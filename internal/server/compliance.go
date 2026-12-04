package server

// Compliance features: legal holds, per-presentation retention, the trash
// (soft delete), four-eyes approval of destructive actions and the
// maintenance work behind them. Audit export lives in auditexport.go and
// data subject access exports in dsar.go.

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Four-eyes actions.
const (
	actionUserDelete   = "user.delete"
	actionResultsErase = "results.erase"
)

type complianceState struct {
	key        ed25519.PrivateKey
	dsar       *ratelimit.Limiter // per operator
	partExport *ratelimit.Limiter // per participant
	auditExp   *ratelimit.Limiter // per admin
	mu         sync.Mutex
	lastAnchor time.Time
}

func (s *Server) initCompliance(d *dynamic) {
	n := d.cfg.Compliance.DSAR.PerUserPerHour
	if n < 1 {
		n = 5
	}
	d.comp = &complianceState{
		key:        s.auditKey,
		dsar:       s.rl.New("dsar", float64(n)/60, n, 10000),
		partExport: s.rl.New("part_export", 6, 3, 100000),
		auditExp:   s.rl.New("audit_export", 1, 5, 1000),
	}
}

func (s *Server) dayMS() int64 { return int64(24 * time.Hour / time.Millisecond) }

// writeHeld answers 409 for an object under legal hold and audits the
// blocked attempt.
func (s *Server) writeHeld(w http.ResponseWriter, r *http.Request, action, targetType, targetID string) {
	s.audit(r.Context(), r, "", action, targetType, targetID, "denied", map[string]any{"reason": "legal_hold"})
	writeErr(w, http.StatusConflict, "legal_hold", "this "+targetType+" is under legal hold and cannot be deleted or erased until the hold is released")
}

// presHeld reports a hold on a presentation (or its owner), failing the
// request on database errors.
func (s *Server) presHeld(w http.ResponseWriter, r *http.Request, action, presID string) bool {
	held, err := s.store.PresentationHeld(r.Context(), presID)
	if err != nil {
		s.fail(w, r, err)
		return true
	}
	if held {
		s.writeHeld(w, r, action, "presentation", presID)
	}
	return held
}

func (s *Server) userHeld(w http.ResponseWriter, r *http.Request, action, userID string) bool {
	held, err := s.store.UserHeld(r.Context(), userID)
	if err != nil {
		s.fail(w, r, err)
		return true
	}
	if held {
		s.writeHeld(w, r, action, "user", userID)
	}
	return held
}

func (s *Server) trashUntil() int64 {
	return s.now().UnixMilli() + int64(s.cfg().Compliance.Deletion.TrashDays)*s.dayMS()
}

// interceptPresentationDelete runs before a presentation is deleted. It
// refuses held presentations and, with soft delete on, moves the
// presentation to the trash instead. It reports whether it answered.
func (s *Server) interceptPresentationDelete(w http.ResponseWriter, r *http.Request, p *model.Presentation) bool {
	if s.presHeld(w, r, "presentation.delete", p.ID) {
		return true
	}
	if !s.cfg().Compliance.Deletion.SoftDelete {
		return false
	}
	it := &store.TrashItem{TargetID: p.ID, OwnerID: p.OwnerID, Label: p.Title, DeletedBy: principalFrom(r.Context()).user.ID, PurgeAt: s.trashUntil()}
	s.live.Flush()
	s.live.Discard(p.ID)
	if err := s.store.TrashPresentation(r.Context(), it); err != nil {
		s.fail(w, r, err)
		return true
	}
	s.audit(r.Context(), r, "", "presentation.trash", "presentation", p.ID, "success", map[string]any{"title": p.Title, "purge_at": it.PurgeAt})
	writeJSON(w, http.StatusOK, map[string]any{"status": "trashed", "purge_at": it.PurgeAt})
	return true
}

// interceptErase runs before results are erased: holds refuse, four-eyes
// turns the request into a pending approval.
func (s *Server) interceptErase(w http.ResponseWriter, r *http.Request, p *model.Presentation) bool {
	if s.presHeld(w, r, "results.erase", p.ID) {
		return true
	}
	if !s.cfg().Compliance.Deletion.FourEyes.ResultsErase {
		return false
	}
	s.requestApproval(w, r, actionResultsErase, "presentation", p.ID, p.Title)
	return true
}

// interceptUserDelete runs before a user is deleted: holds refuse,
// four-eyes asks for approval, soft delete trashes the account.
func (s *Server) interceptUserDelete(w http.ResponseWriter, r *http.Request, u *store.User) bool {
	if s.userHeld(w, r, "user.delete", u.ID) {
		return true
	}
	if s.cfg().Compliance.Deletion.FourEyes.UserDelete {
		s.requestApproval(w, r, actionUserDelete, "user", u.ID, u.Email)
		return true
	}
	if !s.cfg().Compliance.Deletion.SoftDelete {
		return false
	}
	if err := s.trashUser(r.Context(), r, u); err != nil {
		s.fail(w, r, err)
		return true
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "trashed", "purge_at": s.trashUntil()})
	return true
}

func (s *Server) trashUser(ctx context.Context, r *http.Request, u *store.User) error {
	it := &store.TrashItem{TargetID: u.ID, Label: u.Email, DeletedBy: principalFrom(ctx).user.ID, PurgeAt: s.trashUntil()}
	if err := s.store.TrashUser(ctx, it); err != nil {
		return err
	}
	s.audit(ctx, r, "", "user.trash", "user", u.ID, "success", map[string]any{"email": u.Email, "purge_at": it.PurgeAt})
	return nil
}

// ---- legal holds ----

func (s *Server) handleListHolds(w http.ResponseWriter, r *http.Request) {
	hs, err := s.store.ListHolds(r.Context(), r.URL.Query().Get("all") == "1")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type holdView struct {
		store.LegalHold
		Label string `json:"label"`
	}
	out := make([]holdView, 0, len(hs))
	for _, h := range hs {
		out = append(out, holdView{LegalHold: h, Label: s.targetLabel(r.Context(), h.TargetType, h.TargetID)})
	}
	writeJSON(w, http.StatusOK, out)
}

// targetLabel names a hold target for the admin UI ("" when it is gone).
func (s *Server) targetLabel(ctx context.Context, typ, id string) string {
	if typ == store.HoldUser {
		if u, err := s.store.GetUser(ctx, id); err == nil {
			return u.Email
		}
		return ""
	}
	if p, err := s.store.GetPresentationAny(ctx, id); err == nil {
		return p.Title
	}
	return ""
}

func (s *Server) handleCreateHold(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TargetType string `json:"target_type"`
		TargetID   string `json:"target_id"`
		Reason     string `json:"reason"`
		CaseRef    string `json:"case_ref"`
	}
	if err := decode(w, r, 8192, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Reason, in.CaseRef = textutil.Line(in.Reason, 500), textutil.Line(in.CaseRef, 120)
	switch {
	case in.TargetType != store.HoldPresentation && in.TargetType != store.HoldUser:
		s.fail(w, r, &model.ValidationError{Field: "target_type", Message: "target_type must be presentation or user"})
		return
	case in.Reason == "":
		s.fail(w, r, &model.ValidationError{Field: "reason", Message: "a reason is required"})
		return
	case !model.ValidID(in.TargetID):
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	var err error
	if in.TargetType == store.HoldUser {
		_, err = s.store.GetUser(r.Context(), in.TargetID)
	} else {
		_, err = s.store.GetPresentationAny(r.Context(), in.TargetID)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h := &store.LegalHold{ID: model.NewID(), TargetType: in.TargetType, TargetID: in.TargetID, Reason: in.Reason, CaseRef: in.CaseRef,
		CreatedBy: principalFrom(r.Context()).user.ID}
	if err := s.store.CreateHold(r.Context(), h); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "legal_hold.place", in.TargetType, in.TargetID, "success",
		map[string]any{"hold": h.ID, "reason": h.Reason, "case_ref": h.CaseRef})
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) handleReleaseHold(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Reason = textutil.Line(in.Reason, 500)
	if in.Reason == "" {
		s.fail(w, r, &model.ValidationError{Field: "reason", Message: "a reason is required"})
		return
	}
	h, err := s.store.GetHold(r.Context(), r.PathValue("hid"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.ReleaseHold(r.Context(), h.ID, principalFrom(r.Context()).user.ID, in.Reason); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusConflict, "released", "this hold was already released")
			return
		}
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "legal_hold.release", h.TargetType, h.TargetID, "success",
		map[string]any{"hold": h.ID, "reason": in.Reason, "case_ref": h.CaseRef})
	h, _ = s.store.GetHold(r.Context(), h.ID)
	writeJSON(w, http.StatusOK, h)
}

// ---- retention ----

type retentionView struct {
	// Days is the override: 0 inherit, -1 keep until deleted, else days.
	Days          int  `json:"days"`
	EffectiveDays int  `json:"effective_days"`
	GlobalDays    int  `json:"global_days"`
	MinDays       int  `json:"min_days"`
	MaxDays       int  `json:"max_days"`
	AllowOverride bool `json:"allow_override"`
	AllowForever  bool `json:"allow_forever"`
	Held          bool `json:"held"`
}

func (s *Server) retentionOf(ctx context.Context, presID string) (retentionView, error) {
	rb := s.cfg().Compliance.Retention
	v := retentionView{GlobalDays: s.cfg().Privacy.RetentionDays, MinDays: rb.MinDays, MaxDays: rb.MaxDays,
		AllowOverride: rb.AllowOverride, AllowForever: rb.AllowKeepForever}
	d, err := s.store.GetRetention(ctx, presID)
	if err != nil {
		return v, err
	}
	v.Days, v.EffectiveDays = d, s.cfg().RetentionDays(d)
	v.Held, err = s.store.PresentationHeld(ctx, presID)
	return v, err
}

func (s *Server) handleGetRetention(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	v, err := s.retentionOf(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleSetRetention(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActDelete)
	if !ok {
		return
	}
	var in struct {
		Days int `json:"days"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	rb := s.cfg().Compliance.Retention
	switch {
	case in.Days != store.RetentionInherit && !rb.AllowOverride:
		writeErr(w, http.StatusConflict, "retention_locked", "your administrator does not allow per-presentation retention")
		return
	case in.Days == store.RetentionForever && !rb.AllowKeepForever:
		s.fail(w, r, &model.ValidationError{Field: "days", Message: "keeping results until deletion is not allowed"})
		return
	case in.Days < store.RetentionForever || in.Days > 36500,
		in.Days > 0 && ((rb.MinDays > 0 && in.Days < rb.MinDays) || (rb.MaxDays > 0 && in.Days > rb.MaxDays)):
		s.fail(w, r, &model.ValidationError{Field: "days", Message: "retention is outside the allowed range"})
		return
	}
	before, err := s.store.GetRetention(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.SetRetention(r.Context(), p.ID, in.Days, principalFrom(r.Context()).user.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "retention.set", "presentation", p.ID, "success", map[string]any{"before": before, "days": in.Days})
	v, err := s.retentionOf(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// ---- trash ----

func (s *Server) handleListTrash(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	owner := u.ID
	if r.URL.Query().Get("scope") == "all" && auth.Can(u.Role, auth.PermUsersManage) {
		owner = ""
	}
	list, err := s.store.ListTrash(r.Context(), owner)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// trashEntry loads a trash entry the caller may manage: admins any, owners
// their own presentations; everything else is 404.
func (s *Server) trashEntry(w http.ResponseWriter, r *http.Request) (*store.TrashItem, bool) {
	id := r.PathValue("tid")
	u := principalFrom(r.Context()).user
	it, err := s.store.GetTrash(r.Context(), id)
	if err == nil && !auth.Can(u.Role, auth.PermUsersManage) && (it.TargetType != store.HoldPresentation || it.OwnerID != u.ID) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return it, true
}

func (s *Server) handleRestoreTrash(w http.ResponseWriter, r *http.Request) {
	it, ok := s.trashEntry(w, r)
	if !ok {
		return
	}
	if err := s.store.RestoreTrash(r.Context(), it.TargetID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", it.TargetType+".restore", it.TargetType, it.TargetID, "success", map[string]any{"label": it.Label})
	w.WriteHeader(http.StatusNoContent)
}

// handlePurgeTrash deletes a trash entry for good before its time (admin).
func (s *Server) handlePurgeTrash(w http.ResponseWriter, r *http.Request) {
	it, ok := s.trashEntry(w, r)
	if !ok {
		return
	}
	if blocked, err := s.hardDeleteTrash(r.Context(), r, it); err != nil {
		s.fail(w, r, err)
		return
	} else if blocked {
		s.writeHeld(w, r, it.TargetType+".purge", it.TargetType, it.TargetID)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// hardDeleteTrash removes a trashed object for good unless it is held.
func (s *Server) hardDeleteTrash(ctx context.Context, r *http.Request, it *store.TrashItem) (held bool, err error) {
	if it.TargetType == store.HoldUser {
		if held, err = s.store.UserHeld(ctx, it.TargetID); err != nil || held {
			return held, err
		}
		err = s.store.DeleteUser(ctx, it.TargetID)
	} else {
		if held, err = s.store.PresentationHeld(ctx, it.TargetID); err != nil || held {
			return held, err
		}
		s.live.Discard(it.TargetID)
		err = s.store.DeletePresentation(ctx, it.TargetID)
	}
	if errors.Is(err, store.ErrNotFound) {
		err = nil // already gone
	}
	if err != nil {
		return false, err
	}
	if err := s.store.RemoveTrash(ctx, it.TargetID); err != nil {
		return false, err
	}
	s.audit(ctx, r, "", it.TargetType+".purge", it.TargetType, it.TargetID, "success", map[string]any{"label": it.Label})
	return false, nil
}

// ---- four-eyes approvals ----

func (s *Server) requestApproval(w http.ResponseWriter, r *http.Request, action, targetType, targetID, label string) {
	now := s.now().UnixMilli()
	if req, err := s.store.PendingRequest(r.Context(), action, targetID, now); err == nil {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending_approval", "request": req})
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	req := &store.DeletionRequest{ID: model.NewID(), Action: action, TargetType: targetType, TargetID: targetID, Label: label,
		Reason: textutil.Line(r.URL.Query().Get("reason"), 500), RequestedBy: principalFrom(r.Context()).user.ID, RequestedAt: now,
		ExpiresAt: now + s.cfg().Compliance.Deletion.FourEyes.Expiry.Milliseconds()}
	if err := s.store.CreateRequest(r.Context(), req); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "approval.request", targetType, targetID, "pending", map[string]any{"request": req.ID, "action": action})
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending_approval", "request": req})
}

func (s *Server) handleListApprovals(w http.ResponseWriter, r *http.Request) {
	if _, err := s.store.ExpireRequests(r.Context(), s.now().UnixMilli()); err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.store.ListRequests(r.Context(), r.URL.Query().Get("all") == "1")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// decision maps a decision endpoint to the new status and whether the
// decider must differ from the requester.
func (s *Server) handleDecideApproval(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		me := principalFrom(ctx).user
		req, err := s.store.GetRequest(ctx, r.PathValue("rid"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		now := s.now().UnixMilli()
		switch {
		case req.Status != store.RequestPending:
			writeErr(w, http.StatusConflict, "decided", "this request was already "+req.Status)
			return
		case req.ExpiresAt <= now:
			_, _ = s.store.ExpireRequests(ctx, now)
			writeErr(w, http.StatusGone, "expired", "this request has expired; ask again")
			return
		case status == store.RequestCancelled && req.RequestedBy != me.ID:
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		case status != store.RequestCancelled && req.RequestedBy == me.ID:
			s.audit(ctx, r, "", "approval."+statusVerb(status), req.TargetType, req.TargetID, "denied", map[string]any{"request": req.ID, "reason": "four_eyes"})
			writeErr(w, http.StatusForbidden, "four_eyes", "a different administrator must approve or reject your own request")
			return
		}
		if status == store.RequestApproved && !s.approvalExecutable(w, r, req) {
			return
		}
		if err := s.store.DecideRequest(ctx, req.ID, me.ID, status, now, status != store.RequestCancelled); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeErr(w, http.StatusConflict, "decided", "this request was decided by someone else")
				return
			}
			s.fail(w, r, err)
			return
		}
		s.audit(ctx, r, "", "approval."+statusVerb(status), req.TargetType, req.TargetID, "success", map[string]any{"request": req.ID, "action": req.Action, "requested_by": req.RequestedBy})
		if status == store.RequestApproved {
			if err := s.executeApproved(ctx, r, req); err != nil {
				s.fail(w, r, err)
				return
			}
		}
		req, _ = s.store.GetRequest(ctx, req.ID)
		writeJSON(w, http.StatusOK, req)
	}
}

func statusVerb(status string) string {
	switch status {
	case store.RequestApproved:
		return "approve"
	case store.RequestRejected:
		return "reject"
	}
	return "cancel"
}

// approvalExecutable checks that an approved request can run now (target
// exists and is not held).
func (s *Server) approvalExecutable(w http.ResponseWriter, r *http.Request, req *store.DeletionRequest) bool {
	switch req.Action {
	case actionUserDelete:
		u, err := s.store.GetUser(r.Context(), req.TargetID)
		if err != nil {
			s.fail(w, r, err)
			return false
		}
		if u.ID == principalFrom(r.Context()).user.ID {
			writeErr(w, http.StatusConflict, "self", "you cannot delete yourself")
			return false
		}
		if u.Role == auth.RoleAdmin {
			if n, err := s.store.CountAdmins(r.Context()); err != nil || n <= 1 {
				writeErr(w, http.StatusConflict, "last_admin", "at least one administrator must remain")
				return false
			}
		}
		return !s.userHeld(w, r, "user.delete", req.TargetID)
	default:
		if _, err := s.store.GetPresentation(r.Context(), req.TargetID); err != nil {
			s.fail(w, r, err)
			return false
		}
		return !s.presHeld(w, r, "results.erase", req.TargetID)
	}
}

func (s *Server) executeApproved(ctx context.Context, r *http.Request, req *store.DeletionRequest) error {
	if req.Action == actionResultsErase {
		s.live.Flush()
		s.live.Discard(req.TargetID)
		if err := s.store.DeleteResults(ctx, req.TargetID); err != nil {
			return err
		}
		s.shares.drop(req.TargetID)
		s.audit(ctx, r, "", "results.erase", "presentation", req.TargetID, "success", map[string]any{"request": req.ID})
		return nil
	}
	u, err := s.store.GetUser(ctx, req.TargetID)
	if err != nil {
		return err
	}
	if s.cfg().Compliance.Deletion.SoftDelete {
		return s.trashUser(ctx, r, u)
	}
	if err := s.store.DeleteUser(ctx, u.ID); err != nil {
		return err
	}
	s.audit(ctx, r, "", "user.delete", "user", u.ID, "success", map[string]any{"email": u.Email, "request": req.ID})
	return nil
}

// ---- maintenance ----

// purgeRetention applies global and per-presentation retention, skipping
// presentations under legal hold.
func (s *Server) purgeRetention(ctx context.Context, now int64) {
	n, err := s.store.PurgeResults(ctx, now, s.cfg().RetentionDays)
	if err != nil {
		s.log.Error("retention purge failed", "err", err)
		return
	}
	if n == 0 {
		return
	}
	s.log.Info("retention purge", "rows", n)
	s.shares.drop("")
	s.audit(ctx, nil, "", "retention.purge", "system", "", "ok", map[string]any{"rows": n})
	// Drop cached sessions that are not running so purged answers do not
	// linger in memory; they reload from the database.
	for _, a := range s.live.Sessions() {
		if !a.Active {
			s.live.Unload(a.PresentationID)
		}
	}
}

// complianceMaintenance empties the trash, expires approvals and anchors
// the audit chain.
func (s *Server) complianceMaintenance(ctx context.Context, now time.Time) {
	due, err := s.store.DueTrash(ctx, now.UnixMilli())
	if err != nil {
		s.log.Error("trash purge failed", "err", err)
	}
	for i := range due {
		if held, err := s.hardDeleteTrash(ctx, nil, &due[i]); err != nil {
			s.log.Error("trash purge failed", "target", due[i].TargetID, "err", err)
		} else if held {
			s.log.Info("trash purge skipped: legal hold", "target", due[i].TargetID)
		}
	}
	if n, err := s.store.ExpireRequests(ctx, now.UnixMilli()); err != nil {
		s.log.Error("expiring approvals failed", "err", err)
	} else if n > 0 {
		s.audit(ctx, nil, "", "approval.expire", "system", "", "ok", map[string]any{"count": n})
	}
	s.anchorAudit(ctx, now)
}

// anchorAudit logs the chain head at INFO once per anchor interval so
// external log storage keeps checkpoints of the chain.
func (s *Server) anchorAudit(ctx context.Context, now time.Time) {
	iv := s.cfg().Compliance.Audit.AnchorInterval
	if iv <= 0 {
		return
	}
	s.d().comp.mu.Lock()
	due := s.d().comp.lastAnchor.IsZero() || now.Sub(s.d().comp.lastAnchor) >= iv
	if due {
		s.d().comp.lastAnchor = now
	}
	s.d().comp.mu.Unlock()
	if !due {
		return
	}
	seq, head, err := s.store.AuditHead(ctx)
	if err != nil {
		s.log.Error("audit anchor failed", "err", err)
		return
	}
	s.log.Info("audit anchor", "seq", seq, "head_hash", head)
}

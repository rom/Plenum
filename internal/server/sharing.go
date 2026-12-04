package server

import (
	"context"
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/mail"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Sharing presentations with colleagues. Every decision about what a caller
// may do with a presentation is made by auth.Allowed on the Subject built
// here; handlers never compare owner ids themselves.

// subjectFor describes user u in relation to presentation p.
func (s *Server) subjectFor(ctx context.Context, u *store.User, p *model.Presentation) (auth.Subject, error) {
	sub := auth.Subject{Role: u.Role, UserID: u.ID, OwnerID: p.OwnerID}
	if u.ID == p.OwnerID {
		return sub, nil
	}
	role, err := s.store.GetGrantRole(ctx, p.ID, u.ID)
	switch {
	case err == nil:
		sub.Share = role
	case !errors.Is(err, store.ErrNotFound):
		return sub, err
	}
	viaGroup, err := s.groupShareRole(ctx, p.ID, u.ID)
	if err != nil {
		return sub, err
	}
	sub.Share = auth.StrongestShare(sub.Share, viaGroup)
	sub.UnitScope, err = s.unitScopeFor(ctx, u, p.OwnerID)
	return sub, err
}

// accessLabel names how the caller reaches a presentation.
func accessLabel(sub auth.Subject) string {
	switch {
	case sub.UserID == sub.OwnerID:
		return "owner"
	case sub.Share != "":
		return sub.Share
	case sub.UnitScope:
		return "unit"
	}
	return "role"
}

func (s *Server) handleListShared(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	list, err := s.store.ListSharedWith(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	viaGroups, err := s.store.ListSharedViaGroups(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list = mergeShared(list, viaGroups)
	live := map[string]live.ActiveSummary{}
	for _, a := range s.live.Sessions() {
		live[a.PresentationID] = a
	}
	out := make([]presSummary, 0, len(list))
	for _, sp := range list {
		p := sp.Presentation
		// Defence in depth: list only what the central check lets them read.
		if !auth.Allowed(auth.Subject{Role: u.Role, UserID: u.ID, OwnerID: p.OwnerID, Share: sp.Access}, auth.ActRead) {
			continue
		}
		a := live[p.ID]
		out = append(out, presSummary{ID: p.ID, Title: p.Title, Code: p.Code, OwnerID: p.OwnerID, Slides: len(p.Slides),
			Theme: p.Settings.Theme, UpdatedAt: p.UpdatedAt, CreatedAt: p.CreatedAt, Archived: p.Archived, Live: a.Active, Online: a.Online,
			Access: sp.Access, OwnerEmail: sp.OwnerEmail, OwnerName: sp.OwnerName})
	}
	s.addNextStarts(r.Context(), out)
	writeJSON(w, http.StatusOK, out)
}

// handlePermissions tells the UI what the caller may do with a presentation.
func (s *Server) handlePermissions(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActRead)
	if !ok {
		return
	}
	acts := map[string]bool{}
	for _, a := range auth.AllActions {
		acts[a.String()] = auth.Allowed(sub, a)
	}
	writeJSON(w, http.StatusOK, map[string]any{"presentation_id": p.ID, "access": accessLabel(sub), "actions": acts})
}

type accessOwner struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func (s *Server) handleListAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShare)
	if !ok {
		return
	}
	grants, err := s.store.ListGrants(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	groups, err := s.store.ListGroupGrants(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	owner := accessOwner{ID: p.OwnerID}
	if o, err := s.store.GetUser(r.Context(), p.OwnerID); err == nil {
		owner.Email, owner.Name = o.Email, o.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{"owner": owner, "grants": grants, "groups": groups, "roles": auth.ShareRoles,
		"notify": s.mailer.enabled.Load() && s.cfg().Sharing.Notify, "user_search": s.cfg().Sharing.UserSearch})
}

// shareTarget validates a share role for a grantee.
func (s *Server) shareTarget(w http.ResponseWriter, r *http.Request, p *model.Presentation, target *store.User, role string) bool {
	me := principalFrom(r.Context()).user
	switch {
	case !auth.ValidShareRole(role):
		s.fail(w, r, &model.ValidationError{Field: "role", Message: "role must be viewer, moderator, editor or co-owner"})
	case target.ID == p.OwnerID:
		writeErr(w, http.StatusConflict, "owner", "this person owns the presentation")
	case target.ID == me.ID:
		writeErr(w, http.StatusConflict, "self", "you cannot change your own access")
	case !auth.ShareRoleFits(target.Role, role):
		writeErr(w, http.StatusUnprocessableEntity, "role_not_allowed", "this person's account role cannot use that access level")
	default:
		return true
	}
	return false
}

func (s *Server) handleGrantAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShare)
	if !ok {
		return
	}
	var in struct {
		Email  string `json:"email"`
		Role   string `json:"role"`
		Notify bool   `json:"notify"`
	}
	if err := decode(w, r, 2048, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	me := principalFrom(r.Context()).user
	if s.d().lim.search != nil && !s.d().lim.search.Allow(me.ID) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests, wait a moment")
		return
	}
	email := store.NormalizeEmail(textutil.Line(in.Email, 320))
	if !validEmail(email) {
		s.fail(w, r, &model.ValidationError{Field: "email", Message: "enter a valid e-mail address"})
		return
	}
	target, err := s.store.GetUserByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) || (err == nil && target.Disabled) {
		writeErr(w, http.StatusNotFound, "no_user", "nobody with that e-mail address can sign in here")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.shareTarget(w, r, p, target, in.Role) {
		return
	}
	if n, err := s.store.CountGrants(r.Context(), p.ID); err != nil {
		s.fail(w, r, err)
		return
	} else if n >= store.MaxGrantsPerPresentation {
		writeErr(w, http.StatusConflict, "limit", "this presentation is shared with too many people")
		return
	}
	g := &store.Grant{PresentationID: p.ID, UserID: target.ID, Role: in.Role, GrantedBy: me.ID}
	previous, err := s.store.PutGrant(r.Context(), g)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	status, action := http.StatusCreated, "share.grant"
	if previous != "" {
		status, action = http.StatusOK, "share.update"
	}
	s.audit(r.Context(), r, "", action, "presentation", p.ID, "success",
		map[string]any{"user_id": target.ID, "email": target.Email, "role": in.Role, "before": previous})
	notified := false
	if previous == "" && in.Notify && s.mailer.enabled.Load() && s.cfg().Sharing.Notify {
		notified = s.notifyShare(me, target, p, in.Role)
	}
	writeJSON(w, status, map[string]any{"user_id": target.ID, "email": target.Email, "name": target.Name, "role": in.Role, "notified": notified})
}

func (s *Server) handleUpdateAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShare)
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	uid := r.PathValue("user")
	if !model.ValidID(uid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	before, err := s.store.GetGrantRole(r.Context(), p.ID, uid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	target, err := s.store.GetUser(r.Context(), uid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.shareTarget(w, r, p, target, in.Role) {
		return
	}
	if _, err := s.store.PutGrant(r.Context(), &store.Grant{PresentationID: p.ID, UserID: uid, Role: in.Role, GrantedBy: principalFrom(r.Context()).user.ID}); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "share.update", "presentation", p.ID, "success",
		map[string]any{"user_id": uid, "email": target.Email, "role": in.Role, "before": before})
	writeJSON(w, http.StatusOK, map[string]any{"user_id": uid, "email": target.Email, "name": target.Name, "role": in.Role})
}

// handleRevokeAccess removes a grant. Anyone with share rights may remove
// anybody's grant; everybody may remove their own ("leave").
func (s *Server) handleRevokeAccess(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActRead)
	if !ok {
		return
	}
	uid := r.PathValue("user")
	leaving := uid == sub.UserID && sub.Share != ""
	if !leaving && !auth.Allowed(sub, auth.ActShare) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if !model.ValidID(uid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	before, err := s.store.GetGrantRole(r.Context(), p.ID, uid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.DeleteGrant(r.Context(), p.ID, uid); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "share.revoke", "presentation", p.ID, "success",
		map[string]any{"user_id": uid, "role": before, "self": leaving})
	w.WriteHeader(http.StatusNoContent)
}

// MaxUserSearchResults bounds the colleague picker.
const MaxUserSearchResults = 8

// handleUserSearch suggests colleagues to share with. To limit account
// enumeration it needs a role that can share, at least 3 characters (or a
// full address in "exact" mode), returns at most 8 enabled accounts with
// only e-mail and name, and is rate-limited per user.
func (s *Server) handleUserSearch(w http.ResponseWriter, r *http.Request) {
	me := principalFrom(r.Context()).user
	if s.d().lim.search != nil && !s.d().lim.search.Allow(me.ID) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests, wait a moment")
		return
	}
	q := store.NormalizeEmail(textutil.Line(r.URL.Query().Get("q"), 320))
	exact := s.cfg().Sharing.UserSearch == "exact"
	if exact && !validEmail(q) || !exact && utf8.RuneCountInString(q) < 3 {
		writeJSON(w, http.StatusOK, []store.UserMatch{})
		return
	}
	list, err := s.store.SearchUsers(r.Context(), q, exact, me.ID, MaxUserSearchResults)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// notifyShare e-mails the grantee; the link opens the editor, or the
// results for viewers.
func (s *Server) notifyShare(from, to *store.User, p *model.Presentation, role string) bool {
	path := "/edit/" + p.ID
	if role == auth.ShareViewer {
		path = "/results/" + p.ID
	}
	name := from.Name
	if name == "" {
		name = from.Email
	}
	msg := mail.Render(mail.KindShared, mailLang(p.Settings.Language), mail.Data{Product: s.cfg().Branding.ProductName,
		Email: to.Email, Link: s.link(path), Inviter: name, Title: p.Title, Role: role})
	msg.To = to.Email
	return s.mailer.outbox.Enqueue(msg)
}

package server

// Q&A moderation API (see internal/live/qa.go). Every route needs the
// moderate action on the presentation: owners, editors, co-owners, admins
// and the "moderator" share role. A moderator can do nothing here that
// edits the presentation or controls the session; those routes keep
// requiring write or present.

import (
	"bytes"
	"context"
	"net/http"
	"sort"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// maxQABody bounds a moderation command (a reply is the largest part).
const maxQABody = 32 << 10

// qaSession resolves the presentation (moderate access) and its session.
func (s *Server) qaSession(w http.ResponseWriter, r *http.Request) (*model.Presentation, *live.Session, bool) {
	p, ok := s.loadPres(w, r, auth.ActModerate)
	if !ok {
		return nil, nil, false
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	return p, sess, true
}

// handleQASnapshot returns the moderator view: the presenter frame, which
// holds every question with its moderation data and the labels.
func (s *Server) handleQASnapshot(w http.ResponseWriter, r *http.Request) {
	_, sess, ok := s.qaSession(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, sess.Snapshot())
}

func (s *Server) qaSource(w http.ResponseWriter, r *http.Request) (live.FrameSource, bool) {
	p, ok := s.loadPres(w, r, auth.ActModerate)
	if !ok {
		return nil, false
	}
	src, err := s.live.Source(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return src, true
}

func (s *Server) handleQAStream(w http.ResponseWriter, r *http.Request) {
	if src, ok := s.qaSource(w, r); ok {
		s.stream(w, r, src, live.AudiencePresenter)
	}
}

func (s *Server) handleQAWS(w http.ResponseWriter, r *http.Request) {
	if src, ok := s.qaSource(w, r); ok {
		s.wsStream(w, r, src, live.AudiencePresenter)
	}
}

// canModerate reports whether user id may moderate p (assignment target).
func (s *Server) canModerate(ctx context.Context, p *model.Presentation, id string) (bool, error) {
	u, err := s.store.GetUser(ctx, id)
	if err != nil {
		return false, nil
	}
	if u.Disabled {
		return false, nil
	}
	sub, err := s.subjectFor(ctx, u, p)
	if err != nil {
		return false, err
	}
	return auth.Allowed(sub, auth.ActModerate), nil
}

func validQAAction(a string) bool {
	for _, x := range live.QAActions {
		if x == a {
			return true
		}
	}
	return false
}

// handleQAAction applies one moderation command.
func (s *Server) handleQAAction(w http.ResponseWriter, r *http.Request) {
	p, sess, ok := s.qaSession(w, r)
	if !ok {
		return
	}
	var a live.QAAction
	if err := decode(w, r, maxQABody, &a); err != nil {
		s.fail(w, r, err)
		return
	}
	if !validQAAction(a.Action) {
		s.fail(w, r, live.ErrBadAction)
		return
	}
	if a.Action == "assign" && a.Assignee != "" {
		ok, err := s.canModerate(r.Context(), p, a.Assignee)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !ok {
			s.fail(w, r, &model.ValidationError{Field: "assignee", Message: "this person cannot moderate this presentation"})
			return
		}
	}
	me := principalFrom(r.Context()).user
	id, err := sess.Moderate(a, live.QAActor{ID: me.ID, Name: displayName(me)})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	detail := map[string]any{"target": textutil.Line(a.Target, 64)}
	switch a.Action {
	case "merge":
		detail["ids"] = len(a.IDs)
		if len(a.IDs) <= model.MaxMergeBatch {
			detail["merged"] = a.IDs
		}
	case "status", "followup":
		detail["status"] = textutil.Line(a.Status, 16)
	case "assign":
		detail["assignee"] = a.Assignee
	case "reply":
		detail["reply"], detail["visibility"] = id, a.Visibility
	case "reply_edit", "reply_delete":
		detail["reply"] = textutil.Line(a.Reply, 64)
	case "labels":
		detail["labels"] = len(a.Labels)
	case "label_create", "label_update", "label_delete":
		detail["label"] = id
	}
	s.audit(r.Context(), r, "", "qa."+a.Action, "presentation", p.ID, "success", detail)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "frame": sess.Snapshot()})
}

// qaPerson is someone a question can be assigned to.
type qaPerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// assignees lists who may be assigned questions: the owner and the people
// the presentation is shared with who may moderate, the caller, and anyone
// a question is currently assigned to (so names resolve).
func (s *Server) assignees(ctx context.Context, p *model.Presentation, extra ...string) ([]qaPerson, error) {
	seen := map[string]bool{}
	var out []qaPerson
	add := func(id string, check bool) error {
		if id == "" || seen[id] {
			return nil
		}
		seen[id] = true
		u, err := s.store.GetUser(ctx, id)
		if err != nil || u.Disabled {
			return nil
		}
		if check {
			sub, err := s.subjectFor(ctx, u, p)
			if err != nil {
				return err
			}
			if !auth.Allowed(sub, auth.ActModerate) {
				return nil
			}
		}
		out = append(out, qaPerson{ID: u.ID, Name: u.Name, Email: u.Email})
		return nil
	}
	if err := add(p.OwnerID, true); err != nil {
		return nil, err
	}
	grants, err := s.store.ListGrants(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	for _, g := range grants {
		if err := add(g.UserID, true); err != nil {
			return nil, err
		}
	}
	for _, id := range extra {
		if err := add(id, false); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Name+out[i].Email < out[j].Name+out[j].Email
	})
	return out, nil
}

func (s *Server) handleQAAssignees(w http.ResponseWriter, r *http.Request) {
	p, sess, ok := s.qaSession(w, r)
	if !ok {
		return
	}
	extra := []string{principalFrom(r.Context()).user.ID}
	for _, it := range sess.Followup() {
		extra = append(extra, it.Assignee)
	}
	list, err := s.assignees(r.Context(), p, extra...)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// followupRows resolves owner names of the follow-up list.
func (s *Server) followupRows(ctx context.Context, items []live.FollowupItem) []export.FollowupRow {
	names := map[string]string{}
	out := make([]export.FollowupRow, 0, len(items))
	for _, it := range items {
		owner := ""
		if it.Assignee != "" {
			n, ok := names[it.Assignee]
			if !ok {
				if u, err := s.store.GetUser(ctx, it.Assignee); err == nil {
					n = displayName(u)
				}
				names[it.Assignee] = n
			}
			owner = n
		}
		out = append(out, export.FollowupRow{Question: it.Question, Votes: it.Votes, Labels: it.Labels, Owner: owner,
			Status: it.Status, Moderation: it.Moderated, Answer: it.Answer, Merged: it.Merged, CreatedAt: it.CreatedAt})
	}
	return out
}

// followupView is a follow-up list row for the API.
type followupView struct {
	live.FollowupItem
	Owner string `json:"owner,omitempty"`
}

func (s *Server) handleQAFollowup(w http.ResponseWriter, r *http.Request) {
	_, sess, ok := s.qaSession(w, r)
	if !ok {
		return
	}
	items := sess.Followup()
	rows := s.followupRows(r.Context(), items)
	out := make([]followupView, len(items))
	for i := range items {
		out[i] = followupView{FollowupItem: items[i], Owner: rows[i].Owner}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "statuses": model.FollowStatuses})
}

func (s *Server) handleQAFollowupExport(w http.ResponseWriter, r *http.Request) {
	p, sess, ok := s.qaSession(w, r)
	if !ok {
		return
	}
	format := r.PathValue("format")
	if format != "csv" && format != "xlsx" {
		writeErr(w, http.StatusNotFound, "not_found", "unknown format")
		return
	}
	sheets := []export.Sheet{export.FollowupSheet(s.followupRows(r.Context(), sess.Followup()))}
	var buf bytes.Buffer
	var err error
	if format == "csv" {
		err = export.WriteCSV(&buf, sheets)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	} else {
		err = export.WriteXLSX(&buf, sheets)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := safeFilename(p.Title) + "-followup-" + s.now().UTC().Format("20060102") + "." + format
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	s.audit(r.Context(), r, "", "qa.followup.export", "presentation", p.ID, "success", map[string]any{"format": format})
	_, _ = w.Write(buf.Bytes())
}

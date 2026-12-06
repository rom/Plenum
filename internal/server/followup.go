package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/ai"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// "Ask follow-up": the presenter inserts a new open-text or multiple choice
// question after the current slide from the console (or the phone remote)
// and can open voting on it at once, without going to the editor.
//
// The insert is one server-side operation, "insert slide S after slide X",
// applied to the stored presentation under the save lock with the usual
// revision check (see collab.InsertAfter): it never sends or overwrites the
// whole deck, so concurrent editor saves survive, and editors receive the
// new slide through the presence stream like any other saved change. The
// slide id is derived from the client's request id, so a retry or a double
// click inserts once.

// Limits of a follow-up question.
const (
	followUpMinOptions = 2
	followUpMaxOptions = 8
	maxFollowUpBody    = 16 << 10
)

// followUpRequest is the body of POST .../live/followup and
// /remote/followup.
type followUpRequest struct {
	// RequestID is chosen by the client once per dialog submission and
	// reused on retries (idempotency key).
	RequestID string `json:"request_id"`
	// After is the anchor slide (the console's current slide); empty uses
	// the live session's current slide. AfterIndex is where the client saw
	// it (informational: it tells "moved" from "found").
	After      string          `json:"after,omitempty"`
	AfterIndex *int            `json:"after_index,omitempty"`
	Type       model.SlideType `json:"type"`
	Title      string          `json:"title"`
	Options    []string        `json:"options,omitempty"`
	// MultiSelect (multiple choice) lets participants pick several options.
	MultiSelect bool `json:"multi_select,omitempty"`
	// MaxEntries (open text) is how many answers each participant may send.
	MaxEntries int `json:"max_entries,omitempty"`
	// Activate goes to the new slide and opens voting.
	Activate bool `json:"activate,omitempty"`
	// AI is set when the question started as a suggestion (provenance for
	// the audit log and the speaker notes).
	AI *followUpAI `json:"ai,omitempty"`
}

// followUpAI describes the suggestion a follow-up question was based on.
type followUpAI struct {
	Source   string `json:"source"` // "ai" or "fallback" (built-in suggestion)
	Provider string `json:"provider,omitempty"`
	Edited   bool   `json:"edited"`
}

// followUpResponse answers an insert.
type followUpResponse struct {
	SlideID string `json:"slide_id"`
	// Index is the slide's position now (-1 when a replayed insert's slide
	// was deleted since).
	Index int `json:"index"`
	// Anchor is collab.AnchorFound, AnchorMoved or AnchorMissing (empty
	// on a replay).
	Anchor       string               `json:"anchor,omitempty"`
	Replayed     bool                 `json:"replayed"`
	Activated    bool                 `json:"activated"`
	Revision     int64                `json:"revision"`
	Slide        *model.Slide         `json:"slide,omitempty"`
	Presentation *model.Presentation  `json:"presentation"`
	Live         *live.PresenterFrame `json:"live"`
}

// buildFollowUp validates a request and builds the slide (normalised).
func buildFollowUp(in followUpRequest, id, lang string) (model.Slide, error) {
	verr := func(field, msg string, a ...any) error {
		return &model.ValidationError{Field: field, Message: fmt.Sprintf(msg, a...)}
	}
	if !model.ValidID(in.RequestID) {
		return model.Slide{}, verr("request_id", "invalid request id")
	}
	if in.After != "" && !model.ValidID(in.After) {
		return model.Slide{}, verr("after", "invalid id")
	}
	sl := model.Slide{ID: id, Type: in.Type, Title: textutil.Line(in.Title, model.MaxTitleRunes)}
	if sl.Title == "" {
		return model.Slide{}, verr("title", "is required")
	}
	switch in.Type {
	case model.MultipleChoice:
		if len(in.Options) < followUpMinOptions || len(in.Options) > followUpMaxOptions {
			return model.Slide{}, verr("options", "%d to %d options", followUpMinOptions, followUpMaxOptions)
		}
		seen := map[string]bool{}
		for i, o := range in.Options {
			label := textutil.Line(o, model.MaxLabelRunes)
			k := strings.ToLower(label)
			if label == "" {
				return model.Slide{}, verr(fmt.Sprintf("options[%d]", i), "is required")
			}
			if seen[k] {
				return model.Slide{}, verr(fmt.Sprintf("options[%d]", i), "duplicate option")
			}
			seen[k] = true
			sl.Options = append(sl.Options, model.Option{ID: fmt.Sprintf("o%d", i+1), Label: label})
		}
		sl.MultiSelect = in.MultiSelect
	case model.OpenText:
		if len(in.Options) > 0 || in.MultiSelect {
			return model.Slide{}, verr("options", "open text questions have no options")
		}
		if in.MaxEntries < 0 || in.MaxEntries > 10 {
			return model.Slide{}, verr("max_entries", "1 to 10")
		}
		sl.MaxEntries = in.MaxEntries
	default:
		return model.Slide{}, verr("type", "must be open_text or multiple_choice")
	}
	if a := in.AI; a != nil {
		if a.Source != "ai" && a.Source != "fallback" {
			return model.Slide{}, verr("ai.source", "must be ai or fallback")
		}
		if a.Source == "ai" {
			sl.Notes = ai.Note(lang)
		}
	}
	if err := model.NormalizeSlideIn(&sl, 0, lang); err != nil {
		return model.Slide{}, err
	}
	return sl, nil
}

// followUpCaller is who inserts: the signed-in user (console) or the
// presenter who issued a phone remote link.
type followUpCaller struct {
	user *store.User
	via  string // "console" or "remote"
}

// insertFollowUp performs the insert (see the file comment). sess is the
// presentation's live session on this node (the owner).
func (s *Server) insertFollowUp(ctx context.Context, r *http.Request, p *model.Presentation, sess *live.Session, c followUpCaller, in followUpRequest) (*followUpResponse, error) {
	slideID := collab.FollowUpID(p.ID, c.user.ID, in.RequestID)
	sl, err := buildFollowUp(in, slideID, p.Settings.Language)
	if err != nil {
		return nil, err
	}
	key := c.user.ID + "\x00" + in.RequestID
	defer s.collab.LockSave(p.ID)()
	if id, ok := sess.FollowUpFor(key); ok {
		return s.replayFollowUp(ctx, sess, id)
	}
	after := in.After
	if after == "" {
		pres, st := sess.Presentation(), sess.State()
		if st.SlideIndex >= 0 && st.SlideIndex < len(pres.Slides) {
			after = pres.Slides[st.SlideIndex].ID
		}
	}
	seenAt := -1
	if in.AfterIndex != nil {
		seenAt = *in.AfterIndex
	}
	var next *model.Presentation
	var idx int
	var anchor string
	for attempt := 1; ; attempt++ {
		cur, err := s.store.GetPresentation(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if _, i := cur.SlideByID(slideID); i >= 0 {
			// Inserted by an earlier attempt whose answer was lost (or on
			// another process before a restart).
			sess.RememberFollowUp(key, slideID)
			return s.replayFollowUp(ctx, sess, slideID)
		}
		next, idx, anchor = collab.InsertAfter(cur, sl, after, seenAt)
		if err := model.Normalize(next); err != nil {
			return nil, err
		}
		_, err = s.commitPresNote(ctx, cur, next, c.user, slideID)
		if errors.Is(err, store.ErrStale) && attempt < maxSaveAttempts {
			continue
		}
		if err != nil {
			return nil, err
		}
		break
	}
	sess.RememberFollowUp(key, slideID)
	out := &followUpResponse{SlideID: slideID, Index: idx, Anchor: anchor, Revision: next.Revision, Slide: &next.Slides[idx], Presentation: next}
	if in.Activate {
		started, err := sess.Activate(slideID)
		out.Activated = err == nil
		if started {
			s.trackRun(ctx, r, p, sess, "start")
		}
	}
	details := map[string]any{"slide": slideID, "type": string(sl.Type), "index": idx, "anchor": anchor,
		"revision": next.Revision, "activated": out.Activated, "via": c.via}
	if a := in.AI; a != nil {
		details["assisted_by"] = "ai"
		details["ai_source"] = a.Source
		details["ai_provider"] = textutil.Line(a.Provider, 64)
		details["ai_edited"] = a.Edited
	}
	s.audit(ctx, r, "", "presentation.followup", "presentation", p.ID, "success", details)
	out.Live = sess.Snapshot()
	return out, nil
}

// replayFollowUp answers a repeated request: the slide it created, where
// it is now, and nothing changed.
func (s *Server) replayFollowUp(ctx context.Context, sess *live.Session, slideID string) (*followUpResponse, error) {
	cur, err := s.store.GetPresentation(ctx, sess.ID())
	if err != nil {
		return nil, err
	}
	out := &followUpResponse{SlideID: slideID, Index: -1, Replayed: true, Revision: cur.Revision, Presentation: cur, Live: sess.Snapshot()}
	if sl, i := cur.SlideByID(slideID); sl != nil {
		out.Index, out.Slide = i, sl
	}
	return out, nil
}

// handleFollowUp is POST /presentations/{id}/live/followup. The caller
// must be allowed to edit the presentation and to present it, or be a
// co-host with the follow-up capability (auth.MayFollowUp).
func (s *Server) handleFollowUp(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActRead)
	if !ok {
		return
	}
	if !auth.MayFollowUp(sub) {
		if auth.Allowed(sub, auth.ActWrite) {
			writeErr(w, http.StatusForbidden, "forbidden", "you may not control this session")
			return
		}
		if auth.Allowed(sub, auth.ActCohost) {
			s.audit(r.Context(), r, "", "cohost.denied", "presentation", p.ID, "denied", map[string]any{"action": "followup"})
		}
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	via := "console"
	if !auth.Allowed(sub, auth.ActWrite) {
		via = "cohost"
	}
	var in followUpRequest
	if err := decode(w, r, maxFollowUpBody, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	me := principalFrom(r.Context()).user
	out, err := s.insertFollowUp(r.Context(), r, p, sess, followUpCaller{user: me, via: via}, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !out.Replayed && helping(r, sub) {
		sess.NoteCohost(me.ID, displayName(me), "followup", 1)
	}
	writeJSON(w, http.StatusOK, out)
}

// remoteMayFollowUp reports whether the presenter behind a remote link may
// insert follow-up questions: they must be allowed to edit the
// presentation as well as present it (re-checked on every request).
func (s *Server) remoteMayFollowUp(ctx context.Context, rc *remoteCtx) bool {
	sub, err := s.subjectFor(ctx, rc.user, rc.pres)
	return err == nil && auth.Allowed(sub, auth.ActWrite) && auth.Allowed(sub, auth.ActPresent)
}

// handleRemoteFollowUpInfo tells the phone whether to offer the action.
func (s *Server) handleRemoteFollowUpInfo(w http.ResponseWriter, r *http.Request, rc *remoteCtx) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"allowed": s.remoteMayFollowUp(r.Context(), rc)})
}

// handleRemoteFollowUp is "Ask follow-up" from the phone remote.
func (s *Server) handleRemoteFollowUp(w http.ResponseWriter, r *http.Request, rc *remoteCtx) {
	if !s.remoteMayFollowUp(r.Context(), rc) {
		s.audit(r.Context(), r, "", "remote.denied", "presentation", rc.pres.ID, "denied", map[string]any{"action": "followup"})
		writeErr(w, http.StatusForbidden, "forbidden", "this action is not available on the remote")
		return
	}
	var in followUpRequest
	if err := decode(w, r, maxFollowUpBody, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.insertFollowUp(r.Context(), r, rc.pres, rc.sess, followUpCaller{user: rc.user, via: "remote"}, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

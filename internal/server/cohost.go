package server

// Co-hosts: people who help the presenter during a live session. A
// presentation is shared with them as "co-host" with a set of
// capabilities (auth.Caps): moderate replies, manage the Q&A, ask
// follow-up questions, move between slides. The co-host console uses:
//
//   - GET  .../cohost              what the caller may do, the deck outline
//     and the presenter frame;
//   - GET  .../cohost/stream, /ws  the presenter frames (relayed in cluster
//     mode like the presenter's own stream);
//   - POST .../cohost              the live controls a capability allows;
//   - POST .../qa                  Q&A moderation (capability "qa", the
//     same routes as the moderator view);
//   - POST .../live/followup       "Ask follow-up" (capability
//     "followup");
//   - POST .../cohost/presence     the console's heartbeat, so the
//     presenter sees who is co-hosting.
//
// What co-hosts do is added to the presenter's activity line (see
// live/cohost.go).
//
// Every request re-checks the capability through auth.Allowed, so taking
// one away (or the grant) works at once. Requests are about one
// presentation and are proxied to the node that owns its live session.

import (
	"net/http"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// cohostControls maps each live control a co-host may send to the
// action it needs. Everything else (start, stop, reset, timers, results,
// the big screen…) stays with the presenter.
var cohostControls = map[string]auth.Action{
	"entry_status": auth.ActModerateReplies,
	"hide_word":    auth.ActModerateReplies,
	"show_word":    auth.ActModerateReplies,
	"goto":         auth.ActNavigate,
	"next":         auth.ActNavigate,
	"prev":         auth.ActNavigate,
}

// cohostSlide is one slide of the deck outline in the co-host console.
type cohostSlide struct {
	ID     string          `json:"id"`
	Type   model.SlideType `json:"type"`
	Title  string          `json:"title"`
	Hidden bool            `json:"hidden,omitempty"`
}

// cohostView answers GET .../cohost.
type cohostView struct {
	PresentationID string               `json:"presentation_id"`
	Access         string               `json:"access"`
	Can            auth.CohostView      `json:"can"`
	CanPresent     bool                 `json:"can_present"`
	CanEdit        bool                 `json:"can_edit"`
	Slides         []cohostSlide        `json:"slides"`
	Live           *live.PresenterFrame `json:"live"`
}

// cohostSession resolves the presentation (co-host console access) and
// its live session.
func (s *Server) cohostSession(w http.ResponseWriter, r *http.Request) (*model.Presentation, auth.Subject, *live.Session, bool) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActCohost)
	if !ok {
		return nil, sub, nil, false
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return nil, sub, nil, false
	}
	return p, sub, sess, true
}

func (s *Server) handleCohostSnapshot(w http.ResponseWriter, r *http.Request) {
	_, sub, sess, ok := s.cohostSession(w, r)
	if !ok {
		return
	}
	pres := sess.Presentation()
	out := cohostView{PresentationID: pres.ID, Access: accessLabel(sub), Can: auth.CohostFor(sub),
		CanPresent: auth.Allowed(sub, auth.ActPresent), CanEdit: auth.Allowed(sub, auth.ActWrite),
		Slides: make([]cohostSlide, 0, len(pres.Slides)), Live: sess.Snapshot()}
	for _, sl := range pres.Slides {
		out.Slides = append(out.Slides, cohostSlide{ID: sl.ID, Type: sl.Type, Title: sl.Title, Hidden: sl.Hidden})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) cohostSource(w http.ResponseWriter, r *http.Request) (live.FrameSource, bool) {
	p, ok := s.loadPres(w, r, auth.ActCohost)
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

func (s *Server) handleCohostStream(w http.ResponseWriter, r *http.Request) {
	if src, ok := s.cohostSource(w, r); ok {
		s.stream(w, r, src, live.AudiencePresenter)
	}
}

func (s *Server) handleCohostWS(w http.ResponseWriter, r *http.Request) {
	if src, ok := s.cohostSource(w, r); ok {
		s.wsStream(w, r, src, live.AudiencePresenter)
	}
}

// handleCohostControl applies one live control a capability allows. A
// control outside the co-host set, or one the caller's capabilities do
// not cover, is refused (403) and the refusal is audited.
func (s *Server) handleCohostControl(w http.ResponseWriter, r *http.Request) {
	p, sub, sess, ok := s.cohostSession(w, r)
	if !ok {
		return
	}
	var c live.Control
	if err := decode(w, r, 4096, &c); err != nil {
		s.fail(w, r, err)
		return
	}
	need, known := cohostControls[c.Action]
	if !known || !auth.Allowed(sub, need) {
		s.audit(r.Context(), r, "", "cohost.denied", "presentation", p.ID, "denied", map[string]any{"action": textutil.Line(c.Action, 32)})
		writeErr(w, http.StatusForbidden, "forbidden", "you may not do this in this session")
		return
	}
	if err := sess.Control(c); err != nil {
		s.fail(w, r, err)
		return
	}
	details := map[string]any{"via": "cohost", "access": accessLabel(sub)}
	switch c.Action {
	case "entry_status":
		details["target"], details["status"] = textutil.Line(c.Target, 64), textutil.Line(c.Status, 16)
	case "hide_word", "show_word":
		details["word"] = textutil.Line(c.Word, 50)
	case "goto":
		details["index"] = c.Index
	}
	s.audit(r.Context(), r, "", "live."+c.Action, "presentation", p.ID, "success", details)
	if kind := controlActivity(c); kind != "" {
		me := principalFrom(r.Context()).user
		sess.NoteCohost(me.ID, displayName(me), kind, 1)
	}
	writeJSON(w, http.StatusOK, sess.Snapshot())
}

// handleCohostPresence is the co-host console's heartbeat: {"leave": true}
// when it closes. 204.
func (s *Server) handleCohostPresence(w http.ResponseWriter, r *http.Request) {
	_, _, sess, ok := s.cohostSession(w, r)
	if !ok {
		return
	}
	var in struct {
		Leave bool `json:"leave"`
	}
	if err := decode(w, r, 256, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	me := principalFrom(r.Context()).user
	sess.CohostBeat(me.ID, displayName(me), in.Leave)
	w.WriteHeader(http.StatusNoContent)
}

// cohostConsoleHeader marks requests the co-host console sends to the
// shared Q&A and follow-up routes, so the presenter sees them in the
// activity line. It only labels the caller's own, authorised actions.
const cohostConsoleHeader = "X-Plenum-Console"

// helping reports whether an action counts as a helper's for the
// activity line: sent from the co-host console, or by someone who cannot
// present (co-hosts, moderators).
func helping(r *http.Request, sub auth.Subject) bool {
	return r.Header.Get(cohostConsoleHeader) == "cohost" || !auth.Allowed(sub, auth.ActPresent)
}

// controlActivity names a co-host live control for the activity line.
func controlActivity(c live.Control) string {
	switch c.Action {
	case "entry_status":
		switch c.Status {
		case store.StatusVisible:
			return "replies_approved"
		case store.StatusHidden:
			return "replies_hidden"
		}
	case "hide_word":
		return "words_hidden"
	case "show_word":
		return "words_shown"
	case "goto", "next", "prev":
		return "slide"
	}
	return ""
}

// qaActivity names a Q&A command for the activity line ("" for label
// management) and how many questions it touched.
func qaActivity(a live.QAAction) (string, int) {
	switch a.Action {
	case "status":
		switch a.Status {
		case store.StatusVisible:
			return "questions_approved", 1
		case store.StatusAnswered:
			return "questions_answered", 1
		case store.StatusHidden:
			return "questions_hidden", 1
		}
		return "questions_updated", 1
	case "reply":
		return "questions_replied", 1
	case "pin":
		return "questions_pinned", 1
	case "merge":
		return "questions_merged", len(a.IDs)
	case "label_create", "label_update", "label_delete", "unpin":
		return "", 0
	}
	return "questions_updated", 1
}

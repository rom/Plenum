package live

// The big screen's view of a reply list: the presenter scrolls a long list
// of open text answers, reflections or Q&A questions (the index of the
// first reply shown) and zooms one reply to fill the screen. Both are part
// of the presenter state, so every big screen and embed follows them;
// phones never see them. Only replies the audience may see can be shown:
// the list is the audience projection, and the zoomed reply is looked up
// in it again for every frame, so a reply that is hidden afterwards
// disappears from the screen at once.

import (
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// RepliesView is the frame's view of the reply list of the current slide.
type RepliesView struct {
	// Top is the index of the first reply the big screen shows.
	Top  int          `json:"top"`
	Zoom *ZoomedReply `json:"zoom,omitempty"`
}

// ZoomedReply is the reply shown enlarged on the big screen.
type ZoomedReply struct {
	// Kind is "entry" (open text, note, reflection) or "question".
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Body string `json:"body"`
	// Count is how many participants gave an entry (grouped replies).
	Count int `json:"count,omitempty"`
	// Area is the area id of a quadrant note.
	Area string `json:"area,omitempty"`
	// Votes and Answered describe a question.
	Votes    int  `json:"votes,omitempty"`
	Answered bool `json:"answered,omitempty"`
}

// Kinds of a zoomed reply.
const (
	ZoomEntry    = "entry"
	ZoomQuestion = "question"
)

// scrollsReplies reports whether the big screen shows a scrollable reply
// list on slides of type t.
func scrollsReplies(t model.SlideType) bool {
	return t == model.OpenText || t == model.Prediction || t == model.QA
}

// zoomsReplies reports whether a reply of a slide of type t can be zoomed.
func zoomsReplies(t model.SlideType) bool {
	return scrollsReplies(t) || t == model.QuadrantNotes
}

// replyList returns the replies the big screen may show on sl, in its
// order, and maps ids of grouped replies to their group (nil when the
// list is not on the screen now). Caller holds s.mu.
func (s *Session) replyList(sl *model.Slide) ([]ZoomedReply, map[string]string) {
	if sl.Type == model.QA {
		var out []ZoomedReply
		for _, q := range s.sortedQuestions(true) {
			if publicStatus(q.Status) {
				out = append(out, ZoomedReply{Kind: ZoomQuestion, ID: q.ID, Body: q.Body, Votes: q.Votes, Answered: q.Status == store.StatusAnswered})
			}
		}
		return out, nil
	}
	if !groupsReplies(sl.Type) || !s.state.ResultsVisible || (sl.Type == model.Prediction && !s.revealedState(sl)) {
		return nil, nil
	}
	views, alias := groupedEntries(s.data(sl.ID), true, MaxEntriesShown)
	out := make([]ZoomedReply, len(views))
	for i, v := range views {
		out[i] = ZoomedReply{Kind: ZoomEntry, ID: v.ID, Body: v.Body, Count: v.Count, Area: v.Area}
	}
	return out, alias
}

// findReply looks a reply up by id (or the id of any reply of its group).
func findReply(list []ZoomedReply, alias map[string]string, id string) *ZoomedReply {
	if a, ok := alias[id]; ok {
		id = a
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

// repliesControl applies replies_scroll (Index: the first reply shown),
// replies_zoom (Target: a reply id) and replies_unzoom. Caller holds s.mu.
func (s *Session) repliesControl(c Control) error {
	cur := s.current()
	if cur == nil || !s.state.Active || !zoomsReplies(cur.Type) {
		return ErrBadAction
	}
	if s.state.RepliesSlide != cur.ID {
		s.state.RepliesSlide, s.state.RepliesTop, s.state.RepliesZoom = cur.ID, 0, ""
	}
	if c.Action == "replies_unzoom" {
		s.state.RepliesZoom = ""
		return nil
	}
	list, alias := s.replyList(cur)
	switch c.Action {
	case "replies_scroll":
		if !scrollsReplies(cur.Type) || c.Index < 0 || c.Index >= max(len(list), 1) {
			return ErrBadAction
		}
		s.state.RepliesTop = c.Index
	case "replies_zoom":
		r := findReply(list, alias, c.Target)
		if r == nil {
			return ErrNotFound
		}
		s.state.RepliesZoom = r.ID
	}
	return nil
}

// clearReplies forgets the big screen's reply view (new slide, reset).
// Caller holds s.mu.
func (s *Session) clearReplies() {
	s.state.RepliesSlide, s.state.RepliesTop, s.state.RepliesZoom = "", 0, ""
}

// repliesView returns the frame's reply view of the current slide: the
// scroll position, kept within the list, and the zoomed reply while the
// audience may still see it. Caller holds s.mu.
func (s *Session) repliesView() *RepliesView {
	cur := s.current()
	if cur == nil || !s.state.Active || s.state.RepliesSlide != cur.ID || !zoomsReplies(cur.Type) {
		return nil
	}
	v := &RepliesView{Top: s.state.RepliesTop}
	list, alias := s.replyList(cur)
	v.Top = min(v.Top, max(len(list)-1, 0))
	if !scrollsReplies(cur.Type) {
		v.Top = 0
	}
	if s.state.RepliesZoom != "" {
		v.Zoom = findReply(list, alias, s.state.RepliesZoom)
	}
	if v.Top == 0 && v.Zoom == nil {
		return nil
	}
	return v
}

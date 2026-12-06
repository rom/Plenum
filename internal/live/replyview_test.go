package live

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func openTextWithReplies(t *testing.T, texts ...string) (*Session, *clock) {
	t.Helper()
	p := deck()
	p.Settings.TextModeration = true
	_, s, ck, _ := started(t, p)
	goTo(t, s, "ot")
	pids := join(t, s, len(texts))
	for i, txt := range texts {
		ck.add(time.Second)
		respondOK(t, s, pids[i], "ot", model.Answer{Text: txt})
	}
	return s, ck
}

func TestReplyView_ScrollAndZoom(t *testing.T) {
	s, _ := openTextWithReplies(t, "One", "Two", "two", "Three", "Secret")
	r := s.Snapshot().Results
	ids := map[string]string{}
	for _, e := range r.Entries {
		ids[e.Body] = e.ID
		if e.Body != "Secret" {
			if err := s.Control(Control{Action: "entry_status", Target: e.ID, Status: store.StatusVisible}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if f := s.Snapshot(); f.Replies != nil {
		t.Fatalf("no view before the presenter scrolls: %+v", f.Replies)
	}
	// Three visible groups: Two (×2), Three, One.
	if err := s.Control(Control{Action: "replies_scroll", Index: 2}); err != nil {
		t.Fatal(err)
	}
	if f := s.Snapshot(); f.Replies == nil || f.Replies.Top != 2 || f.Replies.Zoom != nil {
		t.Fatalf("scrolled %+v", f.Replies)
	}
	for _, bad := range []int{-1, 3, 1 << 30} {
		if err := s.Control(Control{Action: "replies_scroll", Index: bad}); !errors.Is(err, ErrBadAction) {
			t.Fatalf("index %d: %v", bad, err)
		}
	}
	// Zooming a pending (or unknown) reply is refused: the screen shows only what the audience may see.
	for _, bad := range []string{ids["Secret"], "nope", ""} {
		if err := s.Control(Control{Action: "replies_zoom", Target: bad}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("zoom %q: %v", bad, err)
		}
	}
	if err := s.Control(Control{Action: "replies_zoom", Target: ids["Two"]}); err != nil {
		t.Fatal(err)
	}
	f := s.Snapshot()
	if z := f.Replies.Zoom; z == nil || z.Kind != ZoomEntry || z.Body != "Two" || z.Count != 2 || z.ID != ids["Two"] {
		t.Fatalf("zoom %+v", f.Replies)
	}
	// Embedded screens follow too.
	if v := s.ScreenSnapshot().Replies; v == nil || v.Zoom == nil || v.Top != 2 {
		t.Fatalf("embed screen %+v", v)
	}
	// The raw state never reaches the frame.
	b, _ := json.Marshal(f)
	if strings.Contains(string(b), "replies_slide") || strings.Contains(string(b), "replies_zoom") {
		t.Fatalf("state leaks: %s", b)
	}
	// Phones never see the view.
	pb, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(pb), `"replies"`) || strings.Contains(string(pb), `"zoom"`) {
		t.Fatalf("participant frame: %s", pb)
	}
	// Hiding the zoomed reply takes it off the screen at once.
	if err := s.Control(Control{Action: "entry_status", Target: ids["Two"], Status: store.StatusHidden}); err != nil {
		t.Fatal(err)
	}
	if f := s.Snapshot(); f.Replies == nil || f.Replies.Zoom != nil || f.Replies.Top != 1 {
		t.Fatalf("after hiding (top kept within the list): %+v", f.Replies)
	}
	// Unzoom, and navigation clears everything.
	s.Control(Control{Action: "entry_status", Target: ids["Two"], Status: store.StatusVisible})
	if f := s.Snapshot(); f.Replies.Zoom == nil {
		t.Fatal("zoom comes back with the reply")
	}
	if err := s.Control(Control{Action: "replies_unzoom"}); err != nil {
		t.Fatal(err)
	}
	if f := s.Snapshot(); f.Replies == nil || f.Replies.Zoom != nil {
		t.Fatalf("unzoomed %+v", f.Replies)
	}
	s.Control(Control{Action: "replies_zoom", Target: ids["One"]})
	goTo(t, s, "qa")
	goTo(t, s, "ot")
	if f := s.Snapshot(); f.Replies != nil {
		t.Fatalf("navigation clears the view: %+v", f.Replies)
	}
	s.Control(Control{Action: "replies_zoom", Target: ids["One"]})
	s.Control(Control{Action: "reset"})
	if f := s.Snapshot(); f.Replies != nil {
		t.Fatalf("reset clears the view: %+v", f.Replies)
	}
}

func TestReplyView_SecurityHiddenResults(t *testing.T) {
	s, _ := openTextWithReplies(t, "One")
	id := s.Snapshot().Results.Entries[0].ID
	s.Control(Control{Action: "entry_status", Target: id, Status: store.StatusVisible})
	s.Control(Control{Action: "hide_results"})
	if err := s.Control(Control{Action: "replies_zoom", Target: id}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("zoom while results are hidden: %v", err)
	}
	s.Control(Control{Action: "show_results"})
	if err := s.Control(Control{Action: "replies_zoom", Target: id}); err != nil {
		t.Fatal(err)
	}
	s.Control(Control{Action: "hide_results"})
	if f := s.Snapshot(); f.Replies != nil {
		t.Fatalf("hidden results take the zoom off the screen: %+v", f.Replies)
	}
	// Not on other slides, nor before the start.
	goTo(t, s, "wc")
	if err := s.Control(Control{Action: "replies_scroll"}); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
	s.Control(Control{Action: "stop"})
	goTo(t, s, "ot")
	if err := s.Control(Control{Action: "replies_unzoom"}); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
}

func TestReplyView_QuestionsAndNotes(t *testing.T) {
	s, _, _ := startedQA(t, deck())
	goTo(t, s, "qa")
	pids := join(t, s, 3)
	a := askVisible(t, s, pids[0], "First?")
	b := askVisible(t, s, pids[1], "Second?")
	pending, err := s.Ask(pids[2], "Pending?", true)
	if err != nil {
		t.Fatal(err)
	}
	if pending.Status == store.StatusVisible {
		moderate(t, s, QAAction{Action: "status", Target: pending.ID, Status: store.StatusPending})
	}
	moderate(t, s, QAAction{Action: "status", Target: b, Status: store.StatusAnswered})
	if err := s.Control(Control{Action: "replies_scroll", Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "replies_scroll", Index: 2}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("only public questions count: %v", err)
	}
	if err := s.Control(Control{Action: "replies_zoom", Target: pending.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("pending question: %v", err)
	}
	if err := s.Control(Control{Action: "replies_zoom", Target: b}); err != nil {
		t.Fatal(err)
	}
	z := s.Snapshot().Replies.Zoom
	if z == nil || z.Kind != ZoomQuestion || z.Body != "Second?" || !z.Answered {
		t.Fatalf("question zoom %+v", z)
	}
	moderate(t, s, QAAction{Action: "delete", Target: b})
	if f := s.Snapshot(); f.Replies != nil {
		t.Fatalf("deleted question: no zoom, top kept within the one question left: %+v", f.Replies)
	}
	_ = a

	// Quadrant notes zoom, but the board does not scroll.
	_, s2, _, _ := started(t, exerciseDeck())
	p2 := join(t, s2, 2)
	respondOK(t, s2, p2[0], "qn", model.Answer{Area: "a1", Text: "Strong team"})
	respondOK(t, s2, p2[1], "qn", model.Answer{Area: "a1", Text: "strong team!"})
	id := s2.Snapshot().Results.Entries[0].ID
	if err := s2.Control(Control{Action: "replies_scroll", Index: 0}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("notes scroll: %v", err)
	}
	if err := s2.Control(Control{Action: "replies_zoom", Target: id}); err != nil {
		t.Fatal(err)
	}
	if z := s2.Snapshot().Replies.Zoom; z == nil || z.Count != 2 || z.Area != "a1" {
		t.Fatalf("note zoom %+v", z)
	}
	// A reply id of a group finds the group.
	s2.mu.Lock()
	second := s2.data("qn").entries[1].ID
	s2.mu.Unlock()
	s2.Control(Control{Action: "replies_unzoom"})
	if err := s2.Control(Control{Action: "replies_zoom", Target: second}); err != nil || s2.Snapshot().Replies.Zoom.ID != id {
		t.Fatalf("alias zoom: %v", err)
	}
}

func TestReplyView_Prediction(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	goTo(t, s, "pr")
	pids := join(t, s, 1)
	respondOK(t, s, pids[0], "pr", model.Answer{Choices: []string{"a"}})
	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	respondOK(t, s, pids[0], "pr", model.Answer{Text: "I was wrong"})
	id := s.Snapshot().Results.Entries[0].ID
	if err := s.Control(Control{Action: "replies_zoom", Target: id}); err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "phase", Status: model.PhasePredict}); err != nil {
		t.Fatal(err)
	}
	if f := s.Snapshot(); f.Replies != nil && f.Replies.Zoom != nil {
		t.Fatalf("reflections are off the screen before the reveal: %+v", f.Replies)
	}
}

package live

import (
	"context"
	"errors"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestFollowUp_LogicRememberAndActivate(t *testing.T) {
	p := deck()
	m, _ := newMgr(t, newFake(p), cfg())
	s, _ := m.Get(context.Background(), p.ID)
	if _, ok := s.FollowUpFor("u\x00r1"); ok {
		t.Fatal("unknown key remembered")
	}
	s.RememberFollowUp("u\x00r1", "new")
	if id, ok := s.FollowUpFor("u\x00r1"); !ok || id != "new" {
		t.Fatalf("%q %v", id, ok)
	}
	// Other keyed actions in the same memory do not count as follow-ups.
	s.mu.Lock()
	s.idem.put(followUpPrefix+"u\x00r2", idemResult{})
	s.mu.Unlock()
	if _, ok := s.FollowUpFor("u\x00r2"); ok {
		t.Fatal("empty entry counted")
	}

	// Insert a slide after the current one, as the server does.
	np := s.Presentation()
	np.Slides = append([]model.Slide{np.Slides[0], {ID: "new", Type: model.OpenText, Title: "Why?", MaxEntries: 3, MaxLength: 280}}, np.Slides[1:]...)
	s.UpdatePresentation(&np)
	if s.State().SlideIndex != 0 {
		t.Fatal("current slide moved")
	}
	s.Control(Control{Action: "lock"})
	v := s.Snapshot().Version
	started, err := s.Activate("new")
	if err != nil || !started {
		t.Fatalf("activate: %v %v", started, err)
	}
	st := s.State()
	if !st.Active || st.SlideIndex != 1 || st.Locked || s.Snapshot().Version <= v {
		t.Fatalf("state %+v", st)
	}
	pid := join(t, s, 1)[0]
	if _, err := s.Respond(pid, "new", model.Answer{Text: "because"}); err != nil {
		t.Fatalf("respond: %v", err)
	}
	// Activating again does not restart the session.
	if started, err := s.Activate("new"); err != nil || started {
		t.Fatalf("again: %v %v", started, err)
	}
	if _, err := s.Activate("missing"); !errors.Is(err, ErrBadAction) {
		t.Fatalf("missing: %v", err)
	}
}

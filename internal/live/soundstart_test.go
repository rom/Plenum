package live

import (
	"testing"
	"time"
)

// Sound start times are scheduled on the server clock: the frames carry
// when the slide opened and when its answer was revealed.
func TestSoundAnchors_LogicSlideAndReveal(t *testing.T) {
	_, s, ck, _ := started(t, deck())
	t0 := ck.now().UnixMilli()
	if st := s.State(); st.SlideAt != t0 || st.RevealAt != 0 {
		t.Fatalf("start: %+v", st)
	}
	ck.add(5 * time.Second)
	goTo(t, s, "qz")
	opened := ck.now().UnixMilli()
	pf := s.ParticipantSnapshot()
	if pf.SlideAt != opened || pf.RevealAt != 0 || s.State().SlideAt != opened {
		t.Fatalf("slide_at %d/%d, want %d", pf.SlideAt, s.State().SlideAt, opened)
	}
	// The presenter reveals: the reveal time is kept; revealing again does
	// not move it.
	ck.add(4 * time.Second)
	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	revealed := ck.now().UnixMilli()
	ck.add(time.Second)
	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.RevealAt != revealed {
		t.Fatalf("reveal_at %d, want %d", st.RevealAt, revealed)
	}
	if pf := s.ParticipantSnapshot(); pf.RevealAt != revealed || pf.SlideAt != opened {
		t.Fatalf("phones: %+v", pf)
	}
	// Restarting the quiz timer forgets the reveal.
	if err := s.Control(Control{Action: "restart_timer"}); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.RevealAt != 0 {
		t.Fatalf("restart kept reveal_at %d", st.RevealAt)
	}
	if pf := s.ParticipantSnapshot(); pf.RevealAt != 0 {
		t.Fatalf("phones kept reveal_at %d", pf.RevealAt)
	}
}

func TestSoundAnchors_LogicAutoRevealAtDeadline(t *testing.T) {
	_, s, ck, _ := started(t, deck())
	goTo(t, s, "qz")
	deadline := s.State().QuizStart + 10_000
	// The tick notices the deadline late; the reveal counts from the deadline.
	ck.add(12 * time.Second)
	s.tick()
	if st := s.State(); !st.Revealed || st.RevealAt != deadline {
		t.Fatalf("auto reveal %+v, want reveal_at %d", st, deadline)
	}
	// Leaving the slide clears the reveal anchor.
	goTo(t, s, "ct")
	if st := s.State(); st.RevealAt != 0 || st.SlideAt != ck.now().UnixMilli() {
		t.Fatalf("next slide %+v", st)
	}
}

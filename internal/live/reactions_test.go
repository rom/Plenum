package live

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func TestReact_SlideSets(t *testing.T) {
	p := deck()
	p.Settings.ReactionSet = []string{"1f389", "1f44d"}
	p.Slides[1].ReactionMode, p.Slides[1].ReactionSet = model.ReactionsCustom, []string{"1f525"}
	p.Slides[2].ReactionMode = model.ReactionsOff
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	sub := s.Subscribe(AudienceParticipant)
	<-sub.C
	// The presentation's set on the first slide.
	if err := s.React(pid, "1f389"); err != nil {
		t.Fatal(err)
	}
	if err := s.React(pid, "emoji:1f44d"); err != nil {
		t.Fatal(err)
	}
	if err := s.React(pid, "clap"); !errors.Is(err, ErrBadAction) {
		t.Fatalf("an emoji outside the set: %v", err)
	}
	s.tick()
	if f := decodeP(t, <-sub.C); !slices.Equal(f.ReactionSet, []string{"1f389", "1f44d"}) {
		t.Fatal(f.ReactionSet)
	}
	// The slide's own set.
	goTo(t, s, "wc")
	if err := s.React(pid, "1f389"); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
	if err := s.React(pid, "1f525"); err != nil {
		t.Fatal(err)
	}
	s.tick()
	if f := decodeP(t, <-sub.C); !slices.Equal(f.ReactionSet, []string{"1f525"}) {
		t.Fatal(f.ReactionSet)
	}
	// Reactions off on this slide.
	goTo(t, s, "ot")
	if err := s.React(pid, "1f389"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	s.tick()
	if f := decodeP(t, <-sub.C); f.ReactionSet != nil {
		t.Fatal(f.ReactionSet)
	}
	// Stopped: no set.
	s.Control(Control{Action: "stop"})
	s.tick()
	if f := decodeP(t, <-sub.C); f.ReactionSet != nil {
		t.Fatal(f.ReactionSet)
	}
}

func TestReact_DefaultSetAndAudiencePace(t *testing.T) {
	p := deck()
	p.Settings.Pace = "audience"
	p.Slides[0].ReactionMode = model.ReactionsOff
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	sub := s.Subscribe(AudienceParticipant)
	f := decodeP(t, <-sub.C)
	// Audience pace: the presentation's (standard) set, whatever the
	// presenter's slide says, and no per-slide totals.
	if !slices.Equal(f.ReactionSet, model.DefaultReactions) {
		t.Fatal(f.ReactionSet)
	}
	if err := s.React(pid, "wow"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reactions["1f62e"] != 1 || len(s.state.Reactions) != 0 {
		t.Fatal(s.reactions, s.state.Reactions)
	}
}

func TestReact_TotalsPerSlide(t *testing.T) {
	m, s, _, st := started(t, deck())
	pid := join(t, s, 1)[0]
	sub := s.Subscribe(AudiencePresenter)
	<-sub.C
	for range 3 {
		s.React(pid, "clap")
	}
	s.React(pid, "love")
	s.tick()
	f := decodePr(t, <-sub.C)
	if f.ReactionTotals["1f44f"] != 3 || f.ReactionTotals["2764-fe0f"] != 1 || !slices.Equal(f.ReactionSet, model.DefaultReactions) {
		t.Fatalf("%+v %v", f.ReactionTotals, f.ReactionSet)
	}
	if f.State.Reactions != nil {
		t.Fatal("the totals of every slide must not be in the frame")
	}
	// The burst is cleared after a broadcast, the totals stay.
	s.React(pid, "clap")
	s.tick()
	f = decodePr(t, <-sub.C)
	if f.Reactions["1f44f"] != 1 || f.ReactionTotals["1f44f"] != 4 {
		t.Fatalf("%+v %+v", f.Reactions, f.ReactionTotals)
	}
	// Another slide has its own totals; going back shows the first again.
	goTo(t, s, "wc")
	s.React(pid, "like")
	s.tick()
	if f := decodePr(t, <-sub.C); len(f.ReactionTotals) != 1 || f.ReactionTotals["1f44d"] != 1 {
		t.Fatalf("%+v", f.ReactionTotals)
	}
	goTo(t, s, "mc")
	s.tick()
	if f := decodePr(t, <-sub.C); f.ReactionTotals["1f44f"] != 4 {
		t.Fatalf("%+v", f.ReactionTotals)
	}
	// The big screen sees the current slide's totals too.
	sc := s.Subscribe(AudienceScreen)
	if f := decodePr(t, <-sc.C); f.ReactionTotals["1f44f"] != 4 || f.State.Reactions != nil {
		t.Fatalf("%+v", f.ReactionTotals)
	}
	// The totals survive a restart (they are saved with the live state).
	s.persistState(false)
	st.mu.Lock()
	st.results = &store.Results{Participants: []store.Participant{{ID: pid}}}
	st.mu.Unlock()
	m.Unload(s.ID())
	s2, err := m.Get(context.Background(), s.ID())
	if err != nil || s2 == s {
		t.Fatal(err)
	}
	s2.mu.Lock()
	got := s2.reactionTotals("mc")
	s2.mu.Unlock()
	if got["1f44f"] != 4 || got["2764-fe0f"] != 1 {
		t.Fatalf("%+v", got)
	}
	// Resetting a slide clears its totals; resetting all clears every one.
	if err := s2.Control(Control{Action: "reset", Target: "wc"}); err != nil {
		t.Fatal(err)
	}
	s2.mu.Lock()
	if s2.state.Reactions["wc"] != nil || s2.state.Reactions["mc"] == nil {
		t.Fatal(s2.state.Reactions)
	}
	s2.mu.Unlock()
	if err := s2.Control(Control{Action: "reset_all"}); err != nil {
		t.Fatal(err)
	}
	s2.mu.Lock()
	if s2.state.Reactions != nil || s2.reactionTotals("mc") != nil {
		t.Fatal(s2.state.Reactions)
	}
	s2.mu.Unlock()
}

func TestReact_ErasedResultsDropTotals(t *testing.T) {
	m, s, _, _ := started(t, deck())
	pid := join(t, s, 1)[0]
	s.React(pid, "clap")
	s.persistState(false)
	m.Unload(s.ID())
	// The fake store has no participants: as after erasing the results.
	s2, err := m.Get(context.Background(), s.ID())
	if err != nil {
		t.Fatal(err)
	}
	s2.mu.Lock()
	defer s2.mu.Unlock()
	if s2.state.Reactions != nil {
		t.Fatal(s2.state.Reactions)
	}
}

func TestReact_TotalCapped(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pid := join(t, s, 1)[0]
	s.mu.Lock()
	s.state.Reactions = map[string]map[string]int{"mc": {"1f44f": MaxReactionTotal}}
	s.mu.Unlock()
	if err := s.React(pid, "1f44f"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Reactions["mc"]["1f44f"] != MaxReactionTotal {
		t.Fatal(s.state.Reactions)
	}
}

func TestSimulator_ReactsWithSlideSet(t *testing.T) {
	p := deck()
	p.Slides[0].ReactionMode, p.Slides[0].ReactionSet = model.ReactionsCustom, []string{"1f525", "1f680"}
	_, s, _, _ := started(t, p)
	join(t, s, 3)
	sm := &Simulator{s: s}
	o := sm.observe()
	if !slices.Equal(o.reactions, []string{"1f525", "1f680"}) {
		t.Fatal(o.reactions)
	}
}

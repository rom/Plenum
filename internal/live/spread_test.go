package live

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestSpreadPresenterOnlyAndSuppressed(t *testing.T) {
	m, s, _, _ := started(t, deck())
	m.SetMinGroup(3)
	pids := join(t, s, 4)
	goTo(t, s, "sc")
	for i, pid := range pids[:2] {
		respondOK(t, s, pid, "sc", model.Answer{Scores: map[string]int{"s1": 1 + i, "s2": 5}})
	}
	sp := s.Snapshot().Results.Spread
	if sp == nil || !sp.Suppressed || sp.MinGroup != 3 || sp.Items[0].Stats != nil {
		t.Fatalf("two answers below the threshold must be suppressed: %+v", sp)
	}
	respondOK(t, s, pids[2], "sc", model.Answer{Scores: map[string]int{"s1": 5}})
	sp = s.Snapshot().Results.Spread
	if sp.Suppressed || sp.Items[0].Stats == nil || sp.Items[0].Stats.N != 3 || sp.Items[0].Stats.Max != 5 || len(sp.Items[0].Bins) != 5 {
		t.Fatalf("spread: %+v", sp)
	}
	if !sp.Items[1].Suppressed || sp.Items[1].Stats != nil {
		t.Fatalf("s2: %+v", sp.Items[1])
	}
	// Audience frames never carry it.
	if err := s.Control(Control{Action: "show_results"}); err != nil {
		t.Fatal(err)
	}
	if b := string(s.frame(AudienceParticipant)); strings.Contains(b, `"spread"`) {
		t.Fatal("spread in a participant frame")
	}
	r, err := s.ResultsFor("sc")
	if err != nil || r.Spread == nil {
		t.Fatal("ResultsFor must carry the spread", err)
	}
	if r, _ := s.ResultsFor("ot"); r.Spread != nil {
		t.Fatal("open text has no spread")
	}
	// The big screen toggle.
	if err := s.Control(Control{Action: "show_spread"}); err != nil || !s.State().SpreadScreen {
		t.Fatal("show_spread", err)
	}
	if f := decodePr(t, s.frame(AudiencePresenter)); !f.State.SpreadScreen || f.Results.Spread == nil {
		t.Fatal("presenter frame without the spread state")
	}
	if err := s.Control(Control{Action: "hide_spread"}); err != nil || s.State().SpreadScreen {
		t.Fatal("hide_spread", err)
	}
}

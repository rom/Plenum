package live

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

// progressDeck is deck() with the meter on and the word cloud hidden:
// mc, (wc hidden), ot, sc, rk, qz are counted questions; lb, qa and ct are
// not questions.
func progressDeck(count string) *model.Presentation {
	p := deck()
	p.Settings.Progress = &model.ProgressSettings{Enabled: true, Design: "steps", Count: count}
	p.Slides[1].Hidden = true
	p.Slides[1].Title = "SECRET HIDDEN TITLE"
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func progressOf(t *testing.T, s *Session) *ProgressView {
	t.Helper()
	return s.ParticipantSnapshot().Progress
}

func TestProgress_LogicPresenterPaceQuestions(t *testing.T) {
	_, s, _, _ := started(t, progressDeck(model.ProgressCountInteractive))
	for _, c := range []struct {
		id      string
		current int
		counted bool
	}{
		{"mc", 1, true}, {"wc", 1, false}, {"ot", 2, true}, {"sc", 3, true}, {"rk", 4, true},
		{"qz", 5, true}, {"lb", 5, false}, {"qa", 5, false}, {"ct", 5, false},
	} {
		goTo(t, s, c.id)
		v := progressOf(t, s)
		if v == nil || v.Total != 5 || v.Current != c.current || v.Counted != c.counted {
			t.Errorf("%s: %+v", c.id, v)
		}
	}
	// "next" skips the hidden slide, and the position follows.
	goTo(t, s, "mc")
	ctl(t, s, "next")
	if v := progressOf(t, s); v.Current != 2 || !v.Counted {
		t.Fatalf("after next: %+v", v)
	}
}

func TestProgress_LogicPresenterPaceAllSlides(t *testing.T) {
	_, s, _, _ := started(t, progressDeck(model.ProgressCountAll))
	goTo(t, s, "ct")
	if v := progressOf(t, s); v == nil || v.Total != 8 || v.Current != 8 || !v.Counted {
		t.Fatalf("last slide: %+v", v)
	}
	goTo(t, s, "ot")
	if v := progressOf(t, s); v.Current != 2 || !v.Counted {
		t.Fatalf("ot: %+v", v)
	}
	// The big screen gets the same numbers.
	if v := s.ScreenSnapshot().Progress; v == nil || v.Current != 2 || v.Total != 8 {
		t.Fatalf("screen: %+v", v)
	}
	if v := s.Snapshot().Progress; v == nil || v.Current != 2 {
		t.Fatalf("presenter: %+v", v)
	}
}

func TestProgress_SecurityNoHiddenSlideLeak(t *testing.T) {
	_, s, _, _ := started(t, progressDeck(model.ProgressCountAll))
	goTo(t, s, "mc")
	b, err := json.Marshal(s.ParticipantSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "SECRET HIDDEN TITLE") {
		t.Fatal("hidden slide content in the participant frame")
	}
	pf := decodeP(t, b)
	// Only the counts of visible slides: one hidden of nine.
	if pf.Progress.Total != 8 {
		t.Fatalf("total %+v", pf.Progress)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	var keys map[string]any
	if err := json.Unmarshal(raw["progress"], &keys); err != nil || len(keys) != 3 {
		t.Fatalf("progress must carry counts only: %s", raw["progress"])
	}
	if pf.Settings.Progress == nil || pf.Settings.Progress.Design != "steps" {
		t.Fatalf("settings: %+v", pf.Settings.Progress)
	}
}

func TestProgress_EdgeOffInactiveAndEmpty(t *testing.T) {
	// Off: nothing in the frame, not even the settings.
	_, s, _, _ := started(t, deck())
	pf := snapP(t, s)
	if pf.Progress != nil || pf.Settings.Progress != nil {
		t.Fatalf("off: %+v %+v", pf.Progress, pf.Settings.Progress)
	}
	// Switched off but configured: settings are not sent.
	p := progressDeck(model.ProgressCountInteractive)
	p.Settings.Progress.Enabled = false
	_, s, _, _ = started(t, p)
	if pf := snapP(t, s); pf.Progress != nil || pf.Settings.Progress != nil {
		t.Fatal("disabled meter sent")
	}
	// Not running: no position.
	_, s, _, _ = started(t, progressDeck(model.ProgressCountInteractive))
	ctl(t, s, "stop")
	if v := progressOf(t, s); v != nil {
		t.Fatalf("stopped: %+v", v)
	}
	// Nothing to count: no meter.
	only := &model.Presentation{ID: "co", Title: "Content", Code: "778899",
		Settings: model.Settings{Progress: &model.ProgressSettings{Enabled: true}},
		Slides:   []model.Slide{{ID: "c1", Type: model.Content, Title: "Hello"}}}
	if err := model.Normalize(only); err != nil {
		t.Fatal(err)
	}
	_, s, _, _ = started(t, only)
	if v := progressOf(t, s); v != nil {
		t.Fatalf("no questions: %+v", v)
	}
}

func TestProgress_LogicSelfPacedHasNoServerPosition(t *testing.T) {
	p := progressDeck(model.ProgressCountAll)
	p.Settings.Pace = "audience"
	_, s, _, _ := started(t, p)
	pf := snapP(t, s)
	// Phones count their own answers from the slides they receive: every
	// visible question except quizzes (which need a shared timer).
	if pf.Progress != nil || pf.Settings.Progress == nil {
		t.Fatalf("self-paced: %+v", pf.Progress)
	}
	all := aheadAll(t, s, join(t, s, 1)[0])
	if len(all) != 4 {
		t.Fatalf("self-paced slides: %d", len(all))
	}
	for _, sl := range all {
		if sl.ID == "wc" {
			t.Fatal("hidden slide sent")
		}
	}
}

func TestProgress_LogicTeamsAndInsertedSlides(t *testing.T) {
	p := teamDeck(model.TeamsChoose, model.TeamAverage)
	p.Settings.Progress = &model.ProgressSettings{Enabled: true}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	_, s, _, _ := started(t, p)
	goTo(t, s, "qz")
	if v := progressOf(t, s); v.Current != 6 || v.Total != 6 {
		t.Fatalf("team quiz: %+v", v)
	}
	// Slides added during the session (a drawn question or a follow-up)
	// are counted at once.
	np := s.Presentation()
	np.Slides = append([]model.Slide{{ID: "drawn", Type: model.MultipleChoice, Title: "Drawn", Options: []model.Option{opt("a", "A"), opt("b", "B")}}}, np.Slides...)
	if err := model.Normalize(&np); err != nil {
		t.Fatal(err)
	}
	s.UpdatePresentation(&np)
	if v := progressOf(t, s); v.Total != 7 {
		t.Fatalf("after insert: %+v", v)
	}
}

func TestProgress_LogicRehearsal(t *testing.T) {
	x := newSbx(t, SandboxConfig{})
	p := progressDeck(model.ProgressCountInteractive)
	r := x.start(t, p, SimOptions{Participants: 5, Seed: 1})
	s := r.Session()
	s.mu.Lock()
	active := s.state.Active
	s.mu.Unlock()
	if !active {
		ctl(t, s, "start")
	}
	goTo(t, s, "sc")
	pf := s.ParticipantSnapshot()
	if pf.Rehearsal == "" || pf.Progress == nil || pf.Progress.Current != 3 || pf.Progress.Total != 5 {
		t.Fatalf("rehearsal: %q %+v", pf.Rehearsal, pf.Progress)
	}
}

// snapP is the participant frame as phones decode it.
func snapP(t *testing.T, s *Session) ParticipantFrame {
	t.Helper()
	b, err := json.Marshal(s.ParticipantSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	return decodeP(t, b)
}

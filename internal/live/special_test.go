package live

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

func specialDeck() *model.Presentation {
	p := &model.Presentation{ID: "pres", Title: "Deck", Code: "123456", Slides: []model.Slide{
		{ID: "st", Type: model.Start, Title: "Welcome!", Agenda: []string{"Intro", "Quiz"}},
		{ID: "mc", Type: model.MultipleChoice, Title: "MC", Options: []model.Option{opt("a", "A"), opt("b", "B")}},
		{ID: "qz", Type: model.Quiz, Title: "QZ", Options: []model.Option{opt("a", "Right"), opt("b", "Wrong")}, Correct: []string{"a"}, TimeLimit: 10, Points: 1000},
		{ID: "br", Type: model.Pause, Body: "Coffee", BreakMinutes: 15, BreakSound: "library:gong"},
		{ID: "en", Type: model.End, Title: "Thanks", FeedbackURL: "https://example.org/f", Contact: "ann@example.org", ShowSummary: true},
	}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestSpecial_LogicSlidesShowTheirScreen(t *testing.T) {
	_, s, ck, _ := started(t, specialDeck())
	pr := s.Snapshot().Special
	if pr == nil || pr.Kind != "start" || pr.Overlay || pr.Title != "Welcome!" || len(pr.Agenda) != 2 || pr.SlideID != "st" {
		t.Fatalf("start %+v", pr)
	}
	if ph := s.ParticipantSnapshot().Special; ph == nil || ph.Kind != "start" || len(ph.Agenda) != 2 {
		t.Fatalf("phones %+v", ph)
	}
	goTo(t, s, "mc")
	if s.Snapshot().Special != nil || s.ParticipantSnapshot().Special != nil {
		t.Fatal("a question has no special screen")
	}
	now := ck.now().UnixMilli()
	goTo(t, s, "br")
	v := s.ScreenSnapshot().Special
	if v == nil || v.Kind != "pause" || v.Until != now+15*60_000 || v.Minutes != 15 || v.Body != "Coffee" || v.BreakSound != "library:gong" {
		t.Fatalf("pause %+v", v)
	}
	if err := s.Control(Control{Action: "break_add", Index: 5}); err != nil || s.Snapshot().Special.Until != now+20*60_000 {
		t.Fatalf("break_add %v %+v", err, s.Snapshot().Special)
	}
	if err := s.Control(Control{Action: "break_add", Index: -60}); err != nil || s.Snapshot().Special.Until != now {
		t.Fatal("a break never ends in the past", err)
	}
	ck.add(time.Minute)
	goTo(t, s, "mc")
	goTo(t, s, "br")
	if got := s.Snapshot().Special.Until; got != ck.now().UnixMilli()+15*60_000 {
		t.Fatalf("re-entering restarts the break: %d", got)
	}
	join(t, s, 3)
	goTo(t, s, "en")
	e := s.ParticipantSnapshot().Special
	if e == nil || e.Kind != "end" || e.FeedbackURL != "https://example.org/f" || e.Contact != "ann@example.org" || e.Summary == nil || e.Summary.Participants != 3 {
		t.Fatalf("end %+v", e)
	}
	if s.State().BreakSlide != "" || s.State().BreakUntil != 0 {
		t.Fatal("leaving the pause slide clears its break")
	}
	if err := s.Control(Control{Action: "break_add", Index: 5}); !errors.Is(err, ErrBadAction) {
		t.Fatal("no break to extend", err)
	}
}

func TestSpecial_LogicInterstitialShowHide(t *testing.T) {
	_, s, ck, _ := started(t, specialDeck())
	pids := join(t, s, 2)
	goTo(t, s, "mc")
	now := ck.now().UnixMilli()
	// "Pause now for 7 minutes": uses the deck's pause slide content.
	if err := s.Control(Control{Action: "special_show", Status: "pause", Index: 7}); err != nil {
		t.Fatal(err)
	}
	v := s.ScreenSnapshot().Special
	if v == nil || !v.Overlay || v.Kind != "pause" || v.Until != now+7*60_000 || v.Minutes != 7 || v.Body != "Coffee" || v.SlideID != "br" {
		t.Fatalf("interstitial %+v", v)
	}
	if ph := s.ParticipantSnapshot(); ph.Special == nil || ph.Special.Until != v.Until || ph.Slide == nil || ph.Slide.ID != "mc" {
		t.Fatalf("phones keep their slide under the break: %+v", ph.Special)
	}
	if _, err := s.Respond(pids[0], "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrLocked) {
		t.Fatalf("answers are locked during a break: %v", err)
	}
	if err := s.Control(Control{Action: "break_add", Index: 3}); err != nil || s.State().Interstitial.Until != now+10*60_000 {
		t.Fatal("extend the interstitial break", err)
	}
	if err := s.Control(Control{Action: "special_hide"}); err != nil || s.Snapshot().Special != nil {
		t.Fatal("hide", err)
	}
	if s.State().SlideIndex != 1 {
		t.Fatal("returns to where the presenter was")
	}
	if _, err := s.Respond(pids[0], "mc", model.Answer{Choices: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	// Defaults: the deck's slide length, and the default without one.
	if err := s.Control(Control{Action: "special_show", Status: "pause"}); err != nil || s.Snapshot().Special.Minutes != 15 {
		t.Fatal("pause slide length", err)
	}
	if err := s.Control(Control{Action: "break_add", Index: 500}); !errors.Is(err, ErrBadAction) {
		t.Fatal("break step bounds")
	}
	// Start and end over the deck; moving on hides them.
	if err := s.Control(Control{Action: "special_show", Status: "end"}); err != nil {
		t.Fatal(err)
	}
	e := s.Snapshot().Special
	if e.Kind != "end" || e.Until != 0 || e.Title != "Thanks" || e.Summary == nil || e.Summary.Participants != 2 {
		t.Fatalf("end %+v", e)
	}
	if err := s.Control(Control{Action: "break_add", Index: 3}); !errors.Is(err, ErrBadAction) {
		t.Fatal("an end screen has no break")
	}
	if err := s.Control(Control{Action: "special_show", Status: "start", Target: "st"}); err != nil || s.Snapshot().Special.Title != "Welcome!" {
		t.Fatal("start", err)
	}
	if err := s.Control(Control{Action: "next"}); err != nil || s.Snapshot().Special != nil {
		t.Fatal("navigation hides the interstitial", err)
	}
	if err := s.Control(Control{Action: "special_show", Status: "start"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "stop"}); err != nil || s.State().Interstitial != nil {
		t.Fatal("stop hides it", err)
	}
	for _, bad := range []Control{
		{Action: "special_show", Status: "intro"},
		{Action: "special_show", Status: "pause", Index: model.MaxBreakMinutes + 1},
		{Action: "special_show", Status: "pause", Index: -1},
		{Action: "special_show", Status: "start", Index: 5},
		{Action: "special_show", Status: "start", Target: "mc"},
		{Action: "special_show", Status: "start", Target: "nope"},
	} {
		if err := s.Control(bad); !errors.Is(err, ErrBadAction) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

func TestSpecial_LogicWithoutDeckSlides(t *testing.T) {
	_, s, ck, _ := started(t, deck())
	if err := s.Control(Control{Action: "special_show", Status: "pause"}); err != nil {
		t.Fatal(err)
	}
	v := s.Snapshot().Special
	if v.SlideID != "" || v.Title != "" || v.Until != ck.now().UnixMilli()+int64(model.DefaultBreakMinutes)*60_000 {
		t.Fatalf("default break %+v", v)
	}
	if err := s.Control(Control{Action: "special_show", Status: "end"}); err != nil {
		t.Fatal(err)
	}
	// Without an end slide the summary is shown; the deck has a quiz.
	if v := s.Snapshot().Special; v.Summary == nil || v.Summary.Participants != 0 {
		t.Fatalf("summary %+v", v.Summary)
	}
	// A stale reference (the slide was deleted) falls back to the defaults.
	s.mu.Lock()
	s.state.Interstitial.Slide = "gone"
	v = s.specialView()
	s.mu.Unlock()
	if v.SlideID != "" {
		t.Fatal("stale slide")
	}
	// Self-paced decks show interstitials but not slides.
	p := specialDeck()
	p.Settings.Pace = "audience"
	_, sp, _, _ := started(t, p)
	if sp.Snapshot().Special != nil {
		t.Fatal("self-paced decks have no current special slide")
	}
}

// The interstitial is part of the persisted state: a reconnecting client
// or a new owner node after a restart sees the same screen.
func TestSpecial_ResilienceSurvivesRestart(t *testing.T) {
	m, s, _, st := started(t, specialDeck())
	if err := s.Control(Control{Action: "special_show", Status: "pause", Index: 12}); err != nil {
		t.Fatal(err)
	}
	until := s.State().Interstitial.Until
	s.persistState(false)
	m.Close()
	m2, _ := newMgr(t, st, cfg())
	s2, err := m2.Get(context.Background(), "pres")
	if err != nil {
		t.Fatal(err)
	}
	v := s2.ParticipantSnapshot().Special
	if v == nil || v.Kind != "pause" || v.Until != until || !v.Overlay {
		t.Fatalf("after restart %+v", v)
	}
	f := decodePr(t, s2.frame(AudienceScreen))
	if f.Special == nil || f.Special.Until != until {
		t.Fatal("screen frame")
	}
}

// With the start and end screens on the big screen only, a participant
// frame carries neither the screen nor the slide behind it, only which
// calm screen to show; the big screen and the presenter still get it all.
// Pause screens and the default stay as before.
func TestSpecial_StartEndHiddenFromPhones(t *testing.T) {
	p := specialDeck()
	p.Settings.HideStartOnPhones, p.Settings.HideEndOnPhones = true, true
	_, s, _, _ := started(t, p)
	leaks := func(where string, f *ParticipantFrame, words ...string) {
		t.Helper()
		b, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range words {
			if strings.Contains(string(b), w) {
				t.Errorf("%s: participant frame contains %q: %s", where, w, b)
			}
		}
	}
	ph := s.ParticipantSnapshot()
	if ph.Special != nil || ph.Slide != nil || ph.Calm != "start" || ph.Quiz != nil || ph.Timer != nil {
		t.Fatalf("start on phones %+v", ph)
	}
	leaks("start slide", ph, "Welcome!", "Intro", `"agenda"`, `"special"`)
	if sc := s.ScreenSnapshot().Special; sc == nil || sc.Kind != "start" || sc.Title != "Welcome!" {
		t.Fatalf("big screen %+v", sc)
	}
	if pr := s.Snapshot().Special; pr == nil || pr.Kind != "start" {
		t.Fatalf("presenter %+v", pr)
	}
	goTo(t, s, "mc")
	if ph := s.ParticipantSnapshot(); ph.Calm != "" || ph.Slide == nil || ph.Slide.ID != "mc" {
		t.Fatalf("question %+v", ph)
	}
	// Shown over the deck: the question behind it is not sent either.
	for _, kind := range []string{"start", "end"} {
		if err := s.Control(Control{Action: "special_show", Status: kind}); err != nil {
			t.Fatal(err)
		}
		ph := s.ParticipantSnapshot()
		if ph.Special != nil || ph.Slide != nil || ph.Calm != kind || ph.Results != nil {
			t.Fatalf("%s overlay on phones %+v", kind, ph)
		}
		leaks(kind+" overlay", ph, "Welcome!", "Thanks", "example.org", `"MC"`)
		if sc := s.ScreenSnapshot().Special; sc == nil || sc.Kind != kind || !sc.Overlay {
			t.Fatalf("%s overlay on the big screen %+v", kind, sc)
		}
	}
	if err := s.Control(Control{Action: "special_show", Status: "pause"}); err != nil {
		t.Fatal(err)
	}
	if ph := s.ParticipantSnapshot(); ph.Special == nil || ph.Special.Kind != "pause" || ph.Calm != "" {
		t.Fatalf("pause still shown on phones %+v", ph)
	}
	if err := s.Control(Control{Action: "special_hide"}); err != nil {
		t.Fatal(err)
	}
	goTo(t, s, "en")
	ph = s.ParticipantSnapshot()
	if ph.Special != nil || ph.Slide != nil || ph.Calm != "end" {
		t.Fatalf("end on phones %+v", ph)
	}
	leaks("end slide", ph, "Thanks", "example.org", "ann@", `"feedback_url"`, `"summary"`)
	if sc := s.ScreenSnapshot().Special; sc == nil || sc.Kind != "end" || sc.FeedbackURL == "" {
		t.Fatalf("end on the big screen %+v", sc)
	}

	// Only the end hidden: the start screen reaches phones again.
	q := specialDeck()
	q.Settings.HideEndOnPhones = true
	_, s2, _, _ := started(t, q)
	if ph := s2.ParticipantSnapshot(); ph.Special == nil || ph.Special.Kind != "start" || ph.Calm != "" {
		t.Fatalf("start shown %+v", ph)
	}
}

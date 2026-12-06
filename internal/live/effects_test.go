package live

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

func effectDeck(off bool) *model.Presentation {
	p := &model.Presentation{ID: "pres-fx", Title: "Effects", Code: "828282", Settings: model.Settings{EffectsOff: off},
		Slides: []model.Slide{
			{ID: "s1", Type: model.Content, Title: "One", Effect: &model.SlideEffect{Kind: model.EffectEarthquake, Phones: true}},
			{ID: "s2", Type: model.MultipleChoice, Title: "Two", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}},
				Effect: &model.SlideEffect{Kind: model.EffectConfetti, When: model.EffectOnResults, Phones: true}},
			{ID: "s3", Type: model.Content, Title: "Three", Effect: &model.SlideEffect{Kind: model.EffectRain, When: model.EffectLoop}},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

// Phones only get effects meant for phones, and never one that would
// shake or zoom their screen; the big screen gets every effect.
func TestEffects_ParticipantProjectionSecurity(t *testing.T) {
	_, s, _, _ := started(t, effectDeck(false))
	if f := s.ParticipantSnapshot(); f.Slide == nil || f.Slide.Effect != nil {
		t.Fatalf("earthquake sent to phones: %+v", f.Slide)
	}
	if sf := s.ScreenSnapshot(); sf.Slide.Effect == nil || sf.Slide.Effect.Kind != model.EffectEarthquake {
		t.Errorf("screen lacks effect: %+v", sf.Slide.Effect)
	}
	goTo(t, s, "s2")
	if f := s.ParticipantSnapshot(); f.Slide.Effect == nil || f.Slide.Effect.Kind != model.EffectConfetti || f.Slide.Effect.When != model.EffectOnResults {
		t.Errorf("phone effect %+v", f.Slide.Effect)
	}
	goTo(t, s, "s3")
	b, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), `"effect"`) || strings.Contains(string(b), "effects_off") {
		t.Errorf("screen-only effect or empty flag on phones: %s", b)
	}
}

func TestEffects_ToggleLogic(t *testing.T) {
	_, s, _, _ := started(t, effectDeck(false))
	if s.Snapshot().State.EffectsOff {
		t.Fatal("effects off at start")
	}
	if err := s.Control(Control{Action: "effects_off"}); err != nil {
		t.Fatal(err)
	}
	if !s.Snapshot().State.EffectsOff || !s.ParticipantSnapshot().EffectsOff || !s.ScreenSnapshot().State.EffectsOff {
		t.Error("effects_off not in the frames")
	}
	if err := s.Control(Control{Action: "effects_on"}); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot().State.EffectsOff || s.ParticipantSnapshot().EffectsOff {
		t.Error("effects_on ignored")
	}
}

// The presentation setting is the default of every new session.
func TestEffects_SettingDefaultLogic(t *testing.T) {
	_, s, _, _ := started(t, effectDeck(true))
	if !s.Snapshot().State.EffectsOff {
		t.Fatal("setting not applied at start")
	}
	_ = s.Control(Control{Action: "effects_on"})
	_ = s.Control(Control{Action: "stop"})
	_ = s.Control(Control{Action: "start"})
	if !s.Snapshot().State.EffectsOff {
		t.Error("a new start keeps the live choice instead of the setting")
	}
}

// "Play effect now": the slide's own effect or another kind, once on every
// big screen; phones only where the slide's effect is for phones, never a
// motion; spaced, refused while effects are off or nothing would play.
func TestEffects_PlayNowLogic(t *testing.T) {
	p := effectDeck(false)
	p.Slides = append(p.Slides, model.Slide{ID: "s4", Type: model.Content, Title: "Four"})
	_, s, ck, _ := started(t, p)
	// s1: an earthquake for phones. The screen gets it, phones never.
	if err := s.Control(Control{Action: "effect_play"}); err != nil {
		t.Fatal(err)
	}
	play := s.Snapshot().State.EffectPlay
	if play == nil || play.Seq != 1 || play.Slide != "s1" || play.Effect.Kind != model.EffectEarthquake || play.Effect.Intensity != model.EffectMedium {
		t.Fatalf("play %+v", play)
	}
	if s.ScreenSnapshot().State.EffectPlay == nil {
		t.Error("big screen lacks the play")
	}
	if s.ParticipantSnapshot().EffectPlay != nil {
		t.Error("a shake reached phones")
	}
	// Too soon after the last one.
	if err := s.Control(Control{Action: "effect_play", Target: model.EffectHearts}); !errors.Is(err, ErrTooSoon) {
		t.Fatalf("gap: %v", err)
	}
	ck.add(EffectPlayGapMs * time.Millisecond)
	// Another kind on a slide whose effect is for phones: phones get it.
	if err := s.Control(Control{Action: "effect_play", Target: model.EffectHearts, Status: model.EffectHigh}); err != nil {
		t.Fatal(err)
	}
	pf := s.ParticipantSnapshot().EffectPlay
	if pf == nil || pf.Seq != 2 || pf.Effect.Kind != model.EffectHearts || pf.Effect.Intensity != model.EffectHigh || !pf.Effect.Phones {
		t.Errorf("phone play %+v", pf)
	}
	// Unknown kinds and intensities are refused.
	for _, c := range []Control{{Target: "strobe"}, {Target: model.EffectRain, Status: "max"}} {
		ck.add(2 * time.Second)
		c.Action = "effect_play"
		if err := s.Control(c); !errors.Is(err, ErrBadAction) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	// s3: a screen-only loop of rain, played once with its settings; phones get nothing.
	goTo(t, s, "s3")
	ck.add(2 * time.Second)
	if err := s.Control(Control{Action: "effect_play"}); err != nil {
		t.Fatal(err)
	}
	if e := s.Snapshot().State.EffectPlay.Effect; e.Kind != model.EffectRain || e.When != model.EffectOnStart {
		t.Errorf("own effect %+v", e)
	}
	if s.ParticipantSnapshot().EffectPlay != nil {
		t.Error("screen-only slide sent a play to phones")
	}
	// s4: no effect of its own: a kind is needed.
	goTo(t, s, "s4")
	ck.add(2 * time.Second)
	if err := s.Control(Control{Action: "effect_play"}); !errors.Is(err, ErrBadAction) {
		t.Errorf("nothing to play: %v", err)
	}
	if err := s.Control(Control{Action: "effect_play", Target: model.EffectTypewriter}); err != nil {
		t.Errorf("typewriter: %v", err)
	}
	// Effects off: nothing plays, and phones lose an earlier play.
	goTo(t, s, "s2")
	ck.add(2 * time.Second)
	if err := s.Control(Control{Action: "effect_play"}); err != nil {
		t.Fatal(err)
	}
	if s.ParticipantSnapshot().EffectPlay == nil {
		t.Fatal("phone slide lacks the play")
	}
	_ = s.Control(Control{Action: "effects_off"})
	if s.ParticipantSnapshot().EffectPlay != nil {
		t.Error("play sent while effects are off")
	}
	ck.add(2 * time.Second)
	if err := s.Control(Control{Action: "effect_play"}); !errors.Is(err, ErrBadAction) {
		t.Errorf("effects off: %v", err)
	}
	_ = s.Control(Control{Action: "effects_on"})
	// A stopped session plays nothing.
	_ = s.Control(Control{Action: "stop"})
	ck.add(2 * time.Second)
	if err := s.Control(Control{Action: "effect_play"}); !errors.Is(err, ErrBadAction) {
		t.Errorf("stopped: %v", err)
	}
}

package live

import (
	"encoding/json"
	"strings"
	"testing"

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

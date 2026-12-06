package model

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestEffect_LogicDefaults(t *testing.T) {
	s := Slide{Type: Content, Title: "Hi", Effect: &SlideEffect{Kind: " confetti "}}
	mustNorm(t, &s)
	e := s.Effect
	if e.Kind != EffectConfetti || e.When != EffectOnStart || e.Intensity != EffectMedium || e.Duration != 0 || e.Phones {
		t.Errorf("defaults %+v", e)
	}
	// An empty kind means no effect.
	none := Slide{Type: Content, Title: "Hi", Effect: &SlideEffect{Kind: " ", When: "loop"}}
	mustNorm(t, &none)
	if none.Effect != nil {
		t.Errorf("empty effect kept: %+v", none.Effect)
	}
	// A looping effect has no duration.
	loop := Slide{Type: Content, Title: "Hi", Effect: &SlideEffect{Kind: EffectRain, When: EffectLoop, Duration: 9, Intensity: EffectHigh}}
	mustNorm(t, &loop)
	if loop.Effect.Duration != 0 || loop.Effect.Intensity != EffectHigh {
		t.Errorf("loop %+v", loop.Effect)
	}
	// Every kind and timing is accepted on a question.
	for _, k := range EffectKinds {
		for _, w := range EffectTimings {
			if k == EffectEarthquake && w == EffectLoop {
				continue
			}
			q := Slide{Type: MultipleChoice, Title: "Q", Options: opts("a", "b"), Effect: &SlideEffect{Kind: k, When: w, Duration: 2}}
			if err := NormalizeSlide(&q, 0); err != nil {
				t.Errorf("%s/%s: %v", k, w, err)
			}
		}
	}
}

func TestEffect_ValidationRejects(t *testing.T) {
	cases := []struct {
		s     Slide
		field string
	}{
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: "lightning"}}, "slides[0].effect.kind"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: "Confetti"}}, "slides[0].effect.kind"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectRain, When: "always"}}, "slides[0].effect.when"},
		// Results and close need a slide that takes answers.
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectRain, When: EffectOnResults}}, "slides[0].effect.when"},
		{Slide{Type: Leaderboard, Effect: &SlideEffect{Kind: EffectRain, When: EffectOnClose}}, "slides[0].effect.when"},
		// No continuous shaking.
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectEarthquake, When: EffectLoop}}, "slides[0].effect.when"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectRain, Intensity: "max"}}, "slides[0].effect.intensity"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectRain, Duration: -1}}, "slides[0].effect.duration"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectRain, Duration: MaxEffectDuration + 1}}, "slides[0].effect.duration"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectEarthquake, Duration: MaxEarthquakeDuration + 1}}, "slides[0].effect.duration"},
	}
	for i, c := range cases {
		err := NormalizeSlide(&c.s, 0)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != c.field {
			t.Errorf("case %d: %v (want %s)", i, err, c.field)
		}
	}
}

func TestEffect_BoundaryDurations(t *testing.T) {
	ok := []SlideEffect{
		{Kind: EffectRain, Duration: MaxEffectDuration},
		{Kind: EffectEarthquake, Duration: MaxEarthquakeDuration},
		{Kind: EffectZoomIn, When: EffectLoop},
	}
	for _, e := range ok {
		s := Slide{Type: Content, Title: "x", Effect: &e}
		mustNorm(t, &s)
	}
}

func TestEffect_ForPhonesProjection(t *testing.T) {
	var nilEffect *SlideEffect
	if nilEffect.ForPhones() != nil {
		t.Error("nil effect")
	}
	if (&SlideEffect{Kind: EffectRain}).ForPhones() != nil {
		t.Error("screen-only effect sent to phones")
	}
	for _, k := range []string{EffectEarthquake, EffectZoomIn, EffectZoomOut} {
		if (&SlideEffect{Kind: k, Phones: true}).ForPhones() != nil {
			t.Errorf("%s would move phone screens", k)
		}
	}
	e := &SlideEffect{Kind: EffectSnow, Phones: true}
	c := e.ForPhones()
	if c == nil || c == e || *c != *e {
		t.Errorf("copy %+v", c)
	}
}

func TestEffect_EncodingYAMLAndJSONRoundTrip(t *testing.T) {
	p := Presentation{Title: "FX", Settings: Settings{EffectsOff: true}, Slides: []Slide{
		{Type: MultipleChoice, Title: "Q", Options: opts("a", "b"), Effect: &SlideEffect{Kind: EffectFireworks, When: EffectOnResults, Intensity: EffectLow, Duration: 6, Phones: true}},
		{Type: Content, Title: "C", Effect: &SlideEffect{Kind: EffectLava, When: EffectLoop}},
	}}
	mustNormalize(t, &p)
	y, err := yaml.Marshal(&p)
	if err != nil {
		t.Fatal(err)
	}
	var fromYAML Presentation
	if err := yaml.Unmarshal(y, &fromYAML); err != nil {
		t.Fatal(err)
	}
	mustNormalize(t, &fromYAML)
	j, _ := json.Marshal(&p)
	var fromJSON Presentation
	if err := json.Unmarshal(j, &fromJSON); err != nil {
		t.Fatal(err)
	}
	for name, back := range map[string]Presentation{"yaml": fromYAML, "json": fromJSON} {
		if !back.Settings.EffectsOff {
			t.Errorf("%s: effects_off lost", name)
		}
		for i := range p.Slides {
			if !reflect.DeepEqual(back.Slides[i].Effect, p.Slides[i].Effect) {
				t.Errorf("%s slide %d: %+v != %+v", name, i, back.Slides[i].Effect, p.Slides[i].Effect)
			}
		}
	}
}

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
			if !EffectCanLoop(k) && w == EffectLoop {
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
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: "strobe"}}, "slides[0].effect.kind"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: "Lightning"}}, "slides[0].effect.kind"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: "Confetti"}}, "slides[0].effect.kind"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectRain, When: "always"}}, "slides[0].effect.when"},
		// Results and close need a slide that takes answers.
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectRain, When: EffectOnResults}}, "slides[0].effect.when"},
		{Slide{Type: Leaderboard, Effect: &SlideEffect{Kind: EffectRain, When: EffectOnClose}}, "slides[0].effect.when"},
		// No continuous shaking.
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectEarthquake, When: EffectLoop}}, "slides[0].effect.when"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectTypewriter, When: EffectLoop}}, "slides[0].effect.when"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectReveal, When: EffectLoop}}, "slides[0].effect.when"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectRain, Intensity: "max"}}, "slides[0].effect.intensity"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectHearts, Palette: "rainbow"}}, "slides[0].effect.palette"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectHearts, Palette: "Theme"}}, "slides[0].effect.palette"},
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectSnow, Wind: "up"}}, "slides[0].effect.wind"},
		// An invalid value is refused even where it would be dropped.
		{Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectLava, Wind: "north"}}, "slides[0].effect.wind"},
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
	for _, k := range []string{EffectEarthquake, EffectZoomIn, EffectZoomOut, EffectTypewriter, EffectReveal, EffectHeartbeat} {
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
		{Type: Content, Title: "P", Effect: &SlideEffect{Kind: EffectPetals, Wind: EffectWindLeft, Palette: EffectPaletteBrand, Phones: true}},
		{Type: Content, Title: "T", Effect: &SlideEffect{Kind: EffectTypewriter, Duration: 3}},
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

func TestEffect_PaletteAndWind(t *testing.T) {
	// Kept where the kind uses them, trimmed.
	s := Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectLeaves, Palette: " warm ", Wind: " right "}}
	mustNorm(t, &s)
	if s.Effect.Palette != EffectPaletteWarm || s.Effect.Wind != EffectWindRight {
		t.Errorf("kept %+v", s.Effect)
	}
	// Dropped where the kind has no colours to choose or no wind.
	d := Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectLava, Palette: EffectPaletteCool, Wind: EffectWindLeft}}
	mustNorm(t, &d)
	if d.Effect.Palette != "" || d.Effect.Wind != "" {
		t.Errorf("not dropped %+v", d.Effect)
	}
	for _, k := range EffectKinds {
		for _, p := range EffectPalettes {
			for _, w := range EffectWinds {
				sl := Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: k, Palette: p, Wind: w}}
				mustNorm(t, &sl)
				if (sl.Effect.Palette != "") != oneOf(k, effectsWithPalette) || (sl.Effect.Wind != "") != oneOf(k, effectsWithWind) {
					t.Errorf("%s: %+v", k, sl.Effect)
				}
			}
		}
	}
}

func TestEffect_KindGroups(t *testing.T) {
	// Every group only names known kinds, and no kind repeats.
	seen := map[string]bool{}
	for _, k := range EffectKinds {
		if seen[k] {
			t.Errorf("repeated %s", k)
		}
		seen[k] = true
	}
	for _, list := range [][]string{effectsOnContent, effectsNoLoop, effectsWithPalette, effectsWithWind} {
		for _, k := range list {
			if !seen[k] {
				t.Errorf("unknown %s", k)
			}
		}
	}
	if !EffectOnContent(EffectHeartbeat) || EffectOnContent(EffectLightning) {
		t.Error("EffectOnContent")
	}
	if EffectCanLoop(EffectEarthquake) || !EffectCanLoop(EffectHeartbeat) {
		t.Error("EffectCanLoop")
	}
	// The new kinds are only names: a loop of the heartbeat is fine.
	h := Slide{Type: Content, Title: "x", Effect: &SlideEffect{Kind: EffectHeartbeat, When: EffectLoop, Duration: 4}}
	mustNorm(t, &h)
	if h.Effect.Duration != 0 {
		t.Errorf("loop kept a duration: %+v", h.Effect)
	}
}

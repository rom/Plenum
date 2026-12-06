package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// Slide effects and the effects_off setting survive an import, a YAML
// export and a re-import; unknown kinds, timings and intensities are
// refused with the field.
func TestEffects_ImportExportRoundTrip(t *testing.T) {
	e := newEnv(t)
	pres := e.user("fx1@example.com", auth.RolePresenter)
	doc := map[string]any{"title": "Effects", "settings": map[string]any{"effects_off": true}, "slides": []map[string]any{
		{"type": "multiple_choice", "title": "Q", "options": []map[string]any{{"label": "a"}, {"label": "b"}},
			"effect": map[string]any{"kind": "fireworks", "when": "results", "intensity": "high", "duration": 8, "phones": true}},
		{"type": "content", "title": "C", "effect": map[string]any{"kind": "spotlights", "when": "loop"}},
		{"type": "content", "title": "P", "effect": map[string]any{"kind": "petals", "wind": "left", "palette": "warm", "phones": true}},
	}}
	var p model.Presentation
	r := pres.do("POST", "/api/v1/presentations/import", doc)
	r.json(t, &p)
	if r.code != 201 || p.Slides[1].Effect == nil || p.Slides[1].Effect.Intensity != model.EffectMedium {
		t.Fatalf("%d %s", r.code, r.body)
	}
	y := pres.raw("GET", "/api/v1/presentations/"+p.ID+"/document", nil, nil)
	if y.code != 200 || !strings.Contains(string(y.body), "fireworks") || !strings.Contains(string(y.body), "effects_off") {
		t.Fatalf("export %d %s", y.code, y.body)
	}
	var back model.Presentation
	r = pres.raw("POST", "/api/v1/presentations/import", bytes.NewReader(y.body), map[string]string{"Content-Type": "application/yaml"})
	r.json(t, &back)
	want := model.SlideEffect{Kind: model.EffectFireworks, When: model.EffectOnResults, Intensity: model.EffectHigh, Duration: 8, Phones: true}
	if r.code != 201 || !back.Settings.EffectsOff || back.Slides[0].Effect == nil || *back.Slides[0].Effect != want {
		t.Fatalf("re-import %d %s", r.code, r.body)
	}
	petals := model.SlideEffect{Kind: model.EffectPetals, When: model.EffectOnStart, Intensity: model.EffectMedium, Phones: true, Palette: model.EffectPaletteWarm, Wind: model.EffectWindLeft}
	if back.Slides[2].Effect == nil || *back.Slides[2].Effect != petals {
		t.Fatalf("palette or wind lost: %+v", back.Slides[2].Effect)
	}
	for field, bad := range map[string]map[string]any{
		"effect.kind":      {"kind": "strobe"},
		"effect.when":      {"kind": "earthquake", "when": "loop"},
		"effect.intensity": {"kind": "rain", "intensity": "extreme"},
		"effect.duration":  {"kind": "earthquake", "duration": 10},
		"effect.palette":   {"kind": "hearts", "palette": "neon"},
		"effect.wind":      {"kind": "snow", "wind": "north"},
	} {
		doc["slides"].([]map[string]any)[0]["effect"] = bad
		if r := pres.do("POST", "/api/v1/presentations/import", doc); r.code != 400 || !strings.Contains(string(r.body), field) {
			t.Errorf("%v accepted: %d %s", bad, r.code, r.body)
		}
	}
}

// Only the presenter turns effects off and on; the participant state says
// so, and the setting is the session's default.
func TestEffects_SecurityControlAccess(t *testing.T) {
	e := newEnv(t)
	owner := e.user("fx2@example.com", auth.RolePresenter)
	p := owner.createPres(&model.Presentation{Title: "FX", Settings: model.Settings{EffectsOff: true}, Slides: []model.Slide{
		{Type: model.Content, Title: "Hello", Effect: &model.SlideEffect{Kind: model.EffectSnow, When: model.EffectLoop, Phones: true}},
	}})
	mustControl(t, owner, p.ID, "start")
	other := e.user("fx3@example.com", auth.RolePresenter)
	if r := other.control(p.ID, live.Control{Action: "effects_on"}); r.code != 404 {
		t.Fatalf("stranger: %d", r.code)
	}
	pt := e.join(p.Code)
	if r := pt.control(p.ID, live.Control{Action: "effects_on"}); r.code != 401 && r.code != 403 && r.code != 404 {
		t.Fatalf("participant: %d", r.code)
	}
	st := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if !strings.Contains(string(st.body), `"effects_off":true`) || !strings.Contains(string(st.body), `"kind":"snow"`) {
		t.Fatalf("participant state %s", st.body)
	}
	r := owner.control(p.ID, live.Control{Action: "effects_on"})
	var snap live.PresenterFrame
	r.json(t, &snap)
	if r.code != 200 || snap.State.EffectsOff {
		t.Fatalf("effects_on: %d %s", r.code, r.body)
	}
	if st := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil); strings.Contains(string(st.body), "effects_off") {
		t.Errorf("phones still told effects are off: %s", st.body)
	}
}

// "Play effect now" is a presenter control: strangers and participants
// cannot play effects, a play too soon after the last is refused with 429,
// and each user is rate-limited across sessions. Phones get the play only
// on a slide whose effect is for phones.
func TestEffects_SecurityPlayNow(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true })
	owner := e.user("fx4@example.com", auth.RolePresenter)
	slides := []model.Slide{
		{Type: model.Content, Title: "Phones", Effect: &model.SlideEffect{Kind: model.EffectSnow, Phones: true}},
		{Type: model.Content, Title: "Screen", Effect: &model.SlideEffect{Kind: model.EffectRain}},
	}
	p := owner.createPres(&model.Presentation{Title: "Play", Slides: slides})
	mustControl(t, owner, p.ID, "start")
	other := e.user("fx5@example.com", auth.RolePresenter)
	if r := other.control(p.ID, live.Control{Action: "effect_play"}); r.code != 404 {
		t.Fatalf("stranger: %d", r.code)
	}
	pt := e.join(p.Code)
	if r := pt.control(p.ID, live.Control{Action: "effect_play"}); r.code != 401 && r.code != 403 && r.code != 404 {
		t.Fatalf("participant: %d", r.code)
	}
	r := owner.control(p.ID, live.Control{Action: "effect_play", Target: model.EffectHearts})
	var snap live.PresenterFrame
	r.json(t, &snap)
	if r.code != 200 || snap.State.EffectPlay == nil || snap.State.EffectPlay.Effect.Kind != model.EffectHearts {
		t.Fatalf("play: %d %s", r.code, r.body)
	}
	if st := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil); !strings.Contains(string(st.body), `"effect_play"`) || !strings.Contains(string(st.body), `"hearts"`) {
		t.Errorf("phones lack the play: %s", st.body)
	}
	if r := owner.control(p.ID, live.Control{Action: "effect_play"}); r.code != 429 || !strings.Contains(string(r.body), "rate_limited") {
		t.Errorf("too soon: %d %s", r.code, r.body)
	}
	if r := owner.control(p.ID, live.Control{Action: "effect_play", Target: "strobe"}); r.code != 400 && r.code != 429 {
		t.Errorf("unknown kind: %d", r.code)
	}
	// The screen-only slide: phones get nothing.
	mustControl(t, owner, p.ID, "next")
	if st := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil); strings.Contains(string(st.body), `"effect_play"`) {
		t.Errorf("screen-only slide sent a play: %s", st.body)
	}
	// Across sessions: the user's own limit (a burst of six) ends it.
	got429 := false
	for i := 0; i < 8 && !got429; i++ {
		q := owner.createPres(&model.Presentation{Title: "Play", Slides: slides})
		mustControl(t, owner, q.ID, "start")
		r := owner.control(q.ID, live.Control{Action: "effect_play"})
		switch r.code {
		case 200:
		case 429:
			got429 = true
		default:
			t.Fatalf("play %d: %d %s", i, r.code, r.body)
		}
	}
	if !got429 {
		t.Error("no per-user limit")
	}
}

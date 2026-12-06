package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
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
	for field, bad := range map[string]map[string]any{
		"effect.kind":      {"kind": "strobe"},
		"effect.when":      {"kind": "earthquake", "when": "loop"},
		"effect.intensity": {"kind": "rain", "intensity": "extreme"},
		"effect.duration":  {"kind": "earthquake", "duration": 10},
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

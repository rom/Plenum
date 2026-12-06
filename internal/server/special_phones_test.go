package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// "Show the start/end screen on phones too" turned off: the settings
// survive a YAML export and re-import, and a joined phone's state carries
// neither the start screen's title and agenda nor the end screen's text,
// feedback link and contact, only which calm screen to show.
func TestSpecialScreens_HiddenFromPhones(t *testing.T) {
	e := newEnv(t)
	pres := e.user("phones1@example.com", auth.RolePresenter)
	doc := map[string]any{"title": "Calm", "settings": map[string]any{"hide_start_on_phones": true, "hide_end_on_phones": true}, "slides": []map[string]any{
		{"type": "start", "title": "Secret welcome", "agenda": []string{"Agenda one", "Agenda two"}},
		{"type": "multiple_choice", "title": "Pick", "options": []map[string]any{{"id": "a", "label": "A"}, {"id": "b", "label": "B"}}},
		{"type": "end", "title": "Secret goodbye", "body": "Closing words", "feedback_url": "https://example.org/feedback", "contact": "host@example.org"},
	}}
	var p model.Presentation
	r := pres.do("POST", "/api/v1/presentations/import", doc)
	r.json(t, &p)
	if r.code != 201 || !p.Settings.HideStartOnPhones || !p.Settings.HideEndOnPhones {
		t.Fatalf("%d %s", r.code, r.body)
	}
	y := pres.raw("GET", "/api/v1/presentations/"+p.ID+"/document", nil, nil)
	if y.code != 200 || !strings.Contains(string(y.body), "hide_start_on_phones: true") || !strings.Contains(string(y.body), "hide_end_on_phones: true") {
		t.Fatalf("export %d %s", y.code, y.body)
	}
	var back model.Presentation
	r = pres.raw("POST", "/api/v1/presentations/import", bytes.NewReader(y.body), map[string]string{"Content-Type": "application/yaml"})
	r.json(t, &back)
	if r.code != 201 || !back.Settings.HideStartOnPhones || !back.Settings.HideEndOnPhones {
		t.Fatalf("re-import %d %s", r.code, r.body)
	}

	mustControl(t, pres, p.ID, "start")
	pt := e.join(p.Code)
	state := func(where, calm string, secrets ...string) {
		t.Helper()
		st := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
		body := string(st.body)
		if st.code != 200 || !strings.Contains(body, `"calm":"`+calm+`"`) || strings.Contains(body, `"special"`) {
			t.Fatalf("%s: %d %s", where, st.code, body)
		}
		for _, s := range secrets {
			if strings.Contains(body, s) {
				t.Errorf("%s: phone state contains %q: %s", where, s, body)
			}
		}
	}
	state("start", "start", "Secret welcome", "Agenda one", "Agenda two")
	if r := pres.control(p.ID, live.Control{Action: "goto", Index: 2}); r.code != 200 {
		t.Fatalf("goto %d %s", r.code, r.body)
	}
	state("end", "end", "Secret goodbye", "Closing words", "example.org/feedback", "host@example.org")
	// The presenter still gets the end screen.
	pr := pres.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil)
	if !strings.Contains(string(pr.body), "Secret goodbye") {
		t.Fatalf("presenter state %d %s", pr.code, pr.body)
	}
}

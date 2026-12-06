package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
)

// The logo's placement and look and a slide's "hide the logo" survive an
// import, a YAML export and a re-import; bad values are refused with the
// field; phones get the look (for the plate and opacity) only with a logo.
func TestLogoStyle_ImportExportAndPhones(t *testing.T) {
	e := newEnv(t)
	pres := e.user("logo1@example.com", auth.RolePresenter)
	style := map[string]any{"position": "top_left", "size": "large", "opacity": 80, "plate": "white", "plate_opacity": 70}
	doc := map[string]any{"title": "Logo", "settings": map[string]any{"logo": "/media/logo1234", "logo_style": style}, "slides": []map[string]any{
		{"type": "content", "title": "A"},
		{"type": "content", "title": "B", "hide_logo": true},
	}}
	var p model.Presentation
	r := pres.do("POST", "/api/v1/presentations/import", doc)
	r.json(t, &p)
	want := model.LogoStyle{Position: model.LogoTopLeft, Size: "large", Opacity: 80, Plate: "white", PlateOpacity: 70}
	if r.code != 201 || p.Settings.LogoStyle == nil || *p.Settings.LogoStyle != want || !p.Slides[1].HideLogo {
		t.Fatalf("%d %s", r.code, r.body)
	}
	y := pres.raw("GET", "/api/v1/presentations/"+p.ID+"/document", nil, nil)
	if y.code != 200 || !strings.Contains(string(y.body), "top_left") || !strings.Contains(string(y.body), "hide_logo") {
		t.Fatalf("export %d %s", y.code, y.body)
	}
	var back model.Presentation
	r = pres.raw("POST", "/api/v1/presentations/import", bytes.NewReader(y.body), map[string]string{"Content-Type": "application/yaml"})
	r.json(t, &back)
	if r.code != 201 || back.Settings.LogoStyle == nil || *back.Settings.LogoStyle != want || !back.Slides[1].HideLogo {
		t.Fatalf("re-import %d %s", r.code, r.body)
	}
	for field, bad := range map[string]map[string]any{
		"logo_style.position":      {"position": "centre"},
		"logo_style.size":          {"size": "huge"},
		"logo_style.opacity":       {"opacity": 5},
		"logo_style.plate":         {"plate": "url(x)"},
		"logo_style.plate_opacity": {"plate_opacity": 300},
	} {
		doc["settings"].(map[string]any)["logo_style"] = bad
		if r := pres.do("POST", "/api/v1/presentations/import", doc); r.code != 400 || !strings.Contains(string(r.body), field) {
			t.Errorf("%v accepted: %d %s", bad, r.code, r.body)
		}
	}
	mustControl(t, pres, p.ID, "start")
	pt := e.join(p.Code)
	st := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if !strings.Contains(string(st.body), `"plate":"white"`) || !strings.Contains(string(st.body), `"plate_opacity":70`) {
		t.Fatalf("participant state %s", st.body)
	}
}

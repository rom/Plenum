package server

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func artDeck() *model.Presentation {
	return &model.Presentation{Title: "Library", Settings: model.Settings{Logo: "clipart:rocket-launch"}, Slides: []model.Slide{
		{ID: "intro", Type: model.Content, Title: "Welcome", Image: "icon:rocket?color=accent&size=l", ImageAlt: "Rocket"},
		{ID: "pick", Type: model.ImageChoice, Title: "Pick one", Options: []model.Option{
			{ID: "a", Image: "clipart:sun", Alt: "Sun"}, {ID: "b", Image: "icon:snowflake?color=0a7c86", Alt: "Snowflake"}}},
	}}
}

// Library references are accepted, kept through YAML and JSON export and
// re-import, and anything else with a library scheme is refused.
func TestLibraryPictures_ImportExportRoundTrip(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(artDeck())
	check := func(what string, q *model.Presentation) {
		t.Helper()
		if q.Settings.Logo != "clipart:rocket-launch" || q.Slides[0].Image != "icon:rocket?color=accent&size=l" || q.Slides[0].ImageAlt != "Rocket" ||
			q.Slides[1].Options[0].Image != "clipart:sun" || q.Slides[1].Options[1].Image != "icon:snowflake?color=0a7c86" {
			t.Fatalf("%s: references lost: %+v", what, q)
		}
	}
	check("import", p)
	for _, f := range []string{"yaml", "json"} {
		r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/document?format="+f, nil)
		if r.code != 200 || !bytes.Contains(r.body, []byte("icon:rocket?color=accent")) {
			t.Fatalf("%s export: %d %s", f, r.code, r.body)
		}
		ct := "application/yaml"
		if f == "json" {
			ct = "application/json"
		}
		r = e.admin.raw("POST", "/api/v1/presentations/import", bytes.NewReader(r.body), map[string]string{"Content-Type": ct})
		var q model.Presentation
		r.json(t, &q)
		if r.code != 201 {
			t.Fatalf("%s re-import: %d %s", f, r.code, r.body)
		}
		check(f, &q)
	}
	for _, bad := range []string{`"icon:no-such-icon"`, `"icon:rocket?color=primary"`, `"clipart:sun?color=accent"`, `"icon:rocket?onerror=x"`} {
		doc := `{"title":"x","slides":[{"type":"content","title":"x","image":` + bad + `}]}`
		r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(doc), map[string]string{"Content-Type": "application/json"})
		if r.code != 400 || !strings.Contains(string(r.body), "slides[0].image") {
			t.Errorf("%s accepted: %d %s", bad, r.code, r.body)
		}
	}
	doc, _ := json.Marshal(map[string]any{"title": "x", "settings": map[string]any{"background": "clipart:forest"}})
	// An imported background that is not an image is dropped.
	var q model.Presentation
	r := e.admin.raw("POST", "/api/v1/presentations/import", bytes.NewReader(doc), map[string]string{"Content-Type": "application/json"})
	if r.json(t, &q); r.code != 201 || q.Settings.Background != "" {
		t.Errorf("library background kept: %d %q", r.code, q.Settings.Background)
	}
}

// Phones receive the reference and the alt text; a library logo is drawn
// into the PDF and PowerPoint results.
func TestLibraryPictures_LiveAndExports(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(artDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	pt := e.join(p.Code)
	r := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if r.code != 200 || !bytes.Contains(r.body, []byte(`"image":"icon:rocket?color=accent`)) || !bytes.Contains(r.body, []byte(`"image_alt":"Rocket"`)) {
		t.Fatalf("state: %d %s", r.code, r.body)
	}
	for f, want := range map[string]string{"pdf": "/Subtype /Image", "pptx": "ppt/media/"} {
		r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/"+f, nil)
		if r.code != 200 || !bytes.Contains(r.body, []byte(want)) {
			t.Errorf("%s: %d, logo missing", f, r.code)
		}
	}
}

package server

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/art"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// The background pictures are served from the binary to anyone, with
// caching headers and the usual security headers, and nothing else of the
// embedded tree can be reached through the route.
func TestBackgroundPictures_Serving(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	id := art.Backgrounds()[0].ID
	full, _ := art.Background(id, false)
	thumb, _ := art.Background(id, true)
	for path, want := range map[string][]byte{"/art/bg/" + id + ".webp": full, "/art/bg/thumb/" + id + ".webp": thumb} {
		r := c.raw("GET", path, nil, nil)
		if r.code != 200 || !bytes.Equal(r.body, want) {
			t.Fatalf("%s: %d, %d bytes", path, r.code, len(r.body))
		}
		h := r.header
		if h.Get("Content-Type") != "image/webp" || h.Get("Cache-Control") != "public, max-age=604800" || h.Get("ETag") == "" ||
			h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") ||
			h.Get("Cross-Origin-Resource-Policy") != "same-site" {
			t.Errorf("%s headers: %v", path, h)
		}
		// Revalidation answers 304 without the picture.
		r2 := c.raw("GET", path, nil, map[string]string{"If-None-Match": h.Get("ETag")})
		if r2.code != 304 || len(r2.body) != 0 {
			t.Errorf("%s revalidation: %d", path, r2.code)
		}
		if r3 := c.raw("HEAD", path, nil, nil); r3.code != 200 || len(r3.body) != 0 {
			t.Errorf("%s HEAD: %d", path, r3.code)
		}
	}
	if r := c.raw("GET", "/art/bg/thumb/"+id+".webp", nil, nil); r.header.Get("ETag") == c.raw("GET", "/art/bg/"+id+".webp", nil, nil).header.Get("ETag") {
		t.Error("thumbnail and picture share an ETag")
	}
	for _, bad := range []string{
		"/art/bg/no-such-picture.webp", "/art/bg/" + id, "/art/bg/" + id + ".png", "/art/bg/thumb/" + id + ".png",
		"/art/bg/..%2Fbackgrounds.json", "/art/bg/%2e%2e%2fbackgrounds.json", "/art/bg/full/" + id + ".webp",
		"/art/bg/thumb/..%2f..%2fbackgrounds.json", "/art/bg/" + strings.ToUpper(id) + ".webp",
	} {
		// Unknown paths are 404s or the web app's page, never a file.
		r := c.raw("GET", bad, nil, nil)
		if r.header.Get("Content-Type") == "image/webp" || bytes.HasPrefix(r.body, []byte("RIFF")) || bytes.Contains(r.body, []byte(`"group"`)) {
			t.Errorf("%s: %d %.80s", bad, r.code, r.body)
		}
	}
	// Dot segments are cleaned by the router before the handler sees them.
	if r := c.raw("GET", "/art/bg/thumb/../../art.go", nil, nil); r.code == 200 && bytes.Contains(r.body, []byte("package art")) {
		t.Error("source file served")
	}
	if r := c.raw("POST", "/art/bg/"+id+".webp", nil, nil); r.code == 200 {
		t.Errorf("POST: %d", r.code)
	}
}

// A library background is accepted for the presentation and for single
// slides (or "none" there), survives export and re-import, and reaches
// the big screen; a picture of another kind is not a background.
func TestBackgroundPictures_Presentation(t *testing.T) {
	e := newEnv(t)
	bg := "bg:" + art.Backgrounds()[0].ID
	other := "bg:" + art.Backgrounds()[len(art.Backgrounds())-1].ID
	p := e.admin.createPres(&model.Presentation{Title: "Backdrops", Settings: model.Settings{Background: bg}, Slides: []model.Slide{
		{ID: "a", Type: model.Content, Title: "Own", Background: other, Image: other},
		{ID: "b", Type: model.Content, Title: "Plain", Background: model.BackgroundNone},
		{ID: "c", Type: model.MultipleChoice, Title: "Inherits", Options: []model.Option{{Label: "x", Image: bg, Alt: "x"}, {Label: "y"}}},
	}})
	if p.Settings.Background != bg || p.Slides[0].Background != other || p.Slides[1].Background != "none" || p.Slides[0].Image != other {
		t.Fatalf("not kept: %+v", p)
	}
	for _, f := range []string{"yaml", "json"} {
		r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/document?format="+f, nil)
		ct := map[string]string{"yaml": "application/yaml", "json": "application/json"}[f]
		r = e.admin.raw("POST", "/api/v1/presentations/import", bytes.NewReader(r.body), map[string]string{"Content-Type": ct})
		var q model.Presentation
		if r.json(t, &q); r.code != 201 || q.Settings.Background != bg || q.Slides[0].Background != other || q.Slides[1].Background != "none" {
			t.Fatalf("%s round trip: %d %s", f, r.code, r.body)
		}
	}
	for _, c := range []struct{ field, doc string }{
		{"slides[0].background", `{"title":"x","slides":[{"type":"content","title":"x","background":"clipart:forest"}]}`},
		{"slides[0].background", `{"title":"x","slides":[{"type":"content","title":"x","background":"javascript:alert(1)"}]}`},
		{"slides[0].background", `{"title":"x","slides":[{"type":"content","title":"x","background":"bg:no-such-picture"}]}`},
		{"slides[0].image", `{"title":"x","slides":[{"type":"content","title":"x","image":"bg:` + art.Backgrounds()[0].ID + `?size=l"}]}`},
	} {
		r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(c.doc), map[string]string{"Content-Type": "application/json"})
		if r.code != 400 || !strings.Contains(string(r.body), c.field) {
			t.Errorf("%s accepted: %d %s", c.doc, r.code, r.body)
		}
	}
	// Saving a presentation background that is no background fails.
	p.Settings.Background = "emoji:1f389"
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, p); r.code != 400 || !strings.Contains(string(r.body), "settings.background") {
		t.Errorf("emoji background: %d %s", r.code, r.body)
	}
	// The big screen and phones get the slide's own background.
	e.admin.control(p.ID, live.Control{Action: "start"})
	pt := e.join(p.Code)
	r := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	var st struct {
		Settings struct {
			Background string `json:"background"`
		} `json:"settings"`
		Slide struct {
			Background string `json:"background"`
		} `json:"slide"`
	}
	if err := json.Unmarshal(r.body, &st); err != nil || r.code != 200 || st.Settings.Background != bg || st.Slide.Background != other {
		t.Fatalf("state: %d %s", r.code, r.body)
	}
}

// Picture transforms are stored with the presentation and its slides,
// checked by the server, kept by document export and import, sent to the
// big screen and phones, and do not disturb the results exports (which
// draw no backgrounds or slide pictures).
func TestBackgroundPictures_Transforms(t *testing.T) {
	e := newEnv(t)
	bg := "bg:" + art.Backgrounds()[0].ID
	overlay := 0.4
	deckFx := &model.ImageFx{Zoom: 1.5, X: -0.25, Brightness: -10, Overlay: &overlay}
	slideFx := &model.ImageFx{Rotate: 90, FlipH: true, Crop: &model.CropRect{X: 0.1, Y: 0.1, W: 0.5, H: 0.5, Aspect: "1:1"}, Blur: 4}
	picFx := &model.ImageFx{Rotate: -12.5, FlipV: true, Saturate: -100, Tint: "#336699", TintOpacity: 0.3}
	p := e.admin.createPres(&model.Presentation{Title: "Tools", Settings: model.Settings{Background: bg, BackgroundFx: deckFx}, Slides: []model.Slide{
		{ID: "a", Type: model.Content, Title: "Own", Background: bg, BackgroundFx: slideFx, Image: bg, ImageFx: picFx},
		{ID: "b", Type: model.MultipleChoice, Title: "Poll", Options: []model.Option{{Label: "x"}, {Label: "y"}}},
	}})
	same := func(q *model.Presentation) bool {
		return reflect.DeepEqual(q.Settings.BackgroundFx, deckFx) && reflect.DeepEqual(q.Slides[0].BackgroundFx, slideFx) && reflect.DeepEqual(q.Slides[0].ImageFx, picFx)
	}
	if !same(p) {
		t.Fatalf("not kept: %+v %+v", p.Settings.BackgroundFx, p.Slides[0])
	}
	for _, f := range []string{"yaml", "json", "md"} {
		r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/document?format="+f, nil)
		ct := map[string]string{"yaml": "application/yaml", "json": "application/json", "md": "text/markdown"}[f]
		r = e.admin.raw("POST", "/api/v1/presentations/import", bytes.NewReader(r.body), map[string]string{"Content-Type": ct})
		var q model.Presentation
		if r.json(t, &q); r.code != 201 || !same(&q) {
			t.Fatalf("%s round trip: %d %s", f, r.code, r.body)
		}
	}
	// Every value is checked, also the ones only YAML can carry.
	for _, c := range []struct{ field, ct, doc string }{
		{"slides[0].background_fx.zoom", "application/json", `{"title":"x","slides":[{"type":"content","title":"x","background":"` + bg + `","background_fx":{"zoom":50}}]}`},
		{"slides[0].image_fx.overlay", "application/json", `{"title":"x","slides":[{"type":"content","title":"x","image":"` + bg + `","image_fx":{"overlay":0.5}}]}`},
		{"slides[0].image_fx.crop", "application/json", `{"title":"x","slides":[{"type":"content","title":"x","image":"` + bg + `","image_fx":{"crop":{"x":0.9,"y":0,"w":0.5,"h":1}}}]}`},
		{"settings.background_fx.tint", "application/json", `{"title":"x","settings":{"background":"` + bg + `","background_fx":{"tint":"red","tint_opacity":0.5}},"slides":[{"type":"content","title":"x"}]}`},
		{"settings.background_fx", "application/yaml", "title: x\nsettings:\n  background: " + bg + "\n  background_fx:\n    rotate: .nan\nslides:\n  - type: content\n    title: x\n"},
		{"slides[0].background_fx", "application/yaml", "title: x\nslides:\n  - type: content\n    title: x\n    background: " + bg + "\n    background_fx:\n      zoom: .inf\n"},
	} {
		r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(c.doc), map[string]string{"Content-Type": c.ct})
		if r.code != 400 || !strings.Contains(string(r.body), c.field) {
			t.Errorf("%s accepted: %d %s", c.doc, r.code, r.body)
		}
	}
	p.Slides[0].ImageFx = &model.ImageFx{Brightness: 500}
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, p); r.code != 400 || !strings.Contains(string(r.body), "slides[0].image_fx.brightness") {
		t.Errorf("bad brightness saved: %d %s", r.code, r.body)
	}
	// Phones and the big screen get the transforms.
	e.admin.control(p.ID, live.Control{Action: "start"})
	pt := e.join(p.Code)
	r := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	var st struct {
		Settings struct {
			BackgroundFx *model.ImageFx `json:"background_fx"`
		} `json:"settings"`
		Slide struct {
			BackgroundFx *model.ImageFx `json:"background_fx"`
			ImageFx      *model.ImageFx `json:"image_fx"`
		} `json:"slide"`
	}
	if err := json.Unmarshal(r.body, &st); err != nil || r.code != 200 || !reflect.DeepEqual(st.Settings.BackgroundFx, deckFx) ||
		!reflect.DeepEqual(st.Slide.BackgroundFx, slideFx) || !reflect.DeepEqual(st.Slide.ImageFx, picFx) {
		t.Fatalf("state: %d %s", r.code, r.body)
	}
	for _, f := range []string{"pdf", "pptx", "docx", "csv"} {
		if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/"+f, nil); r.code != 200 || len(r.body) == 0 {
			t.Errorf("results export %s: %d", f, r.code)
		}
	}
}

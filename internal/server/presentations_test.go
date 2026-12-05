package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// The starter title and options reach the audience if kept, so they are in
// the presentation's language (English when none or an unknown one).
func TestPresentations_StarterInAudienceLanguage(t *testing.T) {
	e := newEnv(t)
	var p model.Presentation
	r := e.admin.do("POST", "/api/v1/presentations", map[string]string{"language": "fi"})
	r.json(t, &p)
	if r.code != 201 || p.Title != "Nimetön esitys" || p.Slides[0].Options[1].Label != "Vaihtoehto 2" || p.Slides[0].Title != starterQuestion["fi"] {
		t.Fatalf("fi starter: %d %+v", r.code, p)
	}
	for _, l := range model.Langs {
		if untitledPresentation[l] == "" || starterOption[l] == "" || starterQuestion[l] == "" {
			t.Fatalf("missing starter text for %s", l)
		}
	}
	r = e.admin.do("POST", "/api/v1/presentations", map[string]string{"title": "T"})
	r.json(t, &p)
	if r.code != 201 || p.Settings.Language != "en" || p.Slides[0].Options[0].Label != "Option 1" || p.Slides[0].Title != starterQuestion["en"] {
		t.Fatalf("default language starter: %d %+v", r.code, p)
	}
	if inLang(starterOption, "de") != "Option %d" {
		t.Fatal("unknown language falls back to English")
	}
}

func TestPresentations_CRUD(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	var p model.Presentation
	r := c.do("POST", "/api/v1/presentations", map[string]string{"title": "  ", "language": "sv"})
	r.json(t, &p)
	// The starter texts are in the audience language, not English.
	if r.code != 201 || p.Title != "Namnlös presentation" || len(p.Slides) != 1 || p.Slides[0].Title != starterQuestion["sv"] || len(p.Code) != 6 {
		t.Fatalf("%d %+v", r.code, p)
	}
	if o := p.Slides[0].Options; len(o) != 3 || o[0].Label != "Alternativ 1" || o[2].Label != "Alternativ 3" {
		t.Fatalf("starter options: %+v", o)
	}
	r = c.do("POST", "/api/v1/presentations", map[string]string{"title": "X", "language": "xx"})
	r.json(t, &p)
	if r.code != 400 {
		t.Fatalf("unsupported language: %d", r.code)
	}
	r = c.do("POST", "/api/v1/presentations", map[string]string{"title": "From tpl", "template": "tpl"})
	r.json(t, &p)
	if r.code != 201 || p.Title != "From tpl" || p.Slides[0].Type != model.WordCloud {
		t.Fatal(r.code)
	}
	if r := c.do("POST", "/api/v1/presentations", map[string]string{"template": "nope"}); r.code != 404 {
		t.Fatal(r.code)
	}
	var tpls []templateOut
	c.do("GET", "/api/v1/templates", nil).json(t, &tpls)
	if len(tpls) != 1 {
		t.Fatal(len(tpls))
	}
	// Undeclared metadata falls back to "other"; facets are derived.
	if m, f := tpls[0].Meta, tpls[0].Facets; m.Category != "other" || m.Tags == nil || f.Slides != len(tpls[0].Presentation.Slides) || f.Minutes < 1 || len(f.Types) == 0 {
		t.Fatalf("meta %+v facets %+v", m, f)
	}
	// Update with optimistic locking.
	p.Title = "Renamed"
	p.Slides = append(p.Slides, model.Slide{Type: model.Scale, Title: "Rate", Options: []model.Option{{Label: "x"}}})
	body := map[string]any{"title": p.Title, "settings": p.Settings, "slides": p.Slides, "expect_updated_at": p.UpdatedAt}
	var upd model.Presentation
	r = c.do("PUT", "/api/v1/presentations/"+p.ID, body)
	r.json(t, &upd)
	if r.code != 200 || upd.Title != "Renamed" || len(upd.Slides) != 2 || upd.Slides[1].ScaleMax != 5 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := c.do("PUT", "/api/v1/presentations/"+p.ID, body); r.code != 409 || r.errCode() != "stale" {
		t.Fatalf("stale write: %d", r.code)
	}
	body["expect_updated_at"] = 0
	body["slides"] = []model.Slide{{Type: "bogus", Title: "x"}}
	if r := c.do("PUT", "/api/v1/presentations/"+p.ID, body); r.code != 400 || !strings.Contains(string(r.body), `"field":"slides[0].type"`) {
		t.Fatalf("validation: %d %s", r.code, r.body)
	}
	body["slides"] = nil
	if r := c.do("PUT", "/api/v1/presentations/"+p.ID, body); r.code != 200 {
		t.Fatal(r.code)
	}
	var list []presSummary
	c.do("GET", "/api/v1/presentations", nil).json(t, &list)
	if len(list) != 2 {
		t.Fatal(len(list))
	}
	r = c.do("POST", "/api/v1/presentations/"+p.ID+"/duplicate", nil)
	var dup model.Presentation
	r.json(t, &dup)
	if r.code != 201 || dup.Title != "Copy of Renamed" || dup.Code == p.Code {
		t.Fatal(r.code)
	}
	if r := c.do("DELETE", "/api/v1/presentations/"+dup.ID, nil); r.code != 204 {
		t.Fatal(r.code)
	}
	if r := c.do("GET", "/api/v1/presentations/"+dup.ID, nil); r.code != 404 {
		t.Fatal(r.code)
	}
	for _, id := range []string{"..%2F..", "x y", strings.Repeat("a", 40)} {
		if r := c.do("GET", "/api/v1/presentations/"+id, nil); r.code != 404 {
			t.Errorf("%q: %d", id, r.code)
		}
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{TargetID: p.ID})
	if len(evs) < 2 {
		t.Fatal("presentation changes not audited")
	}
}

func TestPresentations_LiveUpdateWhilePresenting(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	p.Slides[0].Title = "Edited live"
	e.admin.do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": p.Title, "settings": p.Settings, "slides": p.Slides})
	var st live.ParticipantFrame
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if st.Slide.Title != "Edited live" {
		t.Fatal("edit not visible to participants")
	}
}

func TestImportExport_RoundTrip(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	yamlDoc := "title: YAML deck\nsettings:\n  theme: dark\nslides:\n  - type: word_cloud\n    title: Hello\n"
	r := c.raw("POST", "/api/v1/presentations/import", strings.NewReader(yamlDoc), map[string]string{"Content-Type": "application/yaml"})
	var p model.Presentation
	r.json(t, &p)
	if r.code != 201 || p.Settings.Theme != "dark" || p.Slides[0].MaxEntries != 3 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// A built-in template's file, with its template block, imports as is.
	tplDoc := "# A template\ntemplate:\n  category: quiz\n  tags: [a]\ntitle: From a template file\nslides:\n  - type: word_cloud\n    title: Hi\n"
	if r := c.raw("POST", "/api/v1/presentations/import", strings.NewReader(tplDoc), map[string]string{"Content-Type": "application/yaml"}); r.code != 201 {
		t.Fatalf("template file: %d %s", r.code, r.body)
	}
	for _, bad := range []string{"title: x\nunknown: 1\n", "title: [", "{\"title\": 1}", "{\"title\":\"x\",\"zzz\":1}", "title: \"\"\n", "{\"title\":\"x\",\"template\":{}}"} {
		r := c.raw("POST", "/api/v1/presentations/import", strings.NewReader(bad), nil)
		if r.code != 400 {
			t.Errorf("import %q: %d", bad, r.code)
		}
	}
	big := strings.Repeat("a", MaxDocumentBytes+10)
	if r := c.raw("POST", "/api/v1/presentations/import", strings.NewReader(big), nil); r.code != 413 {
		t.Fatalf("oversized import: %d", r.code)
	}
	r = c.do("GET", "/api/v1/presentations/"+p.ID+"/document", nil)
	if r.code != 200 || !strings.Contains(r.header.Get("Content-Disposition"), "yaml-deck.yaml") || !strings.Contains(string(r.body), "word_cloud") {
		t.Fatalf("%d %s", r.code, r.header.Get("Content-Disposition"))
	}
	// The exported YAML imports again.
	r2 := c.raw("POST", "/api/v1/presentations/import", bytes.NewReader(r.body), map[string]string{"Content-Type": "application/yaml"})
	if r2.code != 201 {
		t.Fatalf("re-import: %d %s", r2.code, r2.body)
	}
	r = c.do("GET", "/api/v1/presentations/"+p.ID+"/document?format=json", nil)
	if !strings.Contains(r.header.Get("Content-Disposition"), ".json") {
		t.Fatal("json export")
	}
}

func TestSafeFilename_Edge(t *testing.T) {
	cases := map[string]string{
		"Hello World":                 "hello-world",
		"Åsa & Örjan — Ærø":           "asa-orjan-aro",
		"../../etc/passwd":            "etc-passwd",
		"\"; rm -rf /":                "rm-rf",
		"":                            "presentation",
		"!!!":                         "presentation",
		strings.Repeat("abcdef ", 30): strings.TrimRight(strings.Repeat("abcdef-", 9)[:60], "-"),
	}
	for in, want := range cases {
		if got := safeFilename(in); got != want {
			t.Errorf("safeFilename(%q)=%q want %q", in, got, want)
		}
	}
}

func TestRBAC_Security(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@example.com", auth.RolePresenter)
	other := e.user("other@example.com", auth.RolePresenter)
	analyst := e.user("analyst@example.com", auth.RoleAnalyst)
	p := pres.createPres(quizDeck())
	// Other presenters cannot see or touch it (404, not 403: no existence leak).
	for _, req := range []struct{ m, path string }{
		{"GET", "/api/v1/presentations/" + p.ID}, {"PUT", "/api/v1/presentations/" + p.ID}, {"DELETE", "/api/v1/presentations/" + p.ID},
		{"POST", "/api/v1/presentations/" + p.ID + "/live"}, {"GET", "/api/v1/presentations/" + p.ID + "/results"},
		{"GET", "/api/v1/presentations/" + p.ID + "/live/stream"},
	} {
		if r := other.do(req.m, req.path, map[string]string{}); r.code != 404 {
			t.Errorf("other %s %s: %d", req.m, req.path, r.code)
		}
	}
	// Analysts read and export but never write or present.
	if r := analyst.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := analyst.do("POST", "/api/v1/presentations/"+p.ID+"/live", live.Control{Action: "start"}); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := analyst.do("POST", "/api/v1/presentations", map[string]string{"title": "x"}); r.code != 403 {
		t.Fatal(r.code)
	}
	var list []presSummary
	analyst.do("GET", "/api/v1/presentations?scope=all", nil).json(t, &list)
	if len(list) != 1 {
		t.Fatal("analyst scope=all")
	}
	pres.do("GET", "/api/v1/presentations?scope=all", nil).json(t, &list)
	if len(list) != 1 {
		t.Fatal("presenter scope=all must only list own")
	}
	other.do("GET", "/api/v1/presentations?scope=all", nil).json(t, &list)
	if len(list) != 0 {
		t.Fatal("presenter sees others' presentations")
	}
	// Admin-only endpoints.
	for _, path := range []string{"/api/v1/admin/users", "/api/v1/admin/audit", "/api/v1/admin/overview"} {
		if r := pres.do("GET", path, nil); r.code != 403 {
			t.Errorf("%s: %d", path, r.code)
		}
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "access.denied"})
	if len(evs) == 0 {
		t.Fatal("denials not audited")
	}
	// Admin can do everything.
	if r := e.admin.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatal(r.code)
	}
}

func TestLiveControl_API(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	if r := e.admin.control(p.ID, live.Control{Action: "teleport"}); r.code != 400 || r.errCode() != "bad_action" {
		t.Fatal(r.code)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/live", `{"action":"next","bogus":true}`); r.code != 400 {
		t.Fatal(r.code)
	}
	var snap live.PresenterFrame
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Code != p.Code || snap.Slide.ID != "mc" {
		t.Fatal(snap.Slide)
	}
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "reset"})
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "live.reset"})
	if len(evs) != 1 {
		t.Fatal("reset not audited")
	}
}

func TestResults_ExportAndErase(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	for i := 0; i < 3; i++ {
		e.join(p.Code).respond("mc", model.Answer{Choices: []string{"a"}})
	}
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 2})
	a := e.join(p.Code)
	a.respond("ot", model.Answer{Text: "=HYPERLINK(\"http://evil\")"})
	a.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]any{"text": "@SUM(1)"})

	var res map[string]json.RawMessage
	r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil)
	r.json(t, &res)
	if r.code != 200 || !strings.Contains(string(res["slides"]), `"count":3`) {
		t.Fatalf("%d %s", r.code, res["slides"])
	}
	r = e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/csv", nil)
	csv := string(r.body)
	if r.code != 200 || !strings.HasPrefix(csv, "\xef\xbb\xbf") || !strings.Contains(r.header.Get("Content-Disposition"), ".csv") {
		t.Fatal(r.code)
	}
	for _, injected := range []string{"'=cmd", "'=HYPERLINK", "'@SUM"} {
		if !strings.Contains(csv, injected) {
			t.Errorf("formula not neutralised: %s", injected)
		}
	}
	if strings.Contains(csv, a.id) {
		t.Fatal("raw participant id exported")
	}
	r = e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/xlsx", nil)
	zr, err := zip.NewReader(bytes.NewReader(r.body), int64(len(r.body)))
	if err != nil || len(zr.File) < 5 {
		t.Fatalf("xlsx: %v", err)
	}
	if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/doc", nil); r.code != 404 {
		t.Fatal(r.code)
	}
	var recap map[string]json.RawMessage
	r = e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/recap", nil)
	r.json(t, &recap)
	if r.code != 200 || !strings.Contains(string(recap["presentation"]), "Recap") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+p.ID+"/results", nil); r.code != 204 {
		t.Fatal(r.code)
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &res)
	if strings.Contains(string(res["slides"]), `"count":3`) {
		t.Fatal("results not erased")
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{TargetID: p.ID})
	actions := map[string]bool{}
	for _, ev := range evs {
		actions[ev.Action] = true
	}
	for _, a := range []string{"results.export", "results.erase", "live.start"} {
		if !actions[a] {
			t.Errorf("%s not audited", a)
		}
	}
}

func makePPTX(t *testing.T, slides ...string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, s := range slides {
		w, _ := zw.Create(fmt.Sprintf("ppt/slides/slide%d.xml", i+1))
		w.Write([]byte(s))
	}
	zw.Close()
	return buf.Bytes()
}

const slideXML = `<?xml version="1.0"?><p:sld xmlns:p="p" xmlns:a="a"><p:cSld><p:spTree>
<p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:r><a:t>Our priorities</a:t></a:r></a:p></p:txBody></p:sp>
<p:sp><p:txBody><a:p><a:r><a:t>Speed</a:t></a:r></a:p><a:p><a:r><a:t>Quality</a:t></a:r></a:p><a:p><a:r><a:t>Cost</a:t></a:r></a:p></p:txBody></p:sp>
</p:spTree></p:cSld></p:sld>`

func TestConvert_API(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	var out struct {
		Source       []json.RawMessage  `json:"source"`
		Presentation model.Presentation `json:"presentation"`
	}
	r := c.raw("POST", "/api/v1/convert/slides?language=sv&include_content=1", bytes.NewReader(makePPTX(t, slideXML)), nil)
	r.json(t, &out)
	if r.code != 200 || len(out.Source) != 1 || len(out.Presentation.Slides) < 3 || out.Presentation.Settings.Language != "sv" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	r = c.raw("POST", "/api/v1/convert/slides?language=zz&qa=0&rating=0", strings.NewReader("# Lunch?\n- Pizza\n- Sushi\n"), nil)
	r.json(t, &out)
	if r.code != 200 || out.Presentation.Slides[0].Type != model.MultipleChoice {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := c.raw("POST", "/api/v1/convert/slides", strings.NewReader("   \n\n"), nil); r.code != 422 {
		t.Fatal(r.code)
	}
	if r := c.raw("POST", "/api/v1/convert/slides", bytes.NewReader([]byte("PK\x03\x04garbage")), nil); r.code != 422 {
		t.Fatal(r.code)
	}
	var tr map[string]json.RawMessage
	r = c.do("POST", "/api/v1/convert/transcript", map[string]string{"text": "Anna: we need better onboarding\nBo: onboarding docs are outdated\n[00:12] Anna: and onboarding buddies", "language": "en"})
	r.json(t, &tr)
	if r.code != 200 || !strings.Contains(string(tr["themes"]), "onboarding") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := c.do("POST", "/api/v1/convert/transcript", map[string]string{"text": " \n ", "language": "fi"}); r.code != 422 {
		t.Fatal(r.code)
	}
}

func pngBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func TestMedia_UploadValidation_Security(t *testing.T) {
	e := newEnv(t)
	pres := e.user("m@example.com", auth.RolePresenter)
	r := pres.raw("POST", "/api/v1/media", bytes.NewReader(pngBytes(4, 4)), nil)
	var m map[string]any
	r.json(t, &m)
	if r.code != 201 || m["mime"] != "image/png" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	url := m["url"].(string)
	got := e.client().do("GET", url, nil)
	if got.code != 200 || got.header.Get("Content-Type") != "image/png" || !strings.Contains(got.header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal(got.header)
	}
	rejects := map[string][]byte{
		"svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"html": []byte("<html><script>alert(1)</script>"),
		"exe":  []byte("MZ\x90\x00"),
		"fake": append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 20)...),
		"huge": pngHeader(20000, 20000),
	}
	for name, b := range rejects {
		if r := pres.raw("POST", "/api/v1/media", bytes.NewReader(b), nil); r.code != 415 {
			t.Errorf("%s accepted: %d", name, r.code)
		}
	}
	if r := pres.raw("POST", "/api/v1/media", bytes.NewReader(webpX(640, 480)), nil); r.code != 201 {
		t.Fatalf("webp: %d %s", r.code, r.body)
	}
	for name, b := range map[string][]byte{
		"webp huge":    webpX(16000, 16000),
		"webp garbage": append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), make([]byte, 16)...),
		"webp short":   []byte("RIFF\x00\x00\x00\x00WEBP"),
		"webp unknown": append([]byte("RIFF\x00\x00\x00\x00WEBPZZZZ"), make([]byte, 20)...),
	} {
		if r := pres.raw("POST", "/api/v1/media", bytes.NewReader(b), nil); r.code != 415 {
			t.Errorf("%s accepted: %d", name, r.code)
		}
	}
	e.cfg.Media.MaxBytes = 1024
	if r := pres.raw("POST", "/api/v1/media", bytes.NewReader(append(pngBytes(2, 2), make([]byte, 4096)...)), nil); r.code != 413 {
		t.Fatalf("oversized upload: %d", r.code)
	}
	var list []store.Media
	pres.do("GET", "/api/v1/media", nil).json(t, &list)
	if len(list) != 2 {
		t.Fatal(len(list))
	}
	e.admin.do("GET", "/api/v1/media?scope=all", nil).json(t, &list)
	if len(list) != 2 {
		t.Fatal("admin scope=all")
	}
	other := e.user("o@example.com", auth.RolePresenter)
	id := strings.TrimPrefix(url, "/media/")
	if r := other.do("DELETE", "/api/v1/media/"+id, nil); r.code != 404 {
		t.Fatal("deleted someone else's image")
	}
	if r := pres.do("DELETE", "/api/v1/media/"+id, nil); r.code != 204 {
		t.Fatal(r.code)
	}
	if r := pres.do("DELETE", "/api/v1/media/"+id, nil); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := e.client().do("GET", "/media/"+id, nil); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := e.client().do("GET", "/media/bad%20id", nil); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := e.user("an@example.com", auth.RoleAnalyst).raw("POST", "/api/v1/media", bytes.NewReader(pngBytes(1, 1)), nil); r.code != 403 {
		t.Fatal("analyst upload")
	}
}

// webpX builds a minimal extended-format WebP header.
func webpX(w, h int) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x00\x00\x00\x00")
	put24 := func(v int) { b = append(b, byte(v), byte(v>>8), byte(v>>16)) }
	put24(w - 1)
	put24(h - 1)
	return b
}

func TestWebPSize_Boundary(t *testing.T) {
	vp8 := make([]byte, 30)
	copy(vp8, "RIFF\x00\x00\x00\x00WEBPVP8 ")
	vp8[23], vp8[24], vp8[25] = 0x9d, 0x01, 0x2a
	vp8[26], vp8[27], vp8[28], vp8[29] = 0x80, 0x02, 0xe0, 0x01 // 640x480
	if w, h, ok := webpSize(vp8); !ok || w != 640 || h != 480 {
		t.Fatal(w, h, ok)
	}
	vp8l := make([]byte, 30)
	copy(vp8l, "RIFF\x00\x00\x00\x00WEBPVP8L")
	vp8l[20] = 0x2f
	v := (100 - 1) | (50-1)<<14
	vp8l[21], vp8l[22], vp8l[23], vp8l[24] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	if w, h, ok := webpSize(vp8l); !ok || w != 100 || h != 50 {
		t.Fatal(w, h, ok)
	}
	vp8l[20] = 0
	if _, _, ok := webpSize(vp8l); ok {
		t.Fatal("bad VP8L signature accepted")
	}
	if w, h, ok := webpSize(webpX(1, 1)); !ok || w != 1 || h != 1 {
		t.Fatal(w, h)
	}
}

// pngHeader returns a PNG signature + IHDR claiming the given size.
func pngHeader(w, h int) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1)))
	b := buf.Bytes()
	// IHDR width/height live at offsets 16 and 20.
	put := func(off, v int) { b[off], b[off+1], b[off+2], b[off+3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v) }
	put(16, w)
	put(20, h)
	return b
}

func TestAdminUsers(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	var u store.User
	r := c.do("POST", "/api/v1/admin/users", userInput{Email: "New@Example.com", Name: "New", Role: "presenter", Password: "a sturdy passphrase"})
	r.json(t, &u)
	if r.code != 201 || u.Email != "new@example.com" || strings.Contains(string(r.body), "password_hash") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	bad := []userInput{
		{Email: "not-an-email", Role: "presenter"}, {Email: "a@b", Role: "root"}, {Email: "x@y.z", Role: "presenter", Password: "short"},
		{Email: "new@example.com", Role: "presenter"}, {Email: "a b@c.d", Role: "presenter"}, {Email: "@x", Role: "presenter"}, {Email: "a@b@c", Role: "presenter"},
	}
	for _, in := range bad {
		if r := c.do("POST", "/api/v1/admin/users", in); r.code < 400 {
			t.Errorf("accepted %+v", in)
		}
	}
	// Disable logs the user out.
	nu := e.client()
	nu.do("POST", "/api/v1/auth/login", map[string]string{"email": "new@example.com", "password": "a sturdy passphrase"})
	if r := c.do("PUT", "/api/v1/admin/users/"+u.ID, userInput{Role: "analyst", Disabled: true, Name: "Renamed"}); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := nu.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatal("disabled user still logged in")
	}
	if r := c.do("PUT", "/api/v1/admin/users/"+u.ID, userInput{Role: "wizard"}); r.code != 400 {
		t.Fatal(r.code)
	}
	if r := c.do("PUT", "/api/v1/admin/users/"+u.ID, userInput{Password: "x"}); r.code != 400 {
		t.Fatal(r.code)
	}
	if r := c.do("PUT", "/api/v1/admin/users/"+u.ID, userInput{Password: "a fresh new passphrase"}); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := c.do("PUT", "/api/v1/admin/users/missing", userInput{}); r.code != 404 {
		t.Fatal(r.code)
	}
	// Self-protection and last-admin protection.
	me, _ := e.st.GetUserByEmail(context.Background(), "admin@example.com")
	if r := c.do("PUT", "/api/v1/admin/users/"+me.ID, userInput{Role: "presenter"}); r.code != 409 {
		t.Fatal("self demotion")
	}
	if r := c.do("DELETE", "/api/v1/admin/users/"+me.ID, nil); r.code != 409 {
		t.Fatal("self deletion")
	}
	second := e.user("admin2@example.com", auth.RoleAdmin)
	s2, _ := e.st.GetUserByEmail(context.Background(), "admin2@example.com")
	if r := second.do("PUT", "/api/v1/admin/users/"+me.ID, userInput{Role: "presenter"}); r.code != 200 {
		t.Fatalf("demoting one of two admins: %d", r.code)
	}
	if r := second.do("DELETE", "/api/v1/admin/users/"+s2.ID, nil); r.code != 409 {
		t.Fatal("deleting self")
	}
	if r := c.do("PUT", "/api/v1/admin/users/"+s2.ID, userInput{Role: "presenter"}); r.code != 403 {
		t.Fatal("demoted admin kept admin rights")
	}
	// MFA reset and delete.
	if r := second.do("POST", "/api/v1/admin/users/"+u.ID+"/reset-mfa", nil); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := second.do("POST", "/api/v1/admin/users/missing/reset-mfa", nil); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := second.do("DELETE", "/api/v1/admin/users/"+u.ID, nil); r.code != 204 {
		t.Fatal(r.code)
	}
	if r := second.do("DELETE", "/api/v1/admin/users/"+u.ID, nil); r.code != 404 {
		t.Fatal(r.code)
	}
	var users []store.User
	second.do("GET", "/api/v1/admin/users", nil).json(t, &users)
	if len(users) != 2 {
		t.Fatal(len(users))
	}
	// Last admin cannot be deleted by... a third admin scenario.
	third := e.user("admin3@example.com", auth.RoleAdmin)
	if r := third.do("DELETE", "/api/v1/admin/users/"+s2.ID, nil); r.code != 204 {
		t.Fatalf("deleting one of two admins: %d", r.code)
	}
	var evs []store.AuditEvent
	third.do("GET", "/api/v1/admin/audit?action=user.delete&limit=5&before="+fmt.Sprint(time.Now().Add(time.Hour).UnixMilli()), nil).json(t, &evs)
	if len(evs) != 2 {
		t.Fatalf("audit filter: %d", len(evs))
	}
}

func TestAdmin_LastAdminProtection(t *testing.T) {
	e := newEnv(t)
	other := e.user("x@example.com", auth.RoleAdmin)
	me, _ := e.st.GetUserByEmail(context.Background(), "admin@example.com")
	// Disable the other admin so only one enabled admin remains.
	x, _ := e.st.GetUserByEmail(context.Background(), "x@example.com")
	_ = other
	x.Disabled = true
	e.st.UpdateUser(context.Background(), x)
	x.Disabled = false
	if r := e.admin.do("PUT", "/api/v1/admin/users/"+x.ID, userInput{Role: "admin"}); r.code != 200 {
		t.Fatal(r.code)
	}
	x.Disabled = true
	e.st.UpdateUser(context.Background(), x)
	// me is the last enabled admin: another admin account (disabled) cannot
	// be used, and me cannot be removed through x either.
	if r := e.admin.do("DELETE", "/api/v1/admin/users/"+x.ID, nil); r.code != 409 {
		t.Fatalf("deleting an admin while only one enabled admin remains: %d", r.code)
	}
	_ = me
}

func TestCreateUser_Direct(t *testing.T) {
	e := newEnv(t)
	u, err := CreateUser(context.Background(), e.st, 12, NewUserInput("sso-only@example.com", "", "analyst", ""))
	if err != nil || u.PasswordHash != "" {
		t.Fatal(err)
	}
	if !validEmail("a@b") || validEmail("ab") || validEmail(strings.Repeat("a", 330)+"@b") || validEmail("a@") {
		t.Fatal("validEmail")
	}
}

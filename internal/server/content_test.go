package server

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

func TestPresentations_CRUDLogical(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	var p presJSON
	must(t, c.post("/api/v1/presentations", obj{}), http.StatusCreated).decode(t, &p)
	if p.Title != "Untitled presentation" || p.ThemeID != "builtin-aurora" || len(p.Slides) != 1 || p.Slides[0].Type != "multiple_choice" {
		t.Fatalf("defaults: %+v", p)
	}
	must(t, c.put("/api/v1/presentations/"+p.ID, obj{"title": "Kickoff", "theme_id": "builtin-aurora", "settings": obj{"language": "sv", "results_visibility": "on_reveal"}}), http.StatusOK).decode(t, &p)
	if p.Title != "Kickoff" || p.Settings["language"] != "sv" {
		t.Errorf("update: %+v", p)
	}
	// Empty title on update keeps the old one; bad values are rejected.
	must(t, c.put("/api/v1/presentations/"+p.ID, obj{"title": "   "}), http.StatusOK).decode(t, &p)
	if p.Title != "Kickoff" {
		t.Errorf("blank title overwrote: %q", p.Title)
	}
	expect(t, c.put("/api/v1/presentations/"+p.ID, obj{"theme_id": "builtin-nope"}), http.StatusBadRequest, "unknown theme")
	expect(t, c.put("/api/v1/presentations/"+p.ID, obj{"settings": obj{"language": "xx"}}), http.StatusBadRequest, "bad language")
	expect(t, c.put("/api/v1/presentations/"+p.ID, obj{"settings": obj{"bogus": 1}}), http.StatusBadRequest, "unknown setting")
	expect(t, c.post("/api/v1/presentations", obj{"settings": obj{"results_visibility": "never"}}), http.StatusBadRequest, "bad visibility")
	expect(t, c.post("/api/v1/presentations", obj{"theme_id": "nope"}), http.StatusBadRequest, "create unknown theme")

	// Slides: create, position, update, duplicate, reorder, delete.
	var s2, s3 struct {
		ID       string
		Position int
	}
	must(t, c.post("/api/v1/presentations/"+p.ID+"/slides", obj{"type": "word_cloud", "config": obj{"title": "Words"}}), http.StatusCreated).decode(t, &s2)
	pos := 0
	must(t, c.post("/api/v1/presentations/"+p.ID+"/slides", obj{"type": "content", "config": obj{"title": "Intro"}, "position": pos}), http.StatusCreated).decode(t, &s3)
	if s3.Position != 0 {
		t.Errorf("inserted at %d", s3.Position)
	}
	// Out-of-range position appends.
	var s4 struct {
		ID       string
		Position int
	}
	must(t, c.post("/api/v1/presentations/"+p.ID+"/slides", obj{"type": "content", "config": obj{"title": "End"}, "position": 99}), http.StatusCreated).decode(t, &s4)
	if s4.Position != 3 {
		t.Errorf("out-of-range position -> %d", s4.Position)
	}
	expect(t, c.post("/api/v1/presentations/"+p.ID+"/slides", obj{"type": "nope"}), http.StatusBadRequest, "unknown slide type")
	expect(t, c.post("/api/v1/presentations/"+p.ID+"/slides", obj{"type": "quiz", "config": obj{"title": "No correct", "options": options("a", "b")}}), http.StatusBadRequest, "quiz without correct option")
	var up struct {
		Type   string
		Config map[string]any
	}
	must(t, c.put("/api/v1/presentations/"+p.ID+"/slides/"+s2.ID, obj{"config": obj{"title": "Ord", "max_entries": 5}}), http.StatusOK).decode(t, &up)
	if up.Type != "word_cloud" || up.Config["title"] != "Ord" {
		t.Errorf("slide update kept type? %+v", up)
	}
	must(t, c.put("/api/v1/presentations/"+p.ID+"/slides/"+s2.ID, obj{"type": "open_ended", "config": obj{"title": "Free"}}), http.StatusOK).decode(t, &up)
	if up.Type != "open_ended" {
		t.Errorf("type change: %+v", up)
	}
	expect(t, c.put("/api/v1/presentations/"+p.ID+"/slides/"+s2.ID, obj{"config": obj{"max_entries": 99}}), http.StatusBadRequest, "invalid slide update")
	expect(t, c.put("/api/v1/presentations/"+p.ID+"/slides/nope", obj{}), http.StatusNotFound, "unknown slide")
	must(t, c.post("/api/v1/presentations/"+p.ID+"/slides/"+s2.ID+"/duplicate", nil), http.StatusCreated)
	must(t, c.get("/api/v1/presentations/"+p.ID), http.StatusOK).decode(t, &p)
	if len(p.Slides) != 5 {
		t.Fatalf("slides: %d", len(p.Slides))
	}
	ids := p.slideIDs()
	rev := []string{ids[4], ids[3], ids[2], ids[1], ids[0]}
	must(t, c.put("/api/v1/presentations/"+p.ID+"/order", obj{"ids": rev}), http.StatusOK).decode(t, &p)
	if fmt.Sprint(p.slideIDs()) != fmt.Sprint(rev) {
		t.Errorf("reorder: %v", p.slideIDs())
	}
	for _, bad := range [][]string{rev[:4], {rev[0], rev[0], rev[1], rev[2], rev[3]}, {rev[0], rev[1], rev[2], rev[3], "nope"}, nil} {
		expect(t, c.put("/api/v1/presentations/"+p.ID+"/order", obj{"ids": bad}), http.StatusBadRequest, fmt.Sprint("bad order ", len(bad)))
	}
	must(t, c.del("/api/v1/presentations/"+p.ID+"/slides/"+rev[0]), http.StatusOK)
	expect(t, c.del("/api/v1/presentations/"+p.ID+"/slides/"+rev[0]), http.StatusNotFound, "delete slide twice")

	// Duplicate deck, YAML export, then delete (also ends running sessions).
	var dup presJSON
	must(t, c.post("/api/v1/presentations/"+p.ID+"/duplicate", nil), http.StatusCreated).decode(t, &dup)
	if dup.Title != "Kickoff (copy)" || len(dup.Slides) != 4 || dup.ID == p.ID {
		t.Errorf("duplicate: %+v", dup)
	}
	r := must(t, c.get("/api/v1/presentations/"+p.ID+"/export"), http.StatusOK)
	if !strings.HasPrefix(r.hdr.Get("Content-Type"), "application/yaml") || !strings.Contains(r.hdr.Get("Content-Disposition"), `filename="Kickoff.yaml"`) {
		t.Errorf("export headers: %v", r.hdr)
	}
	// Round trip: the exported YAML imports to an equivalent deck.
	var back presJSON
	must(t, c.post("/api/v1/presentations/import", string(r.body)), http.StatusCreated).decode(t, &back)
	if back.Title != "Kickoff" || len(back.Slides) != 4 {
		t.Errorf("YAML round trip: %+v", back)
	}
	s := c.startSession(t, p.ID)
	must(t, c.del("/api/v1/presentations/"+p.ID), http.StatusOK)
	expect(t, c.get("/api/v1/presentations/"+p.ID), http.StatusNotFound, "deleted presentation")
	expect(t, e.client().get("/api/v1/join/"+s.Code), http.StatusNotFound, "session of deleted presentation")
	var list []presJSON
	must(t, c.get("/api/v1/presentations"), http.StatusOK).decode(t, &list)
	if len(list) != 2 {
		t.Errorf("list after delete: %d", len(list))
	}
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "presentation.delete"}); len(l) != 1 {
		t.Errorf("presentation.delete audit entries: %d", len(l))
	}
	expect(t, c.post("/api/v1/presentations/"+dup.ID+"/sessions", nil), http.StatusCreated, "present duplicate")
	empty := c.importDeck(t, obj{"title": "Empty", "slides": []any{}})
	expect(t, c.post("/api/v1/presentations/"+empty.ID+"/sessions", nil), http.StatusBadRequest, "present empty deck")
	expect(t, c.get("/api/v1/slide-types"), http.StatusOK, "slide types")
}

func TestTemplatesAndGenerators(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	var ts []struct {
		Key    string `json:"key"`
		Slides int    `json:"slides"`
	}
	must(t, c.get("/api/v1/templates"), http.StatusOK).decode(t, &ts)
	if len(ts) == 0 {
		t.Fatal("no templates")
	}
	var p presJSON
	must(t, c.post("/api/v1/templates/"+ts[0].Key+"/use", nil), http.StatusCreated).decode(t, &p)
	if len(p.Slides) != ts[0].Slides {
		t.Errorf("template slides %d != %d", len(p.Slides), ts[0].Slides)
	}
	expect(t, c.post("/api/v1/templates/nope/use", nil), http.StatusNotFound, "unknown template")

	outline := "# Kubernetes basics\n- Pod: smallest deployable unit\n- Service: stable network endpoint\n- Deployment: manages replica sets\n\n# Next steps\n- Try minikube\n- Read the docs\n"
	for _, mode := range []string{"", "mixed", "quiz", "poll"} {
		r := must(t, c.post("/api/v1/generate/outline?preview=1", obj{"title": "K8s", "text": outline, "mode": mode}), http.StatusOK)
		if !strings.Contains(string(r.body), `"slides"`) {
			t.Errorf("preview %s: %s", mode, truncate(string(r.body), 200))
		}
	}
	expect(t, c.post("/api/v1/generate/outline", obj{"text": outline, "mode": "chaos"}), http.StatusBadRequest, "bad mode")
	expect(t, c.post("/api/v1/generate/outline", obj{"text": "   \n\n"}), http.StatusBadRequest, "empty outline")
	must(t, c.post("/api/v1/generate/outline", obj{"title": "K8s", "text": outline}), http.StatusCreated)

	conv := "Anna: We need to ship the beta before Friday.\nBo: Testing is behind, can we automate more?\nAnna: Decision: we freeze features on Wednesday.\n"
	must(t, c.post("/api/v1/generate/conversation", obj{"title": "Standup", "text": conv}), http.StatusCreated)
	expect(t, c.post("/api/v1/generate/conversation", obj{"text": ""}), http.StatusBadRequest, "empty conversation")

	pptx := makePPTX(t, [][]string{{"Quarterly review", "Revenue up 12%", "Churn: customers leaving per month"}, {"Roadmap", "Mobile app", "SSO"}})
	r := must(t, c.upload("/api/v1/generate/pptx", "file", "deck.pptx", pptx, map[string]string{"title": "Q3", "mode": "quiz"}), http.StatusCreated)
	var gp presJSON
	r.decode(t, &gp)
	if gp.Title != "Q3" || len(gp.Slides) == 0 {
		t.Errorf("pptx deck: %+v", gp)
	}
	must(t, c.upload("/api/v1/generate/pptx?preview=1", "file", "deck.pptx", pptx, map[string]string{"mode": "weird"}), http.StatusOK)
	expect(t, c.upload("/api/v1/generate/pptx", "file", "deck.pptx", []byte("not a zip"), nil), http.StatusBadRequest, "pptx garbage")
	expect(t, c.upload("/api/v1/generate/pptx", "other", "deck.pptx", pptx, nil), http.StatusBadRequest, "pptx wrong field")
	expect(t, c.upload("/api/v1/generate/pptx", "file", "deck.pptx", makePPTX(t, [][]string{{}}), nil), http.StatusBadRequest, "pptx without text")
	expect(t, c.post("/api/v1/generate/pptx", obj{}), http.StatusBadRequest, "pptx as JSON")
}

func makePPTX(t *testing.T, slidesText [][]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, paras := range slidesText {
		w, _ := zw.Create(fmt.Sprintf("ppt/slides/slide%d.xml", i+1))
		var sb strings.Builder
		sb.WriteString(`<?xml version="1.0"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>`)
		for _, para := range paras {
			sb.WriteString(`<p:sp><p:txBody><a:p><a:r><a:t>` + para + `</a:t></a:r></a:p></p:txBody></p:sp>`)
		}
		sb.WriteString(`</p:spTree></p:cSld></p:sld>`)
		_, _ = w.Write([]byte(sb.String()))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestThemes_CRUD(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	admin := e.admin()
	var list []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Builtin bool   `json:"builtin"`
	}
	must(t, c.get("/api/v1/themes"), http.StatusOK).decode(t, &list)
	if len(list) == 0 || !list[0].Builtin || list[0].ID != "builtin-aurora" {
		t.Fatalf("themes: %+v", list)
	}
	var th struct{ ID, Name string }
	must(t, c.post("/api/v1/themes", obj{"name": "  ", "config": obj{"primary": "#112233"}}), http.StatusCreated).decode(t, &th)
	if th.Name != "My theme" {
		t.Errorf("default theme name %q", th.Name)
	}
	var th2 struct{ ID string }
	must(t, c.post("/api/v1/themes", obj{"name": "Aardvark", "config": obj{}}), http.StatusCreated).decode(t, &th2)
	must(t, c.get("/api/v1/themes"), http.StatusOK).decode(t, &list)
	n := len(list)
	if list[n-2].Name != "Aardvark" || list[n-1].Name != "My theme" || !list[n-3].Builtin {
		t.Errorf("custom themes not sorted after builtins: %+v", list[n-3:])
	}
	for _, bad := range []obj{
		{"config": obj{"primary": "red; background:url(javascript:alert(1))"}},
		{"config": obj{"font_heading": "x'); @import url(evil"}},
		{"config": obj{"background": obj{"type": "image", "image": "http://insecure.example/bg.png"}}},
		{"config": obj{"radius": 99}},
		{"config": obj{"unknown": true}},
	} {
		expect(t, c.post("/api/v1/themes", bad), http.StatusBadRequest, fmt.Sprint("theme ", bad))
	}
	must(t, c.put("/api/v1/themes/"+th.ID, obj{"name": "Renamed", "config": obj{"accent": "#abcdef"}}), http.StatusOK)
	expect(t, c.put("/api/v1/themes/"+th.ID, obj{"config": obj{"accent": "nope"}}), http.StatusBadRequest, "invalid theme update")
	expect(t, c.put("/api/v1/themes/builtin-aurora", obj{"config": obj{}}), http.StatusForbidden, "edit builtin")
	expect(t, c.del("/api/v1/themes/builtin-aurora"), http.StatusForbidden, "delete builtin")
	expect(t, c.put("/api/v1/themes/nope", obj{"config": obj{}}), http.StatusNotFound, "unknown theme")
	// A presentation can use own theme.
	expect(t, c.post("/api/v1/presentations", obj{"theme_id": th.ID}), http.StatusCreated, "presentation with own theme")
	must(t, c.del("/api/v1/themes/"+th.ID), http.StatusOK)
	expect(t, c.del("/api/v1/themes/"+th.ID), http.StatusNotFound, "delete twice")

	// Shared themes: created by admins, visible to all, editable by admins only.
	var shared struct{ ID string }
	must(t, admin.post("/api/v1/themes", obj{"name": "Corporate", "config": obj{}, "shared": true}), http.StatusCreated).decode(t, &shared)
	if !strings.Contains(string(must(t, c.get("/api/v1/themes"), http.StatusOK).body), shared.ID) {
		t.Error("shared theme not visible to presenter")
	}
	expect(t, c.put("/api/v1/themes/"+shared.ID, obj{"config": obj{}}), http.StatusNotFound, "presenter edits shared theme")
	expect(t, c.post("/api/v1/presentations", obj{"theme_id": shared.ID}), http.StatusCreated, "presenter uses shared theme")
	must(t, admin.put("/api/v1/themes/"+shared.ID, obj{"name": "Corp", "config": obj{}}), http.StatusOK)
	must(t, admin.del("/api/v1/themes/"+shared.ID), http.StatusOK)
}

func TestAssets_UploadServeDelete(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Storage.MaxUploadBytes = 64 << 10 })
	c := e.presenter()
	png := tinyPNG()
	var a struct {
		ID, URL, MIME, Kind, Filename string
		Size                          int64
	}
	must(t, c.upload("/api/v1/assets", "file", "../../etc/Logo åäö.png", png, nil), http.StatusCreated).decode(t, &a)
	if a.MIME != "image/png" || a.Kind != "image" || a.Filename != "Logo åäö.png" || a.URL != "/api/v1/assets/"+a.ID {
		t.Errorf("asset: %+v", a)
	}
	// Served publicly (audiences need it) with a locked-down policy.
	r := must(t, e.client().get(a.URL), http.StatusOK)
	if !bytes.Equal(r.body, png) {
		t.Error("asset bytes differ")
	}
	h := r.hdr
	if h.Get("Content-Type") != "image/png" || h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("ETag") == "" || h.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("asset headers: %v", h)
	}
	expect(t, e.client().get(a.URL, withHeader("If-None-Match", h.Get("ETag"))), http.StatusNotModified, "conditional GET")
	var list []struct{ ID, URL string }
	must(t, c.get("/api/v1/assets"), http.StatusOK).decode(t, &list)
	if len(list) != 1 || list[0].URL != a.URL {
		t.Errorf("list: %+v", list)
	}
	// Fonts get CORS so themes can load them.
	var f struct{ ID, MIME string }
	must(t, c.upload("/api/v1/assets", "file", "font.woff2", append([]byte("wOF2"), make([]byte, 64)...), nil), http.StatusCreated).decode(t, &f)
	if f.MIME != "font/woff2" || e.client().get("/api/v1/assets/"+f.ID).hdr.Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("font asset: %+v", f)
	}
	for _, bad := range []string{"nope", "..%2f..%2fsecret.key", strings.Repeat("g", 24), strings.Repeat("a", 24)} {
		expect(t, e.client().get("/api/v1/assets/"+bad), http.StatusNotFound, "asset "+bad)
	}
	// File missing on disk (e.g. volume lost): 404, not 500.
	_ = os.Remove(filepath.Join(e.cfg.Storage.DataDir, "assets", f.ID))
	expect(t, e.client().get("/api/v1/assets/"+f.ID), http.StatusNotFound, "asset file missing")
	must(t, c.del("/api/v1/assets/"+f.ID), http.StatusOK)
	must(t, c.del("/api/v1/assets/"+a.ID), http.StatusOK)
	expect(t, c.del("/api/v1/assets/"+a.ID), http.StatusNotFound, "delete twice")
	expect(t, e.client().get(a.URL), http.StatusNotFound, "deleted asset")
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "asset.upload"}); len(l) != 2 {
		t.Errorf("asset.upload audit entries = %d", len(l))
	}
}

func TestSecurity_AssetUpload_RejectsDisguisedFiles(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Storage.MaxUploadBytes = 64 << 10 })
	c := e.presenter()
	cases := map[string][]byte{
		"html.png":     []byte("<!doctype html><script>alert(document.cookie)</script>"),
		"svg.png":      []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		"svg2.png":     []byte(`<svg onload=alert(1)>`),
		"polyglot.png": append([]byte("PK\x03\x04"), []byte("<html><script>alert(1)</script></html>")...),
		"pdf.png":      []byte("%PDF-1.7\n<</JS (app.alert(1))>>"),
		"empty.png":    {},
		"bom-html.png": []byte("\xEF\xBB\xBF<html>"),
		"exe.png":      []byte("MZ\x90\x00"),
	}
	for name, data := range cases {
		body, ct := multipartBody("file", name, data, nil)
		r := c.do("POST", "/api/v1/assets", body, withHeader("Content-Type", ct))
		if r.code != http.StatusUnsupportedMediaType {
			t.Errorf("%s: want 415, got %s", name, r)
		}
	}
	// A type the operator did not allow is refused even if detected.
	e2 := newEnv(t, func(c *config.Config) { c.Storage.AllowedTypes = []string{"image/png"} })
	gif := []byte("GIF89a\x01\x00\x01\x00")
	expect(t, e2.presenter().upload("/api/v1/assets", "file", "a.gif", gif, nil), http.StatusUnsupportedMediaType, "gif not allowed")

	// A real image/HTML polyglot is accepted as an image but can never execute:
	// it is served with the sniffed type, nosniff and a sandbox CSP.
	var a struct{ ID, MIME string }
	must(t, c.upload("/api/v1/assets", "file", "x.html", append([]byte("GIF89a"), []byte("<html><script>alert(1)</script>")...), nil), http.StatusCreated).decode(t, &a)
	r := must(t, e.client().get("/api/v1/assets/"+a.ID), http.StatusOK)
	if a.MIME != "image/gif" || r.hdr.Get("Content-Type") != "image/gif" || !strings.Contains(r.hdr.Get("Content-Security-Policy"), "sandbox") ||
		r.hdr.Get("Content-Disposition") != "inline" {
		t.Errorf("polyglot served as %q / %v", a.MIME, r.hdr)
	}
}

func TestBoundaryValue_UploadSizeLimit(t *testing.T) {
	t.Parallel()
	const max = 32 << 10
	e := newEnv(t, func(c *config.Config) { c.Storage.MaxUploadBytes = max })
	c := e.presenter()
	png := tinyPNG()
	exact := append(append([]byte{}, png...), make([]byte, max-len(png))...)
	expect(t, c.upload("/api/v1/assets", "file", "exact.png", exact, nil), http.StatusCreated, "upload at limit")
	expect(t, c.upload("/api/v1/assets", "file", "over.png", append(exact, 0), nil), http.StatusRequestEntityTooLarge, "upload limit+1")
	huge := append(append([]byte{}, png...), make([]byte, max+128<<10)...)
	expect(t, c.upload("/api/v1/assets", "file", "huge.png", huge, nil), http.StatusRequestEntityTooLarge, "upload far over limit")
	expect(t, c.upload("/api/v1/assets", "", "", nil, map[string]string{"x": "y"}), http.StatusBadRequest, "upload without file")
	expect(t, c.post("/api/v1/assets", obj{}), http.StatusBadRequest, "upload as JSON")
	// PPTX generator is limited to 4x the upload size.
	big := append([]byte("PK"), make([]byte, 4*max+64<<10)...)
	expect(t, c.upload("/api/v1/generate/pptx", "file", "big.pptx", big, nil), http.StatusRequestEntityTooLarge, "pptx over limit")
}

func TestBoundaryValue_SlideLimit300(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	mk := func(n int) []any {
		s := make([]any, n)
		for i := range s {
			s[i] = obj{"type": "content", "title": fmt.Sprint("S", i)}
		}
		return s
	}
	r := c.post("/api/v1/presentations/import", obj{"title": "Too many", "slides": mk(301)})
	expect(t, r, http.StatusBadRequest, "import 301 slides")
	p := c.importDeck(t, obj{"title": "Max", "slides": mk(300)})
	if len(p.Slides) != 300 {
		t.Fatalf("imported %d", len(p.Slides))
	}
	expect(t, c.post("/api/v1/presentations/"+p.ID+"/slides", obj{"type": "content", "config": obj{}}), http.StatusBadRequest, "301st slide")
	expect(t, c.post("/api/v1/presentations/"+p.ID+"/slides/"+p.Slides[0].ID+"/duplicate", nil), http.StatusBadRequest, "duplicate 301st slide")
	must(t, c.del("/api/v1/presentations/"+p.ID+"/slides/"+p.Slides[0].ID), http.StatusOK)
	expect(t, c.post("/api/v1/presentations/"+p.ID+"/slides", obj{"type": "content", "config": obj{}}), http.StatusCreated, "300th slide again")
}

func TestImport_MalformedDecks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	for name, body := range map[string]string{
		"empty":         "",
		"scalar":        "42",
		"list":          "- a\n- b",
		"no slides":     "title: x",
		"slides scalar": "slides: 3",
		"slide scalar":  "slides: [3]",
		"bad type":      `{"slides":[{"type":"bogus"}]}`,
		"bad settings":  `{"settings":{"language":"klingon"},"slides":[]}`,
		"yaml bomb-ish": "a: &a [x,x,x,x,x,x,x,x,x]\nb: &b [*a,*a,*a,*a,*a,*a,*a,*a,*a]\nc: &c [*b,*b,*b,*b,*b,*b,*b,*b,*b]\nd: &d [*c,*c,*c,*c,*c,*c,*c,*c,*c]\nslides: [*d]",
		"invalid utf8":  "title: \xff\xfe\nslides: []",
		"tabs":          "title:\tx\n\tslides: []",
	} {
		r := c.post("/api/v1/presentations/import", body)
		if r.code != http.StatusBadRequest {
			t.Errorf("import %s: want 400, got %s", name, r)
		}
	}
	big := strings.Repeat("#", 2<<20+1)
	expect(t, c.post("/api/v1/presentations/import", big), http.StatusRequestEntityTooLarge, "import over 2 MiB")
	// Unknown/custom theme falls back to the default; builtin keys map to builtin IDs.
	p := c.importDeck(t, obj{"title": "T", "theme": "midnight", "slides": []any{}})
	q := c.importDeck(t, obj{"title": "T", "theme": "nope", "slides": []any{}})
	if q.ThemeID != "builtin-aurora" || !strings.HasPrefix(p.ThemeID, "builtin-") {
		t.Errorf("import themes: %q %q", p.ThemeID, q.ThemeID)
	}
	var th struct{ ID string }
	must(t, c.post("/api/v1/themes", obj{"name": "Mine", "config": obj{}}), http.StatusCreated).decode(t, &th)
	if own := c.importDeck(t, obj{"title": "T", "theme": th.ID, "slides": []any{}}); own.ThemeID != th.ID {
		t.Errorf("import with own theme: %q", own.ThemeID)
	}
}

func TestSizeResource_APIRateLimitPerUser(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Limits.APIPerMinute = 10 }) // burst 25
	c := e.presenter()
	saw := false
	for i := 0; i < 40; i++ {
		if r := c.get("/api/v1/slide-types"); r.code == http.StatusTooManyRequests {
			saw = true
			break
		}
	}
	if !saw {
		t.Error("API never rate limited")
	}
	// Limits are per user: another account is unaffected.
	expect(t, e.presenter().get("/api/v1/slide-types"), http.StatusOK, "other user")
}

func TestResilience_AssetStorageUnavailable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	// Something occupies the assets directory path (misconfigured volume).
	if err := os.WriteFile(filepath.Join(e.cfg.Storage.DataDir, "assets"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	expect500(t, c.upload("/api/v1/assets", "file", "a.png", tinyPNG(), nil), "upload without storage")
}

func TestImportDeck_CLIEntryPoint(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.user("presenter")
	p, err := e.srv.ImportDeck(context.Background(), u.ID, &slides.Deck{Title: "CLI", Theme: "aurora",
		Slides: []slides.DeckSlide{{Type: "content", Config: []byte(`{"title":"Hi"}`)}}})
	if err != nil || p.ThemeID != "builtin-aurora" {
		t.Fatalf("ImportDeck: %+v %v", p, err)
	}
	var got presJSON
	must(t, e.as(u).get("/api/v1/presentations/"+p.ID), http.StatusOK).decode(t, &got)
	if len(got.Slides) != 1 || got.Title != "CLI" {
		t.Errorf("imported: %+v", got)
	}
}

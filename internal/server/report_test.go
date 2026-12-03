package server

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func TestResults_ReportExports(t *testing.T) {
	e := newEnv(t)
	d := quizDeck()
	d.Settings.Logo = "/static/logo.png" // not loaded: only uploaded media is embedded
	p := e.admin.createPres(d)
	e.admin.control(p.ID, live.Control{Action: "start"})
	parts := make([]*participant, 3)
	for i := range parts {
		parts[i] = e.join(p.Code)
		parts[i].do("POST", "/api/v1/live/"+p.Code+"/nickname", map[string]string{"nickname": "Real Person"})
		parts[i].respond("mc", model.Answer{Choices: []string{"a"}})
	}
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 1})
	e.admin.control(p.ID, live.Control{Action: "merge_words", Status: "on"})
	parts[0].respond("wc", model.Answer{Words: []string{"Climate"}})
	parts[1].respond("wc", model.Answer{Words: []string{"climates"}})
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 2})
	parts[2].respond("ot", model.Answer{Text: "[click](https://evil.example) <script>x</script> åäö"})
	parts[0].do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]any{"text": "Why <b>this</b>?"})

	base := "/api/v1/presentations/" + p.ID + "/results/export/"
	r := e.admin.do("GET", base+"md", nil)
	md := string(r.body)
	if r.code != 200 || r.header.Get("Content-Type") != "text/markdown; charset=utf-8" || !strings.Contains(r.header.Get("Content-Disposition"), "-results-") ||
		!strings.HasSuffix(r.header.Get("Content-Disposition"), `.md"`) || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", r.code, r.header)
	}
	for _, want := range []string{"# Deck åäö", "| climate | 2 |", "\\[click\\](https\\[:\\]//evil.example) \\<script\\>", "Why \\<b\\>this\\</b\\>?"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	for _, bad := range []string{parts[0].id, parts[0].token, "Real Person"} {
		if strings.Contains(md, bad) {
			t.Fatalf("markdown leaks %q", bad)
		}
	}

	r = e.admin.do("GET", base+"pdf", nil)
	if r.code != 200 || r.header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(r.body, []byte("%PDF-1.4")) || bytes.Contains(r.body, []byte("/Subtype /Image")) {
		t.Fatalf("pdf %d %v", r.code, r.header)
	}
	r = e.admin.do("GET", base+"pptx", nil)
	if r.code != 200 || !strings.Contains(r.header.Get("Content-Type"), "presentationml") {
		t.Fatalf("pptx %d", r.code)
	}
	zr, err := zip.NewReader(bytes.NewReader(r.body), int64(len(r.body)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "ppt/media/") {
			t.Fatal("remote/static logo embedded")
		}
	}

	// An uploaded logo is embedded.
	up := e.admin.raw("POST", "/api/v1/media", bytes.NewReader(pngBytes(8, 4)), nil)
	var m map[string]any
	up.json(t, &m)
	p.Settings.Logo = m["url"].(string)
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, p); r.code != 200 {
		t.Fatalf("update: %d %s", r.code, r.body)
	} else {
		r.json(t, p) // the next save is based on the new revision
	}
	if r := e.admin.do("GET", base+"pdf", nil); !bytes.Contains(r.body, []byte("/Subtype /Image")) {
		t.Fatal("logo not in pdf")
	}
	r = e.admin.do("GET", base+"pptx", nil)
	zr, _ = zip.NewReader(bytes.NewReader(r.body), int64(len(r.body)))
	found := false
	for _, f := range zr.File {
		found = found || f.Name == "ppt/media/logo.png"
	}
	if !found {
		t.Fatal("logo not in pptx")
	}
	// A logo pointing at a missing image is ignored.
	p.Settings.Logo = "/media/doesnotexist"
	e.admin.do("PUT", "/api/v1/presentations/"+p.ID, p)
	if r := e.admin.do("GET", base+"pdf", nil); r.code != 200 || bytes.Contains(r.body, []byte("/Subtype /Image")) {
		t.Fatal("missing logo")
	}
}

func TestResults_ReportExports_Security(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	other := e.user("other@example.com", auth.RolePresenter)
	anon := e.client()
	for _, f := range []string{"pdf", "pptx", "md"} {
		path := "/api/v1/presentations/" + p.ID + "/results/export/" + f
		if r := other.do("GET", path, nil); r.code != 404 && r.code != 403 {
			t.Errorf("%s by non-owner: %d", f, r.code)
		}
		if r := anon.do("GET", path, nil); r.code != 401 {
			t.Errorf("%s anonymous: %d", f, r.code)
		}
	}
	for _, bad := range []string{"PDF", "md5", "pdf%00", "..%2fcsv", "html"} {
		if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/"+bad, nil); r.code != 404 {
			t.Errorf("format %q: %d", bad, r.code)
		}
	}
	if r := e.admin.do("GET", "/api/v1/presentations/nope/results/export/pdf", nil); r.code != 404 {
		t.Errorf("missing presentation: %d", r.code)
	}
}

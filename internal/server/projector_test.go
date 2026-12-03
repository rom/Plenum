package server

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func TestProjector_ToggleAndScale(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	if p.Settings.ProjectorMode || p.Settings.ProjectorScale != 100 {
		t.Fatalf("defaults: %+v", p.Settings)
	}
	path := "/api/v1/presentations/" + p.ID + "/projector"
	r := e.admin.do("POST", path, map[string]any{"enabled": true, "scale": 140})
	if r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	var f live.PresenterFrame
	r.json(t, &f)
	if !f.Settings.ProjectorMode || f.Settings.ProjectorScale != 140 {
		t.Fatalf("frame settings: %+v", f.Settings)
	}
	// Persisted in the presentation settings.
	var got model.Presentation
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &got)
	if !got.Settings.ProjectorMode || got.Settings.ProjectorScale != 140 {
		t.Fatalf("not persisted: %+v", got.Settings)
	}
	// Omitted fields keep their value.
	e.admin.do("POST", path, map[string]any{"enabled": false}).json(t, &f)
	if f.Settings.ProjectorMode || f.Settings.ProjectorScale != 140 {
		t.Fatalf("partial update: %+v", f.Settings)
	}
	e.admin.do("POST", path, map[string]any{"scale": 80}).json(t, &f)
	if f.Settings.ProjectorScale != 80 {
		t.Fatalf("boundary 80: %+v", f.Settings)
	}
	if r := e.admin.do("POST", path, map[string]any{"scale": 160}); r.code != 200 {
		t.Fatalf("boundary 160: %d", r.code)
	}
	// Participants never see projector settings.
	pt := e.join(p.Code)
	if r := pt.do("GET", "/api/v1/live/"+p.Code+"/state", nil); strings.Contains(string(r.body), "projector") {
		t.Fatalf("leaked to participants: %s", r.body)
	}
	if !strings.Contains(e.logText(), "live.projector") {
		t.Fatal("not audited")
	}
}

func TestProjector_Validation(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	path := "/api/v1/presentations/" + p.ID + "/projector"
	for _, body := range []any{
		map[string]any{"scale": 79}, map[string]any{"scale": 161}, map[string]any{"scale": -100}, map[string]any{"scale": 0},
		map[string]any{}, map[string]any{"scale": "big"}, map[string]any{"enabled": "yes"}, map[string]any{"enabled": true, "x": 1},
		"not json", `{"enabled":true}{"enabled":false}`, `{"scale":1e999}`, `{"scale":120.5}`,
		strings.Repeat(" ", 2000) + `{"enabled":true}`,
	} {
		if r := e.admin.do("POST", path, body); r.code != 400 && r.code != 413 {
			t.Errorf("%v: %d %s", body, r.code, r.body)
		}
	}
	// The settings validator rejects out of range values in documents too.
	doc := quizDeck()
	doc.Settings.ProjectorScale = 400
	if r := e.admin.do("POST", "/api/v1/presentations/import", doc); r.code != 400 || !strings.Contains(string(r.body), "projector_scale") {
		t.Fatalf("import: %d %s", r.code, r.body)
	}
	var cur model.Presentation
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	cur.Settings.ProjectorScale = 79
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, cur); r.code != 400 {
		t.Fatalf("put: %d", r.code)
	}
}

func TestProjector_Authz(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@example.com", auth.RolePresenter)
	other := e.user("other@example.com", auth.RolePresenter)
	analyst := e.user("analyst@example.com", auth.RoleAnalyst)
	p := owner.createPres(quizDeck())
	path := "/api/v1/presentations/" + p.ID + "/projector"
	body := map[string]any{"enabled": true}
	if r := other.do("POST", path, body); r.code != 404 {
		t.Fatalf("other presenter: %d", r.code)
	}
	if r := analyst.do("POST", path, body); r.code != 404 {
		t.Fatalf("analyst: %d", r.code)
	}
	if r := e.client().do("POST", path, body); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	csrfLess := e.user("nocsrf@example.com", auth.RoleAdmin)
	csrfLess.csrf = ""
	if r := csrfLess.do("POST", path, body); r.code != 403 {
		t.Fatalf("csrf: %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/nope!/projector", body); r.code != 404 {
		t.Fatalf("bad id: %d", r.code)
	}
	if r := owner.do("POST", path, body); r.code != 200 {
		t.Fatalf("owner: %d %s", r.code, r.body)
	}
}

func TestPWA_StaticHeaders(t *testing.T) {
	e := newEnv(t)
	e.srv.web = fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>Plenum</title>")},
		"sw.js":                {Data: []byte("self.addEventListener('fetch', () => {})")},
		"offline.html":         {Data: []byte("<!doctype html><title>Offline</title>")},
		"manifest.webmanifest": {Data: []byte(`{"name":"Plenum"}`)},
		"assets/index-abc.js":  {Data: []byte("1")},
	}
	c := e.client()
	r := c.do("GET", "/sw.js", nil)
	if r.code != 200 || !strings.HasPrefix(r.header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("sw: %d %q", r.code, r.header.Get("Content-Type"))
	}
	if cc := r.header.Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
		t.Fatalf("sw cache: %q", cc)
	}
	if r.header.Get("Service-Worker-Allowed") != "/" {
		t.Fatal("scope header")
	}
	csp := r.header.Get("Content-Security-Policy")
	for _, d := range []string{"script-src 'self'", "worker-src 'self'", "connect-src 'self'", "manifest-src 'self'"} {
		if !strings.Contains(csp, d) {
			t.Errorf("CSP lacks %q: %s", d, csp)
		}
	}
	if strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatal("CSP weakened")
	}
	if r.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("nosniff")
	}
	m := c.do("GET", "/manifest.webmanifest", nil)
	if m.code != 200 || m.header.Get("Content-Type") != "application/manifest+json" || m.header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("manifest: %d %v", m.code, m.header)
	}
	if o := c.do("GET", "/offline.html", nil); o.code != 200 || o.header.Get("Cache-Control") != "no-cache" || !strings.Contains(string(o.body), "Offline") {
		t.Fatalf("offline: %d %v", o.code, o.header)
	}
	// Hashed assets keep their immutable caching; a missing worker is a 404,
	// never the index page (which a browser would refuse as a worker anyway).
	if a := c.do("GET", "/assets/index-abc.js", nil); a.header.Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatal("asset cache")
	}
	delete(e.srv.web.(fstest.MapFS), "sw.js")
	if r := c.do("GET", "/sw.js", nil); r.code != 404 {
		t.Fatalf("missing sw: %d", r.code)
	}
}

func TestInfo_Realtime(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Server.WebSocket.Prefer = true })
	var info struct {
		Realtime struct {
			WebSocket bool   `json:"websocket"`
			Prefer    string `json:"prefer"`
		} `json:"realtime"`
	}
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if !info.Realtime.WebSocket || info.Realtime.Prefer != "websocket" {
		t.Fatalf("%+v", info)
	}
	e2 := newEnv(t, func(c *configT) { c.Server.WebSocket.Enabled = false; c.Server.WebSocket.Prefer = true })
	e2.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info.Realtime.WebSocket || info.Realtime.Prefer != "sse" {
		t.Fatalf("disabled: %+v", info)
	}
}

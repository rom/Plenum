package server

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/ratelimit"
)

func TestIntegrationStatus_LogicFlagsAndCodes(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Integrations.Zoom.Enabled = false })
	e.srv.d().integ.fs = testIntegrationFS()
	c := e.client()
	r := c.raw("GET", "/api/v1/integrations/status", nil, map[string]string{"Origin": "https://n-abc-script.googleusercontent.com"})
	var st map[string]any
	r.json(t, &st)
	if r.code != 200 || r.header.Get("Access-Control-Allow-Origin") != "*" || st["powerpoint"] != true || st["zoom"] != false ||
		st["google_import"] != false || st["embed"] != true || st["code"] != nil {
		t.Fatalf("%d %v %s", r.code, r.header, r.body)
	}
	if r := c.raw("OPTIONS", "/api/v1/integrations/status", nil, map[string]string{"Origin": "https://x.example", "Access-Control-Request-Method": "GET"}); r.code != 204 ||
		r.header.Get("Access-Control-Allow-Methods") != "GET" {
		t.Fatalf("preflight: %d %v", r.code, r.header)
	}
	p := e.admin.createPres(quizDeck())
	code := func(c string) any {
		var out map[string]any
		e.client().do("GET", "/api/v1/integrations/status?code="+c, nil).json(t, &out)
		return out["code"]
	}
	if got := code(p.Code); got != "not_live" {
		t.Fatalf("stopped: %v", got)
	}
	e.admin.control(p.ID, live.Control{Action: "start"})
	if got := code(p.Code); got != "live" {
		t.Fatalf("running: %v", got)
	}
	for _, bad := range []string{"000000", "x", strings.Repeat("9", 80)} {
		if got := code(bad); got != "unknown" {
			t.Errorf("%q: %v", bad, got)
		}
	}
	// QR-only presentations do not admit their code.
	e.admin.do("PATCH", "/api/v1/presentations/"+p.ID, map[string]any{"settings": map[string]any{"join_qr_only": true}})
	if got := code(p.Code); got != "unknown" && got != "live" {
		t.Fatalf("qr only: %v", got)
	}
}

func TestIntegrationStatus_SecurityRateLimited(t *testing.T) {
	e := newEnv(t)
	e.srv.d().lim.join = ratelimit.New(1, 1, 10)
	c := e.client()
	c.do("GET", "/api/v1/integrations/status?code=123456", nil)
	if r := c.do("GET", "/api/v1/integrations/status?code=123456", nil); r.code != 429 {
		t.Fatalf("join limit: %d", r.code)
	}
	// Without a code the probe is not limited by the join limiter.
	if r := c.do("GET", "/api/v1/integrations/status", nil); r.code != 200 {
		t.Fatalf("flags: %d", r.code)
	}
	// Wrong codes count towards the code-miss limit.
	e.srv.d().lim.join = nil
	e.srv.d().lim.codeMiss = ratelimit.New(0.001, 2, 10)
	for i := 0; i < 3; i++ {
		c.do("GET", "/api/v1/integrations/status?code=99999"+string(rune('0'+i)), nil)
	}
	if r := c.do("GET", "/api/v1/integrations/status?code=123456", nil); r.code != 429 {
		t.Fatalf("code misses: %d", r.code)
	}
}

func TestIntegrationOffPage_Logic(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Integrations.PowerPoint.Enabled = false
		c.Integrations.Teams.Enabled = false
	})
	e.srv.d().integ.fs = testIntegrationFS()
	c := e.client()
	r := c.raw("GET", "/integrations/powerpoint/content.html", nil, map[string]string{"Accept-Language": "sv-SE,sv;q=0.9"})
	if r.code != 404 || !strings.Contains(string(r.body), "Avstängd") || !strings.Contains(string(r.body), `lang="sv"`) ||
		!strings.Contains(r.header.Get("Content-Security-Policy"), "frame-ancestors 'self' https://") {
		t.Fatalf("%d %s %v", r.code, r.body, r.header)
	}
	if r := c.raw("GET", "/integrations/teams/tab.html", nil, map[string]string{"Accept-Language": "de"}); r.code != 404 || !strings.Contains(string(r.body), "Turned off") {
		t.Fatalf("english fallback: %d %s", r.code, r.body)
	}
	// Other files of a disabled integration stay plain 404s.
	if r := c.do("GET", "/integrations/powerpoint/manifest.xml", nil); r.code != 404 || strings.Contains(string(r.body), "Turned off") {
		t.Fatalf("manifest: %d", r.code)
	}
	// Enabled integrations are unchanged.
	if r := c.do("GET", "/integrations/zoom/index.html", nil); r.code != 200 {
		t.Fatalf("zoom: %d", r.code)
	}
}

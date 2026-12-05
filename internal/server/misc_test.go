package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/harden"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func TestHealthMetricsInfo(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Metrics.Token = "s3cret" })
	c := e.client()
	if r := c.do("GET", "/healthz", nil); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := c.do("GET", "/readyz", nil); r.code != 200 || !strings.Contains(string(r.body), `"up"`) {
		t.Fatal(r.code)
	}
	if r := c.do("GET", "/metrics", nil); r.code != 401 {
		t.Fatal("metrics without token")
	}
	r := c.raw("GET", "/metrics", nil, map[string]string{"Authorization": "Bearer s3cret"})
	for _, m := range []string{"plenum_http_requests_total", "plenum_live_sessions", "plenum_db_open_connections", "plenum_uptime_seconds", "plenum_streams_open", "plenum_goroutines", `plenum_build_info{version="`} {
		if !strings.Contains(string(r.body), m) {
			t.Errorf("missing metric %s", m)
		}
	}
	var info map[string]any
	c.do("GET", "/api/v1/info", nil).json(t, &info)
	if info["product_name"] != "Plenum" || len(info["themes"].([]any)) != 39 || len(info["fonts"].([]any)) != 21 || info["local_login"] != true {
		t.Fatalf("%v", info)
	}
	if r := c.do("GET", "/theme.css", nil); r.code != 200 || !strings.Contains(string(r.body), `[data-theme="camouflage"]`) {
		t.Fatal("theme css")
	}
	var themes []map[string]any
	c.do("GET", "/api/v1/themes", nil).json(t, &themes)
	if len(themes) != 39 || themes[38]["font"] != "fraunces" {
		t.Fatal(len(themes))
	}
	e.cfg.Metrics.Enabled = false
	if r := c.do("GET", "/metrics", nil); r.code != 404 {
		t.Fatal(r.code)
	}
	// Readiness reports a broken database.
	e.st.Close()
	if r := c.do("GET", "/readyz", nil); r.code != 503 {
		t.Fatalf("readyz with closed DB: %d", r.code)
	}
}

func TestOverview(t *testing.T) {
	e := newEnv(t)
	e.srv.SetHardening(&harden.Report{Platform: "test", Landlock: true})
	var o map[string]any
	r := e.admin.do("GET", "/api/v1/admin/overview", nil)
	r.json(t, &o)
	if r.code != 200 || o["version"] != "test" || o["hardening"].(map[string]any)["landlock"] != true {
		t.Fatalf("%d %v", r.code, o)
	}
	if strings.Contains(string(r.body), "0123456789abcdef") {
		t.Fatal("secret leaked in overview")
	}
	cfgPart := o["config"].(map[string]any)
	if cfgPart["data_region"] != "EU" {
		t.Fatal(cfgPart)
	}
}

func TestSecurityHeaders(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Server.HSTS = true
		c.Server.FrameAncestors = []string{"'self'", "https://teams.microsoft.com"}
		c.Branding.FontOrigins = []string{"https://fonts.example.com"}
	})
	r := e.client().do("GET", "/healthz", nil)
	h := r.header
	csp := h.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "script-src 'self'", "object-src 'none'", "base-uri 'none'",
		"frame-ancestors 'self' https://teams.microsoft.com", "font-src 'self' data: https://fonts.example.com"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP missing %q: %s", want, csp)
		}
	}
	if strings.Contains(csp, "unsafe-eval") || strings.Contains(strings.Split(csp, "script-src")[1], "unsafe-inline;") {
		t.Fatal("unsafe script policy")
	}
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "Cross-Origin-Opener-Policy": "same-origin",
		"Strict-Transport-Security": "max-age=63072000; includeSubDomains"} {
		if h.Get(k) != v {
			t.Errorf("%s=%q", k, h.Get(k))
		}
	}
	if h.Get("X-Request-Id") == "" || h.Get("Permissions-Policy") == "" {
		t.Fatal("missing headers")
	}
	// The join page's QR scanner may use the camera of this origin only;
	// frames from elsewhere get no camera, and nothing gets the microphone.
	pp := h.Get("Permissions-Policy")
	if !strings.Contains(pp, "camera=(self)") || !strings.Contains(pp, "microphone=()") || !strings.Contains(pp, "geolocation=()") {
		t.Errorf("Permissions-Policy=%q", pp)
	}
}

func TestStaticAndFallbacks(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	if r := c.do("GET", "/", nil); r.code != 200 || !strings.Contains(string(r.body), "not built") {
		t.Fatal("no-web fallback")
	}
	e.srv.web = fstest.MapFS{
		"index.html":       {Data: []byte("<!doctype html><title>Plenum</title>")},
		"assets/app-1.js":  {Data: []byte("console.log(1)")},
		"favicon.svg":      {Data: []byte("<svg/>")},
		"assets/dir/x.css": {Data: []byte("x")},
	}
	cases := []struct {
		path, cache string
		code        int
		index       bool
	}{
		{"/", "no-cache", 200, true}, {"/j/123456", "no-cache", 200, true}, {"/present/abc", "no-cache", 200, true},
		{"/assets/app-1.js", "public, max-age=31536000, immutable", 200, false}, {"/favicon.svg", "public, max-age=3600", 200, false},
		{"/missing.png", "", 404, false}, {"/../../etc/passwd", "", 0, false}, {"/assets/dir", "no-cache", 200, true},
	}
	for _, tc := range cases {
		r := c.do("GET", tc.path, nil)
		if tc.code != 0 && r.code != tc.code {
			t.Errorf("%s: code %d", tc.path, r.code)
		}
		if tc.cache != "" && r.header.Get("Cache-Control") != tc.cache {
			t.Errorf("%s: cache %q", tc.path, r.header.Get("Cache-Control"))
		}
		if strings.Contains(string(r.body), "root:") {
			t.Fatal("path traversal")
		}
		if tc.index && !strings.Contains(string(r.body), "<title>Plenum") {
			t.Errorf("%s: not index (%d)", tc.path, r.code)
		}
	}
	if r := c.do("POST", "/somewhere", "{}"); r.code != 405 {
		t.Fatal(r.code)
	}
	if r := c.do("GET", "/api/v1/nope", nil); r.code != 404 || r.errCode() != "not_found" {
		t.Fatal(r.code)
	}
	if r := c.do("DELETE", "/api/v1/info", nil); r.code != 404 && r.code != 405 {
		t.Fatal(r.code)
	}
}

func TestPanicRecovery_Resilience(t *testing.T) {
	e := newEnv(t)
	h := e.srv.middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("kaboom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "internal") || strings.Contains(rec.Body.String(), "kaboom") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(e.logText(), "kaboom") {
		t.Fatal("panic not logged")
	}
}

func TestAPIRateLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true; c.RateLimit.APIPerMinutePerIP = 1 })
	limited := false
	for i := 0; i < 40; i++ {
		if r := e.client().do("GET", "/api/v1/info", nil); r.code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("API not rate limited")
	}
	// Health checks are never rate limited.
	for i := 0; i < 50; i++ {
		if r := e.client().do("GET", "/healthz", nil); r.code != 200 {
			t.Fatal("healthz limited")
		}
	}
}

func TestClientIP_TrustedProxies(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Server.TrustedProxies = []string{"10.0.0.0/8", "127.0.0.1/32"} })
	mk := func(remote string, xff ...string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = remote
		for _, x := range xff {
			r.Header.Add("X-Forwarded-For", x)
		}
		return r
	}
	cases := []struct {
		r    *http.Request
		want string
	}{
		{mk("203.0.113.5:1234"), "203.0.113.5"},
		{mk("203.0.113.5:1234", "1.2.3.4"), "203.0.113.5"}, // untrusted peer: ignore header
		{mk("10.1.1.1:1", "198.51.100.7"), "198.51.100.7"},
		{mk("10.1.1.1:1", "6.6.6.6, 198.51.100.7, 10.2.2.2"), "198.51.100.7"}, // right-most untrusted
		{mk("10.1.1.1:1", "6.6.6.6", "10.2.2.2"), "6.6.6.6"},
		{mk("10.1.1.1:1", "garbage"), "10.1.1.1"},
		{mk("10.1.1.1:1", "10.3.3.3"), "10.1.1.1"},
		{mk("not-an-addr"), "not-an-addr"},
	}
	for i, c := range cases {
		if got := e.srv.clientIP(c.r); got != c.want {
			t.Errorf("case %d: %s want %s", i, got, c.want)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Server.PublicURL = "https://plenum.example.se" })
	mk := func(origin, host string) *http.Request {
		r := httptest.NewRequest("POST", "/", nil)
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}
	cases := []struct {
		r  *http.Request
		ok bool
	}{
		{mk("", "x"), true}, {mk("http://x", "x"), true}, {mk("https://plenum.example.se", "internal:8080"), true},
		{mk("https://evil.example", "x"), false}, {mk("http://plenum.example.se", "y"), false}, {mk("::", "x"), false},
		{mk("null", "x"), false},
	}
	for i, c := range cases {
		if got := e.srv.sameOrigin(c.r); got != c.ok {
			t.Errorf("case %d: %v", i, got)
		}
	}
}

func TestMaintenance_RetentionPurge(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Privacy.RetentionDays = 1
		c.Privacy.AuditRetentionDays = 1
		c.Privacy.PurgeInterval = 10 * time.Millisecond
	})
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.join(p.Code).respond("mc", model.Answer{Choices: []string{"a"}})
	e.lm.Flush()
	old := &store.AuditEvent{ID: "old", TS: time.Now().Add(-72 * time.Hour).UnixMilli(), Action: "x"}
	e.st.AppendAudit(context.Background(), old)
	expired := &store.Session{ID: "exp", UserID: "u", ExpiresAt: 1}
	e.st.CreateSession(context.Background(), expired)
	// Pretend it is three days later.
	e.srv.now = func() time.Time { return time.Now().Add(72 * time.Hour) }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.srv.RunMaintenance(ctx); close(done) }()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "x"})
		r, _ := e.st.LoadResults(context.Background(), p.ID)
		if len(evs) == 0 && len(r.Responses) == 0 && strings.Contains(e.logText(), "retention purge") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	r, _ := e.st.LoadResults(context.Background(), p.ID)
	if len(r.Responses) != 0 || len(r.Participants) != 0 {
		t.Fatalf("retention purge did not delete: %+v", r)
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "x"})
	if len(evs) != 0 {
		t.Fatal("old audit not purged")
	}
	if !strings.Contains(e.logText(), "retention purge") {
		t.Fatal("purge not logged")
	}
	// Purge with a broken database only logs.
	e.st.Close()
	e.srv.purge(context.Background())
	if !strings.Contains(e.logText(), "purging sessions failed") {
		t.Fatal("purge failure not logged")
	}
}

func TestFail_Mapping(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		err  error
		code int
		key  string
	}{
		{store.ErrNotFound, 404, "not_found"}, {live.ErrNotFound, 404, "not_found"}, {store.ErrStale, 409, "stale"},
		{store.ErrConflict, 409, "conflict"}, {live.ErrBusy, 503, "busy"}, {live.ErrFull, 503, "full"},
		{live.ErrNotParticipant, 401, "rejoin"}, {live.ErrClosed, 409, "closed"}, {live.ErrQADisabled, 409, "qa_disabled"},
		{live.ErrRejected, 422, "rejected"}, {live.ErrBadAction, 400, "bad_action"}, {errBodyTooLarge, 413, "too_large"},
		{errors.New("secret db detail"), 500, "internal"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		e.srv.fail(rec, httptest.NewRequest("GET", "/x", nil), c.err)
		var body struct {
			Error apiError `json:"error"`
		}
		json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.code || body.Error.Code != c.key {
			t.Errorf("%v → %d %s", c.err, rec.Code, body.Error.Code)
		}
		if strings.Contains(rec.Body.String(), "secret db detail") {
			t.Fatal("internal error leaked")
		}
	}
}

func TestSanitizeJSONErr_Truncation(t *testing.T) {
	long := errors.New("json: " + strings.Repeat("x", 500))
	if got := sanitizeJSONErr(long); len(got) != 120 || strings.HasPrefix(got, "json:") {
		t.Fatal(len(got))
	}
}

func TestInternalErrors_ClosedDatabase_Resilience(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.st.Close()
	for _, req := range []struct{ m, path string }{
		{"GET", "/api/v1/presentations"}, {"GET", "/api/v1/presentations/" + p.ID}, {"GET", "/api/v1/admin/users"},
		{"POST", "/api/v1/join"}, {"GET", "/api/v1/admin/audit"}, {"GET", "/api/v1/admin/overview"},
	} {
		r := e.admin.do(req.m, req.path, map[string]string{"code": p.Code})
		if r.code < 400 {
			t.Errorf("%s %s with closed DB: %d", req.m, req.path, r.code)
		}
		if strings.Contains(string(r.body), "sql") {
			t.Errorf("%s leaks database error: %s", req.path, r.body)
		}
	}
}

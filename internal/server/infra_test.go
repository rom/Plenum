package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

func TestHealthInfoAndJoinHost(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.client()
	if m := must(t, c.get("/healthz"), http.StatusOK).m(t); m["status"] != "ok" {
		t.Errorf("healthz: %v", m)
	}
	r := must(t, c.get("/readyz"), http.StatusOK).m(t)
	if r["status"] != "ready" || jget(r, "checks", "database") != "ok" {
		t.Errorf("readyz: %v", r)
	}
	info := must(t, c.get("/api/v1/info"), http.StatusOK).m(t)
	if info["product_name"] != "Plenum" || info["join_host"] != strings.TrimPrefix(e.ts.URL, "http://") || num(info["code_length"]) != 6 || info["local_login"] != true {
		t.Errorf("info: %v", info)
	}
	e.cfg.Server.PublicURL = "https://vote.example.org/base"
	if h := e.srv.joinHost(httptest.NewRequest("GET", "/", nil)); h != "vote.example.org" {
		t.Errorf("joinHost from public_url = %q", h)
	}
	e.cfg.Branding.JoinHost = "plen.example"
	if h := e.srv.joinHost(httptest.NewRequest("GET", "/", nil)); h != "plen.example" {
		t.Errorf("joinHost from branding = %q", h)
	}
	expect(t, c.get("/api/v1/does-not-exist"), http.StatusNotFound, "unknown API")
	// The /api/ catch-all answers unknown methods with a JSON 404 (never the SPA).
	if r := c.do("PATCH", "/api/v1/presentations", nil); r.code != http.StatusNotFound || !strings.Contains(string(r.body), "no such endpoint") {
		t.Errorf("wrong method on API: %s", r)
	}
}

func TestResilience_ReadyzWhenDatabaseClosed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	_ = e.st.Close()
	r := e.client().get("/readyz")
	if r.code != http.StatusServiceUnavailable || jget(r.m(t), "checks", "database") != "unavailable" {
		t.Errorf("readyz with closed DB: %s", r)
	}
	// Liveness and static content keep working; the API fails closed.
	expect(t, e.client().get("/healthz"), http.StatusOK, "healthz with closed DB")
	expect(t, e.client().get("/"), http.StatusOK, "SPA with closed DB")
	expect(t, c.get("/api/v1/presentations"), http.StatusUnauthorized, "API with closed DB fails closed")
	_, lr := e.login("x@example.com", "y")
	if lr.code == http.StatusOK || lr.code >= 600 {
		t.Errorf("login with closed DB: %s", lr)
	}
	e.srv.ready.Store(false)
	if m := e.client().get("/readyz").m(t); jget(m, "checks", "server") != "shutting down" {
		t.Errorf("readyz while shutting down: %v", m)
	}
}

func TestWeb_SPAFallbackAndCaching(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.client()
	for _, p := range []string{"/", "/j/123456", "/edit/abc", "/app"} {
		r := must(t, c.get(p), http.StatusOK)
		if !strings.Contains(string(r.body), "Plenum SPA") || r.hdr.Get("Cache-Control") != "no-cache" || !strings.HasPrefix(r.hdr.Get("Content-Type"), "text/html") {
			t.Errorf("%s: %s %v", p, r, r.hdr)
		}
	}
	r := must(t, c.get("/assets/app-1a2b3c.js"), http.StatusOK)
	if r.hdr.Get("Cache-Control") != "public, max-age=31536000, immutable" || !strings.Contains(r.hdr.Get("Content-Type"), "javascript") {
		t.Errorf("asset caching: %v", r.hdr)
	}
	r = must(t, c.get("/favicon.svg"), http.StatusOK)
	if r.hdr.Get("Cache-Control") != "public, max-age=3600" {
		t.Errorf("root file caching: %v", r.hdr)
	}
	for _, p := range []string{"/assets/missing.js", "/assets/app.css", "/missing.png", "/robots.txt"} {
		expect(t, c.get(p), http.StatusNotFound, "missing "+p)
	}
	expect(t, c.post("/", obj{}), http.StatusMethodNotAllowed, "POST to SPA")
	expect(t, c.do("HEAD", "/", nil), http.StatusOK, "HEAD SPA")
	r = c.get("/assets/app-1a2b3c.css", withHeader("Range", "bytes=0-3"))
	if r.code != http.StatusPartialContent || string(r.body) != "body" {
		t.Errorf("range request: %s", r)
	}

	noWeb := newEnvWeb(t, nil)
	r = noWeb.client().get("/")
	if r.code != http.StatusNotFound || !strings.Contains(string(r.body), "make web") {
		t.Errorf("no web UI: %s", r)
	}
	noIndex := newEnvWeb(t, fstest.MapFS{"assets/a.js": {Data: []byte("x")}})
	expect(t, noIndex.client().get("/somewhere"), http.StatusNotFound, "web without index.html")
	expect(t, noIndex.client().get("/assets/a.js"), http.StatusOK, "asset without index.html")
}

func TestNew_ConfigurationErrorsAndBootstrap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	open := func(t *testing.T, cfg *config.Config) *store.Store {
		st, err := store.Open(ctx, cfg.Database)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	}
	log := slog.New(slog.DiscardHandler)

	cfg := testConfig(t)
	st := open(t, cfg)
	cfg.Server.TrustedProxies = []string{"not-a-cidr"}
	if _, err := New(ctx, cfg, log, st, nil); err == nil {
		t.Error("bad trusted proxy accepted")
	}
	cfg.Server.TrustedProxies = nil
	cfg.Auth.MFA.EncryptionKey = "too-short"
	if _, err := New(ctx, cfg, log, st, nil); err == nil {
		t.Error("short encryption key accepted")
	}
	cfg.Auth.MFA.EncryptionKey = ""
	cfg.Auth.Bootstrap.AdminEmail = "root@example.com"
	cfg.Auth.Bootstrap.AdminPassword = "weak"
	if _, err := New(ctx, cfg, log, st, nil); err == nil || !strings.Contains(err.Error(), "bootstrap") {
		t.Errorf("weak bootstrap password: %v", err)
	}
	// Key file is generated with private permissions and reused.
	keyPath := filepath.Join(cfg.Storage.DataDir, "secret.key")
	fi, err := os.Stat(keyPath)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("secret.key: %v %v", fi, err)
	}
	k1, _ := os.ReadFile(keyPath)

	cfg.Auth.Bootstrap.AdminPassword = testPassword
	s, err := New(ctx, cfg, log, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if k2, _ := os.ReadFile(keyPath); string(k1) != string(k2) {
		t.Error("secret.key regenerated")
	}
	u, err := st.UserByEmail(ctx, "root@example.com")
	if err != nil || u.Role != "admin" {
		t.Fatalf("bootstrap admin: %v %v", u, err)
	}
	if l, _ := st.ListAudit(ctx, store.AuditFilter{Action: "user.bootstrap"}); len(l) != 1 {
		t.Error("bootstrap not audited")
	}
	// Built-in themes are re-seeded when modified; bootstrap runs only on an empty DB.
	th, _ := st.ThemeByID(ctx, "builtin-aurora")
	th.Name = "Tampered"
	_ = st.UpdateTheme(ctx, th)
	cfg.Auth.Bootstrap.AdminEmail = "second@example.com"
	s, err = New(ctx, cfg, log, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if th, _ := st.ThemeByID(ctx, "builtin-aurora"); th.Name == "Tampered" {
		t.Error("builtin theme not restored")
	}
	if _, err := st.UserByEmail(ctx, "second@example.com"); err == nil {
		t.Error("bootstrap ran on a non-empty database")
	}
	// A truncated key file is an error, not a silently weak key.
	if err := os.WriteFile(keyPath, []byte("short\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(ctx, cfg, log, st, nil); err == nil {
		t.Error("short secret.key accepted")
	}
	// Unwritable data dir.
	if _, err := loadOrCreateKey(filepath.Join(keyPath, "sub")); err == nil {
		t.Error("loadOrCreateKey under a file succeeded")
	}
	// Database without schema: seeding themes fails cleanly.
	cfg2 := testConfig(t)
	st2, err := store.Open(ctx, cfg2.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if _, err := New(ctx, cfg2, log, st2, nil); err == nil {
		t.Error("New on unmigrated DB succeeded")
	}
}

func TestServe_GracefulShutdown(t *testing.T) {
	t.Parallel()
	cfg := testConfig(t)
	cfg.Server.Listen = "127.0.0.1:0"
	cfg.Server.ShutdownTimeout = 2 * time.Second
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, cfg, slog.New(slog.DiscardHandler), st, testWeb())
	if err != nil {
		t.Fatal(err)
	}
	ln, err := s.Listen()
	if err != nil {
		t.Fatal(err)
	}
	sctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- s.Serve(sctx, ln) }()
	url := "http://" + ln.Addr().String()
	var res *http.Response
	for i := 0; i < 50; i++ {
		if res, err = http.Get(url + "/healthz"); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not shut down")
	}
	if s.ready.Load() {
		t.Error("still ready after shutdown")
	}
	s.Close() // idempotent

	// A listener that fails makes Serve return the error.
	s2, err := New(ctx, cfg, slog.New(slog.DiscardHandler), st, nil)
	if err != nil {
		t.Fatal(err)
	}
	bad, _ := net.Listen("tcp", "127.0.0.1:0")
	bad.Close()
	if err := s2.Serve(ctx, bad); err == nil {
		t.Error("Serve on closed listener returned nil")
	}
	s2.Close()
	// TLS configured but certificate missing.
	cfg.Server.TLSCert, cfg.Server.TLSKey = "/nonexistent/cert.pem", "/nonexistent/key.pem"
	s3, _ := New(ctx, cfg, slog.New(slog.DiscardHandler), st, nil)
	ln3, _ := net.Listen("tcp", "127.0.0.1:0")
	if err := s3.Serve(ctx, ln3); err == nil {
		t.Error("Serve with missing TLS cert returned nil")
	}
	s3.Close()
}

func TestMaintenance_RetentionAndPurge(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) {
		c.Live.ResultsRetention = time.Millisecond
		c.Audit.Retention = time.Millisecond
		c.Live.SessionExpiry = time.Millisecond
	})
	p := e.presenter()
	pr := p.importDeck(t, deck("Old", mc("Q", "A")))
	s1 := p.startSession(t, pr.ID)
	pr2 := p.importDeck(t, deck("Old2", mc("Q", "A")))
	s2 := p.startSession(t, pr2.ID)
	must(t, p.post("/api/v1/sessions/"+s1.ID+"/end", nil), http.StatusOK)
	// An expired login session is purged.
	u := e.user("presenter")
	_ = e.st.CreateUserSession(context.Background(), &store.UserSession{IDHash: "dead", UserID: u.ID, CSRF: "x", CreatedAt: 1, ExpiresAt: 2, LastSeen: 1})
	time.Sleep(20 * time.Millisecond)
	e.srv.maintenance()
	if _, err := e.st.LiveSessionByID(context.Background(), s1.ID); err == nil {
		t.Error("ended session not purged by retention")
	}
	if ls, err := e.st.LiveSessionByID(context.Background(), s2.ID); err == nil && ls.Status != "ended" {
		t.Errorf("stale session not expired: %+v", ls)
	}
	expect(t, e.client().get("/api/v1/join/"+s2.Code), http.StatusNotFound, "expired session code")
	if _, err := e.st.UserSessionByHash(context.Background(), "dead"); err == nil {
		t.Error("expired login session not purged")
	}
	// The background loop starts and stops cleanly.
	e.srv.startBackground()
	e.srv.Close()
}

func TestUnit_Limiter(t *testing.T) {
	t.Parallel()
	if newLimiter(0, 5) != nil {
		t.Error("zero rate should disable limiting")
	}
	var nilL *limiter
	if !nilL.allow("x") {
		t.Error("nil limiter must allow")
	}
	nilL.gc()
	now := time.Unix(1000, 0)
	l := newLimiter(60, 0) // 1/s, burst = 60
	l.now = func() time.Time { return now }
	for i := 0; i < 60; i++ {
		if !l.allow("k") {
			t.Fatalf("denied within burst at %d", i)
		}
	}
	if l.allow("k") {
		t.Error("allowed beyond burst")
	}
	now = now.Add(1100 * time.Millisecond)
	if !l.allow("k") || l.allow("k") {
		t.Error("refill of one token per second")
	}
	// Key flooding fails closed once the table is full of active keys.
	l.maxKeys = 2
	if !l.allow("a") || l.allow("b") {
		t.Error("key table should be full (k, a)")
	}
	now = now.Add(time.Hour)
	if !l.allow("b") {
		t.Error("gc should free refilled keys")
	}
	l.gc()
	if len(l.buckets) != 1 {
		t.Errorf("gc left %d buckets", len(l.buckets))
	}
}

func TestUnit_HelpersEdgeCases(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"Räksmörgås 2024!":       "R-ksm-rg-s-2024",
		"":                       "plenum",
		"???":                    "plenum",
		"a_b-c":                  "a_b-c",
		strings.Repeat("x", 100): strings.Repeat("x", 80),
	} {
		if got := safeFilename(in); got != want {
			t.Errorf("safeFilename(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"\x89PNG\r\n\x1a\nxxxx": "image/png", "\xff\xd8\xff\xe0": "image/jpeg", "GIF87a": "image/gif",
		"RIFF\x00\x00\x00\x00WEBPVP8 ": "image/webp", "wOF2": "font/woff2", "wOFF": "font/woff",
		"\x00\x01\x00\x00": "font/ttf", "true": "font/ttf", "OTTO": "font/otf", "<svg": "", "RIFFxxxxWAVE": "",
	} {
		if got, _ := sniffAsset([]byte(in)); got != want {
			t.Errorf("sniffAsset(%q) = %q, want %q", in, got, want)
		}
	}
	if got := trimErr(errors.New(strings.Repeat("e", 500))); len(got) != 300 {
		t.Errorf("trimErr len %d", len(got))
	}
	if routeLabel(httptest.NewRequest("GET", "/api/x", nil), "") != "api_unmatched" || routeLabel(httptest.NewRequest("GET", "/x", nil), "") != "static" {
		t.Error("routeLabel fallbacks")
	}
	for in, want := range map[string]slog.Level{"debug": slog.LevelDebug, "warn": slog.LevelWarn, "error": slog.LevelError, "info": slog.LevelInfo, "": slog.LevelInfo} {
		if slogLevel(in) != want {
			t.Errorf("slogLevel(%q)", in)
		}
	}
	if NewLogger(config.Logging{Level: "debug", Format: "text"}) == nil || NewLogger(config.Logging{Format: "json"}) == nil {
		t.Error("NewLogger")
	}
	// Every live error maps to a stable status and code.
	for _, tc := range []struct {
		err  error
		code int
		name string
	}{
		{live.ErrNotFound, 404, "not_found"}, {live.ErrEnded, 410, "ended"}, {live.ErrAlreadyVoted, 409, "already_answered"},
		{live.ErrLimit, 409, "limit"}, {live.ErrLocked, 409, "locked"}, {live.ErrNotActive, 409, "not_active"},
		{live.ErrTooLate, 409, "too_late"}, {live.ErrNotInteractive, 409, "not_interactive"}, {live.ErrFull, 503, "full"},
		{live.ErrBadControl, 400, "bad_control"}, {slides.ErrInvalidPayload, 400, "invalid"}, {errors.New("db down"), 500, "error"},
	} {
		wrapped := fmt.Errorf("ctx: %w", tc.err)
		if liveStatus(wrapped) != tc.code || liveCode(wrapped) != tc.name {
			t.Errorf("%v -> %d %s", tc.err, liveStatus(wrapped), liveCode(wrapped))
		}
	}
	// Internal errors never leak their message.
	e := newEnv(t)
	w := httptest.NewRecorder()
	e.srv.liveError(w, errors.New("secret table name"))
	if w.Code != 500 || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("liveError 500: %d %s", w.Code, w.Body)
	}
	// Prometheus label escaping.
	m := newHTTPMetrics()
	m.observe("GET", "a\"b\\c\nd", 0, 3*time.Second)
	var sb strings.Builder
	m.write(&sb)
	if !strings.Contains(sb.String(), `route="a\"b\\c\nd"`) || !strings.Contains(sb.String(), `code="200"`) {
		t.Errorf("metrics escaping: %s", sb.String())
	}
	var nm *httpMetrics
	nm.observe("GET", "/", 200, 0)
}

func TestResilience_PanicRecovery(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	h := e.srv.observe(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/x", nil))
	if w.Code != 500 || !strings.Contains(w.Body.String(), "internal error") || strings.Contains(w.Body.String(), "boom") {
		t.Errorf("panic response: %d %s", w.Code, w.Body)
	}
	// http.ErrAbortHandler is re-panicked so net/http can abort the connection.
	h = e.srv.observe(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("ErrAbortHandler swallowed")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}()
	// A panic after the header was written does not write a second header.
	h = e.srv.observe(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(202); panic("late") }))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 202 {
		t.Errorf("late panic status %d", w.Code)
	}
}

func TestEdge_ExpiredAndIdleSessions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.user("presenter")
	ctx := context.Background()
	now := store.Now()
	mk := func(tok string, created, expires, last int64) *client {
		_ = e.st.CreateUserSession(ctx, &store.UserSession{IDHash: auth.HashToken(tok), UserID: u.ID, CSRF: "c", MFAPassed: true, CreatedAt: created, ExpiresAt: expires, LastSeen: last})
		c := e.client()
		c.csrf = "c"
		return c
	}
	expired := mk("expired-token", now-10, now-1, now-1)
	expect(t, expired.get("/api/v1/auth/me", withHeader("Cookie", "plenum_session=expired-token")), http.StatusUnauthorized, "expired session")
	idle := mk("idle-token", now-10, now+3600_000, now-e.cfg.Auth.SessionIdleTTL.Milliseconds()-1000)
	expect(t, idle.get("/api/v1/auth/me", withHeader("Cookie", "plenum_session=idle-token")), http.StatusUnauthorized, "idle session")
	if _, err := e.st.UserSessionByHash(ctx, auth.HashToken("idle-token")); err == nil {
		t.Error("idle session not deleted")
	}
	// A session last seen > 60 s ago is touched (sliding idle timeout).
	stale := mk("stale-token", now-10, now+3600_000, now-120_000)
	expect(t, stale.get("/api/v1/auth/me", withHeader("Cookie", "plenum_session=stale-token")), http.StatusOK, "stale but valid session")
	us, _ := e.st.UserSessionByHash(ctx, auth.HashToken("stale-token"))
	if us == nil || us.LastSeen < now {
		t.Errorf("last_seen not refreshed: %+v", us)
	}
	// Session of a deleted user.
	ghost := e.user("presenter")
	gc := e.as(ghost)
	_ = e.st.DeleteUser(ctx, ghost.ID)
	expect(t, gc.get("/api/v1/auth/me"), http.StatusUnauthorized, "session of deleted user")
}

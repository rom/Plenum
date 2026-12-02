package server

// Test harness for the HTTP layer: every test gets its own SQLite database in
// t.TempDir(), a real *Server and an httptest.Server. Argon2id hashing is slow
// (64 MiB per hash; ~0.5 s under -race), so most clients are logged in by
// creating a login session directly in the store; the real login endpoint is
// exercised by the authentication tests.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

const testPassword = "Correct-Horse-42"

var (
	hashOnce   sync.Once
	sharedHash string
	userSeq    atomic.Int64
)

// pwHash returns an argon2id hash of testPassword, computed once per process.
func pwHash() string {
	hashOnce.Do(func() {
		h, err := auth.HashPassword(testPassword)
		if err != nil {
			panic(err)
		}
		sharedHash = h
	})
	return sharedHash
}

// testWeb is the fake embedded SPA.
func testWeb() fs.FS {
	return fstest.MapFS{
		"index.html":            {Data: []byte("<!doctype html><title>Plenum SPA</title>")},
		"assets/app-1a2b3c.js":  {Data: []byte("console.log('plenum')")},
		"assets/app-1a2b3c.css": {Data: []byte("body{margin:0}")},
		"favicon.svg":           {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)},
	}
}

type opt func(*config.Config)

type env struct {
	t   *testing.T
	cfg *config.Config
	st  *store.Store
	srv *Server
	ts  *httptest.Server
}

func testConfig(t *testing.T) *config.Config {
	cfg := config.Default()
	dir := t.TempDir()
	cfg.Storage.DataDir = dir
	cfg.Database.DSN = "file:" + filepath.Join(dir, "plenum.db") + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)"
	cfg.Auth.MFA.RequiredRoles = nil
	cfg.Auth.MFA.EncryptionKey = "test-encryption-key-0123456789abcdef-xyz"
	cfg.Live.BroadcastInterval = 20 * time.Millisecond
	cfg.Live.HeartbeatInterval = time.Second
	cfg.Limits = config.Limits{LoginPerMinute: 1000, JoinPerMinute: 100000, SubmitPerMinute: 100000, APIPerMinute: 100000}
	cfg.Monitoring.Token = "monitoring-token-0123456789"
	cfg.Logging.Level = "error"
	return cfg
}

func newEnv(t *testing.T, opts ...opt) *env { return newEnvWeb(t, testWeb(), opts...) }

func newEnvWeb(t *testing.T, web fs.FS, opts ...opt) *env {
	t.Helper()
	cfg := testConfig(t)
	for _, o := range opts {
		o(cfg)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	srv, err := New(ctx, cfg, slog.New(slog.DiscardHandler), st, web)
	if err != nil {
		_ = st.Close()
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	e := &env{t: t, cfg: cfg, st: st, srv: srv, ts: ts}
	t.Cleanup(func() {
		ts.CloseClientConnections()
		ts.Close()
		srv.Close()
		_ = st.Close()
	})
	return e
}

// user creates an account directly in the store (password = testPassword).
func (e *env) user(role string) *store.User {
	e.t.Helper()
	n := userSeq.Add(1)
	u := &store.User{Email: fmt.Sprintf("%s-%d@example.com", role, n), Name: fmt.Sprintf("%s %d", role, n), Role: role, PasswordHash: pwHash()}
	if err := e.st.CreateUser(context.Background(), u); err != nil {
		e.t.Fatalf("create user: %v", err)
	}
	return u
}

// client returns an anonymous client with a cookie jar that never follows redirects.
func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, hc: &http.Client{Jar: jar, Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// as returns a client logged in as u via a session created in the store
// (fast path that skips argon2 verification).
func (e *env) as(u *store.User) *client {
	e.t.Helper()
	c := e.client()
	c.u = u
	tok := auth.RandomToken(32)
	now := store.Now()
	us := &store.UserSession{IDHash: auth.HashToken(tok), UserID: u.ID, CSRF: auth.RandomToken(24), MFAPassed: true,
		CreatedAt: now, ExpiresAt: now + time.Hour.Milliseconds(), LastSeen: now, IP: "127.0.0.1"}
	if err := e.st.CreateUserSession(context.Background(), us); err != nil {
		e.t.Fatalf("create session: %v", err)
	}
	u0, _ := url.Parse(e.ts.URL)
	c.hc.Jar.SetCookies(u0, []*http.Cookie{{Name: e.cfg.Auth.CookieName, Value: tok, Path: "/"}})
	c.csrf = us.CSRF
	return c
}

func (e *env) presenter() *client { return e.as(e.user("presenter")) }
func (e *env) admin() *client     { return e.as(e.user("admin")) }
func (e *env) auditor() *client   { return e.as(e.user("auditor")) }

// login performs a real password login and stores the CSRF token.
func (e *env) login(email, password string) (*client, *resp) {
	c := e.client()
	r := c.post("/api/v1/auth/login", map[string]string{"email": email, "password": password})
	if r.code == http.StatusOK {
		var me meJSON
		r.decode(e.t, &me)
		c.csrf = me.CSRF
	}
	return c, r
}

type meJSON struct {
	User struct {
		ID         string `json:"id"`
		Email      string `json:"email"`
		Role       string `json:"role"`
		MFAEnabled bool   `json:"mfa_enabled"`
	} `json:"user"`
	Permissions   []string `json:"permissions"`
	CSRF          string   `json:"csrf"`
	MFARequired   bool     `json:"mfa_required"`
	MFAEnrollment bool     `json:"mfa_enrollment_required"`
}

type client struct {
	e      *env
	hc     *http.Client
	csrf   string
	bearer string
	u      *store.User
}

type resp struct {
	code    int
	hdr     http.Header
	body    []byte
	cookies []*http.Cookie
}

func (r *resp) decode(t testing.TB, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %d %q: %v", r.code, truncate(string(r.body), 300), err)
	}
}

func (r *resp) m(t testing.TB) map[string]any {
	t.Helper()
	var m map[string]any
	r.decode(t, &m)
	return m
}

func (r *resp) errCode() string {
	var e apiError
	_ = json.Unmarshal(r.body, &e)
	return e.Code
}

func (r *resp) String() string { return fmt.Sprintf("%d %s", r.code, truncate(string(r.body), 400)) }

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

type reqOpt func(*http.Request)

func withHeader(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }
func noCSRF() reqOpt                { return func(r *http.Request) { r.Header.Del("X-CSRF-Token") } }

// rawBody marks a body that is sent verbatim.
type rawBody []byte

func (c *client) do(method, path string, body any, opts ...reqOpt) *resp {
	var rd io.Reader
	ct := ""
	switch b := body.(type) {
	case nil:
	case rawBody:
		rd, ct = bytes.NewReader(b), "application/json"
	case string:
		rd, ct = strings.NewReader(b), "application/json"
	case io.Reader:
		rd = b
	default:
		js, err := json.Marshal(b)
		if err != nil {
			c.e.t.Errorf("marshal: %v", err)
			return &resp{code: -1}
		}
		rd, ct = bytes.NewReader(js), "application/json"
	}
	req, err := http.NewRequest(method, c.e.ts.URL+path, rd)
	if err != nil {
		c.e.t.Errorf("new request: %v", err)
		return &resp{code: -1}
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	for _, o := range opts {
		o(req)
	}
	res, err := c.hc.Do(req)
	if err != nil {
		c.e.t.Errorf("%s %s: %v", method, path, err)
		return &resp{code: -1}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return &resp{code: res.StatusCode, hdr: res.Header, body: b, cookies: res.Cookies()}
}

func (c *client) get(path string, o ...reqOpt) *resp         { return c.do("GET", path, nil, o...) }
func (c *client) post(path string, b any, o ...reqOpt) *resp { return c.do("POST", path, b, o...) }
func (c *client) put(path string, b any, o ...reqOpt) *resp  { return c.do("PUT", path, b, o...) }
func (c *client) del(path string, o ...reqOpt) *resp         { return c.do("DELETE", path, nil, o...) }

// must asserts the status code.
func must(t testing.TB, r *resp, want int) *resp {
	t.Helper()
	if r.code != want {
		t.Fatalf("want %d, got %s", want, r)
	}
	return r
}

func expect(t testing.TB, r *resp, want int, what string) {
	t.Helper()
	if r.code != want {
		t.Errorf("%s: want %d, got %s", what, want, r)
	}
}

// multipartBody builds a multipart/form-data body with one file and extra fields.
func multipartBody(field, filename string, data []byte, fields map[string]string) (io.Reader, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if field != "" {
		fw, _ := mw.CreateFormFile(field, filename)
		_, _ = fw.Write(data)
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func (c *client) upload(path, field, filename string, data []byte, fields map[string]string) *resp {
	body, ct := multipartBody(field, filename, data, fields)
	return c.do("POST", path, body, withHeader("Content-Type", ct))
}

// ---- content helpers ----

type presJSON struct {
	ID         string         `json:"id"`
	OwnerID    string         `json:"owner_id"`
	Title      string         `json:"title"`
	ThemeID    string         `json:"theme_id"`
	SlideCount int            `json:"slide_count"`
	Settings   map[string]any `json:"settings"`
	Slides     []struct {
		ID       string          `json:"id"`
		Type     string          `json:"type"`
		Position int             `json:"position"`
		Config   json.RawMessage `json:"config"`
	} `json:"slides"`
}

func (p presJSON) slideIDs() []string {
	var ids []string
	for _, s := range p.Slides {
		ids = append(ids, s.ID)
	}
	return ids
}

// importDeck creates a presentation from a JSON deck and returns it.
func (c *client) importDeck(t testing.TB, deck any) presJSON {
	t.Helper()
	js, _ := json.Marshal(deck)
	r := must(t, c.post("/api/v1/presentations/import", rawBody(js)), http.StatusCreated)
	var p presJSON
	r.decode(t, &p)
	return p
}

type sessJSON struct {
	ID             string `json:"id"`
	PresentationID string `json:"presentation_id"`
	OwnerID        string `json:"owner_id"`
	Code           string `json:"code"`
	Status         string `json:"status"`
}

func (c *client) startSession(t testing.TB, pid string) sessJSON {
	t.Helper()
	r := c.post("/api/v1/presentations/"+pid+"/sessions", nil)
	if r.code != http.StatusCreated && r.code != http.StatusOK {
		t.Fatalf("start session: %s", r)
	}
	var s sessJSON
	r.decode(t, &s)
	return s
}

func (c *client) control(t testing.TB, sid string, ctl map[string]any) *resp {
	t.Helper()
	return c.post("/api/v1/sessions/"+sid+"/control", ctl)
}

// audience returns a fresh participant client (bearer token, no cookies).
func (e *env) audience(t testing.TB, code, nick string, o ...reqOpt) *client {
	t.Helper()
	c := &client{e: e, hc: &http.Client{Timeout: 20 * time.Second}}
	r := must(t, c.post("/api/v1/join/"+code, map[string]string{"nickname": nick}, o...), http.StatusOK)
	var j struct {
		Token string `json:"token"`
	}
	r.decode(t, &j)
	if j.Token == "" {
		t.Fatal("join returned no token")
	}
	c.bearer = j.Token
	return c
}

func (c *client) answer(code, slideID string, payload any) *resp {
	return c.post("/api/v1/join/"+code+"/answer", map[string]any{"slide_id": slideID, "payload": payload})
}

// ---- SSE ----

type sseStream struct {
	res    *http.Response
	br     *bufio.Reader
	cancel context.CancelFunc
}

// stream opens an SSE endpoint; the returned stream is closed at test end.
func (c *client) stream(t testing.TB, path string, timeout time.Duration) (*sseStream, *resp) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	req, _ := http.NewRequestWithContext(ctx, "GET", c.e.ts.URL+path, nil)
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	hc := &http.Client{Jar: c.hc.Jar}
	res, err := hc.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("stream %s: %v", path, err)
	}
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		cancel()
		return nil, &resp{code: res.StatusCode, hdr: res.Header, body: b}
	}
	s := &sseStream{res: res, br: bufio.NewReader(res.Body), cancel: cancel}
	t.Cleanup(s.close)
	return s, &resp{code: res.StatusCode, hdr: res.Header}
}

func (s *sseStream) close() {
	s.cancel()
	_ = s.res.Body.Close()
}

// next returns the data of the next `event: snapshot` message.
func (s *sseStream) next() (map[string]any, error) {
	event := ""
	for {
		line, err := s.br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: ") && event == "snapshot":
			var m map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &m); err != nil {
				return nil, err
			}
			return m, nil
		case line == "":
			event = ""
		}
	}
}

// until reads snapshots until pred matches.
func (s *sseStream) until(t testing.TB, pred func(map[string]any) bool) map[string]any {
	t.Helper()
	for {
		m, err := s.next()
		if err != nil {
			t.Fatalf("stream ended before condition: %v", err)
		}
		if pred(m) {
			return m
		}
	}
}

// ---- small JSON path helpers ----

func jget(v any, keys ...any) any {
	for _, k := range keys {
		switch kk := k.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = m[kk]
		case int:
			a, ok := v.([]any)
			if !ok || kk >= len(a) {
				return nil
			}
			v = a[kk]
		}
	}
	return v
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) int {
	f, _ := v.(float64)
	return int(f)
}

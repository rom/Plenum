package server

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/mail"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
)

type env struct {
	t     *testing.T
	cfg   *config.Config
	st    *store.Store
	lm    *live.Manager
	srv   *Server
	ts    *httptest.Server
	logs  *bytes.Buffer
	admin *client
	db    string
	logMu *sync.Mutex
	mail  *mail.Memory // receives e-mail when cfg.Mail.Host is set
}

type envOpt func(*config.Config)

func newEnv(t *testing.T, opts ...envOpt) *env {
	t.Helper()
	cfg := config.Default()
	cfg.Live.BroadcastInterval = 20 * time.Millisecond
	cfg.Live.PersistInterval = 50 * time.Millisecond
	cfg.RateLimit.Enabled = false
	cfg.Auth.PasswordMinLength = 12
	for _, o := range opts {
		o(cfg)
	}
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "s.db")
	st, err := store.Open(ctx, "sqlite", "file:"+dbPath, store.Options{MaxOpenConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	sw := &syncWriter{w: logs}
	log := slog.New(slog.NewTextHandler(sw, &slog.HandlerOptions{Level: slog.LevelDebug}))
	lm := live.NewManager(live.Config{BroadcastInterval: cfg.Live.BroadcastInterval, HeartbeatInterval: time.Second,
		PersistInterval: cfg.Live.PersistInterval, IdleUnloadAfter: time.Hour, MaxParticipants: cfg.Live.MaxParticipants,
		MaxOpenTextPerSlide: 100, MaxQuestionsPerSession: 100, Durability: live.Durability(cfg.Live.Durability),
		CommitTimeout: cfg.Live.CommitTimeout}, st, moderation.New(nil, nil), log)
	tpl := &model.Presentation{Title: "Template", Slides: []model.Slide{{Type: model.WordCloud, Title: "One word"}}}
	model.Normalize(tpl)
	mem := &mail.Memory{}
	var mailer mail.Sender
	if cfg.Mail.Host != "" {
		mailer = mem
	}
	srv := New(Deps{Config: cfg, Source: testSource(cfg), Store: st, Live: lm, Log: log, Secret: []byte("0123456789abcdef0123456789abcdef"),
		Templates: []Template{{ID: "tpl", Presentation: tpl}}, Version: "test", Mailer: mailer})
	ts := httptest.NewServer(srv)
	e := &env{t: t, cfg: cfg, st: st, lm: lm, srv: srv, ts: ts, logs: logs, db: dbPath, logMu: &sw.mu, mail: mem}
	t.Cleanup(func() {
		ts.CloseClientConnections()
		ts.Close()
		srv.FlushMail(5 * time.Second)
		srv.CloseRehearsals()
		lm.Close()
		st.Close()
	})
	if cfg.Auth.LocalEnabled {
		e.admin = e.user("admin@example.com", auth.RoleAdmin)
	}
	return e
}

// logText returns the captured log output (safe while the server runs).
func (e *env) logText() string {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	return e.logs.String()
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(b)
}

const testPassword = "correct horse battery"

// user creates an account and returns a logged-in client.
func (e *env) user(email, role string) *client {
	e.t.Helper()
	if _, err := CreateUser(context.Background(), e.st, 12, NewUserInput(email, "Test", role, testPassword)); err != nil {
		e.t.Fatal(err)
	}
	c := e.client()
	if r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword}); r.code != 200 {
		e.t.Fatalf("login %s: %d %s", email, r.code, r.body)
	}
	c.refreshCSRF()
	return c
}

type client struct {
	e       *env
	hc      *http.Client
	csrf    string
	headers map[string]string
	// retryBusy makes the client retry a 503 "busy" answer for a bounded
	// time, as real clients do (it comes with Retry-After). Cluster tests
	// set it: their 600 ms lease can lapse briefly on an overloaded runner.
	retryBusy bool
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, hc: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		headers: map[string]string{}}
}

type resp struct {
	code   int
	body   []byte
	header http.Header
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %q: %v", r.body, err)
	}
}

func (r resp) errCode() string {
	var e struct {
		Error apiError `json:"error"`
	}
	_ = json.Unmarshal(r.body, &e)
	return e.Error.Code
}

func (c *client) raw(method, path string, body io.Reader, hdr map[string]string) resp {
	c.e.t.Helper()
	req, _ := http.NewRequest(method, c.e.ts.URL+path, body)
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	var payload []byte
	if c.retryBusy && body != nil {
		payload, _ = io.ReadAll(body)
		req.Body = io.NopCloser(bytes.NewReader(payload))
		req.ContentLength = int64(len(payload))
	}
	r := c.send(req)
	for deadline := time.Now().Add(5 * time.Second); c.retryBusy && r.errCode() == "busy" &&
		r.code == http.StatusServiceUnavailable && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
		if payload != nil {
			req.Body = io.NopCloser(bytes.NewReader(payload))
		}
		r = c.send(req)
	}
	return r
}

func (c *client) send(req *http.Request) resp {
	c.e.t.Helper()
	res, err := c.hc.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{code: res.StatusCode, body: b, header: res.Header}
}

func (c *client) do(method, path string, v any) resp {
	c.e.t.Helper()
	var body io.Reader
	hdr := map[string]string{}
	if v != nil {
		switch x := v.(type) {
		case string:
			body = strings.NewReader(x)
		default:
			b, _ := json.Marshal(v)
			body = bytes.NewReader(b)
		}
		hdr["Content-Type"] = "application/json"
	}
	return c.raw(method, path, body, hdr)
}

func (c *client) refreshCSRF() {
	var me meResponse
	r := c.do("GET", "/api/v1/auth/me", nil)
	r.json(c.e.t, &me)
	c.csrf = me.CSRF
}

// createPres creates a presentation from a document and returns it.
func (c *client) createPres(p *model.Presentation) *model.Presentation {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/presentations/import", p)
	if r.code != 201 {
		c.e.t.Fatalf("import: %d %s", r.code, r.body)
	}
	var out model.Presentation
	r.json(c.e.t, &out)
	return &out
}

func (c *client) control(id string, ctl live.Control) resp {
	return c.do("POST", "/api/v1/presentations/"+id+"/live", ctl)
}

// participant is an anonymous audience member.
type participant struct {
	*client
	code, token, id string
}

func (e *env) join(code string) *participant {
	e.t.Helper()
	c := e.client()
	r := c.do("POST", "/api/v1/join", map[string]string{"code": code})
	if r.code != 200 {
		e.t.Fatalf("join: %d %s", r.code, r.body)
	}
	var j joinResponse
	r.json(e.t, &j)
	c.headers[participantHeader] = j.Token
	return &participant{client: c, code: code, token: j.Token, id: j.Participant}
}

func (p *participant) respond(slide string, a model.Answer) resp {
	return p.do("POST", "/api/v1/live/"+p.code+"/respond", map[string]any{"slide_id": slide, "answer": a})
}

func quizDeck() *model.Presentation {
	return &model.Presentation{Title: "Deck åäö", Settings: model.Settings{QAEnabled: true, Reactions: true, Nicknames: true},
		Slides: []model.Slide{
			{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{{ID: "a", Label: "=cmd|' /C calc'!A0"}, {ID: "b", Label: "B"}}},
			{ID: "wc", Type: model.WordCloud, Title: "Words"},
			{ID: "ot", Type: model.OpenText, Title: "Thoughts?"},
			{ID: "qz", Type: model.Quiz, Title: "Quiz", Options: []model.Option{{ID: "a", Label: "Yes"}, {ID: "b", Label: "No"}}, Correct: []string{"a"}},
			{ID: "lb", Type: model.Leaderboard, Title: "Top"},
		}}
}

// ---- fake OpenID Connect provider ----

type fakeIdP struct {
	srv    *httptest.Server
	key    *rsa.PrivateKey
	mu     sync.Mutex
	nonce  string
	claims map[string]any
	fail   bool
}

func newIdP(t *testing.T) *fakeIdP {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{key: key, claims: map[string]any{}}
	mux := http.NewServeMux()
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/auth", "token_endpoint": f.srv.URL + "/token",
			"jwks_uri": f.srv.URL + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"},
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		b64 := base64.RawURLEncoding.EncodeToString
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.fail || r.Form.Get("code") != "good-code" || r.Form.Get("code_verifier") == "" {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		claims := map[string]any{"iss": f.srv.URL, "aud": "plenum", "sub": "user-1", "exp": time.Now().Add(time.Hour).Unix(),
			"iat": time.Now().Unix(), "nonce": f.nonce, "email": "sso@example.com", "email_verified": true, "name": "SSO User"}
		for k, v := range f.claims {
			claims[k] = v
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": f.sign(claims)})
	})
	return f
}

func (f *fakeIdP) sign(claims map[string]any) string {
	b64 := base64.RawURLEncoding.EncodeToString
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	p, _ := json.Marshal(claims)
	unsigned := b64(h) + "." + b64(p)
	sum := sha256.Sum256([]byte(unsigned))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	return unsigned + "." + b64(sig)
}

// oidcLogin runs the browser part of the flow and returns the callback
// response.
func (f *fakeIdP) login(t *testing.T, c *client, code string) resp {
	t.Helper()
	r := c.raw("GET", "/api/v1/auth/oidc/start", nil, nil)
	if r.code != 302 {
		t.Fatalf("start: %d %s", r.code, r.body)
	}
	loc, _ := url.Parse(r.header.Get("Location"))
	q := loc.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		t.Fatal("PKCE missing")
	}
	f.mu.Lock()
	f.nonce = q.Get("nonce")
	f.mu.Unlock()
	return c.raw("GET", "/api/v1/auth/oidc/callback?state="+url.QueryEscape(q.Get("state"))+"&code="+code, nil, nil)
}

// flipLast changes the last character of a token to a different one. A fixed
// replacement such as "A" would leave the token unchanged whenever it already
// ended in that character.
func flipLast(tok string) string {
	c := byte('A')
	if tok[len(tok)-1] == c {
		c = 'B'
	}
	return tok[:len(tok)-1] + string(c)
}

// testSource is the configuration file of a test server: the test's
// configuration, with the shortcuts tests take that the file rules do not
// allow (very short broadcast intervals, a cluster on SQLite) set back.
// Those keys only apply after a restart, so the running server keeps the
// test's values.
func testSource(cfg *config.Config) *config.Source {
	c := *cfg
	c.Live.BroadcastInterval = max(c.Live.BroadcastInterval, 50*time.Millisecond)
	c.Cluster = config.Default().Cluster
	return config.SourceOf(&c)
}

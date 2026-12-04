package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/integrations"
	"github.com/rom/plenum/internal/integrations/googletest"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/store"
)

const testDeckID = "1DeckAbCdEfGhIjKl"

type googleEnv struct {
	*env
	fake *googletest.Fake
}

func newGoogleEnv(t *testing.T, opts ...envOpt) *googleEnv {
	opts = append([]envOpt{func(c *config.Config) {
		c.Server.PublicURL = "https://plenum.example.org"
		c.Integrations.Google.ClientID = "fake-client.apps.googleusercontent.com"
		c.Integrations.Google.ClientSecret = "fake-secret"
	}}, opts...)
	e := newEnv(t, opts...)
	f := googletest.New(t.Cleanup)
	if e.srv.d().google == nil {
		t.Fatal("google import not configured")
	}
	e.srv.d().google.client = f.Client(e.srv.googleRedirectURL())
	f.AddFile(testDeckID, googletest.File{Name: "Quarterly review", MimeType: integrations.GoogleSlidesMIME, Data: makePPTX(t, slideXML, slideXML)})
	return &googleEnv{env: e, fake: f}
}

func deckLink(id string) string { return "https://docs.google.com/presentation/d/" + id + "/edit" }

// start begins an import and plays the user's consent at the fake.
func (ge *googleEnv) start(c *client, id string) (state, code string) {
	ge.t.Helper()
	r := c.do("POST", "/api/v1/integrations/google/start", map[string]any{"url": deckLink(id), "language": "sv"})
	var out struct {
		AuthURL string `json:"auth_url"`
	}
	r.json(ge.t, &out)
	if r.code != 200 || !strings.HasPrefix(out.AuthURL, ge.fake.URL("/o/oauth2/v2/auth")) {
		ge.t.Fatalf("start: %d %s", r.code, r.body)
	}
	code, state, err := ge.fake.Authorize(out.AuthURL)
	if err != nil {
		ge.t.Fatal(err)
	}
	return state, code
}

func TestGoogleImport_LogicImportsDeck(t *testing.T) {
	ge := newGoogleEnv(t)
	presenter := ge.user("p@example.com", auth.RolePresenter)
	state, code := ge.start(presenter, testDeckID)
	r := presenter.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": state, "code": code})
	var p model.Presentation
	r.json(t, &p)
	if r.code != 201 || p.ID == "" || len(p.Slides) < 3 || p.Settings.Language != "sv" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if got := presenter.do("GET", "/api/v1/presentations/"+p.ID, nil); got.code != 200 {
		t.Fatalf("owner cannot read: %d", got.code)
	}
	// The token was revoked after the import and never stored.
	if len(ge.fake.Revoked()) != 1 {
		t.Fatalf("revoked: %v", ge.fake.Revoked())
	}
	logs := ge.logText()
	for _, a := range []string{"google_import.start", "google_import.fetch", "presentation.google_import"} {
		if !strings.Contains(logs, a) {
			t.Errorf("not audited: %s", a)
		}
	}
	if strings.Contains(logs, "ya29.") || strings.Contains(logs, code) {
		t.Fatal("token or code logged")
	}
	// The state is single-use.
	if r := presenter.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": state, "code": code}); r.code != 400 || r.errCode() != "state_invalid" {
		t.Fatalf("replay: %d %s", r.code, r.body)
	}
	// Other link forms.
	for _, link := range []string{testDeckID, "https://drive.google.com/file/d/" + testDeckID + "/view"} {
		if r := presenter.do("POST", "/api/v1/integrations/google/start", map[string]any{"url": link}); r.code != 200 {
			t.Errorf("%s: %d", link, r.code)
		}
	}
}

func TestGoogleImport_SecurityStateBinding(t *testing.T) {
	ge := newGoogleEnv(t)
	presenter := ge.user("p@example.com", auth.RolePresenter)
	other := ge.user("o@example.com", auth.RolePresenter)
	finish := func(c *client, state, code string) resp {
		return c.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": state, "code": code})
	}
	// Another account cannot complete someone's flow (login CSRF or a
	// stolen callback URL), and the state is burnt.
	state, code := ge.start(presenter, testDeckID)
	if r := finish(other, state, code); r.code != 400 || r.errCode() != "state_invalid" {
		t.Fatalf("other user: %d %s", r.code, r.body)
	}
	if r := finish(presenter, state, code); r.code != 400 {
		t.Fatalf("burnt state: %d", r.code)
	}
	// The same account in another login session cannot either.
	state, code = ge.start(presenter, testDeckID)
	if r := finish(ge.login("p@example.com"), state, code); r.code != 400 || r.errCode() != "state_invalid" {
		t.Fatalf("other session: %d %s", r.code, r.body)
	}
	// Unknown, malformed and expired states.
	for _, st := range []string{"", "nope", strings.Repeat("a", 200)} {
		if r := finish(presenter, st, code); r.code != 400 || r.errCode() != "state_invalid" {
			t.Errorf("state %.10q: %d %s", st, r.code, r.body)
		}
	}
	state, code = ge.start(presenter, testDeckID)
	ge.srv.now = func() time.Time { return time.Now().Add(googleStateTTL + time.Minute) }
	if r := finish(presenter, state, code); r.code != 400 || r.errCode() != "state_invalid" {
		t.Fatalf("expired: %d %s", r.code, r.body)
	}
	ge.srv.now = time.Now
	// PKCE: a code that was issued for another flow's challenge (an
	// injected or intercepted code) fails at Google's token endpoint.
	stateA, _ := ge.start(presenter, testDeckID)
	_, codeB := ge.start(presenter, testDeckID)
	if r := finish(presenter, stateA, codeB); r.code != 502 || r.errCode() != "google_token" {
		t.Fatalf("PKCE mismatch: %d %s", r.code, r.body)
	}
	// The user cancelled at Google.
	state, _ = ge.start(presenter, testDeckID)
	if r := presenter.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": state, "error": "access_denied"}); r.code != 400 || r.errCode() != "google_denied" {
		t.Fatalf("denied: %d %s", r.code, r.body)
	}
	if !strings.Contains(ge.logText(), "google_import.finish") || !strings.Contains(ge.logText(), "outcome=denied") {
		t.Fatal("refusals not audited")
	}
	if len(ge.fake.Revoked()) != 0 {
		t.Fatal("no token should have been issued")
	}
}

func TestGoogleImport_NegativeDownloads(t *testing.T) {
	ge := newGoogleEnv(t)
	presenter := ge.user("p@example.com", auth.RolePresenter)
	ge.fake.AddFile("sheet0123456789", googletest.File{Name: "Budget", MimeType: "application/vnd.google-apps.spreadsheet"})
	ge.fake.AddFile("bigdeck01234567", googletest.File{Name: "Big", MimeType: integrations.GoogleSlidesMIME, Data: make([]byte, 2<<20)})
	ge.fake.AddFile("evildeck0123456", googletest.File{Name: "Evil", MimeType: integrations.GoogleSlidesMIME, ExportRedirect: "https://evil.test/deck"})
	ge.fake.AddFile("htmldeck0123456", googletest.File{Name: "Html", MimeType: integrations.GoogleSlidesMIME, Data: []byte("<html>")})
	ge.fake.AddFile("zipdeck01234567", googletest.File{Name: "Zip", MimeType: integrations.GoogleSlidesMIME, Data: []byte("PK\x03\x04 broken")})
	for id, want := range map[string][2]any{
		"sheet0123456789": {422, "unsupported"},
		"bigdeck01234567": {413, "too_large"},
		"evildeck0123456": {403, "host_not_allowed"},
		"htmldeck0123456": {422, "unsupported"},
		"zipdeck01234567": {422, "unsupported"},
		"missing01234567": {403, "google_no_access"},
	} {
		state, code := ge.start(presenter, id)
		r := presenter.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": state, "code": code})
		if r.code != want[0] || r.errCode() != want[1] {
			t.Errorf("%s: %d %s", id, r.code, r.body)
		}
	}
	// Every token was revoked, also after failures.
	if n := len(ge.fake.Revoked()); n != 6 {
		t.Fatalf("revoked %d tokens", n)
	}
	// Token endpoint failures.
	state, code := ge.start(presenter, testDeckID)
	ge.fake.FailTokens(500)
	if r := presenter.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": state, "code": code}); r.code != 502 || r.errCode() != "google_token" {
		t.Fatalf("token error: %d %s", r.code, r.body)
	}
	// Google unreachable for the download.
	ge.fake.FailTokens(0)
	state, code = ge.start(presenter, testDeckID)
	ge.srv.d().google.client.DriveURL = "https://unknown.invalid/drive/v3"
	if r := presenter.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": state, "code": code}); r.code != 502 || r.errCode() != "fetch_failed" {
		t.Fatalf("unreachable: %d %s", r.code, r.body)
	}
}

func TestGoogleImport_LogicDriveFileScopeMessage(t *testing.T) {
	ge := newGoogleEnv(t, func(c *config.Config) { c.Integrations.Google.Scope = config.GoogleScopeFile })
	presenter := ge.user("p@example.com", auth.RolePresenter)
	state, code := ge.start(presenter, "missing01234567")
	r := presenter.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": state, "code": code})
	if r.code != 403 || !strings.Contains(string(r.body), "Open with") {
		t.Fatalf("%d %s", r.code, r.body)
	}
}

func TestGoogleImport_SecurityAuthzAndInput(t *testing.T) {
	ge := newGoogleEnv(t)
	body := map[string]any{"url": deckLink(testDeckID)}
	analyst := ge.user("a@example.com", auth.RoleAnalyst)
	for _, p := range []string{"/api/v1/integrations/google/start", "/api/v1/integrations/google/finish"} {
		if r := analyst.do("POST", p, body); r.code != 403 {
			t.Errorf("analyst %s: %d", p, r.code)
		}
		if r := ge.client().do("POST", p, body); r.code != 401 {
			t.Errorf("anonymous %s: %d", p, r.code)
		}
		nocsrf := *ge.admin
		nocsrf.csrf = ""
		if r := nocsrf.do("POST", p, body); r.code != 403 {
			t.Errorf("csrf %s: %d", p, r.code)
		}
	}
	for _, link := range []string{"", "https://evil.example/presentation/d/" + testDeckID, "http://docs.google.com/presentation/d/" + testDeckID, "javascript:alert(1)"} {
		if r := ge.admin.do("POST", "/api/v1/integrations/google/start", map[string]any{"url": link}); r.code != 400 || r.errCode() != "bad_url" {
			t.Errorf("%q: %d %s", link, r.code, r.body)
		}
	}
	for _, b := range []any{"nope", `{"url":"x","evil":1}`} {
		for _, p := range []string{"/api/v1/integrations/google/start", "/api/v1/integrations/google/finish"} {
			if r := ge.admin.do("POST", p, b); r.code != 400 {
				t.Errorf("%s %v: %d", p, b, r.code)
			}
		}
	}
	if r := ge.admin.do("POST", "/api/v1/integrations/google/finish", map[string]any{"state": "x", "code": strings.Repeat("c", 3000)}); r.code != 400 {
		t.Fatalf("long code: %d", r.code)
	}
	// Pending states per user are bounded.
	for i := 0; i < store.MaxOAuthStates; i++ {
		ge.admin.do("POST", "/api/v1/integrations/google/start", body)
	}
	if r := ge.admin.do("POST", "/api/v1/integrations/google/start", body); r.code != 429 {
		t.Fatalf("state limit: %d", r.code)
	}
	// The per-user import rate limit applies.
	ge.srv.d().integ.presentLim = ratelimit.New(1, 1, 10)
	presenter := ge.user("p@example.com", auth.RolePresenter)
	presenter.do("POST", "/api/v1/integrations/google/start", body)
	if r := presenter.do("POST", "/api/v1/integrations/google/start", body); r.code != 429 {
		t.Fatalf("rate limit: %d", r.code)
	}
	// Expired states are purged with the rest.
	ge.srv.now = func() time.Time { return time.Now().Add(time.Hour) }
	ge.srv.purge(t.Context())
	if n, _ := ge.st.PurgeOAuthStates(t.Context(), time.Now().Add(time.Hour).UnixMilli()); n != 0 {
		t.Fatalf("%d states left", n)
	}
}

func TestGoogleImport_NegativeNotConfigured(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/api/v1/integrations/google/start", "/api/v1/integrations/google/finish"} {
		if r := e.admin.do("POST", p, map[string]any{"url": deckLink(testDeckID)}); r.code != 404 || r.errCode() != "not_configured" {
			t.Errorf("%s: %d %s", p, r.code, r.body)
		}
	}
	var info map[string]json.RawMessage
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	var flags map[string]bool
	_ = json.Unmarshal(info["integrations"], &flags)
	if flags["google_import"] || !flags["embed"] || flags["powerpoint"] {
		t.Fatalf("flags: %s", info["integrations"])
	}
}

func TestGoogleImport_LogicVerifier(t *testing.T) {
	g := &googleImport{pkceKey: []byte("k")}
	v := g.verifier("state")
	if len(v) != 43 || v != g.verifier("state") || v == g.verifier("other") || strings.ContainsAny(v, "+/=") {
		t.Fatalf("%q", v)
	}
	if stateID("a") == stateID("b") || len(stateID("a")) != 64 {
		t.Fatal("state id")
	}
}

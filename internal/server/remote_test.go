package server

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

type remoteEnv struct {
	*env
	owner *client
	pres  *model.Presentation
	link  remoteLink
}

func newRemoteEnv(t *testing.T) *remoteEnv {
	e := newEnv(t)
	owner := e.user("owner@example.com", auth.RolePresenter)
	deck := quizDeck()
	deck.Slides[0].Notes = "Say hello"
	p := owner.createPres(deck)
	re := &remoteEnv{env: e, owner: owner, pres: p}
	re.link = re.create(owner)
	return re
}

func (re *remoteEnv) create(c *client) remoteLink {
	re.t.Helper()
	r := c.do("POST", "/api/v1/presentations/"+re.pres.ID+"/remote", map[string]any{})
	if r.code != 201 {
		re.t.Fatalf("create remote: %d %s", r.code, r.body)
	}
	if r.header.Get("Cache-Control") != "no-store" {
		re.t.Fatal("remote link cacheable")
	}
	var l remoteLink
	r.json(re.t, &l)
	return l
}

// remote calls the remote API with a token.
func (re *remoteEnv) remote(method, path, tok string, body any) resp {
	re.t.Helper()
	c := re.client()
	c.headers[remoteHeader] = tok
	return c.do(method, path, body)
}

func TestRemote_CreateAndControl(t *testing.T) {
	re := newRemoteEnv(t)
	l := re.link
	if !strings.HasPrefix(l.URL, "http://localhost:8080/remote#") || !strings.HasSuffix(l.URL, l.Token) {
		t.Fatalf("url: %s", l.URL)
	}
	if !strings.HasPrefix(l.QR, "data:image/svg+xml;base64,") {
		t.Fatal("qr")
	}
	ttl := time.Until(time.UnixMilli(l.ExpiresAt))
	if ttl < 11*time.Hour || ttl > 12*time.Hour+time.Minute {
		t.Fatalf("expiry in %v", ttl)
	}
	r := re.remote("GET", "/api/v1/remote", l.Token, nil)
	if r.code != 200 || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("state: %d", r.code)
	}
	var f live.PresenterFrame
	r.json(t, &f)
	if f.ID != re.pres.ID || f.Slide == nil || f.Slide.Notes != "Say hello" || strings.Contains(string(r.body), "remote_key") {
		t.Fatalf("frame: %s", r.body)
	}
	for _, a := range []live.Control{{Action: "start"}, {Action: "next"}, {Action: "show_results"}, {Action: "lock"}, {Action: "goto", Index: 3}, {Action: "restart_timer"}, {Action: "reveal"}, {Action: "prev"}} {
		if r := re.remote("POST", "/api/v1/remote/control", l.Token, a); r.code != 200 {
			t.Fatalf("%s: %d %s", a.Action, r.code, r.body)
		}
	}
	re.remote("GET", "/api/v1/remote", l.Token, nil).json(t, &f)
	if !f.State.Active || f.State.SlideIndex != 2 {
		t.Fatalf("state: %+v", f.State)
	}
	if !strings.Contains(re.logText(), "remote.create") || !strings.Contains(re.logText(), "live.next") {
		t.Fatal("not audited")
	}
	// Moderation: a participant question approved and hidden from the phone.
	pt := re.join(re.pres.Code)
	var q struct {
		ID string `json:"id"`
	}
	pt.do("POST", "/api/v1/live/"+re.pres.Code+"/questions", map[string]any{"text": "Why?"}).json(t, &q)
	for _, st := range []string{"visible", "answered", "hidden"} {
		if r := re.remote("POST", "/api/v1/remote/control", l.Token, live.Control{Action: "question_status", Target: q.ID, Status: st}); r.code != 200 {
			t.Fatalf("%s: %d %s", st, r.code, r.body)
		}
	}
	if r := re.remote("POST", "/api/v1/remote/control", l.Token, live.Control{Action: "question_status", Target: "nope", Status: "visible"}); r.code != 404 {
		t.Fatalf("unknown question: %d", r.code)
	}
}

func TestRemote_DeniedActionsAndInput(t *testing.T) {
	re := newRemoteEnv(t)
	tok := re.link.Token
	for _, a := range []string{"reset", "reset_all", "question_delete", "entry_status", "hide_word", "show_word", "grade", "", "drop_tables"} {
		if r := re.remote("POST", "/api/v1/remote/control", tok, live.Control{Action: a}); r.code != 403 {
			t.Errorf("%q: %d", a, r.code)
		}
	}
	for _, st := range []string{"pending", "bogus", ""} {
		if r := re.remote("POST", "/api/v1/remote/control", tok, live.Control{Action: "question_status", Target: "x", Status: st}); r.code != 400 {
			t.Errorf("status %q: %d", st, r.code)
		}
	}
	for _, body := range []any{"nope", `{"action":"next"}{}`, `{"action":"next","evil":1}`, `{"action":"` + strings.Repeat("a", 5000) + `"}`} {
		if r := re.remote("POST", "/api/v1/remote/control", tok, body); r.code != 400 && r.code != 413 {
			t.Errorf("%.40v: %d", body, r.code)
		}
	}
	if r := re.remote("POST", "/api/v1/remote/control", tok, live.Control{Action: "goto", Index: 99}); r.code != 400 {
		t.Fatalf("goto out of range: %d", r.code)
	}
	if !strings.Contains(re.logText(), "remote.denied") {
		t.Fatal("denied action not audited")
	}
}

func TestRemote_TokenValidation(t *testing.T) {
	re := newRemoteEnv(t)
	tok := re.link.Token
	other := re.owner.createPres(quizDeck())
	key := re.lm.Loaded(re.pres.ID).RemoteKey()
	future := time.Now().Add(time.Hour)
	bad := map[string]string{
		"missing":         "",
		"garbage":         "abc",
		"truncated":       tok[:len(tok)-3],
		"flipped":         flipLast(tok),
		"participant":     re.join(re.pres.Code).token,
		"foreign signer":  auth.NewSigner([]byte("another secret, 32 bytes long!!!"), "remote").Sign("r1:" + re.pres.ID + ":x:1:" + key),
		"wrong version":   re.srv.remote.Sign("r0:" + re.pres.ID + ":u:" + "9999999999:" + key),
		"other pres":      re.srv.signRemote(other.ID, re.owner.me().User.ID, key, future),
		"bad ids":         re.srv.remote.Sign("r1:a b:c:9999999999:" + key),
		"bad expiry":      re.srv.remote.Sign("r1:" + re.pres.ID + ":" + re.owner.me().User.ID + ":soon:" + key),
		"empty key":       re.srv.signRemote(re.pres.ID, re.owner.me().User.ID, "", future),
		"wrong key":       re.srv.signRemote(re.pres.ID, re.owner.me().User.ID, "stale", future),
		"unknown user":    re.srv.signRemote(re.pres.ID, "nobody", key, future),
		"unknown pres":    re.srv.signRemote("nopres", re.owner.me().User.ID, key, future),
		"too many fields": re.srv.remote.Sign("r1:" + re.pres.ID + ":" + re.owner.me().User.ID + ":9999999999:" + key + ":x"),
	}
	for name, tk := range bad {
		if r := re.remote("GET", "/api/v1/remote", tk, nil); r.code != 401 || r.errCode() != "remote_invalid" {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
		if r := re.remote("POST", "/api/v1/remote/control", tk, live.Control{Action: "next"}); r.code != 401 {
			t.Errorf("%s control: %d", name, r.code)
		}
	}
	// A valid token in the query string only works for GET (event stream).
	c := re.client()
	if r := c.do("GET", "/api/v1/remote?t="+tok, nil); r.code != 200 {
		t.Fatalf("query GET: %d", r.code)
	}
	if r := c.do("POST", "/api/v1/remote/control?t="+tok, live.Control{Action: "next"}); r.code != 401 {
		t.Fatalf("query POST: %d", r.code)
	}
	// Cross-site POSTs are refused even with a valid token.
	if r := re.remote("POST", "/api/v1/remote/control", tok, nil); r.code == 403 {
		t.Fatal("empty body should not be a CSRF error")
	}
	cs := re.client()
	cs.headers[remoteHeader] = tok
	if r := cs.raw("POST", "/api/v1/remote/control", strings.NewReader(`{"action":"next"}`), map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}); r.code != 403 {
		t.Fatalf("cross-origin: %d", r.code)
	}
}

func TestRemote_Expiry(t *testing.T) {
	re := newRemoteEnv(t)
	tok := re.link.Token
	exp := time.UnixMilli(re.link.ExpiresAt)
	re.srv.now = func() time.Time { return exp.Add(-time.Second) }
	if r := re.remote("GET", "/api/v1/remote", tok, nil); r.code != 200 {
		t.Fatalf("just before expiry: %d", r.code)
	}
	re.srv.now = func() time.Time { return exp }
	if r := re.remote("GET", "/api/v1/remote", tok, nil); r.code != 401 {
		t.Fatalf("at expiry: %d", r.code)
	}
	re.srv.now = func() time.Time { return exp.Add(13 * time.Hour) }
	if r := re.remote("POST", "/api/v1/remote/control", tok, live.Control{Action: "next"}); r.code != 401 {
		t.Fatalf("after expiry: %d", r.code)
	}
}

func TestRemote_RevokeSurvivesReload(t *testing.T) {
	re := newRemoteEnv(t)
	old := re.link.Token
	second := re.create(re.owner).Token
	if r := re.remote("GET", "/api/v1/remote", second, nil); r.code != 200 {
		t.Fatal("second link")
	}
	if r := re.remote("GET", "/api/v1/remote", old, nil); r.code != 200 {
		t.Fatal("creating a link must not revoke the others")
	}
	if r := re.owner.do("DELETE", "/api/v1/presentations/"+re.pres.ID+"/remote", nil); r.code != 204 {
		t.Fatalf("revoke: %d", r.code)
	}
	for _, tk := range []string{old, second} {
		if r := re.remote("GET", "/api/v1/remote", tk, nil); r.code != 401 {
			t.Fatalf("revoked link works: %d", r.code)
		}
	}
	fresh := re.create(re.owner).Token
	// The generation key is persisted: after unloading the session (as on
	// restart) revoked links stay dead and the new one keeps working.
	re.lm.Flush()
	re.lm.Unload(re.pres.ID)
	if r := re.remote("GET", "/api/v1/remote", old, nil); r.code != 401 {
		t.Fatal("revocation lost on reload")
	}
	if r := re.remote("GET", "/api/v1/remote", fresh, nil); r.code != 200 {
		t.Fatalf("fresh link after reload: %d", r.code)
	}
	if !strings.Contains(re.logText(), "remote.revoke") {
		t.Fatal("revocation not audited")
	}
}

func TestRemote_Authz(t *testing.T) {
	re := newRemoteEnv(t)
	tok := re.link.Token
	other := re.user("other@example.com", auth.RolePresenter)
	analyst := re.user("analyst@example.com", auth.RoleAnalyst)
	path := "/api/v1/presentations/" + re.pres.ID + "/remote"
	for name, c := range map[string]*client{"other": other, "analyst": analyst} {
		if r := c.do("POST", path, map[string]any{}); r.code != 404 {
			t.Errorf("%s create: %d", name, r.code)
		}
		if r := c.do("DELETE", path, nil); r.code != 404 {
			t.Errorf("%s revoke: %d", name, r.code)
		}
	}
	if r := re.client().do("POST", path, map[string]any{}); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	nocsrf := *re.owner
	nocsrf.csrf = ""
	if r := nocsrf.do("POST", path, map[string]any{}); r.code != 403 {
		t.Fatalf("csrf: %d", r.code)
	}
	// An admin may create a remote for any presentation (present_any).
	if l := re.create(re.admin); l.Token == "" {
		t.Fatal("admin")
	}
	// Losing the right to present kills the link at once.
	ctx := context.Background()
	u, _ := re.st.GetUserByEmail(ctx, "owner@example.com")
	u.Role = auth.RoleAnalyst
	if err := re.st.UpdateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	if r := re.remote("GET", "/api/v1/remote", tok, nil); r.code != 401 {
		t.Fatalf("demoted user: %d", r.code)
	}
	u.Role, u.Disabled = auth.RolePresenter, true
	_ = re.st.UpdateUser(ctx, u)
	if r := re.remote("GET", "/api/v1/remote", tok, nil); r.code != 401 {
		t.Fatalf("disabled user: %d", r.code)
	}
	u.Disabled = false
	_ = re.st.UpdateUser(ctx, u)
	if r := re.remote("GET", "/api/v1/remote", tok, nil); r.code != 200 {
		t.Fatalf("re-enabled user: %d", r.code)
	}
	var p model.Presentation
	re.owner.do("GET", "/api/v1/presentations/"+re.pres.ID, nil).json(t, &p)
	p.Archived = true
	if r := re.owner.do("PUT", "/api/v1/presentations/"+re.pres.ID, p); r.code != 200 {
		t.Fatalf("archive: %d", r.code)
	}
	if r := re.remote("GET", "/api/v1/remote", tok, nil); r.code != 401 {
		t.Fatalf("archived: %d", r.code)
	}
}

func TestRemote_StreamAndWS(t *testing.T) {
	re := newRemoteEnv(t)
	tok := re.link.Token
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", re.ts.URL+"/api/v1/remote/stream?t="+tok, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream: %d", res.StatusCode)
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	found := false
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "data: ") && strings.Contains(sc.Text(), `"type":"presenter"`) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no presenter frame on the remote stream")
	}
	c, code := re.dialWS("/api/v1/remote/ws?t="+tok, nil, nil)
	if code != 101 {
		t.Fatalf("ws: %d", code)
	}
	readFrame(t, c, "presenter")
	if _, code := re.dialWS("/api/v1/remote/ws?t=bad", nil, nil); code != 401 {
		t.Fatalf("ws bad token: %d", code)
	}
}

// me returns the logged-in user of a client.
func (c *client) me() meResponse {
	var m meResponse
	c.do("GET", "/api/v1/auth/me", nil).json(c.e.t, &m)
	return m
}

package server

import (
	"bufio"
	"bytes"
	"context"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

type embedEnv struct {
	*env
	owner *client
	pres  *model.Presentation
	link  embedLink
}

func newEmbedEnv(t *testing.T, opts ...envOpt) *embedEnv {
	e := newEnv(t, opts...)
	owner := e.user("owner@example.com", auth.RolePresenter)
	deck := quizDeck()
	deck.Slides[0].Notes = "Secret speaker notes"
	p := owner.createPres(deck)
	ee := &embedEnv{env: e, owner: owner, pres: p}
	ee.link = ee.create(owner)
	return ee
}

func (ee *embedEnv) create(c *client) embedLink {
	ee.t.Helper()
	r := c.do("POST", "/api/v1/presentations/"+ee.pres.ID+"/embed", map[string]any{})
	if r.code != 201 {
		ee.t.Fatalf("create embed: %d %s", r.code, r.body)
	}
	if r.header.Get("Cache-Control") != "no-store" {
		ee.t.Fatal("embed link cacheable")
	}
	var l embedLink
	r.json(ee.t, &l)
	return l
}

func (ee *embedEnv) embed(path, tok string) resp {
	ee.t.Helper()
	c := ee.client()
	c.headers[embedHeader] = tok
	return c.do("GET", path, nil)
}

func (ee *embedEnv) frame(tok string) live.PresenterFrame {
	ee.t.Helper()
	r := ee.embed("/api/v1/embed", tok)
	if r.code != 200 || r.header.Get("Cache-Control") != "no-store" {
		ee.t.Fatalf("embed state: %d %s", r.code, r.body)
	}
	var f live.PresenterFrame
	r.json(ee.t, &f)
	return f
}

func TestEmbed_LogicCreateAndView(t *testing.T) {
	ee := newEmbedEnv(t)
	l := ee.link
	if !strings.HasPrefix(l.URL, "http://localhost:8080/embed#e1:") || !strings.HasSuffix(l.URL, l.Token) ||
		l.Code != ee.pres.Code || l.ParticipantURL != "http://localhost:8080/embed/j/"+ee.pres.Code {
		t.Fatalf("link: %+v", l)
	}
	if ttl := time.Until(time.UnixMilli(l.ExpiresAt)); ttl < 29*24*time.Hour || ttl > 30*24*time.Hour+time.Minute {
		t.Fatalf("expiry in %v", ttl)
	}
	f := ee.frame(l.Token)
	if f.ID != ee.pres.ID || f.Code != ee.pres.Code || f.Slide == nil || f.Slide.ID != "mc" {
		t.Fatalf("frame: %+v", f)
	}
	if !strings.Contains(ee.logText(), "embed.create") {
		t.Fatal("not audited")
	}
}

func TestEmbed_SecurityScreenFrameRedacted(t *testing.T) {
	ee := newEmbedEnv(t)
	tok := ee.link.Token
	id := ee.pres.ID
	ee.owner.control(id, live.Control{Action: "start"})
	pt := ee.join(ee.pres.Code)
	pt.respond("mc", model.Answer{Choices: []string{"a"}})
	var q struct {
		ID string `json:"id"`
	}
	pt.do("POST", "/api/v1/live/"+ee.pres.Code+"/questions", map[string]any{"text": "Hidden question"}).json(t, &q)
	ee.owner.control(id, live.Control{Action: "question_status", Target: q.ID, Status: "hidden"})
	ee.owner.control(id, live.Control{Action: "hide_results"})
	r := ee.embed("/api/v1/embed", tok)
	body := string(r.body)
	for _, leak := range []string{"Secret speaker notes", "Hidden question", "remote_key", "embed_key", `"next"`, `"results"`} {
		if strings.Contains(body, leak) {
			t.Errorf("screen frame leaks %s: %s", leak, body)
		}
	}
	// The presenter still sees all of it.
	pr := ee.owner.do("GET", "/api/v1/presentations/"+id+"/live", nil)
	if !strings.Contains(string(pr.body), "Secret speaker notes") || !strings.Contains(string(pr.body), "Hidden question") {
		t.Fatal("presenter frame lost data")
	}
	// Results appear once the presenter shows them.
	ee.owner.control(id, live.Control{Action: "show_results"})
	if f := ee.frame(tok); f.Results == nil {
		t.Fatal("visible results missing")
	}
	// Quiz: the correct answer stays hidden until revealed.
	ee.owner.control(id, live.Control{Action: "goto", Index: 3})
	if f := ee.frame(tok); f.Slide.Type != model.Quiz || len(f.Slide.Correct) != 0 {
		t.Fatalf("quiz answer leaked: %+v", f.Slide)
	}
	ee.owner.control(id, live.Control{Action: "reveal"})
	if f := ee.frame(tok); len(f.Slide.Correct) != 1 {
		t.Fatalf("revealed answer missing: %+v", f.Slide)
	}
	// Leaderboards are shown without "show results".
	ee.owner.control(id, live.Control{Action: "goto", Index: 4})
	ee.owner.control(id, live.Control{Action: "hide_results"})
	if f := ee.frame(tok); f.Results == nil {
		t.Fatal("leaderboard missing")
	}
}

func TestEmbed_SecurityTokenValidation(t *testing.T) {
	ee := newEmbedEnv(t)
	tok := ee.link.Token
	other := ee.owner.createPres(quizDeck())
	key := ee.lm.Loaded(ee.pres.ID).EmbedKey()
	uid := ee.owner.me().User.ID
	future := time.Now().Add(time.Hour)
	remote := ee.owner.do("POST", "/api/v1/presentations/"+ee.pres.ID+"/remote", map[string]any{})
	var rl remoteLink
	remote.json(t, &rl)
	bad := map[string]string{
		"missing":         "",
		"garbage":         "abc",
		"truncated":       tok[:len(tok)-3],
		"flipped":         tok[:len(tok)-1] + "A",
		"remote token":    rl.Token,
		"remote signer":   ee.srv.remote.Sign("e1:" + ee.pres.ID + ":" + uid + ":9999999999:" + key),
		"participant":     ee.join(ee.pres.Code).token,
		"foreign signer":  auth.NewSigner([]byte("another secret, 32 bytes long!!!"), "embed").Sign("e1:" + ee.pres.ID + ":" + uid + ":9999999999:" + key),
		"wrong version":   ee.srv.embed.Sign("r1:" + ee.pres.ID + ":" + uid + ":9999999999:" + key),
		"other pres":      ee.srv.signEmbed(other.ID, uid, key, future),
		"bad ids":         ee.srv.embed.Sign("e1:a b:c:9999999999:" + key),
		"bad expiry":      ee.srv.embed.Sign("e1:" + ee.pres.ID + ":" + uid + ":soon:" + key),
		"empty key":       ee.srv.signEmbed(ee.pres.ID, uid, "", future),
		"wrong key":       ee.srv.signEmbed(ee.pres.ID, uid, "stale", future),
		"remote key":      ee.srv.signEmbed(ee.pres.ID, uid, ee.lm.Loaded(ee.pres.ID).RemoteKey(), future),
		"unknown user":    ee.srv.signEmbed(ee.pres.ID, "nobody", key, future),
		"unknown pres":    ee.srv.signEmbed("nopres", uid, key, future),
		"too many fields": ee.srv.embed.Sign("e1:" + ee.pres.ID + ":" + uid + ":9999999999:" + key + ":x"),
	}
	for name, tk := range bad {
		if r := ee.embed("/api/v1/embed", tk); r.code != 401 || r.errCode() != "embed_invalid" {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	// An embed link is display-only: it cannot drive the presentation.
	c := ee.client()
	c.headers[remoteHeader] = tok
	for _, p := range []string{"/api/v1/remote", "/api/v1/remote/slides"} {
		if r := c.do("GET", p, nil); r.code != 401 {
			t.Errorf("embed token on %s: %d", p, r.code)
		}
	}
	if r := c.do("POST", "/api/v1/remote/control", live.Control{Action: "next"}); r.code != 401 {
		t.Fatalf("embed token controls: %d", r.code)
	}
	if r := ee.client().do("POST", "/api/v1/embed", map[string]any{}); r.code != 404 && r.code != 405 {
		t.Fatalf("POST embed: %d", r.code)
	}
	// The query parameter works for the stream fallback.
	if r := ee.client().do("GET", "/api/v1/embed?t="+tok, nil); r.code != 200 {
		t.Fatalf("query: %d", r.code)
	}
}

func TestEmbed_BoundaryExpiry(t *testing.T) {
	ee := newEmbedEnv(t)
	tok := ee.link.Token
	exp := time.UnixMilli(ee.link.ExpiresAt)
	ee.srv.now = func() time.Time { return exp.Add(-time.Second) }
	if r := ee.embed("/api/v1/embed", tok); r.code != 200 {
		t.Fatalf("just before expiry: %d", r.code)
	}
	ee.srv.now = func() time.Time { return exp }
	if r := ee.embed("/api/v1/embed", tok); r.code != 401 {
		t.Fatalf("at expiry: %d", r.code)
	}
}

func TestEmbed_SecurityRevocation(t *testing.T) {
	ee := newEmbedEnv(t)
	old := ee.link.Token
	second := ee.create(ee.owner).Token
	remote := ee.owner.do("POST", "/api/v1/presentations/"+ee.pres.ID+"/remote", map[string]any{})
	var rl remoteLink
	remote.json(t, &rl)
	if r := ee.embed("/api/v1/embed", old); r.code != 200 {
		t.Fatal("creating a link must not revoke the others")
	}
	if r := ee.owner.do("DELETE", "/api/v1/presentations/"+ee.pres.ID+"/embed", nil); r.code != 204 {
		t.Fatalf("revoke: %d", r.code)
	}
	for _, tk := range []string{old, second} {
		if r := ee.embed("/api/v1/embed", tk); r.code != 401 {
			t.Fatalf("revoked link works: %d", r.code)
		}
	}
	// Revoking embed links leaves the phone remote alone.
	c := ee.client()
	c.headers[remoteHeader] = rl.Token
	if r := c.do("GET", "/api/v1/remote", nil); r.code != 200 {
		t.Fatalf("remote revoked with embed links: %d", r.code)
	}
	fresh := ee.create(ee.owner).Token
	ee.lm.Flush()
	ee.lm.Unload(ee.pres.ID)
	if r := ee.embed("/api/v1/embed", old); r.code != 401 {
		t.Fatal("revocation lost on reload")
	}
	if r := ee.embed("/api/v1/embed", fresh); r.code != 200 {
		t.Fatalf("fresh link after reload: %d", r.code)
	}
	if !strings.Contains(ee.logText(), "embed.revoke") {
		t.Fatal("revocation not audited")
	}
}

func TestEmbed_SecurityAuthz(t *testing.T) {
	ee := newEmbedEnv(t)
	tok := ee.link.Token
	path := "/api/v1/presentations/" + ee.pres.ID + "/embed"
	other := ee.user("other@example.com", auth.RolePresenter)
	analyst := ee.user("analyst@example.com", auth.RoleAnalyst)
	viewer := ee.user("viewer@example.com", auth.RolePresenter)
	editor := ee.user("editor@example.com", auth.RolePresenter)
	for email, role := range map[string]string{"viewer@example.com": "viewer", "editor@example.com": "editor"} {
		if r := ee.owner.do("POST", "/api/v1/presentations/"+ee.pres.ID+"/access", map[string]any{"email": email, "role": role}); r.code != 201 && r.code != 200 {
			t.Fatalf("share: %d %s", r.code, r.body)
		}
	}
	for name, c := range map[string]*client{"other": other, "analyst": analyst, "viewer": viewer} {
		if r := c.do("POST", path, map[string]any{}); r.code != 404 {
			t.Errorf("%s create: %d", name, r.code)
		}
		if r := c.do("DELETE", path, nil); r.code != 404 {
			t.Errorf("%s revoke: %d", name, r.code)
		}
	}
	// A shared editor may present, so may create an embed link (auth.Allowed).
	el := ee.create(editor)
	if r := ee.embed("/api/v1/embed", el.Token); r.code != 200 {
		t.Fatalf("editor link: %d", r.code)
	}
	if r := ee.client().do("POST", path, map[string]any{}); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	nocsrf := *ee.owner
	nocsrf.csrf = ""
	if r := nocsrf.do("POST", path, map[string]any{}); r.code != 403 {
		t.Fatalf("csrf: %d", r.code)
	}
	if r := nocsrf.do("DELETE", path, nil); r.code != 403 {
		t.Fatalf("csrf revoke: %d", r.code)
	}
	// Revoking the editor's share kills the editor's link.
	if r := ee.owner.do("DELETE", "/api/v1/presentations/"+ee.pres.ID+"/access/"+ee.uid("editor@example.com"), nil); r.code != 204 {
		t.Fatalf("unshare: %d", r.code)
	}
	if r := ee.embed("/api/v1/embed", el.Token); r.code != 401 {
		t.Fatalf("unshared editor link: %d", r.code)
	}
	ctx := context.Background()
	u, _ := ee.st.GetUserByEmail(ctx, "owner@example.com")
	u.Disabled = true
	_ = ee.st.UpdateUser(ctx, u)
	if r := ee.embed("/api/v1/embed", tok); r.code != 401 {
		t.Fatalf("disabled user: %d", r.code)
	}
	u.Disabled = false
	_ = ee.st.UpdateUser(ctx, u)
	var p model.Presentation
	ee.owner.do("GET", "/api/v1/presentations/"+ee.pres.ID, nil).json(t, &p)
	p.Archived = true
	ee.owner.do("PUT", "/api/v1/presentations/"+ee.pres.ID, p)
	if r := ee.embed("/api/v1/embed", tok); r.code != 401 {
		t.Fatalf("archived: %d", r.code)
	}
}

func TestEmbed_NegativeDisabled(t *testing.T) {
	ee := newEmbedEnv(t)
	tok := ee.link.Token
	ee.cfg.Integrations.Embed.Enabled = false
	if r := ee.owner.do("POST", "/api/v1/presentations/"+ee.pres.ID+"/embed", map[string]any{}); r.code != 404 {
		t.Fatalf("create while disabled: %d", r.code)
	}
	if r := ee.embed("/api/v1/embed", tok); r.code != 404 {
		t.Fatalf("view while disabled: %d", r.code)
	}
	if csp := ee.client().do("GET", "/embed", nil).header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("disabled embed page frameable: %s", csp)
	}
}

func TestEmbed_LogicStreamAndWS(t *testing.T) {
	ee := newEmbedEnv(t)
	tok := ee.link.Token
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ee.ts.URL+"/api/v1/embed/stream?t="+tok, nil)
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
		if line := sc.Text(); strings.HasPrefix(line, "data: ") && strings.Contains(line, `"type":"presenter"`) {
			if strings.Contains(line, "Secret speaker notes") {
				t.Fatal("notes on the embed stream")
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no frame on the embed stream")
	}
	// Broadcasts reach screen subscribers too (one frame per audience).
	ee.owner.control(ee.pres.ID, live.Control{Action: "next"})
	c, code := ee.dialWS("/api/v1/embed/ws?t="+tok, nil, nil)
	if code != 101 {
		t.Fatalf("ws: %d", code)
	}
	f := readFrame(t, c, "presenter")
	if s, _ := f["slide"].(map[string]any); s == nil || s["id"] != "wc" {
		t.Fatalf("ws frame: %v", f["slide"])
	}
	if _, code := ee.dialWS("/api/v1/embed/ws?t=bad", nil, nil); code != 401 {
		t.Fatalf("ws bad token: %d", code)
	}
}

func TestRemote_LogicSlidesAndAdvance(t *testing.T) {
	re := newRemoteEnv(t)
	c := re.client()
	c.headers[remoteHeader] = re.link.Token
	r := c.do("GET", "/api/v1/remote/slides", nil)
	var slides []live.SlideRef
	r.json(t, &slides)
	if r.code != 200 || len(slides) != 5 || slides[3].ID != "qz" || slides[3].Index != 3 || slides[3].Title != "Quiz" {
		t.Fatalf("slides: %d %s", r.code, r.body)
	}
	if strings.Contains(string(r.body), "Say hello") {
		t.Fatal("slide list carries notes")
	}
	// "Advance together": the add-in maps a PowerPoint slide to a Plenum
	// slide id and sends goto with its index.
	var f live.PresenterFrame
	c.do("POST", "/api/v1/remote/control", live.Control{Action: "goto", Index: slides[3].Index}).json(t, &f)
	if f.State.SlideIndex != 3 {
		t.Fatalf("goto: %+v", f.State)
	}
	anon := re.client()
	if r := anon.do("GET", "/api/v1/remote/slides", nil); r.code != 401 {
		t.Fatalf("anonymous slides: %d", r.code)
	}
	// Cross-site pages cannot advance even with a stolen token in hand.
	cs := re.client()
	cs.headers[remoteHeader] = re.link.Token
	if r := cs.raw("POST", "/api/v1/remote/control", strings.NewReader(`{"action":"goto","index":1}`),
		map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}); r.code != 403 {
		t.Fatalf("cross-origin advance: %d", r.code)
	}
	// The integration pages are same-origin, so their Origin is accepted.
	if r := cs.raw("POST", "/api/v1/remote/control", strings.NewReader(`{"action":"goto","index":1}`),
		map[string]string{"Origin": "http://localhost:8080", "Content-Type": "application/json"}); r.code != 200 {
		t.Fatalf("same-origin advance: %d %s", r.code, r.body)
	}
}

func TestQR_LogicPNG(t *testing.T) {
	e := newEnv(t)
	r := e.client().do("GET", "/api/v1/qr/123456.png", nil)
	if r.code != 200 || r.header.Get("Content-Type") != "image/png" {
		t.Fatalf("png: %d", r.code)
	}
	img, err := png.Decode(bytes.NewReader(r.body))
	if err != nil || img.Bounds().Dx() < 100 {
		t.Fatalf("decode: %v", err)
	}
	for _, p := range []string{"/api/v1/qr/abc.png", "/api/v1/qr/.png"} {
		if r := e.client().do("GET", p, nil); r.code != 404 {
			t.Errorf("%s: %d", p, r.code)
		}
	}
	e.srv.cfg.Server.PublicURL = "https://" + strings.Repeat("a", 1100) + ".example"
	if r := e.client().do("GET", "/api/v1/qr/123456.png", nil); r.code != 500 {
		t.Fatalf("oversized link: %d", r.code)
	}
}

func TestCSP_SecurityPerRoute(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Integrations.FrameAncestors = []string{"https://teams.microsoft.com", "https://*.officeapps.live.com"}
	})
	e.srv.integ.fs = testIntegrationFS()
	framed := "frame-ancestors 'self' https://teams.microsoft.com https://*.officeapps.live.com"
	for _, p := range []string{"/embed", "/embed/", "/embed/j/123456", "/integrations/zoom/index.html", "/integrations/shared/common.js",
		"/integrations/powerpoint/content.html", "/integrations/teams/tab.html"} {
		r := e.client().do("GET", p, nil)
		csp := r.header.Get("Content-Security-Policy")
		if r.code != 200 || !strings.Contains(csp, framed) || !strings.Contains(csp, "default-src 'self'") || strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: %d %s", p, r.code, csp)
		}
		if r.header.Get("Set-Cookie") != "" {
			t.Errorf("%s sets a cookie", p)
		}
	}
	for _, p := range []string{"/", "/dashboard", "/screen/x", "/present/x", "/remote", "/j/123456", "/api/v1/info", "/embedded", "/api/v1/embed"} {
		csp := e.client().do("GET", p, nil).header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "teams.microsoft.com") {
			t.Errorf("%s: %s", p, csp)
		}
	}
	// Only the vendor pages may load their vendor's script.
	office := e.client().do("GET", "/integrations/powerpoint/content.html", nil).header.Get("Content-Security-Policy")
	teams := e.client().do("GET", "/integrations/teams/tab.html", nil).header.Get("Content-Security-Policy")
	zoom := e.client().do("GET", "/integrations/zoom/index.html", nil)
	embed := e.client().do("GET", "/embed", nil).header.Get("Content-Security-Policy")
	if !strings.Contains(office, "script-src 'self' "+officeJSHost+";") || strings.Contains(office, "res.cdn.office.net") {
		t.Errorf("office: %s", office)
	}
	if !strings.Contains(teams, "script-src 'self' "+teamsSDKURL+";") || strings.Contains(teams, "appsforoffice") {
		t.Errorf("teams: %s", teams)
	}
	for _, csp := range []string{zoom.header.Get("Content-Security-Policy"), embed} {
		if !strings.Contains(csp, "script-src 'self';") {
			t.Errorf("third-party script allowed: %s", csp)
		}
	}
	// Zoom's OWASP header check.
	for _, h := range []string{"Strict-Transport-Security", "X-Content-Type-Options", "Content-Security-Policy", "Referrer-Policy"} {
		if zoom.header.Get(h) == "" {
			t.Errorf("zoom page lacks %s", h)
		}
	}
	// Downloads are sandboxed and never frameable.
	for _, p := range []string{"/integrations/google-slides/Sidebar.html", "/integrations/teams/plenum-teams.zip"} {
		r := e.client().do("GET", p, nil)
		if csp := r.header.Get("Content-Security-Policy"); r.code != 200 || !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: %d %s", p, r.code, csp)
		}
	}
	if ct := e.client().do("GET", "/integrations/google-slides/Sidebar.html", nil).header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("Sidebar.html served as %s", ct)
	}
}

package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func setCode(c *client, id string, body any) resp {
	return c.do("PUT", "/api/v1/presentations/"+id+"/join/code", body)
}

func TestJoinCode_Logical(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	old := p.Code
	// The session runs and someone has joined with the random code.
	owner.control(p.ID, live.Control{Action: "start"})
	early := e.join(old)

	r := setCode(owner, p.ID, map[string]any{"code": " math-101 "})
	if r.code != 200 {
		t.Fatalf("set code: %d %s", r.code, r.body)
	}
	var info joinInfo
	r.json(t, &info)
	if info.Code != "MATH101" || !strings.HasSuffix(info.CodeURL, "/j/MATH101") || info.QROnly || !info.CustomCodes {
		t.Fatalf("info %+v", info)
	}
	// New participants join with the new code, in any case and spacing.
	late := e.join("Math 101")
	if late.id == "" {
		t.Fatal("join with new code")
	}
	// The old code no longer admits anybody new...
	if r := e.client().do("POST", "/api/v1/join", map[string]string{"code": old}); r.code != 404 {
		t.Fatalf("old code join: %d", r.code)
	}
	// ...but whoever joined with it keeps going, with the old code and
	// their token (and a rejoin with the token works too).
	if r := early.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 200 {
		t.Fatalf("early participant: %d %s", r.code, r.body)
	}
	if r := early.do("POST", "/api/v1/join", map[string]string{"code": old, "token": early.token}); r.code != 200 {
		t.Fatalf("rejoin with old code: %d %s", r.code, r.body)
	} else {
		var j joinResponse
		r.json(t, &j)
		if j.Participant != early.id || j.Code != "MATH101" {
			t.Fatalf("rejoin: %+v", j)
		}
	}
	// A token for another presentation does not unlock the old code.
	other := owner.createPres(quizDeck())
	stranger := e.join(other.Code)
	if r := stranger.do("GET", "/api/v1/live/"+old+"/state", nil); r.code != 404 {
		t.Fatalf("foreign token with old code: %d", r.code)
	}
	// The presenter frame shows the new code.
	var snap live.PresenterFrame
	owner.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Code != "MATH101" || snap.Join == nil || !strings.HasSuffix(snap.Join.URL, "/j/MATH101") {
		t.Fatalf("frame %q %+v", snap.Code, snap.Join)
	}
	// Audit trail.
	if !strings.Contains(auditActions(t, e), "presentation.code_change") {
		t.Fatal("no audit entry")
	}
	// Generate random restores a numeric code of the configured length.
	r = setCode(owner, p.ID, map[string]any{"random": true})
	r.json(t, &info)
	if r.code != 200 || len(info.Code) != e.cfg.Live.CodeLength || strings.Trim(info.Code, "0123456789") != "" {
		t.Fatalf("random: %d %+v", r.code, info)
	}
	// Setting the current code again is a no-op.
	if r := setCode(owner, p.ID, map[string]any{"code": info.Code}); r.code != 200 {
		t.Fatalf("same code: %d", r.code)
	}
	// GET shows the same.
	var got joinInfo
	owner.do("GET", "/api/v1/presentations/"+p.ID+"/join", nil).json(t, &got)
	if got.Code != info.Code {
		t.Fatalf("get %+v", got)
	}
}

func auditActions(t *testing.T, e *env) string {
	t.Helper()
	r := e.admin.do("GET", "/api/v1/admin/audit?limit=200", nil)
	return string(r.body)
}

func TestJoinCode_Negative(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Live.ReservedCodes = []string{"ACME"} })
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	q := owner.createPres(quizDeck())
	if r := setCode(owner, p.ID, map[string]any{"code": "TAKEN1"}); r.code != 200 {
		t.Fatal(r.code)
	}
	// Duplicate: 409 with suggestions that are free.
	r := setCode(owner, q.ID, map[string]any{"code": "taken1"})
	if r.code != 409 || r.errCode() != "code_taken" {
		t.Fatalf("duplicate: %d %s", r.code, r.body)
	}
	var dup struct {
		Suggestions []string `json:"suggestions"`
	}
	r.json(t, &dup)
	if len(dup.Suggestions) == 0 {
		t.Fatal("no suggestions")
	}
	for _, s := range dup.Suggestions {
		if r := setCode(owner, q.ID, map[string]any{"code": s}); r.code != 200 {
			t.Fatalf("suggestion %q not free: %d", s, r.code)
		}
		break
	}
	// The released code of p is quarantined for q.
	pOld := "TAKEN1"
	setCode(owner, p.ID, map[string]any{"code": "TAKEN2"})
	if r := setCode(owner, q.ID, map[string]any{"code": pOld}); r.code != 409 {
		t.Fatalf("quarantined: %d", r.code)
	}
	// Reserved (built-in and configured), offensive, malformed.
	for _, c := range []string{"admin", "Acme", "fuck", "xxshitxx", "ab", "abcdefghijklm", "kö1234", ""} {
		r := setCode(owner, p.ID, map[string]any{"code": c})
		if r.code != 400 || r.errCode() != "invalid" {
			t.Errorf("%q: %d %s", c, r.code, r.body)
		}
	}
	if r := setCode(owner, p.ID, `{"code":`); r.code != 400 {
		t.Fatalf("bad json: %d", r.code)
	}
}

func TestJoinCode_Security(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	for role, want := range map[string]int{"viewer": 404, "moderator": 404, "editor": 200, "co-owner": 200} {
		email := role + "@x.se"
		c := e.user(email, auth.RolePresenter)
		if r := owner.do("POST", "/api/v1/presentations/"+p.ID+"/access", map[string]any{"email": email, "role": role}); r.code != 201 {
			t.Fatalf("grant %s: %d %s", role, r.code, r.body)
		}
		code := strings.ToUpper(strings.ReplaceAll(role, "-", "")) + "1"
		if r := setCode(c, p.ID, map[string]any{"code": code}); r.code != want {
			t.Errorf("%s set code: %d, want %d", role, r.code, want)
		}
		if r := c.do("POST", "/api/v1/presentations/"+p.ID+"/join/qr", nil); r.code != want {
			t.Errorf("%s rotate: %d, want %d", role, r.code, want)
		}
		if r := c.do("GET", "/api/v1/presentations/"+p.ID+"/join", nil); r.code != want {
			t.Errorf("%s join info: %d, want %d", role, r.code, want)
		}
	}
	// Strangers and anonymous callers.
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	if r := setCode(stranger, p.ID, map[string]any{"code": "MINE1"}); r.code != 404 {
		t.Fatalf("stranger: %d", r.code)
	}
	if r := setCode(e.client(), p.ID, map[string]any{"code": "MINE1"}); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	// CSRF is enforced.
	owner.csrf = ""
	if r := setCode(owner, p.ID, map[string]any{"code": "MINE1"}); r.code != 403 {
		t.Fatalf("no csrf: %d", r.code)
	}
}

func TestJoinCode_Boundary_Disabled(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Live.CustomCodes = false })
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	if r := setCode(owner, p.ID, map[string]any{"code": "MATH101"}); r.code != 403 || r.errCode() != "custom_codes_disabled" {
		t.Fatalf("disabled: %d %s", r.code, r.body)
	}
	if r := setCode(owner, p.ID, map[string]any{"random": true}); r.code != 200 {
		t.Fatalf("random still allowed: %d", r.code)
	}
}

func TestJoinCode_RateLimited(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true })
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	limited := false
	for i := 0; i < 12; i++ {
		r := setCode(owner, p.ID, map[string]any{"random": true})
		if r.code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("code changes are not rate limited")
	}
}

// qrSetup creates a QR-only presentation and returns it with its QR token.
func qrSetup(t *testing.T, e *env, owner *client, rotate bool) (*model.Presentation, string) {
	t.Helper()
	d := quizDeck()
	d.Settings.JoinQROnly, d.Settings.JoinQRRotate = true, rotate
	p := owner.createPres(d)
	var info joinInfo
	r := owner.do("GET", "/api/v1/presentations/"+p.ID+"/join", nil)
	r.json(t, &info)
	tok, ok := strings.CutPrefix(info.QRURL, e.cfg.Server.PublicURL+"/q#")
	if r.code != 200 || !info.QROnly || !ok || !qrTokenRe.MatchString(tok) {
		t.Fatalf("join info: %d %+v", r.code, info)
	}
	return p, tok
}

func TestJoinQR_Flow(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p, tok := qrSetup(t, e, owner, false)
	owner.control(p.ID, live.Control{Action: "start"})

	// Typing the code: the same 404 as an unknown code.
	typed := e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code})
	unknown := e.client().do("POST", "/api/v1/join", map[string]string{"code": "99999999"})
	if typed.code != 404 || string(typed.body) != string(unknown.body) {
		t.Fatalf("code join: %d %s vs %s", typed.code, typed.body, unknown.body)
	}
	if r := e.client().do("GET", "/api/v1/access/"+p.Code, nil); r.code != 404 {
		t.Fatalf("access by code: %d", r.code)
	}
	if r := e.client().do("GET", "/api/v1/participant/sso/start?code="+p.Code, nil); r.code != 404 {
		t.Fatalf("sso start by code: %d", r.code)
	}

	// Through the QR link: code plus a pass cookie, then the usual join.
	ph := e.client()
	r := ph.do("POST", "/api/v1/join/qr", map[string]string{"token": tok})
	if r.code != 200 {
		t.Fatalf("join/qr: %d %s", r.code, r.body)
	}
	var out struct {
		Code string `json:"code"`
	}
	r.json(t, &out)
	if out.Code != p.Code {
		t.Fatalf("code %q", out.Code)
	}
	if c := r.header.Get("Set-Cookie"); !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "Path=/api/v1") || strings.Contains(c, tok) {
		t.Fatalf("cookie %q", c)
	}
	r = ph.do("POST", "/api/v1/join", map[string]string{"code": p.Code})
	if r.code != 200 {
		t.Fatalf("join with pass: %d %s", r.code, r.body)
	}
	var j joinResponse
	r.json(t, &j)
	if r := ph.do("GET", "/api/v1/access/"+p.Code, nil); r.code != 200 {
		t.Fatalf("access with pass: %d", r.code)
	}
	// A participant token alone also rejoins (pass cookie expired).
	if r := e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code, "token": j.Token}); r.code != 200 {
		t.Fatalf("rejoin with token: %d", r.code)
	}
	// A pass for another presentation does not help.
	q, qtok := qrSetup(t, e, owner, false)
	other := e.client()
	other.do("POST", "/api/v1/join/qr", map[string]string{"token": qtok})
	if r := other.do("POST", "/api/v1/join", map[string]string{"code": p.Code}); r.code != 404 {
		t.Fatalf("foreign pass: %d", r.code)
	}
	if r := other.do("POST", "/api/v1/join", map[string]string{"code": q.Code}); r.code != 200 {
		t.Fatalf("own pass: %d", r.code)
	}

	// The big screen gets the QR link, participants never.
	var snap live.PresenterFrame
	owner.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Join == nil || !snap.Join.QROnly || snap.Join.URL != e.cfg.Server.PublicURL+"/q#"+tok {
		t.Fatalf("presenter join view %+v", snap.Join)
	}
	if r := ph.do("GET", "/api/v1/live/"+p.Code+"/state", map[string]string{}); strings.Contains(string(r.body), tok) {
		t.Fatal("token in participant state")
	}

	// Rotation: the old token stops working, the new one works.
	r = owner.do("POST", "/api/v1/presentations/"+p.ID+"/join/qr", nil)
	var info joinInfo
	r.json(t, &info)
	newTok := strings.TrimPrefix(info.QRURL, e.cfg.Server.PublicURL+"/q#")
	if r.code != 200 || newTok == tok {
		t.Fatalf("rotate: %d %+v", r.code, info)
	}
	if r := e.client().do("POST", "/api/v1/join/qr", map[string]string{"token": tok}); r.code != 404 {
		t.Fatalf("old token: %d", r.code)
	}
	if r := e.client().do("POST", "/api/v1/join/qr", map[string]string{"token": newTok}); r.code != 200 {
		t.Fatalf("new token: %d", r.code)
	}
	snap = live.PresenterFrame{}
	owner.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Join.URL != info.QRURL {
		t.Fatal("frame not updated after rotation")
	}
	// Already joined participants are unaffected by the rotation.
	if r := e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code, "token": j.Token}); r.code != 200 {
		t.Fatalf("rejoin after rotation: %d", r.code)
	}
	if !strings.Contains(auditActions(t, e), "presentation.join_link_rotate") {
		t.Fatal("rotation not audited")
	}
	// Turning QR-only off makes the code work again and the screen shows it.
	d := quizDeck()
	d.Settings.JoinQROnly = false
	if r := owner.do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": "T", "settings": d.Settings, "slides": p.Slides}); r.code != 200 {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	if r := e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code}); r.code != 200 {
		t.Fatalf("code join after turning off: %d", r.code)
	}
	snap = live.PresenterFrame{}
	owner.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Join == nil || snap.Join.QROnly || !strings.HasSuffix(snap.Join.URL, "/j/"+p.Code) {
		t.Fatalf("join view after turning off: %+v", snap.Join)
	}
}

func TestJoinQR_Negative(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p, tok := qrSetup(t, e, owner, false)
	for _, bad := range []string{"", "x", strings.ToUpper(tok), tok + "a", "aaaaaaaaaaaaaaaa", "../../../etc/pas"} {
		if r := e.client().do("POST", "/api/v1/join/qr", map[string]string{"token": bad}); r.code != 404 {
			t.Errorf("%q: %d", bad, r.code)
		}
	}
	// Archived presentations are not found through their link.
	if err := e.st.UpdatePresentation(context.Background(), &model.Presentation{ID: p.ID, Title: p.Title, Settings: p.Settings, Slides: p.Slides, OwnerID: p.OwnerID, Archived: true}, 0); err != nil {
		t.Fatal(err)
	}
	if r := e.client().do("POST", "/api/v1/join/qr", map[string]string{"token": tok}); r.code != 404 {
		t.Fatalf("archived: %d", r.code)
	}
	// A forged pass cookie does not admit a code join.
	c := e.client()
	u, _ := url.Parse(e.ts.URL + "/api/v1/")
	c.hc.Jar.SetCookies(u, []*http.Cookie{{Name: joinPassPrefix + p.ID, Value: "jp1:" + p.ID + ":9999999999.forged", Path: "/api/v1"}})
	if r := c.do("POST", "/api/v1/join", map[string]string{"code": p.Code}); r.code != 404 {
		t.Fatalf("forged pass: %d", r.code)
	}
	// An expired pass neither.
	exp := e.srv.joinPass.Sign("jp1:" + p.ID + ":1")
	c.hc.Jar.SetCookies(u, []*http.Cookie{{Name: joinPassPrefix + p.ID, Value: exp, Path: "/api/v1"}})
	if e.srv.hasJoinPass(&http.Request{Header: http.Header{"Cookie": {joinPassPrefix + p.ID + "=" + exp}}}, p.ID) {
		t.Fatal("expired pass accepted")
	}
}

func TestJoinQR_MissBudget(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.RateLimit.Enabled = true
		c.RateLimit.CodeMissesPerMinutePerIP = 3
	})
	owner := e.user("owner@x.se", auth.RolePresenter)
	p, tok := qrSetup(t, e, owner, false)
	c := e.client()
	// Refused QR-only code lookups and wrong tokens spend the same budget.
	c.do("POST", "/api/v1/join", map[string]string{"code": p.Code})
	c.do("POST", "/api/v1/join/qr", map[string]string{"token": "aaaaaaaaaaaaaaaa"})
	c.do("POST", "/api/v1/join/qr", map[string]string{"token": "bbbbbbbbbbbbbbbb"})
	if r := c.do("POST", "/api/v1/join/qr", map[string]string{"token": tok}); r.code != 429 {
		t.Fatalf("after misses: %d", r.code)
	}
}

func TestJoinQR_RotateOnSessionStart(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p, tok := qrSetup(t, e, owner, true)
	if r := owner.do("POST", "/api/v1/presentations/"+p.ID+"/sessions", map[string]any{}); r.code != 201 {
		t.Fatalf("new session: %d %s", r.code, r.body)
	}
	if r := e.client().do("POST", "/api/v1/join/qr", map[string]string{"token": tok}); r.code != 404 {
		t.Fatalf("old token after new session: %d", r.code)
	}
	// Without the option the link stays.
	q, qtok := qrSetup(t, e, owner, false)
	owner.do("POST", "/api/v1/presentations/"+q.ID+"/sessions", map[string]any{})
	if r := e.client().do("POST", "/api/v1/join/qr", map[string]string{"token": qtok}); r.code != 200 {
		t.Fatalf("token without rotation: %d", r.code)
	}
}

func TestJoinQR_ImageAndPage(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	_, tok := qrSetup(t, e, owner, false)
	base := e.cfg.Server.PublicURL
	for u, want := range map[string]int{
		base + "/q#" + tok:              200,
		base + "/j/123456":              200,
		base + "/j/MATH101":             200,
		base + "/j/math101":             400, // not canonical
		base + "/q#" + tok + "x":        400,
		"https://evil.example/q#" + tok: 400,
		base + "/remote#abc":            400,
		"":                              400,
	} {
		r := e.client().do("POST", "/api/v1/qr", map[string]string{"url": u})
		if r.code != want {
			t.Errorf("%q: %d, want %d", u, r.code, want)
		}
		if want == 200 && !strings.Contains(string(r.body), "data:image/svg+xml;base64,") {
			t.Errorf("%q: %s", u, r.body)
		}
	}
	// The QR join page never sends a Referer.
	r := e.client().do("GET", "/q", nil)
	if got := r.header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("referrer policy %q", got)
	}
	if got := e.client().do("GET", "/j/123456", nil).header.Get("Referrer-Policy"); got == "no-referrer" {
		t.Fatal("no-referrer leaked to other pages")
	}
	// The token never reaches the logs: it travels in bodies and fragments.
	e.client().do("POST", "/api/v1/join/qr", map[string]string{"token": tok})
	time.Sleep(20 * time.Millisecond)
	if strings.Contains(e.logText(), tok) {
		t.Fatal("token in logs")
	}
}

func TestJoinQR_RemoteToggle(t *testing.T) {
	if !remoteActions["show_join_qr"] || !remoteActions["hide_join_qr"] {
		t.Fatal("phone remote cannot show the QR code")
	}
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	if r := owner.control(p.ID, live.Control{Action: "show_join_qr"}); r.code != 200 {
		t.Fatalf("show: %d %s", r.code, r.body)
	}
	var snap live.PresenterFrame
	owner.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if !snap.State.JoinQR {
		t.Fatal("not shown")
	}
}

func TestJoinCode_StoreErrorsAreInternal(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	e.st.Close()
	if r := setCode(owner, p.ID, map[string]any{"code": "MATH101"}); r.code < 500 && r.code != 404 && r.code != 401 {
		t.Fatalf("closed store: %d", r.code)
	}
	var _ = store.ErrCodeTaken
}

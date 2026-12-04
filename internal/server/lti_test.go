package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/lti"
	"github.com/rom/plenum/internal/lti/ltitest"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// ---- fake LMS harness ----

type ltiEnv struct {
	*env
	plat *ltitest.Platform
	pid  string // registration id
}

const ltiTarget = "http://localhost:8080/lti/launch"

func newLTIEnv(t *testing.T, reg map[string]any, opts ...envOpt) *ltiEnv {
	t.Helper()
	opts = append([]envOpt{func(c *config.Config) { c.LTI.Enabled = true }}, opts...)
	e := newEnv(t, opts...)
	plat := ltitest.New(t)
	plat.ToolJWKS = e.ts.URL + "/lti/jwks"
	e.srv.SetLTIHTTPClient(plat.Client())
	in := map[string]any{"name": "Moodle", "issuer": plat.Issuer(), "client_id": plat.ClientID, "deployments": []string{plat.DeploymentID},
		"auth_url": plat.AuthURL(), "jwks_url": plat.JWKSURL(), "token_url": plat.TokenURL(),
		"frame_origins": []string{"https://school.example.org"}}
	for k, v := range reg {
		in[k] = v
	}
	r := e.admin.do("POST", "/api/v1/admin/lti/platforms", in)
	if r.code != 201 {
		t.Fatalf("register: %d %s", r.code, r.body)
	}
	var p ltiPlatformView
	r.json(t, &p)
	return &ltiEnv{env: e, plat: plat, pid: p.ID}
}

// browser is a cookie-less client: the LTI state cookie is Secure and the
// test server speaks HTTP, so it is carried by hand.
func (le *ltiEnv) browser() *client {
	c := le.client()
	c.hc.Jar = nil
	return c
}

type loginResult struct {
	state, nonce, cookie string
	authURL              *url.URL
}

func (le *ltiEnv) login(t *testing.T, c *client, extra url.Values) loginResult {
	t.Helper()
	q := url.Values{"iss": {le.plat.Issuer()}, "login_hint": {"hint-1"}, "target_link_uri": {ltiTarget},
		"client_id": {le.plat.ClientID}, "lti_message_hint": {"msg-1"}, "lti_deployment_id": {le.plat.DeploymentID}}
	for k, v := range extra {
		q[k] = v
	}
	r := c.raw("GET", "/lti/login?"+q.Encode(), nil, nil)
	if r.code != 302 {
		t.Fatalf("login: %d %s", r.code, r.body)
	}
	u, _ := url.Parse(r.header.Get("Location"))
	if !strings.HasPrefix(u.String(), le.plat.AuthURL()) {
		t.Fatalf("login redirect = %s", u)
	}
	var cookie string
	for _, sc := range r.header.Values("Set-Cookie") {
		if strings.HasPrefix(sc, ltiStateCookie+"=") {
			cookie = strings.SplitN(sc, ";", 2)[0]
			for _, attr := range []string{"Secure", "HttpOnly", "SameSite=None", "Partitioned", "Path=/lti/"} {
				if !strings.Contains(sc, attr) {
					t.Fatalf("state cookie lacks %s: %s", attr, sc)
				}
			}
		}
	}
	if cookie == "" {
		t.Fatal("no state cookie")
	}
	return loginResult{state: u.Query().Get("state"), nonce: u.Query().Get("nonce"), cookie: cookie, authURL: u}
}

// post sends the platform's form post to /lti/launch and returns the
// redirect fragment.
func (le *ltiEnv) post(t *testing.T, c *client, cookie string, form url.Values) url.Values {
	t.Helper()
	hdr := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	if cookie != "" {
		hdr["Cookie"] = cookie
	}
	r := c.raw("POST", "/lti/launch", strings.NewReader(form.Encode()), hdr)
	if r.code != 303 {
		t.Fatalf("launch: %d %s", r.code, r.body)
	}
	loc := r.header.Get("Location")
	if !strings.HasPrefix(loc, ltiViewPath+"#") {
		t.Fatalf("launch redirect = %s", loc)
	}
	frag, _ := url.ParseQuery(strings.TrimPrefix(loc, ltiViewPath+"#"))
	return frag
}

// launch runs login and launch for a user and returns the fragment.
func (le *ltiEnv) launch(t *testing.T, msgType, sub string, roles []string, mutate func(map[string]any)) url.Values {
	t.Helper()
	c := le.browser()
	lr := le.login(t, c, nil)
	claims := le.plat.Claims(msgType, sub, roles, lr.nonce)
	if mutate != nil {
		mutate(claims)
	}
	return le.post(t, c, lr.cookie, ltitest.FormPostLaunch(le.plat.Sign(t, claims), lr.state))
}

func (le *ltiEnv) session(t *testing.T, frag url.Values) ltiSessionResponse {
	t.Helper()
	if frag.Get("error") != "" {
		t.Fatalf("launch error %q", frag.Get("error"))
	}
	r := le.client().do("POST", "/api/v1/lti/session", map[string]string{"ticket": frag.Get("t")})
	if r.code != 200 {
		t.Fatalf("session: %d %s", r.code, r.body)
	}
	var out ltiSessionResponse
	r.json(t, &out)
	return out
}

func (le *ltiEnv) ctxClient(token string) *client {
	c := le.client()
	c.headers[ltiContextHdr] = token
	return c
}

func (le *ltiEnv) audited(t *testing.T, action string) []store.AuditEvent {
	t.Helper()
	evs, err := le.st.ListAudit(context.Background(), store.AuditFilter{Action: action})
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func ltiDeck() *model.Presentation {
	return &model.Presentation{Title: "Week 1 quiz", Settings: model.Settings{ParticipantAccess: model.AccessLTI},
		Slides: []model.Slide{
			{ID: "q1", Type: model.Quiz, Title: "Pick", Options: []model.Option{{ID: "a", Label: "Yes"}, {ID: "b", Label: "No"}}, Correct: []string{"a"}},
			{ID: "gr", Type: model.Quiz, QuizKind: model.QuizGraded, Title: "Explain", Accepted: []string{"light to sugar"}, TimeLimit: 60},
		}}
}

func verifyToolJWT(t *testing.T, le *ltiEnv, tok string) map[string]any {
	t.Helper()
	r := le.client().raw("GET", "/lti/jwks", nil, nil)
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(r.body, &set); err != nil || len(set.Keys) == 0 {
		t.Fatalf("jwks: %s", r.body)
	}
	parsed, err := jwt.ParseSigned(tok, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	keys := set.Key(parsed.Headers[0].KeyID)
	if len(keys) != 1 {
		t.Fatalf("kid %q not in JWKS", parsed.Headers[0].KeyID)
	}
	var c map[string]any
	if err := parsed.Claims(keys[0].Key, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// ---- full flows ----

// Deep linking → learner launches → quiz → session end → grades in the
// LMS gradebook, with graded free text first PendingManual and final
// after grading.
func TestLTI_FullFlow_DeepLinkLaunchGrades(t *testing.T) {
	le := newLTIEnv(t, map[string]any{"link_by_email": true, "store_pii": true})
	teacher := le.user("teacher@school.example.org", auth.RolePresenter)
	pres := teacher.createPres(ltiDeck())

	// Deep linking: the instructor's LMS identity links to the existing
	// account by e-mail (allowed by the registration and the SSO rules).
	s := le.session(t, le.launch(t, lti.MsgDeepLinking, "teacher", []string{lti.RoleInstructor}, nil))
	if s.Role != ltiRoleDeepLink || s.Context == "" || !s.AcceptLineItem || s.Platform != "Moodle" {
		t.Fatalf("deep link session = %+v", s)
	}
	ic := le.ctxClient(s.Context)
	var list []ltiPresentationRef
	ic.do("GET", "/api/v1/lti/presentations", nil).json(t, &list)
	if len(list) != 1 || list[0].ID != pres.ID || list[0].Quiz != 2 || list[0].MaxPoints != 2000 {
		t.Fatalf("presentations = %+v", list)
	}
	r := ic.do("POST", "/api/v1/lti/deeplink", map[string]any{"presentation_id": pres.ID, "gradable": true})
	if r.code != 200 {
		t.Fatalf("deeplink: %d %s", r.code, r.body)
	}
	var dl struct{ ReturnURL, JWT string }
	_ = json.Unmarshal(r.body, &struct {
		R *string `json:"return_url"`
		J *string `json:"jwt"`
	}{&dl.ReturnURL, &dl.JWT})
	if dl.ReturnURL != le.plat.Server.URL+"/deeplink/return" {
		t.Fatalf("return url %q", dl.ReturnURL)
	}
	claims := verifyToolJWT(t, le, dl.JWT)
	if claims["iss"] != le.plat.ClientID || claims["aud"] != le.plat.Issuer() || claims[lti.ClaimDLData] != "opaque-platform-data" ||
		claims[lti.ClaimMessageType] != lti.MsgDeepLinkingResult || claims[lti.ClaimDeploymentID] != le.plat.DeploymentID {
		t.Fatalf("deep link response = %v", claims)
	}
	item := claims[lti.ClaimDLContentItems].([]any)[0].(map[string]any)
	li := item["lineItem"].(map[string]any)
	if item["url"] != "http://localhost:8080/lti/launch" || li["scoreMaximum"].(float64) != 2000 || item["title"] != pres.Title {
		t.Fatalf("content item = %v", item)
	}
	custom := item["custom"].(map[string]any)
	if len(le.audited(t, "lti.deeplink")) != 1 || len(le.audited(t, "lti.account_link")) != 1 {
		t.Fatal("deep linking not audited")
	}

	// The platform stores the link and creates the line item.
	liURL := le.plat.AddLineItem(lti.LineItem{Label: pres.Title, ScoreMaximum: 2000, ResourceLinkID: "link-1"})
	learnerLaunch := func(sub string) ltiSessionResponse {
		return le.session(t, le.launch(t, lti.MsgResourceLink, sub, []string{lti.RoleLearner}, func(c map[string]any) {
			c[lti.ClaimCustom] = custom
			c[lti.ClaimAGS] = map[string]any{"scope": []string{lti.ScopeScore, lti.ScopeLineItem}, "lineitems": le.plat.LineItemsURL(), "lineitem": liURL}
		}))
	}
	l1, l2 := learnerLaunch("s1"), learnerLaunch("s2")
	if l1.Role != ltiRoleLearner || l1.Presentation.ID != pres.ID || l1.ParticipantToken == "" || l1.Participant == l2.Participant {
		t.Fatalf("learner session = %+v", l1)
	}
	// The same learner gets the same pseudonymous participant id.
	if again := learnerLaunch("s1"); again.Participant != l1.Participant {
		t.Fatal("pseudonym not stable")
	}
	// participant_access "lti": joining without an LTI token is refused.
	if r := le.client().do("POST", "/api/v1/join", map[string]string{"code": pres.Code}); r.code != 403 || r.errCode() != "lti_required" {
		t.Fatalf("anonymous join: %d %s", r.code, r.body)
	}
	join := func(s ltiSessionResponse) *participant {
		c := le.client()
		r := c.do("POST", "/api/v1/join", map[string]string{"code": pres.Code, "token": s.ParticipantToken})
		if r.code != 200 {
			t.Fatalf("join: %d %s", r.code, r.body)
		}
		var j joinResponse
		r.json(t, &j)
		if j.Participant != s.Participant {
			t.Fatalf("joined as %s, want %s", j.Participant, s.Participant)
		}
		c.headers[participantHeader] = j.Token
		return &participant{client: c, code: pres.Code, token: j.Token, id: j.Participant}
	}
	p1, p2 := join(l1), join(l2)
	// The access info tells the join page what is going on.
	var info accessInfo
	le.client().do("GET", "/api/v1/access/"+pres.Code, nil).json(t, &info)
	if info.ParticipantAccess != model.AccessLTI || !info.Available {
		t.Fatalf("access = %+v", info)
	}

	// The quiz.
	for _, c := range []live.Control{{Action: "start"}, {Action: "goto", Index: 0}} {
		if r := teacher.control(pres.ID, c); r.code != 200 {
			t.Fatalf("control: %d %s", r.code, r.body)
		}
	}
	if r := p1.respond("q1", model.Answer{Choices: []string{"a"}}); r.code != 200 {
		t.Fatalf("respond: %d %s", r.code, r.body)
	}
	p2.respond("q1", model.Answer{Choices: []string{"b"}})
	teacher.control(pres.ID, live.Control{Action: "goto", Index: 1})
	p1.respond("gr", model.Answer{Text: "Plants use sunlight"})
	if r := teacher.control(pres.ID, live.Control{Action: "stop"}); r.code != 200 {
		t.Fatalf("stop: %d", r.code)
	}
	if len(le.audited(t, "lti.grades_queue")) != 1 {
		t.Fatal("session end did not queue grades")
	}
	if sent, failed := le.srv.ltiGradeTick(context.Background()); sent != 2 || failed != 0 {
		t.Fatalf("tick sent %d failed %d", sent, failed)
	}
	scores := le.plat.Scores(liURL)
	if len(scores) != 2 {
		t.Fatalf("scores = %+v", scores)
	}
	byUser := map[string]lti.Score{}
	for _, sc := range scores {
		byUser[sc.UserID] = sc
	}
	if s1 := byUser["s1"]; *s1.ScoreGiven != 1000 || *s1.ScoreMaximum != 2000 || s1.GradingProgress != lti.GradingPendingMan || s1.ActivityProgress != lti.ActivitySubmitted {
		t.Fatalf("s1 = %+v", s1)
	}
	if s2 := byUser["s2"]; *s2.ScoreGiven != 0 || s2.GradingProgress != lti.GradingFullyGraded {
		t.Fatalf("s2 = %+v", s2)
	}

	// Status view.
	var st ltiStatus
	teacher.do("GET", "/api/v1/presentations/"+pres.ID+"/lti", nil).json(t, &st)
	if len(st.Links) != 1 || !st.Links[0].Gradable || !st.Links[0].CanGrade || st.Counts["sent"] != 2 || st.Max != 2000 || len(st.Learners) != 2 {
		t.Fatalf("status = %+v", st)
	}
	if st.Learners[0].Name == "" || st.Learners[0].Nickname == "" {
		t.Fatalf("store_pii: names expected: %+v", st.Learners[0])
	}

	// Grade the free text, send again: final grade replaces PendingManual.
	sess, _ := le.lm.Get(context.Background(), pres.ID)
	key := sess.Snapshot().Results.Quiz.Grading[0].Key
	if r := teacher.control(pres.ID, live.Control{Action: "grade", Slide: "gr", Target: key, Status: model.GradeCorrect}); r.code != 200 {
		t.Fatalf("grade: %d %s", r.code, r.body)
	}
	if r := teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{}); r.code != 202 {
		t.Fatalf("send grades: %d %s", r.code, r.body)
	}
	le.srv.ltiGradeTick(context.Background())
	scores = le.plat.Scores(liURL)
	last := scores[len(scores)-1]
	if len(scores) != 4 {
		t.Fatalf("scores after resend = %d", len(scores))
	}
	final := map[string]lti.Score{}
	for _, sc := range scores[2:] {
		final[sc.UserID] = sc
	}
	if f := final["s1"]; *f.ScoreGiven != 2000 || f.GradingProgress != lti.GradingFullyGraded {
		t.Fatalf("final s1 = %+v (last %+v)", f, last)
	}
	if len(le.audited(t, "lti.grades_send")) < 2 {
		t.Fatal("grade passback not audited")
	}
	// Viewers of the presentation cannot see or send grades.
	other := le.user("other@school.example.org", auth.RolePresenter)
	if r := other.do("GET", "/api/v1/presentations/"+pres.ID+"/lti", nil); r.code != 404 {
		t.Fatalf("stranger status: %d", r.code)
	}
	if r := other.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{}); r.code != 404 {
		t.Fatalf("stranger send: %d", r.code)
	}
}

// An instructor opens an unconfigured link: a presenter account is
// provisioned in the platform's unit, the link is bound in the iframe, and
// a hand-off ticket signs the instructor in in a new window.
func TestLTI_InstructorBindAndHandoff(t *testing.T) {
	e0 := newLTIEnv(t, nil)
	unit := e0.admin.do("POST", "/api/v1/admin/units", map[string]any{"name": "Biology"})
	var u store.Unit
	unit.json(t, &u)
	r := e0.admin.do("PUT", "/api/v1/admin/lti/platforms/"+e0.pid, map[string]any{"name": "Moodle", "issuer": e0.plat.Issuer(),
		"client_id": e0.plat.ClientID, "deployments": []string{e0.plat.DeploymentID}, "auth_url": e0.plat.AuthURL(),
		"jwks_url": e0.plat.JWKSURL(), "token_url": e0.plat.TokenURL(), "unit_id": u.ID, "instructor_access": "editor"})
	if r.code != 200 {
		t.Fatalf("update: %d %s", r.code, r.body)
	}
	le := e0
	s := le.session(t, le.launch(t, lti.MsgResourceLink, "teach-2", []string{lti.RoleInstructor}, nil))
	if s.Role != ltiRoleInstructor || s.Presentation != nil || s.Context == "" {
		t.Fatalf("instructor session = %+v", s)
	}
	// Without store_pii the account has a synthetic address.
	users, _ := le.st.ListUsers(context.Background())
	var inst *store.User
	for _, x := range users {
		if strings.HasSuffix(x.Email, "@"+ltiNoEmailDomain) {
			inst = x
		}
	}
	if inst == nil || inst.Role != auth.RolePresenter || strings.Contains(inst.Name, "Test Person") {
		t.Fatalf("provisioned = %+v", inst)
	}
	if unitOf, _ := le.st.UserUnit(context.Background(), inst.ID); unitOf != u.ID {
		t.Fatalf("unit = %q", unitOf)
	}
	// Someone else's presentation cannot be bound.
	foreign := le.admin.createPres(ltiDeck())
	ic := le.ctxClient(s.Context)
	if r := ic.do("POST", "/api/v1/lti/bind", map[string]any{"presentation_id": foreign.ID}); r.code != 404 {
		t.Fatalf("bind foreign: %d", r.code)
	}
	// Hand-off: sign in in a new window, create a presentation there.
	r = ic.do("POST", "/api/v1/lti/handoff", nil)
	var h struct {
		URL string `json:"url"`
	}
	r.json(t, &h)
	frag, _ := url.ParseQuery(strings.TrimPrefix(h.URL, ltiViewPath+"#"))
	win := le.client()
	r = win.do("POST", "/api/v1/lti/signin", map[string]string{"ticket": frag.Get("h")})
	if r.code != 200 || !strings.Contains(string(r.body), "/dashboard") {
		t.Fatalf("signin: %d %s", r.code, r.body)
	}
	if r := win.do("POST", "/api/v1/lti/signin", map[string]string{"ticket": frag.Get("h")}); r.code != 401 {
		t.Fatalf("hand-off reused: %d", r.code)
	}
	win.refreshCSRF()
	own := win.createPres(ltiDeck())
	r = ic.do("POST", "/api/v1/lti/bind", map[string]any{"presentation_id": own.ID, "gradable": true})
	if r.code != 200 {
		t.Fatalf("bind: %d %s", r.code, r.body)
	}
	// The next launch of the link opens that presentation, for a second
	// instructor of the course too (editor access granted).
	s2 := le.session(t, le.launch(t, lti.MsgResourceLink, "teach-3", []string{lti.RoleTeachingAsst}, nil))
	if s2.Presentation == nil || s2.Presentation.ID != own.ID {
		t.Fatalf("second instructor = %+v", s2)
	}
	if len(le.audited(t, "lti.grant")) != 1 || len(le.audited(t, "lti.link")) != 1 || len(le.audited(t, "lti.account_create")) != 2 {
		t.Fatal("instructor actions not audited")
	}
	// A learner launch of the bound link works; deep linking does not.
	if s := le.session(t, le.launch(t, lti.MsgResourceLink, "kid", []string{lti.RoleLearner}, nil)); s.Presentation.ID != own.ID {
		t.Fatalf("learner = %+v", s)
	}
	if f := le.launch(t, lti.MsgDeepLinking, "kid", []string{lti.RoleLearner}, nil); f.Get("error") != "role" {
		t.Fatalf("learner deep link: %v", f)
	}
	// Learners get no instructor context; a learner on an unbound link
	// sees "not ready".
	f := le.launch(t, lti.MsgResourceLink, "kid", []string{lti.RoleLearner}, func(c map[string]any) {
		c[lti.ClaimResourceLink] = map[string]any{"id": "link-2"}
	})
	if f.Get("error") != "not_ready" {
		t.Fatalf("unbound learner: %v", f)
	}
	if r := le.ctxClient("forged").do("GET", "/api/v1/lti/presentations", nil); r.code != 401 {
		t.Fatalf("forged context: %d", r.code)
	}
	if r := ic.do("POST", "/api/v1/lti/deeplink", map[string]any{"presentation_id": own.ID}); r.code != 403 {
		t.Fatalf("deeplink with a resource link context: %d", r.code)
	}
	// A disabled account cannot launch or use its context.
	inst, _ = le.st.GetUser(context.Background(), inst.ID)
	inst.Disabled = true
	_ = le.st.UpdateUser(context.Background(), inst)
	if r := ic.do("GET", "/api/v1/lti/presentations", nil); r.code != 403 {
		t.Fatalf("disabled context: %d", r.code)
	}
	if f := le.launch(t, lti.MsgResourceLink, "teach-2", []string{lti.RoleInstructor}, nil); f.Get("error") != "account_disabled" {
		t.Fatalf("disabled launch: %v", f)
	}
}

// LTI never takes over an account by e-mail unless the registration and
// the SSO linking rules both allow it, and never an administrator's.
func TestLTI_SecurityAccountLinking(t *testing.T) {
	le := newLTIEnv(t, map[string]any{"store_pii": true}) // link_by_email off
	le.user("teach@school.example.org", auth.RolePresenter)
	if f := le.launch(t, lti.MsgResourceLink, "teach", []string{lti.RoleInstructor}, nil); f.Get("error") != "account_exists" {
		t.Fatalf("linked without permission: %v", f)
	}
	r := le.admin.do("GET", "/api/v1/admin/lti/platforms", nil)
	var ps []ltiPlatformView
	r.json(t, &ps)
	in := map[string]any{"name": "Moodle", "issuer": ps[0].Issuer, "client_id": ps[0].ClientID, "deployments": ps[0].Deployments,
		"auth_url": ps[0].AuthURL, "jwks_url": ps[0].JWKSURL, "token_url": ps[0].TokenURL, "link_by_email": true, "store_pii": true}
	if r := le.admin.do("PUT", "/api/v1/admin/lti/platforms/"+le.pid, in); r.code != 200 {
		t.Fatal(r.code)
	}
	// The administrator's address is never linked.
	if f := le.launch(t, lti.MsgResourceLink, "admin", []string{lti.RoleInstructor}, func(c map[string]any) {
		c["email"] = "admin@example.com"
	}); f.Get("error") != "account_exists" {
		t.Fatalf("admin account linked: %v", f)
	}
	// With SSO linking off globally, the registration cannot override it.
	le.cfg.Auth.OIDC.LinkByEmail = false
	if f := le.launch(t, lti.MsgResourceLink, "teach", []string{lti.RoleInstructor}, nil); f.Get("error") != "account_exists" {
		t.Fatalf("linked against the SSO rules: %v", f)
	}
	le.cfg.Auth.OIDC.LinkByEmail = true
	if f := le.launch(t, lti.MsgResourceLink, "teach", []string{lti.RoleInstructor}, nil); f.Get("t") == "" {
		t.Fatalf("allowed link failed: %v", f)
	}
	if len(le.audited(t, "lti.account_link")) != 4 {
		t.Fatalf("link decisions audited: %d", len(le.audited(t, "lti.account_link")))
	}
}

// Every check of the launch: browser binding, replay, signature and
// claims, platform and deployment.
func TestLTI_SecurityLaunchNegative(t *testing.T) {
	le := newLTIEnv(t, nil)
	other := ltitest.New(t)
	sign := func(c map[string]any) string { return le.plat.Sign(t, c) }
	base := func(nonce string) map[string]any {
		return le.plat.Claims(lti.MsgResourceLink, "u1", []string{lti.RoleLearner}, nonce)
	}
	cases := []struct {
		name  string
		token func(nonce string) string
		want  string
	}{
		{"bad signature", func(n string) string { return ltitest.SignRS256(t, other.Key, le.plat.KID, base(n)) }, "token"},
		{"wrong aud", func(n string) string { c := base(n); c["aud"] = "x"; return sign(c) }, "token"},
		{"expired", func(n string) string {
			c := base(n)
			c["exp"] = time.Now().Add(-time.Minute).Unix()
			return sign(c)
		}, "token"},
		{"wrong nonce", func(n string) string { return sign(base("not-" + n)) }, "token"},
		{"unknown deployment", func(n string) string { c := base(n); c[lti.ClaimDeploymentID] = "x"; return sign(c) }, "token"},
		{"alg none", func(n string) string { return ltitest.Unsigned(base(n)) }, "token"},
		{"HS256", func(n string) string {
			return ltitest.SignHS256(t, []byte("secret-secret-secret-secret-1234"), le.plat.KID, base(n))
		}, "token"},
		{"other issuer's token", func(n string) string {
			c := other.Claims(lti.MsgResourceLink, "u1", nil, n)
			c["aud"] = le.plat.ClientID
			return other.Sign(t, c)
		}, "token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := le.browser()
			lr := le.login(t, c, nil)
			if f := le.post(t, c, lr.cookie, ltitest.FormPostLaunch(tc.token(lr.nonce), lr.state)); f.Get("error") != tc.want {
				t.Fatalf("got %v", f)
			}
		})
	}
	evs := le.audited(t, "lti.launch")
	if len(evs) < len(cases) || evs[0].Outcome != "failure" {
		t.Fatalf("failed launches audited: %d", len(evs))
	}

	// The replay checks need a launch that succeeds: an instructor.
	base = func(nonce string) map[string]any {
		return le.plat.Claims(lti.MsgResourceLink, "teacher", []string{lti.RoleInstructor}, nonce)
	}
	t.Run("replayed form post", func(t *testing.T) {
		c := le.browser()
		lr := le.login(t, c, nil)
		form := ltitest.FormPostLaunch(sign(base(lr.nonce)), lr.state)
		if f := le.post(t, c, lr.cookie, form); f.Get("t") == "" {
			t.Fatalf("first: %v", f)
		}
		if f := le.post(t, c, lr.cookie, form); f.Get("error") != "state" {
			t.Fatalf("replay: %v", f)
		}
	})
	t.Run("replayed nonce", func(t *testing.T) {
		// Two states that carry the same nonce: the second use of the
		// nonce is refused even though its state is fresh.
		c := le.browser()
		lr := le.login(t, c, nil)
		tok := sign(base(lr.nonce))
		if f := le.post(t, c, lr.cookie, ltitest.FormPostLaunch(tok, lr.state)); f.Get("t") == "" {
			t.Fatalf("first: %v", f)
		}
		st2 := "second-state"
		_ = le.st.PutLTIState(context.Background(), st2, ltiLoginState{Platform: le.pid, Nonce: lr.nonce, LoginHint: "h"}, time.Now().Add(time.Minute).UnixMilli())
		cookie := ltiStateCookie + "=" + le.srv.d().lti.signer.Sign("st~"+st2)
		if f := le.post(t, c, cookie, ltitest.FormPostLaunch(tok, st2)); f.Get("error") != "replay" {
			t.Fatalf("replayed nonce: %v", f)
		}
	})
	t.Run("state of another browser", func(t *testing.T) {
		a, b := le.browser(), le.browser()
		la := le.login(t, a, nil)
		lb := le.login(t, b, nil)
		if f := le.post(t, a, la.cookie, ltitest.FormPostLaunch(sign(base(lb.nonce)), lb.state)); f.Get("error") != "state" {
			t.Fatalf("cross-browser state: %v", f)
		}
	})
	t.Run("forged cookie", func(t *testing.T) {
		c := le.browser()
		lr := le.login(t, c, nil)
		if f := le.post(t, c, ltiStateCookie+"=st~"+lr.state+".AAAA", ltitest.FormPostLaunch(sign(base(lr.nonce)), lr.state)); f.Get("relogin") == "" {
			t.Fatalf("forged cookie: %v", f)
		}
	})
	t.Run("blocked cookie: relogin in a new window", func(t *testing.T) {
		c := le.browser()
		lr := le.login(t, c, nil)
		c = le.browser() // a browser that did not keep the cookie
		f := le.post(t, c, "", ltitest.FormPostLaunch(sign(base(lr.nonce)), lr.state))
		rl := f.Get("relogin")
		if rl == "" {
			t.Fatalf("no relogin offered: %v", f)
		}
		r := c.raw("GET", "/lti/relogin?t="+url.QueryEscape(rl), nil, nil)
		if r.code != 302 || !strings.Contains(r.header.Get("Location"), "login_hint=hint-1") || !strings.Contains(r.header.Get("Location"), "lti_message_hint=msg-1") {
			t.Fatalf("relogin: %d %s", r.code, r.header.Get("Location"))
		}
		if r := c.raw("GET", "/lti/relogin?t="+url.QueryEscape(rl), nil, nil); r.code != 303 {
			t.Fatalf("relogin reused: %d", r.code)
		}
		if f := le.post(t, c, "", ltitest.FormPostLaunch("x", "unknown-state")); f.Get("error") != "state" {
			t.Fatalf("unknown state without cookie: %v", f)
		}
	})
	t.Run("deep linking checks", func(t *testing.T) {
		dl := func(mut func(map[string]any)) string {
			return le.launch(t, lti.MsgDeepLinking, "teacher", []string{lti.RoleInstructor}, func(c map[string]any) {
				st := c[lti.ClaimDeepLinkSettings].(map[string]any)
				mut(st)
			}).Get("error")
		}
		if e := dl(func(st map[string]any) { st["deep_link_return_url"] = "https://evil.example/return" }); e != "return_origin" {
			t.Fatalf("foreign return URL: %q", e)
		}
		if e := dl(func(st map[string]any) { st["accept_types"] = []string{"file"} }); e != "unsupported" {
			t.Fatalf("no resource links: %q", e)
		}
	})
	t.Run("ticket used once", func(t *testing.T) {
		f := le.launch(t, lti.MsgResourceLink, "teacher", []string{lti.RoleInstructor}, nil)
		le.session(t, f)
		if r := le.client().do("POST", "/api/v1/lti/session", map[string]string{"ticket": f.Get("t")}); r.code != 401 {
			t.Fatalf("ticket replay: %d", r.code)
		}
		if r := le.client().do("POST", "/api/v1/lti/session", map[string]string{"ticket": "garbage.x"}); r.code != 401 {
			t.Fatalf("garbage ticket: %d", r.code)
		}
	})
	t.Run("platform error and malformed posts", func(t *testing.T) {
		c := le.browser()
		if f := le.post(t, c, "", url.Values{"error": {"login_required"}}); f.Get("error") != "denied" {
			t.Fatalf("platform error: %v", f)
		}
		if f := le.post(t, c, "", url.Values{"state": {"x"}}); f.Get("error") != "launch" {
			t.Fatalf("no id_token: %v", f)
		}
	})
	t.Run("login checks", func(t *testing.T) {
		c := le.browser()
		bad := func(q url.Values, want string) {
			t.Helper()
			r := c.raw("POST", "/lti/login", strings.NewReader(q.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
			if r.code != 303 || !strings.HasSuffix(r.header.Get("Location"), "#error="+want) {
				t.Fatalf("%v: %d %s", q, r.code, r.header.Get("Location"))
			}
		}
		ok := url.Values{"iss": {le.plat.Issuer()}, "login_hint": {"h"}, "target_link_uri": {ltiTarget}, "client_id": {le.plat.ClientID}}
		with := func(k, v string) url.Values {
			q := url.Values{}
			for kk, vv := range ok {
				q[kk] = vv
			}
			q.Set(k, v)
			return q
		}
		bad(with("iss", "https://unknown.example"), "platform")
		bad(with("client_id", "other"), "platform")
		bad(with("lti_deployment_id", "nope"), "deployment")
		bad(with("target_link_uri", "https://evil.example/lti/launch"), "login")
		bad(with("login_hint", ""), "login")
		// POST works like GET; client_id may be omitted when unique.
		q := with("client_id", "")
		r := c.raw("POST", "/lti/login", strings.NewReader(q.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if r.code != 302 {
			t.Fatalf("post login: %d", r.code)
		}
	})
}

func TestLTI_Disabled(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/lti/login", "/lti/jwks", "/.well-known/jwks.json", "/lti/relogin", "/lti/register"} {
		if r := e.client().raw("GET", p, nil, nil); r.code != 404 {
			t.Errorf("%s: %d", p, r.code)
		}
	}
	if r := e.client().raw("POST", "/lti/launch", nil, nil); r.code != 404 {
		t.Errorf("launch: %d", r.code)
	}
	if r := e.client().do("POST", "/api/v1/lti/session", map[string]string{"ticket": "x"}); r.code != 404 {
		t.Errorf("session: %d", r.code)
	}
	if r := e.admin.do("GET", "/api/v1/admin/lti", nil); r.code != 200 || !strings.Contains(string(r.body), `"enabled":false`) {
		t.Errorf("tool: %d %s", r.code, r.body)
	}
	if r := e.admin.do("GET", "/api/v1/admin/lti/platforms", nil); r.code != 404 {
		t.Errorf("platforms: %d", r.code)
	}
	pres := e.admin.createPres(ltiDeck())
	if r := e.admin.do("GET", "/api/v1/presentations/"+pres.ID+"/lti", nil); r.code != 200 {
		t.Errorf("status: %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{}); r.code != 404 {
		t.Errorf("grades: %d", r.code)
	}
	// participant_access "lti" without LTI: nobody can join.
	if r := e.client().do("POST", "/api/v1/join", map[string]string{"code": pres.Code}); r.code != 403 {
		t.Errorf("join: %d", r.code)
	}
}

func TestLTI_RateLimited(t *testing.T) {
	le := newLTIEnv(t, nil, func(c *config.Config) { c.RateLimit.Enabled = true; c.LTI.LaunchesPerMinutePerIP = 1 })
	c := le.browser()
	n429 := 0
	for i := 0; i < 20; i++ {
		if r := c.raw("GET", "/lti/login?iss=x", nil, nil); r.code == 429 {
			n429++
		}
	}
	if n429 == 0 {
		t.Fatal("login initiation is not rate limited")
	}
}

// ---- administration ----

func TestLTI_AdminRegistrationAndKeys(t *testing.T) {
	le := newLTIEnv(t, nil)
	base := map[string]any{"name": "Canvas", "issuer": "https://canvas.instructure.com", "client_id": "10000000000001",
		"deployments": []string{"1:abc"}, "auth_url": "https://sso.canvaslms.com/api/lti/authorize_redirect",
		"jwks_url": "https://sso.canvaslms.com/api/lti/security/jwks", "token_url": "https://sso.canvaslms.com/login/oauth2/token"}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for kk, vv := range base {
			m[kk] = vv
		}
		m[k] = v
		return m
	}
	for _, bad := range []map[string]any{
		with("issuer", "http://canvas.instructure.com"), with("issuer", ""), with("name", ""), with("client_id", ""),
		with("deployments", []string{}), with("auth_url", "not a url"), with("jwks_url", "https://u:p@x.example/jwks"),
		with("token_url", "ftp://x.example"), with("frame_origins", []string{"https://x.example/path"}),
		with("instructor_access", "owner"), with("unit_id", "nounit"), with("client_id", strings.Repeat("x", 300)),
	} {
		if r := le.admin.do("POST", "/api/v1/admin/lti/platforms", bad); r.code != 400 {
			t.Errorf("accepted %v: %d %s", bad, r.code, r.body)
		}
	}
	r := le.admin.do("POST", "/api/v1/admin/lti/platforms", with("frame_origins", []string{"https://School.Instructure.com/", "https://school.instructure.com"}))
	if r.code != 201 {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	var p ltiPlatformView
	r.json(t, &p)
	if len(p.FrameOrigins) != 1 || p.FrameOrigins[0] != "https://school.instructure.com" || p.InstructorAccess != "editor" || !p.Enabled ||
		len(p.EffectiveOrigins) != 3 {
		t.Fatalf("platform = %+v", p)
	}
	if r := le.admin.do("POST", "/api/v1/admin/lti/platforms", base); r.code != 409 {
		t.Fatalf("duplicate: %d", r.code)
	}
	// The views may be framed by the platforms, nothing else.
	csp := le.client().raw("GET", "/embed/lti", nil, nil).header.Get("Content-Security-Policy")
	for _, want := range []string{"https://school.instructure.com", "https://sso.canvaslms.com", le.plat.Issuer()} {
		if !strings.Contains(csp, "frame-ancestors") || !strings.Contains(csp, want) {
			t.Fatalf("embed CSP lacks %s: %s", want, csp)
		}
	}
	if !strings.Contains(csp, "form-action 'self' ") {
		t.Fatalf("form-action: %s", csp)
	}
	if other := le.client().raw("GET", "/dashboard", nil, nil).header.Get("Content-Security-Policy"); !strings.Contains(other, "frame-ancestors 'none'") ||
		strings.Contains(other, "school.instructure.com") {
		t.Fatalf("default CSP widened: %s", other)
	}
	// Disabling a platform removes its origins.
	off := with("enabled", false)
	off["frame_origins"] = []string{"https://school.instructure.com"}
	if r := le.admin.do("PUT", "/api/v1/admin/lti/platforms/"+p.ID, off); r.code != 200 {
		t.Fatalf("disable: %d", r.code)
	}
	if csp := le.client().raw("GET", "/embed/lti", nil, nil).header.Get("Content-Security-Policy"); strings.Contains(csp, "school.instructure.com") {
		t.Fatalf("disabled platform still framing: %s", csp)
	}
	if r := le.admin.do("PUT", "/api/v1/admin/lti/platforms/nope", base); r.code != 404 {
		t.Fatalf("update unknown: %d", r.code)
	}
	if r := le.admin.do("PUT", "/api/v1/admin/lti/platforms/"+p.ID, with("name", "")); r.code != 400 {
		t.Fatalf("update invalid: %d", r.code)
	}
	// Presenters cannot manage registrations.
	pr := le.user("p@example.org", auth.RolePresenter)
	for _, rr := range []resp{pr.do("GET", "/api/v1/admin/lti/platforms", nil), pr.do("POST", "/api/v1/admin/lti/platforms", base),
		pr.do("DELETE", "/api/v1/admin/lti/platforms/"+p.ID, nil), pr.do("POST", "/api/v1/admin/lti/keys/rotate", nil),
		pr.do("GET", "/api/v1/admin/lti", nil), pr.do("POST", "/api/v1/admin/lti/registrations", map[string]any{})} {
		if rr.code != 403 {
			t.Fatalf("presenter: %d", rr.code)
		}
	}

	// Tool configuration values.
	var info ltiToolInfo
	le.admin.do("GET", "/api/v1/admin/lti", nil).json(t, &info)
	if info.LoginURL != "http://localhost:8080/lti/login" || info.LaunchURL != "http://localhost:8080/lti/launch" ||
		info.JWKSURL != "http://localhost:8080/lti/jwks" || len(info.Keys) != 1 || info.ToolConfiguration["initiate_login_uri"] != info.LoginURL ||
		info.CanvasConfiguration["oidc_initiation_url"] != info.LoginURL {
		t.Fatalf("tool info = %+v", info)
	}
	first := info.Keys[0].KID
	// Rotation: both keys are published during the overlap.
	r = le.admin.do("POST", "/api/v1/admin/lti/keys/rotate", nil)
	r.json(t, &info)
	if len(info.Keys) != 2 || info.Keys[0].KID == first || info.Keys[1].Status != store.LTIKeyRetiring {
		t.Fatalf("after rotation = %+v", info.Keys)
	}
	var set jose.JSONWebKeySet
	jr := le.client().raw("GET", "/.well-known/jwks.json", nil, nil)
	if err := json.Unmarshal(jr.body, &set); err != nil || len(set.Keys) != 2 || jr.header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("jwks = %s", jr.body)
	}
	for _, k := range set.Keys {
		if !k.IsPublic() {
			t.Fatal("private key published")
		}
	}
	// New signatures use the new key.
	key, _ := le.srv.ltiActiveKey(context.Background())
	if key.KID != info.Keys[0].KID {
		t.Fatal("rotation did not switch the signing key")
	}
	// After the overlap the old key is dropped.
	later := time.Now().Add(le.cfg.LTI.KeyOverlap + time.Hour)
	le.srv.now = func() time.Time { return later }
	le.srv.purge(context.Background())
	le.client().raw("GET", "/lti/jwks", nil, nil).json(t, &set)
	if len(set.Keys) != 1 {
		t.Fatalf("old key still published: %d", len(set.Keys))
	}
	le.srv.now = time.Now
	// Sealed keys are never stored in clear.
	keys, _ := le.st.ListLTIKeys(context.Background())
	for _, k := range keys {
		if !strings.HasPrefix(k.Sealed, "v1.") || strings.Contains(k.Sealed, "PRIVATE") {
			t.Fatal("key not sealed")
		}
	}
	if r := le.admin.do("DELETE", "/api/v1/admin/lti/platforms/"+p.ID, nil); r.code != 204 {
		t.Fatalf("delete: %d", r.code)
	}
	if r := le.admin.do("DELETE", "/api/v1/admin/lti/platforms/"+p.ID, nil); r.code != 404 {
		t.Fatalf("delete twice: %d", r.code)
	}
	for _, a := range []string{"lti.platform_create", "lti.platform_update", "lti.platform_delete", "lti.key_rotate"} {
		if len(le.audited(t, a)) == 0 {
			t.Errorf("%s not audited", a)
		}
	}
}

// ---- grade passback edge cases ----

func ltiGradableSetup(t *testing.T, le *ltiEnv) (*client, *model.Presentation, string, []*participant) {
	t.Helper()
	teacher := le.user("teacher@example.org", auth.RolePresenter)
	pres := teacher.createPres(ltiDeck())
	custom := map[string]any{ltiCustomLink: le.srv.d().lti.signer.Sign("dl~" + pres.ID + "~" + le.pid), ltiCustomGraded: "1"}
	var ps []*participant
	for _, sub := range []string{"a", "b"} {
		s := le.session(t, le.launch(t, lti.MsgResourceLink, sub, []string{lti.RoleLearner}, func(c map[string]any) { c[lti.ClaimCustom] = custom }))
		c := le.client()
		var j joinResponse
		c.do("POST", "/api/v1/join", map[string]string{"code": pres.Code, "token": s.ParticipantToken}).json(t, &j)
		c.headers[participantHeader] = j.Token
		ps = append(ps, &participant{client: c, code: pres.Code, token: j.Token, id: j.Participant})
	}
	teacher.control(pres.ID, live.Control{Action: "start"})
	teacher.control(pres.ID, live.Control{Action: "goto", Index: 0})
	for _, p := range ps {
		if r := p.respond("q1", model.Answer{Choices: []string{"a"}}); r.code != 200 {
			t.Fatalf("respond: %d %s", r.code, r.body)
		}
	}
	return teacher, pres, custom[ltiCustomLink].(string), ps
}

// Grades are retried with backoff, line items are created when the link
// has none, and permanent errors fail without retrying.
func TestLTI_GradeRetriesAndLineItem(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	le.plat.FailScores = 1
	teacher.control(pres.ID, live.Control{Action: "stop"})
	ctx := context.Background()
	if sent, _ := le.srv.ltiGradeTick(ctx); sent != 1 {
		t.Fatalf("first tick sent %d", sent)
	}
	if items := le.plat.LineItems(); len(items) != 1 || items[0].ScoreMaximum != 2000 || items[0].Tag != ltiLineItemTag || items[0].ResourceLinkID != "link-1" {
		t.Fatalf("line item = %+v", items)
	}
	var st ltiStatus
	teacher.do("GET", "/api/v1/presentations/"+pres.ID+"/lti", nil).json(t, &st)
	if st.Counts["pending"] != 1 || st.Counts["sent"] != 1 {
		t.Fatalf("after a failure = %+v", st.Counts)
	}
	for _, l := range st.Learners {
		if l.Status == "pending" && (l.Grade.Attempts != 1 || l.Grade.LastError == "" || l.NextAt <= time.Now().UnixMilli()) {
			t.Fatalf("retry state = %+v", l)
		}
	}
	// Not due yet.
	if sent, _ := le.srv.ltiGradeTick(ctx); sent != 0 {
		t.Fatal("retried before the backoff")
	}
	// Make the retry due now.
	ls, _ := le.st.ListLTILearners(ctx, pres.ID)
	for _, l := range ls {
		if l.Status == store.LTIGradePending {
			_ = le.st.SetLTIGrade(ctx, l.LinkID, l.ParticipantID, l.Status, time.Now().Add(-time.Second).UnixMilli(), l.Grade)
		}
	}
	if sent, _ := le.srv.ltiGradeTick(ctx); sent != 1 {
		t.Fatal("retry did not send")
	}
	// A line item that disappeared is a permanent error.
	links, _ := le.st.ListLTILinks(ctx, pres.ID)
	links[0].LineItemURL = le.plat.Server.URL + "/lineitems/999"
	_ = le.st.PutLTILink(ctx, &links[0])
	teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{"link_id": links[0].ID})
	if _, failed := le.srv.ltiGradeTick(ctx); failed != 2 {
		t.Fatalf("permanent failures = %d", failed)
	}
	// Retries stop after grade_max_attempts.
	le.cfg.LTI.GradeMaxAttempts = 1
	links[0].LineItemURL = ""
	_ = le.st.PutLTILink(ctx, &links[0])
	le.plat.FailScores = 2
	teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{})
	if _, failed := le.srv.ltiGradeTick(ctx); failed != 2 {
		t.Fatalf("max attempts failures = %d", failed)
	}
	if ltiBackoff(1) < 12*time.Second || ltiBackoff(1) > 18*time.Second || ltiBackoff(40) > 73*time.Minute {
		t.Fatal("backoff out of range")
	}
}

func TestLTI_SendGradesChecks(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	links, _ := le.st.ListLTILinks(context.Background(), pres.ID)
	// Marking a link gradable via the panel.
	links[0].Gradable = false
	_ = le.st.PutLTILink(context.Background(), &links[0])
	if r := teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{"link_id": links[0].ID, "gradable": true}); r.code != 202 {
		t.Fatalf("send: %d %s", r.code, r.body)
	}
	l, _ := le.st.GetLTILink(context.Background(), links[0].ID)
	if !l.Gradable {
		t.Fatal("link not marked gradable")
	}
	if r := teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{"link_id": "nope", "gradable": true}); r.code != 404 {
		t.Fatalf("unknown link: %d", r.code)
	}
	// A presentation without quiz questions has nothing to grade.
	poll := teacher.createPres(&model.Presentation{Title: "Poll", Slides: []model.Slide{{Type: model.WordCloud, Title: "W"}}})
	_ = le.st.PutLTILink(context.Background(), &store.LTILink{ID: "lpoll", PlatformID: le.pid, PresentationID: poll.ID,
		AGSScopes: []string{lti.ScopeScore}, LineItemURL: "https://x/li"})
	if r := teacher.do("POST", "/api/v1/presentations/"+poll.ID+"/lti/grades", map[string]any{}); r.code != 409 {
		t.Fatalf("no quiz: %d", r.code)
	}
}

func TestLTI_Roster(t *testing.T) {
	le := newLTIEnv(t, map[string]any{"nrps": true})
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	le.plat.SetMembers([]lti.Member{{UserID: "a", Name: "Anna", Roles: []string{lti.RoleLearner}},
		{UserID: "c", Name: "Cecilia", Roles: []string{lti.RoleLearner}}, {UserID: "t", Name: "Teacher", Roles: []string{lti.RoleInstructor}}})
	links, _ := le.st.ListLTILinks(context.Background(), pres.ID)
	var roster []ltiRosterEntry
	r := teacher.do("GET", "/api/v1/presentations/"+pres.ID+"/lti/roster?link="+links[0].ID, nil)
	if r.code != 200 {
		t.Fatalf("roster: %d %s", r.code, r.body)
	}
	r.json(t, &roster)
	if len(roster) != 3 || !roster[0].Participated || roster[1].Participated || roster[2].Learner {
		t.Fatalf("roster = %+v", roster)
	}
	if r := teacher.do("GET", "/api/v1/presentations/"+pres.ID+"/lti/roster?link=nope", nil); r.code != 404 {
		t.Fatalf("unknown link: %d", r.code)
	}
	// Without the admin's opt-in there is no roster.
	in := map[string]any{"name": "Moodle", "issuer": le.plat.Issuer(), "client_id": le.plat.ClientID, "deployments": []string{le.plat.DeploymentID},
		"auth_url": le.plat.AuthURL(), "jwks_url": le.plat.JWKSURL(), "token_url": le.plat.TokenURL(), "nrps": false}
	le.admin.do("PUT", "/api/v1/admin/lti/platforms/"+le.pid, in)
	if r := teacher.do("GET", "/api/v1/presentations/"+pres.ID+"/lti/roster?link="+links[0].ID, nil); r.code != 403 {
		t.Fatalf("roster without opt-in: %d", r.code)
	}
	if len(le.audited(t, "lti.roster")) != 1 {
		t.Fatal("roster read not audited")
	}
}

// Learner data goes with "erase results"; LTI participant tokens cannot be
// minted from ordinary ones.
func TestLTI_ErasureAndTokens(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, ps := ltiGradableSetup(t, le)
	// An ordinary participant token for the same id is refused by the
	// LTI gate.
	plain := le.client()
	plain.headers[participantHeader] = le.srv.partSigner.Sign(pres.ID + ":" + ps[0].id)
	if r := plain.do("GET", "/api/v1/live/"+pres.Code+"/me", nil); r.code != 403 {
		t.Fatalf("plain token on an LTI presentation: %d", r.code)
	}
	if r := ps[0].do("GET", "/api/v1/live/"+pres.Code+"/me", nil); r.code != 200 {
		t.Fatalf("LTI token: %d", r.code)
	}
	if r := teacher.do("DELETE", "/api/v1/presentations/"+pres.ID+"/results", nil); r.code != 204 && r.code != 202 && r.code != 200 {
		t.Fatalf("erase: %d %s", r.code, r.body)
	}
	if ls, _ := le.st.ListLTILearners(context.Background(), pres.ID); len(ls) != 0 {
		t.Fatal("LTI learners survived erasure")
	}
}

// ---- dynamic registration ----

func TestLTI_DynamicRegistration(t *testing.T) {
	le := newLTIEnv(t, nil)
	var gotToken string
	var gotMeta map[string]any
	mux := http.NewServeMux()
	lms := httptest.NewTLSServer(mux)
	defer lms.Close()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": lms.URL, "authorization_endpoint": lms.URL + "/auth",
			"token_endpoint": lms.URL + "/token", "jwks_uri": lms.URL + "/jwks", "registration_endpoint": lms.URL + "/register",
			"https://purl.imsglobal.org/spec/lti-platform-configuration": map[string]any{"product_family_code": "moodle"}})
	})
	mux.HandleFunc("/bad-config", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": "https://elsewhere.example"})
	})
	mux.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotMeta)
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "dyn-client", "https://purl.imsglobal.org/spec/lti-tool-configuration": map[string]any{"deployment_id": "7"}})
	})
	le.srv.SetLTIHTTPClient(lms.Client())
	link := func() string {
		r := le.admin.do("POST", "/api/v1/admin/lti/registrations", map[string]any{})
		var out struct {
			URL string `json:"url"`
		}
		r.json(t, &out)
		return strings.TrimPrefix(out.URL, "http://localhost:8080")
	}
	u := link()
	q := "&openid_configuration=" + url.QueryEscape(lms.URL+"/.well-known/openid-configuration") + "&registration_token=reg-tok"
	r := le.client().raw("GET", u+q, nil, map[string]string{"Accept-Language": "sv-SE,sv;q=0.9"})
	if r.code != 200 || !strings.Contains(string(r.body), "registrerat") || !strings.Contains(r.header.Get("Content-Security-Policy"), "frame-ancestors "+lms.URL) {
		t.Fatalf("register: %d %s %s", r.code, r.body, r.header.Get("Content-Security-Policy"))
	}
	if gotToken != "Bearer reg-tok" || gotMeta["initiate_login_uri"] != "http://localhost:8080/lti/login" {
		t.Fatalf("registration request: %q %v", gotToken, gotMeta)
	}
	p, err := le.st.FindLTIPlatform(context.Background(), lms.URL, "dyn-client")
	if err != nil || p.Deployments[0] != "7" || !p.Enabled || p.Name != "moodle" {
		t.Fatalf("registered platform = %+v %v", p, err)
	}
	if r := le.client().raw("GET", u+q, nil, nil); r.code != 400 || !strings.Contains(string(r.body), "expired") {
		t.Fatalf("link reused: %d %s", r.code, r.body)
	}
	// The configuration must belong to the issuer it names.
	u2 := link()
	r = le.client().raw("GET", u2+"&openid_configuration="+url.QueryEscape(lms.URL+"/bad-config"), nil, nil)
	if r.code != 400 {
		t.Fatalf("mismatched issuer: %d %s", r.code, r.body)
	}
	if r := le.client().raw("GET", link()+"&openid_configuration=http://insecure.example/x", nil, nil); r.code != 400 {
		t.Fatalf("insecure config: %d", r.code)
	}
	if r := le.client().raw("GET", "/lti/register.js", nil, nil); r.code != 200 || !strings.Contains(string(r.body), "org.imsglobal.lti.close") {
		t.Fatalf("register.js: %d", r.code)
	}
	if r := le.admin.do("POST", "/api/v1/admin/lti/registrations", map[string]any{"unit_id": "nope"}); r.code != 400 {
		t.Fatalf("unknown unit: %d", r.code)
	}
	if len(le.audited(t, "lti.registration_link")) < 3 {
		t.Fatal("registration links not audited")
	}
}

// A key sealed under another master secret (the secret was replaced) is
// retired and replaced instead of breaking every launch.
func TestLTI_UnreadableKeyReplaced(t *testing.T) {
	le := newLTIEnv(t, nil)
	ctx := context.Background()
	old, err := lti.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := old.Seal([]byte("another master secret, long enough"))
	pub, _ := old.PublicJSON()
	if err := le.st.PutLTIKey(ctx, &store.LTIKey{KID: old.KID, Sealed: sealed, PublicJWK: pub, Status: store.LTIKeyActive,
		CreatedAt: time.Now().Add(time.Hour).UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	le.srv.d().lti.mu.Lock()
	le.srv.d().lti.key = nil
	le.srv.d().lti.mu.Unlock()
	keys, _ := le.st.ListLTIKeys(ctx)
	for _, k := range keys {
		if k.KID != old.KID {
			_ = le.st.RetireLTIKeys(ctx, old.KID, time.Now().UnixMilli())
		}
	}
	k, err := le.srv.ltiActiveKey(ctx)
	if err != nil || k.KID == old.KID {
		t.Fatalf("key = %v, %v", k, err)
	}
	keys, _ = le.st.ListLTIKeys(ctx)
	for _, x := range keys {
		if x.KID == old.KID && x.Status != store.LTIKeyRetiring {
			t.Fatalf("unreadable key still active: %+v", x)
		}
	}
	var info ltiToolInfo
	if r := le.admin.do("GET", "/api/v1/admin/lti", nil); r.code != 200 {
		t.Fatalf("tool info: %d %s", r.code, r.body)
	} else {
		r.json(t, &info)
	}
	active := 0
	for _, x := range info.Keys {
		if x.Status == store.LTIKeyActive {
			active++
			if x.KID != k.KID {
				t.Fatalf("keys = %+v", info.Keys)
			}
		}
	}
	if active != 1 {
		t.Fatalf("active keys = %d", active)
	}
}

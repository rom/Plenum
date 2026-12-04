package server

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/lti"
	"github.com/rom/plenum/internal/lti/ltitest"
	"github.com/rom/plenum/internal/store"
)

// The maintenance worker sends due grades on its own.
func TestLTI_GradeWorker(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	teacher.control(pres.ID, live.Control{Action: "stop"})
	old := ltiGradeInterval
	ltiGradeInterval = 20 * time.Millisecond
	t.Cleanup(func() { ltiGradeInterval = old })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { le.srv.runLTIGrades(ctx); close(done) }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		items := le.plat.LineItems()
		if len(items) == 1 && len(le.plat.Scores(items[0].ID)) == 2 {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("the worker did not send the grades")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	// Without LTI the worker idles (LTI can be switched on in Admin →
	// Settings) and returns when its context ends.
	e := newEnv(t)
	ictx, icancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer icancel()
	e.srv.runLTIGrades(ictx)
}

// Course teachers get the access the registration grants, never a
// downgrade, and nothing with "owner only".
func TestLTI_InstructorAccessGrants(t *testing.T) {
	le := newLTIEnv(t, map[string]any{"instructor_access": "viewer"})
	owner := le.user("owner@example.org", auth.RolePresenter)
	pres := owner.createPres(ltiDeck())
	custom := map[string]any{ltiCustomLink: le.srv.d().lti.signer.Sign("dl~" + pres.ID + "~" + le.pid)}
	launch := func() {
		t.Helper()
		le.session(t, le.launch(t, lti.MsgResourceLink, "colleague", []string{lti.RoleInstructor}, func(c map[string]any) { c[lti.ClaimCustom] = custom }))
	}
	role := func() string {
		t.Helper()
		gs, err := le.st.ListGrants(context.Background(), pres.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range gs {
			if strings.HasPrefix(g.GrantedBy, "lti:") {
				return g.Role
			}
		}
		return ""
	}
	launch()
	if role() != auth.ShareViewer {
		t.Fatalf("viewer access: %q", role())
	}
	launch() // already a viewer: no new grant
	if n := len(le.audited(t, "lti.grant")); n != 1 {
		t.Fatalf("grants audited: %d", n)
	}
	update := func(access string) {
		t.Helper()
		in := map[string]any{"name": "Moodle", "issuer": le.plat.Issuer(), "client_id": le.plat.ClientID, "deployments": []string{le.plat.DeploymentID},
			"auth_url": le.plat.AuthURL(), "jwks_url": le.plat.JWKSURL(), "token_url": le.plat.TokenURL(), "instructor_access": access}
		if r := le.admin.do("PUT", "/api/v1/admin/lti/platforms/"+le.pid, in); r.code != 200 {
			t.Fatalf("update: %d %s", r.code, r.body)
		}
	}
	update("editor")
	launch()
	if role() != auth.ShareEditor {
		t.Fatalf("editor access: %q", role())
	}
	update("viewer")
	launch()
	if role() != auth.ShareEditor {
		t.Fatalf("downgraded to %q", role())
	}
	// "Owner only" grants nothing to a new colleague.
	update("none")
	le.session(t, le.launch(t, lti.MsgResourceLink, "colleague-2", []string{lti.RoleInstructor}, func(c map[string]any) { c[lti.ClaimCustom] = custom }))
	if n := len(le.audited(t, "lti.grant")); n != 2 {
		t.Fatalf("grants audited: %d", n)
	}
}

// The picker lists the teacher's own presentations and those they may
// present through sharing; contexts are checked on every call.
func TestLTI_PickerAndContextChecks(t *testing.T) {
	le := newLTIEnv(t, nil)
	s := le.session(t, le.launch(t, lti.MsgDeepLinking, "teach", []string{lti.RoleInstructor}, nil))
	ic := le.ctxClient(s.Context)
	// Find the provisioned account and share two presentations with it.
	other := le.user("other@example.org", auth.RolePresenter)
	canPresent := other.createPres(ltiDeck())
	viewOnly := other.createPres(ltiDeck())
	var uid string
	users, _ := le.st.ListUsers(context.Background())
	for _, u := range users {
		if strings.HasSuffix(u.Email, "@"+ltiNoEmailDomain) {
			uid = u.ID
		}
	}
	ctx := context.Background()
	_, _ = le.st.PutGrant(ctx, &store.Grant{PresentationID: canPresent.ID, UserID: uid, Role: auth.ShareEditor, GrantedBy: "test"})
	_, _ = le.st.PutGrant(ctx, &store.Grant{PresentationID: viewOnly.ID, UserID: uid, Role: auth.ShareViewer, GrantedBy: "test"})
	var list []ltiPresentationRef
	ic.do("GET", "/api/v1/lti/presentations", nil).json(t, &list)
	if len(list) != 1 || list[0].ID != canPresent.ID {
		t.Fatalf("picker = %+v", list)
	}
	// Deep linking contexts cannot bind or open a view-only presentation.
	if r := ic.do("POST", "/api/v1/lti/bind", map[string]any{"presentation_id": canPresent.ID}); r.code != 403 {
		t.Fatalf("bind with a deep linking context: %d", r.code)
	}
	if r := ic.do("POST", "/api/v1/lti/deeplink", map[string]any{"presentation_id": viewOnly.ID}); r.code != 404 {
		t.Fatalf("deep link a view-only presentation: %d", r.code)
	}
	if r := ic.do("POST", "/api/v1/lti/deeplink", map[string]any{"presentation_id": "../x"}); r.code != 404 {
		t.Fatalf("deep link an invalid id: %d", r.code)
	}
	// Cross-origin calls are refused.
	evil := map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}
	for _, p := range []string{"/api/v1/lti/session", "/api/v1/lti/signin"} {
		if r := le.client().raw("POST", p, strings.NewReader(`{"ticket":"x"}`), evil); r.code != 403 {
			t.Fatalf("%s cross-origin: %d", p, r.code)
		}
	}
	// A disabled platform invalidates its contexts.
	in := map[string]any{"name": "Moodle", "issuer": le.plat.Issuer(), "client_id": le.plat.ClientID, "deployments": []string{le.plat.DeploymentID},
		"auth_url": le.plat.AuthURL(), "jwks_url": le.plat.JWKSURL(), "token_url": le.plat.TokenURL(), "enabled": false}
	le.admin.do("PUT", "/api/v1/admin/lti/platforms/"+le.pid, in)
	if r := ic.do("GET", "/api/v1/lti/presentations", nil); r.code != 403 || r.errCode() != "platform_disabled" {
		t.Fatalf("disabled platform: %d %s", r.code, r.body)
	}
	// ... and its pending relogins.
	c := le.browser()
	q := url.Values{"iss": {le.plat.Issuer()}, "login_hint": {"h"}, "target_link_uri": {ltiTarget}}
	if r := c.raw("GET", "/lti/login?"+q.Encode(), nil, nil); r.code != 303 || !strings.HasSuffix(r.header.Get("Location"), "#error=platform") {
		t.Fatalf("login on a disabled platform: %d %s", r.code, r.header.Get("Location"))
	}
}

func TestLTI_ReloginDisabledPlatform(t *testing.T) {
	le := newLTIEnv(t, nil)
	c := le.browser()
	lr := le.login(t, c, nil)
	f := le.post(t, c, "", ltitest.FormPostLaunch("x", lr.state))
	in := map[string]any{"name": "Moodle", "issuer": le.plat.Issuer(), "client_id": le.plat.ClientID, "deployments": []string{le.plat.DeploymentID},
		"auth_url": le.plat.AuthURL(), "jwks_url": le.plat.JWKSURL(), "token_url": le.plat.TokenURL(), "enabled": false}
	le.admin.do("PUT", "/api/v1/admin/lti/platforms/"+le.pid, in)
	r := c.raw("GET", "/lti/relogin?t="+url.QueryEscape(f.Get("relogin")), nil, nil)
	if r.code != 303 || !strings.HasSuffix(r.header.Get("Location"), "#error=platform") {
		t.Fatalf("relogin on a disabled platform: %d %s", r.code, r.header.Get("Location"))
	}
	// A launch on a disabled platform fails as well.
	lr2 := ltiLoginState{Platform: le.pid, Nonce: "n", LoginHint: "h"}
	_ = le.st.PutLTIState(context.Background(), "st-disabled", lr2, time.Now().Add(time.Minute).UnixMilli())
	cookie := ltiStateCookie + "=" + le.srv.d().lti.signer.Sign("st~st-disabled")
	if f := le.post(t, c, cookie, ltitest.FormPostLaunch("x", "st-disabled")); f.Get("error") != "platform" {
		t.Fatalf("launch on a disabled platform: %v", f)
	}
}

func TestLTI_DisabledAdminAndAPI(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/api/v1/admin/lti/keys/rotate", "/api/v1/admin/lti/registrations"} {
		if r := e.admin.do("POST", p, map[string]any{}); r.code != 404 {
			t.Errorf("%s: %d", p, r.code)
		}
	}
	if r := e.client().do("POST", "/api/v1/lti/signin", map[string]string{"ticket": "x"}); r.code != 404 {
		t.Errorf("signin: %d", r.code)
	}
	c := e.client()
	c.headers[ltiContextHdr] = "x"
	if r := c.do("GET", "/api/v1/lti/presentations", nil); r.code != 404 {
		t.Errorf("presentations: %d", r.code)
	}
	if r := e.client().raw("GET", "/lti/register.js", nil, nil); r.code != 404 && r.code != 200 {
		t.Errorf("register.js: %d", r.code)
	}
}

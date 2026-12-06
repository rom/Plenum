package server

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func withMail(c *config.Config) {
	c.Mail.Host, c.Mail.From = "smtp.test", "Plenum <noreply@plenum.test>"
}

func (e *env) uid(email string) string {
	e.t.Helper()
	u, err := e.st.GetUserByEmail(context.Background(), email)
	if err != nil {
		e.t.Fatal(err)
	}
	return u.ID
}

// grant shares presentation pid directly in the store (bypassing the API
// validation, so tests can also create grants the API would refuse).
func (e *env) grant(pid, email, role string) {
	e.t.Helper()
	if _, err := e.st.PutGrant(context.Background(), &store.Grant{PresentationID: pid, UserID: e.uid(email), Role: role, GrantedBy: "test"}); err != nil {
		e.t.Fatal(err)
	}
}

// status performs a request and returns only the status code; streaming
// responses are cut off after the headers.
func (c *client) status(method, path string, body any) int {
	c.e.t.Helper()
	if !strings.HasSuffix(path, "/stream") {
		return c.do(method, path, body).code
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, method, c.e.ts.URL+path, nil)
	res, err := c.hc.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// TestAuthz_PresentationRoutesMatrix checks every presentation route for
// every kind of caller: owner, admin, analyst, an unrelated presenter, the
// three share roles, and an analyst holding a grant above their role.
// Denials must be 404 (no existence leak) unless the route itself needs a
// role permission the caller lacks (403).
func TestAuthz_PresentationRoutesMatrix(t *testing.T) {
	e := newEnv(t)
	subjects := map[string]*client{
		"owner":    e.user("owner@x.se", auth.RolePresenter),
		"admin":    e.admin,
		"analyst":  e.user("analyst@x.se", auth.RoleAnalyst),
		"stranger": e.user("stranger@x.se", auth.RolePresenter),
		"viewer":   e.user("viewer@x.se", auth.RolePresenter),
		"editor":   e.user("editor@x.se", auth.RolePresenter),
		"coowner":  e.user("coowner@x.se", auth.RolePresenter),
		"anaedit":  e.user("anaedit@x.se", auth.RoleAnalyst),
		"mod":      e.user("mod@x.se", auth.RolePresenter),
		"anamod":   e.user("anamod@x.se", auth.RoleAnalyst),
	}
	e.user("extra@x.se", auth.RolePresenter)  // has a viewer grant; target of PUT/DELETE
	e.user("extra2@x.se", auth.RolePresenter) // target of POST
	extra := e.uid("extra@x.se")
	grants := map[string]string{"viewer@x.se": "viewer", "editor@x.se": "editor", "coowner@x.se": "co-owner",
		"anaedit@x.se": "editor", "extra@x.se": "viewer", "mod@x.se": "moderator", "anamod@x.se": "moderator"}

	// Allowed actions per subject, written out by hand.
	allowed := map[string]string{
		"owner":    "read write present results delete share moderate",
		"admin":    "read write present results delete share moderate",
		"analyst":  "read results",
		"stranger": "",
		"viewer":   "read results",
		"editor":   "read write present results moderate",
		"coowner":  "read write present results delete share moderate",
		"anaedit":  "read results",
		// The moderator role moderates Q&A but never edits, presents or
		// controls the session; an analyst cannot hold it.
		"mod":    "read results moderate",
		"anamod": "read results",
	}
	// Route-level role permissions (403 when missing).
	needsCreate := map[string]bool{"analyst": true, "anaedit": true, "anamod": true}

	routes := []struct {
		method, path string
		body         any
		action       auth.Action
		create       bool // route requires presentation.create
	}{
		{"GET", "", nil, auth.ActRead, false},
		{"PUT", "", map[string]any{"title": "Changed", "slides": []any{}}, auth.ActWrite, false},
		{"DELETE", "", nil, auth.ActDelete, false},
		{"POST", "/duplicate", nil, auth.ActRead, true},
		{"GET", "/document", nil, auth.ActRead, false},
		{"GET", "/document?format=json", nil, auth.ActRead, false},
		{"GET", "/permissions", nil, auth.ActRead, false},
		{"GET", "/live", nil, auth.ActPresent, false},
		{"GET", "/live/stream", nil, auth.ActPresent, false},
		{"POST", "/live", map[string]any{"action": "start"}, auth.ActPresent, false},
		{"POST", "/live/enter", map[string]any{"via": "link"}, auth.ActPresent, false},
		{"GET", "/results", nil, auth.ActResults, false},
		{"GET", "/results/export/csv", nil, auth.ActResults, false},
		{"GET", "/results/export/xlsx", nil, auth.ActResults, false},
		{"POST", "/recap", nil, auth.ActResults, false},
		{"POST", "/ai/summary", nil, auth.ActResults, false},
		{"POST", "/ai/followups", nil, auth.ActResults, false},
		{"DELETE", "/results", nil, auth.ActDelete, false},
		{"GET", "/access", nil, auth.ActShare, false},
		{"POST", "/access", map[string]any{"email": "extra2@x.se", "role": "viewer"}, auth.ActShare, false},
		{"POST", "/access/bulk", map[string]any{"tokens": []string{"extra2@x.se"}, "role": "viewer"}, auth.ActShare, false},
		{"PUT", "/access/" + extra, map[string]any{"role": "editor"}, auth.ActShare, false},
		{"DELETE", "/access/" + extra, nil, auth.ActShare, false},
		{"POST", "/projector", map[string]any{"enabled": true}, auth.ActPresent, false},
		{"POST", "/remote", nil, auth.ActPresent, false},
		{"PUT", "/retention", map[string]any{"days": 30}, auth.ActDelete, false},
		{"GET", "/qa", nil, auth.ActModerate, false},
		{"GET", "/qa/stream", nil, auth.ActModerate, false},
		{"POST", "/qa", map[string]any{"action": "label_create", "name": "Security"}, auth.ActModerate, false},
		{"GET", "/qa/assignees", nil, auth.ActModerate, false},
		{"GET", "/qa/followup", nil, auth.ActModerate, false},
		{"GET", "/qa/followup/export/csv", nil, auth.ActModerate, false},
		{"GET", "/qa/followup/export/xlsx", nil, auth.ActModerate, false},
	}
	owner := subjects["owner"]
	shared := func() *model.Presentation {
		p := owner.createPres(quizDeck())
		for email, role := range grants {
			e.grant(p.ID, email, role)
		}
		return p
	}
	for _, rt := range routes {
		// Routes that delete something get a fresh presentation per
		// caller (the first success would change what the next caller
		// sees); the others share one per route, which keeps this
		// 300-request matrix fast under the race detector.
		var p *model.Presentation
		for name, c := range subjects {
			if p == nil || rt.method == "DELETE" {
				p = shared()
			}
			code := c.status(rt.method, "/api/v1/presentations/"+p.ID+rt.path, rt.body)
			want := strings.Contains(" "+allowed[name]+" ", " "+rt.action.String()+" ")
			label := name + " " + rt.method + " " + rt.path
			switch {
			case rt.create && needsCreate[name]:
				if code != 403 {
					t.Errorf("%s: got %d, want 403 (role lacks presentation.create)", label, code)
				}
			case want:
				if code == 404 || code == 403 || code >= 500 {
					t.Errorf("%s: got %d, want success", label, code)
				}
			default:
				if code != 404 {
					t.Errorf("%s: got %d, want 404", label, code)
				}
			}
		}
	}
	// Unknown and malformed ids are 404 for everyone, including admins.
	for _, path := range []string{"/api/v1/presentations/nope", "/api/v1/presentations/" + strings.Repeat("a", 40) + "/access",
		"/api/v1/presentations/%2e%2e/permissions"} {
		if r := e.admin.do("GET", path, nil); r.code != 404 {
			t.Errorf("%s: %d", path, r.code)
		}
	}
	// Anonymous callers are refused before any lookup.
	if r := e.client().do("GET", "/api/v1/presentations/x/access", nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
}

func TestPermissions_Endpoint(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	ed := e.user("ed@x.se", auth.RolePresenter)
	ana := e.user("ana@x.se", auth.RoleAnalyst)
	p := owner.createPres(quizDeck())
	e.grant(p.ID, "ed@x.se", "editor")
	var got struct {
		Access  string          `json:"access"`
		Actions map[string]bool `json:"actions"`
	}
	ed.do("GET", "/api/v1/presentations/"+p.ID+"/permissions", nil).json(t, &got)
	if got.Access != "editor" || !got.Actions["write"] || !got.Actions["present"] || got.Actions["share"] || got.Actions["delete"] {
		t.Fatalf("editor: %+v", got)
	}
	owner.do("GET", "/api/v1/presentations/"+p.ID+"/permissions", nil).json(t, &got)
	if got.Access != "owner" || !got.Actions["share"] || !got.Actions["moderate"] || !got.Actions["share_results"] || !got.Actions["cohost"] || !got.Actions["followup"] || len(got.Actions) != 12 {
		t.Fatalf("owner: %+v", got)
	}
	ana.do("GET", "/api/v1/presentations/"+p.ID+"/permissions", nil).json(t, &got)
	if got.Access != "role" || got.Actions["write"] || !got.Actions["results"] {
		t.Fatalf("analyst: %+v", got)
	}
}

func TestSharing_Flow(t *testing.T) {
	e := newEnv(t, withMail)
	owner := e.user("owner@x.se", auth.RolePresenter)
	ann := e.user("ann@x.se", auth.RolePresenter)
	e.user("bo@x.se", auth.RoleAnalyst)
	p := owner.createPres(quizDeck())
	base := "/api/v1/presentations/" + p.ID + "/access"

	// Not shared yet: invisible to Ann.
	if r := ann.do("GET", "/api/v1/presentations/"+p.ID, nil); r.code != 404 {
		t.Fatal("visible before sharing", r.code)
	}
	r := owner.do("POST", base, map[string]any{"email": " ANN@x.se ", "role": "editor", "notify": true})
	if r.code != 201 {
		t.Fatalf("grant: %d %s", r.code, r.body)
	}
	e.srv.FlushMail(5 * time.Second)
	msgs := e.mail.To("ann@x.se")
	if len(msgs) != 1 || !strings.Contains(msgs[0].Text, "/edit/"+p.ID) || !strings.Contains(msgs[0].Text, e.cfg.Server.PublicURL) || !strings.Contains(msgs[0].Subject, p.Title) {
		t.Fatalf("notification: %+v", msgs)
	}
	// Ann now sees it under "Shared with me", with the owner's address.
	var list []presSummary
	ann.do("GET", "/api/v1/presentations?scope=shared", nil).json(t, &list)
	if len(list) != 1 || list[0].ID != p.ID || list[0].Access != "editor" || list[0].OwnerEmail != "owner@x.se" {
		t.Fatalf("shared list: %+v", list)
	}
	// ...but not in her own list.
	ann.do("GET", "/api/v1/presentations", nil).json(t, &list)
	if len(list) != 0 {
		t.Fatal("shared presentation in own list")
	}
	// Ann edits and presents.
	if r := ann.do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": "Edited by Ann", "slides": p.Slides}); r.code != 200 {
		t.Fatalf("editor save: %d %s", r.code, r.body)
	}
	if got, _ := e.st.GetPresentation(context.Background(), p.ID); got.OwnerID != e.uid("owner@x.se") || got.Title != "Edited by Ann" {
		t.Fatal("owner changed or title not saved")
	}
	// Re-sharing with the same role is an update (200), no second e-mail.
	if r := owner.do("POST", base, map[string]any{"email": "ann@x.se", "role": "viewer", "notify": true}); r.code != 200 {
		t.Fatalf("update via POST: %d", r.code)
	}
	e.srv.FlushMail(5 * time.Second)
	if len(e.mail.To("ann@x.se")) != 1 {
		t.Fatal("notified twice")
	}
	if r := ann.do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": "x", "slides": p.Slides}); r.code != 404 {
		t.Fatal("viewer could save", r.code)
	}
	// Notify=false sends nothing; viewer link goes to results.
	if r := owner.do("POST", base, map[string]any{"email": "bo@x.se", "role": "viewer", "notify": false}); r.code != 201 {
		t.Fatalf("grant analyst viewer: %d %s", r.code, r.body)
	}
	e.srv.FlushMail(5 * time.Second)
	if len(e.mail.To("bo@x.se")) != 0 {
		t.Fatal("notify=false sent mail")
	}
	// Access list.
	var acc struct {
		Owner  accessOwner    `json:"owner"`
		Grants []store.Grant  `json:"grants"`
		Roles  []string       `json:"roles"`
		Notify bool           `json:"notify"`
		Extra  map[string]any `json:"-"`
	}
	owner.do("GET", base, nil).json(t, &acc)
	if acc.Owner.Email != "owner@x.se" || len(acc.Grants) != 2 || acc.Grants[0].Email != "ann@x.se" || acc.Grants[0].Role != "viewer" || !acc.Notify || len(acc.Roles) != 5 {
		t.Fatalf("access list: %+v", acc)
	}
	// Role change via PUT, then promote Ann to co-owner who can share on.
	if r := owner.do("PUT", base+"/"+e.uid("ann@x.se"), map[string]any{"role": "co-owner"}); r.code != 200 {
		t.Fatalf("put: %d %s", r.code, r.body)
	}
	if r := ann.do("DELETE", base+"/"+e.uid("bo@x.se"), nil); r.code != 204 {
		t.Fatalf("co-owner revoke: %d", r.code)
	}
	// Ann leaves on her own.
	if r := ann.do("DELETE", base+"/"+e.uid("ann@x.se"), nil); r.code != 204 {
		t.Fatalf("leave: %d", r.code)
	}
	if r := ann.do("GET", "/api/v1/presentations/"+p.ID, nil); r.code != 404 {
		t.Fatal("still visible after leaving")
	}
	// Audit trail.
	for _, a := range []string{"share.grant", "share.update", "share.revoke"} {
		evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: a, TargetID: p.ID})
		if len(evs) == 0 {
			t.Errorf("%s not audited", a)
		}
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "share.revoke"})
	if len(evs) != 2 || !strings.Contains(evs[0].Detail, `"self":true`) {
		t.Fatalf("revoke audit: %+v", evs)
	}
	// Deleting the presentation removes the access list.
	e.grant(p.ID, "ann@x.se", "viewer")
	if r := owner.do("DELETE", "/api/v1/presentations/"+p.ID, nil); r.code != 204 {
		t.Fatal(r.code)
	}
	ann.do("GET", "/api/v1/presentations?scope=shared", nil).json(t, &list)
	if len(list) != 0 {
		t.Fatal("deleted presentation still shared")
	}
}

func TestSharing_Negative(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	co := e.user("co@x.se", auth.RolePresenter)
	e.user("ann@x.se", auth.RolePresenter)
	e.user("ana@x.se", auth.RoleAnalyst)
	off := e.user("off@x.se", auth.RolePresenter)
	_ = off
	u, _ := e.st.GetUserByEmail(context.Background(), "off@x.se")
	u.Disabled = true
	e.st.UpdateUser(context.Background(), u)
	p := owner.createPres(quizDeck())
	e.grant(p.ID, "co@x.se", "co-owner")
	base := "/api/v1/presentations/" + p.ID + "/access"
	cases := []struct {
		c    *client
		body any
		code int
		err  string
	}{
		{owner, map[string]any{"email": "ann@x.se", "role": "owner"}, 400, "invalid"},
		{owner, map[string]any{"email": "ann@x.se", "role": ""}, 400, "invalid"},
		{owner, map[string]any{"email": "ann@x.se", "role": "Editor"}, 400, "invalid"},
		{owner, map[string]any{"email": "not-an-email", "role": "viewer"}, 400, "invalid"},
		{owner, map[string]any{"email": "", "role": "viewer"}, 400, "invalid"},
		{owner, map[string]any{"email": "nobody@x.se", "role": "viewer"}, 404, "no_user"},
		{owner, map[string]any{"email": "off@x.se", "role": "viewer"}, 404, "no_user"},
		{owner, map[string]any{"email": "owner@x.se", "role": "viewer"}, 409, "owner"},
		{co, map[string]any{"email": "owner@x.se", "role": "viewer"}, 409, "owner"},
		{co, map[string]any{"email": "co@x.se", "role": "viewer"}, 409, "self"},
		{owner, map[string]any{"email": "ana@x.se", "role": "editor"}, 422, "role_not_allowed"},
		{owner, map[string]any{"email": "ana@x.se", "role": "co-owner"}, 422, "role_not_allowed"},
		{owner, `{"email":"ann@x.se","role":"viewer","extra":1}`, 400, "bad_request"},
		{owner, `{"email":"ann@x.se"`, 400, "bad_request"},
		{owner, `{"email":"ann@x.se","role":"viewer"} {}`, 400, "bad_request"},
		{owner, `[]`, 400, "bad_request"},
		{owner, map[string]any{"email": strings.Repeat("a", 3000) + "@x.se", "role": "viewer"}, 413, "too_large"},
		{owner, map[string]any{"email": "ann@x.se\r\nBcc: evil@x.se", "role": "viewer"}, 400, "invalid"},
		{owner, map[string]any{"email": "ann@x.se\x00.evil", "role": "viewer"}, 404, "no_user"},
	}
	for i, tc := range cases {
		r := tc.c.do("POST", base, tc.body)
		if r.code != tc.code || r.errCode() != tc.err {
			t.Errorf("case %d: %d %s", i, r.code, r.body)
		}
	}
	// PUT / DELETE on users without a grant, and malformed ids.
	ann := e.uid("ann@x.se")
	for _, tc := range []struct {
		method, path string
		body         any
		code         int
	}{
		{"PUT", base + "/" + ann, map[string]any{"role": "viewer"}, 404},
		{"DELETE", base + "/" + ann, nil, 404},
		{"PUT", base + "/bad%20id", map[string]any{"role": "viewer"}, 404},
		{"DELETE", base + "/bad%20id", nil, 404},
		{"PUT", base + "/" + e.uid("co@x.se"), map[string]any{"role": "nope"}, 400},
		{"PUT", base + "/" + e.uid("co@x.se"), `{"role":1}`, 400},
	} {
		if r := owner.do(tc.method, tc.path, tc.body); r.code != tc.code {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, r.code, r.body)
		}
	}
	// An analyst whose grant was set above their role cannot be "updated" to editor either.
	e.grant(p.ID, "ana@x.se", "viewer")
	if r := owner.do("PUT", base+"/"+e.uid("ana@x.se"), map[string]any{"role": "editor"}); r.code != 422 {
		t.Fatalf("analyst promote: %d", r.code)
	}
	// Co-owner cannot change their own grant.
	if r := co.do("PUT", base+"/"+e.uid("co@x.se"), map[string]any{"role": "viewer"}); r.code != 409 {
		t.Fatalf("self update: %d", r.code)
	}
	// Grant limit.
	for i := 0; i < store.MaxGrantsPerPresentation; i++ {
		e.st.PutGrant(context.Background(), &store.Grant{PresentationID: p.ID, UserID: model.NewID(), Role: "viewer"})
	}
	if r := owner.do("POST", base, map[string]any{"email": "ann@x.se", "role": "viewer"}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("limit: %d %s", r.code, r.body)
	}
	// Mail not configured: sharing works, nothing is sent, notify is reported false.
	var acc struct {
		Notify bool `json:"notify"`
	}
	owner.do("GET", base, nil).json(t, &acc)
	if acc.Notify {
		t.Fatal("notify advertised without mail")
	}
	// CSRF: mutations without the token are refused.
	owner.csrf = ""
	if r := owner.do("POST", base, map[string]any{"email": "ann@x.se", "role": "viewer"}); r.code != 403 {
		t.Fatalf("csrf: %d", r.code)
	}
}

func TestUserSearch(t *testing.T) {
	e := newEnv(t)
	pres := e.user("anna.me@x.se", auth.RolePresenter)
	e.user("anna.berg@x.se", auth.RolePresenter)
	e.user("annika@x.se", auth.RoleAnalyst)
	ana := e.user("ana@x.se", auth.RoleAnalyst)
	var got []map[string]any
	search := func(c *client, q string) resp { return c.do("GET", "/api/v1/users/search?q="+q, nil) }
	search(pres, "ann").json(t, &got)
	if len(got) != 2 {
		t.Fatalf("prefix: %+v", got)
	}
	for _, m := range got {
		if len(m) != 3 || m["email"] == "anna.me@x.se" || m["role"] != nil || m["last_login"] != nil {
			t.Fatalf("leaks or includes self: %+v", m)
		}
	}
	for _, q := range []string{"", "an", "%25%25%25", "zzz", strings.Repeat("a", 400)} {
		search(pres, q).json(t, &got)
		if len(got) != 0 {
			t.Errorf("%q: %+v", q, got)
		}
	}
	// Analysts cannot share, so cannot search.
	if r := search(ana, "ann"); r.code != 403 {
		t.Fatalf("analyst: %d", r.code)
	}
	if r := e.client().do("GET", "/api/v1/users/search?q=ann", nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	// Exact mode only finds full addresses.
	e.cfg.Sharing.UserSearch = "exact"
	search(pres, "ann").json(t, &got)
	if len(got) != 0 {
		t.Fatal("exact mode prefix match")
	}
	search(pres, "Annika@x.se").json(t, &got)
	if len(got) != 1 {
		t.Fatal("exact mode full match")
	}
}

func TestUserSearch_RateLimited(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true })
	c := e.user("p@x.se", auth.RolePresenter)
	// Create the presentation first: the limiter refills about one request
	// per second, so slow steps between exhausting the budget and the share
	// request (for example under -race) must not give a token back.
	p := c.createPres(quizDeck())
	limited := false
	for i := 0; i < 60; i++ {
		if r := c.do("GET", "/api/v1/users/search?q=abc", nil); r.code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("search not rate limited")
	}
	// The share endpoint shares the budget (it also reveals whether an address exists).
	// The bucket refills one token per second, so one request may slip
	// through if a token came back since the last search; the next one,
	// sent straight after, must be refused.
	shared := false
	for i := 0; i < 2 && !shared; i++ {
		r := c.do("POST", "/api/v1/presentations/"+p.ID+"/access", map[string]any{"email": "x@x.se", "role": "viewer"})
		shared = r.code == 429
	}
	if !shared {
		t.Fatal("share not limited")
	}
}

func TestSharing_Concurrent(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	e.user("ann@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	var wg sync.WaitGroup
	codes := make(chan int, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			role := []string{"viewer", "editor"}[i%2]
			codes <- owner.do("POST", "/api/v1/presentations/"+p.ID+"/access", map[string]any{"email": "ann@x.se", "role": role}).code
		}(i)
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != 200 && c != 201 && c != 409 {
			t.Fatalf("unexpected %d", c)
		}
	}
	if n, _ := e.st.CountGrants(context.Background(), p.ID); n != 1 {
		t.Fatal("grants", n)
	}
}

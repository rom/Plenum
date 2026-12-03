package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/scim"
	"github.com/rom/plenum/internal/store"
)

const (
	scimTok1 = "entra-0123456789abcdef0123456789abcdef"
	scimTok2 = "okta-0123456789abcdef0123456789abcdefgh"
)

func scimEnv(t *testing.T, mod func(*config.SCIM)) *env {
	t.Helper()
	return newEnv(t, func(c *config.Config) {
		c.SCIM.Enabled = true
		c.SCIM.Tokens = []config.SCIMToken{{Name: "entra", Token: scimTok1}, {Name: "okta", Token: scimTok2}}
		c.SCIM.GroupRoleMapping = map[string]string{"Plenum Admins": "admin", "Plenum Analysts": "analyst"}
		if mod != nil {
			mod(&c.SCIM)
		}
	})
}

type scimResp struct {
	code   int
	header http.Header
	body   map[string]any
	raw    string
}

func (e *env) scimDo(method, path string, body any, token string) scimResp {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		rd = strings.NewReader(string(j))
	}
	req, _ := http.NewRequest(method, e.ts.URL+path, rd)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if rd != nil {
		req.Header.Set("Content-Type", "application/scim+json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	out := scimResp{code: res.StatusCode, header: res.Header, raw: string(b)}
	_ = json.Unmarshal(b, &out.body)
	return out
}

func (e *env) scim(method, path string, body any) scimResp {
	e.t.Helper()
	return e.scimDo(method, path, body, scimTok1)
}

func (r scimResp) want(t *testing.T, code int) scimResp {
	t.Helper()
	if r.code != code {
		t.Fatalf("want %d, got %d: %s", code, r.code, r.raw)
	}
	if r.raw != "" && !strings.HasPrefix(r.header.Get("Content-Type"), scim.ContentType) {
		t.Fatalf("content type %q", r.header.Get("Content-Type"))
	}
	return r
}

func (r scimResp) scimType(t *testing.T, typ string) {
	t.Helper()
	if r.body["scimType"] != typ {
		t.Fatalf("want scimType %q: %s", typ, r.raw)
	}
	if s, _ := r.body["schemas"].([]any); len(s) != 1 || s[0] != scim.SchemaError {
		t.Fatalf("not a SCIM error: %s", r.raw)
	}
}

func newSCIMUser(userName, email, ext string) map[string]any {
	return map[string]any{"schemas": []string{scim.SchemaUser}, "userName": userName, "externalId": ext, "active": true,
		"name":   map[string]any{"givenName": "Greta", "familyName": "Garbo"},
		"emails": []map[string]any{{"value": email, "type": "work", "primary": true}}}
}

func TestSCIM_SecurityAuth(t *testing.T) {
	e := scimEnv(t, nil)
	for _, tok := range []string{"", "wrong-token", scimTok1 + "x", scimTok1[:len(scimTok1)-1]} {
		r := e.scimDo("GET", "/scim/v2/Users", nil, tok).want(t, 401)
		if r.header.Get("WWW-Authenticate") == "" {
			t.Fatal("no WWW-Authenticate")
		}
	}
	// Basic auth and cookies are not accepted.
	req, _ := http.NewRequest("GET", e.ts.URL+"/scim/v2/Users", nil)
	req.Header.Set("Authorization", "Basic "+scimTok1)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "x"})
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 401 {
		t.Fatal(res.StatusCode)
	}
	e.scimDo("GET", "/scim/v2/Users", nil, scimTok2).want(t, 200)
	e.scim("GET", "/scim/v2/Users", nil).want(t, 200)
	// The operator session cookie does not open SCIM.
	if r := e.admin.raw("GET", "/scim/v2/Users", nil, nil); r.code != 401 {
		t.Fatal(r.code)
	}
	// Repeated failures from one address are throttled.
	for i := 0; i < 12; i++ {
		e.scimDo("GET", "/scim/v2/Users", nil, "nope")
	}
	e.scimDo("GET", "/scim/v2/Users", nil, scimTok1).want(t, 429)
	var evs []store.AuditEvent
	e.admin.do("GET", "/api/v1/admin/audit?action=scim.auth", nil).json(t, &evs)
	if len(evs) == 0 || evs[0].Outcome != "failure" {
		t.Fatal(evs)
	}
}

func TestSCIM_SizeRateLimit(t *testing.T) {
	e := scimEnv(t, func(c *config.SCIM) { c.RequestsPerMinute = 1 })
	n := 0
	for i := 0; i < 20; i++ {
		if e.scim("GET", "/scim/v2/ServiceProviderConfig", nil).code == 429 {
			n++
		}
	}
	if n == 0 {
		t.Fatal("not rate limited")
	}
	// The other token has its own budget.
	e.scimDo("GET", "/scim/v2/ServiceProviderConfig", nil, scimTok2).want(t, 200)
}

func TestSCIM_NegativeDisabled(t *testing.T) {
	e := newEnv(t)
	r := e.scimDo("GET", "/scim/v2/Users", nil, scimTok1).want(t, 404)
	if r.body["status"] != "404" {
		t.Fatal(r.raw)
	}
}

func TestSCIM_LogicDiscovery(t *testing.T) {
	e := scimEnv(t, nil)
	r := e.scim("GET", "/scim/v2/ServiceProviderConfig", nil).want(t, 200)
	if r.body["patch"].(map[string]any)["supported"] != true {
		t.Fatal(r.raw)
	}
	r = e.scim("GET", "/scim/v2/ResourceTypes", nil).want(t, 200)
	if r.body["totalResults"].(float64) != 2 {
		t.Fatal(r.raw)
	}
	e.scim("GET", "/scim/v2/ResourceTypes/user", nil).want(t, 200)
	e.scim("GET", "/scim/v2/ResourceTypes/Nope", nil).want(t, 404)
	e.scim("GET", "/scim/v2/Schemas", nil).want(t, 200)
	e.scim("GET", "/scim/v2/Schemas/"+scim.SchemaGroup, nil).want(t, 200)
	e.scim("POST", "/scim/v2/ServiceProviderConfig", "{}").want(t, 405)
	e.scim("POST", "/scim/v2/Bulk", "{}").want(t, 501)
	e.scim("POST", "/scim/v2/Users/.search", "{}").want(t, 501)
	e.scim("GET", "/scim/v2/Nope", nil).want(t, 404)
	e.scim("GET", "/scim/v2/Users/a/b", nil).want(t, 404)
	e.scim("DELETE", "/scim/v2/Users", nil).want(t, 405)
	e.scim("DELETE", "/scim/v2/Groups", nil).want(t, 405)
}

func TestSCIM_LogicUserLifecycle(t *testing.T) {
	e := scimEnv(t, nil)
	r := e.scim("POST", "/scim/v2/Users", newSCIMUser("greta@corp.example", "Greta@Example.se", "ext-1")).want(t, 201)
	id := r.body["id"].(string)
	if r.header.Get("Location") != e.cfg.Server.PublicURL+"/scim/v2/Users/"+id {
		t.Fatal(r.header.Get("Location"))
	}
	if r.body["userName"] != "greta@corp.example" || r.body["active"] != true || r.body["externalId"] != "ext-1" ||
		r.body["displayName"] != "Greta Garbo" {
		t.Fatal(r.raw)
	}
	u, err := e.st.GetUser(context.Background(), id)
	if err != nil || u.Email != "greta@example.se" || u.Role != "presenter" {
		t.Fatal(u, err)
	}
	// Uniqueness.
	e.scim("POST", "/scim/v2/Users", newSCIMUser("GRETA@corp.example", "other@example.se", "")).want(t, 409).scimType(t, "uniqueness")
	e.scim("POST", "/scim/v2/Users", newSCIMUser("x@corp.example", "greta@example.se", "")).want(t, 409).scimType(t, "uniqueness")
	e.scim("POST", "/scim/v2/Users", newSCIMUser("admin@example.com", "new@example.se", "")).want(t, 409).scimType(t, "uniqueness")
	// Validation.
	e.scim("POST", "/scim/v2/Users", map[string]any{"emails": []any{}}).want(t, 400).scimType(t, "invalidValue")
	e.scim("POST", "/scim/v2/Users", map[string]any{"userName": "not-an-email"}).want(t, 400).scimType(t, "invalidValue")
	e.scim("POST", "/scim/v2/Users", map[string]any{"userName": "a@b.se", "active": "maybe"}).want(t, 400)
	e.scim("POST", "/scim/v2/Users", `{"userName":`).want(t, 400).scimType(t, "invalidSyntax")
	e.scim("POST", "/scim/v2/Users", `{"userName":"a@b.se"} {}`).want(t, 400).scimType(t, "invalidSyntax")
	req, _ := http.NewRequest("POST", e.ts.URL+"/scim/v2/Users", strings.NewReader(`{"userName":"a@b.se"}`))
	req.Header.Set("Authorization", "Bearer "+scimTok1)
	req.Header.Set("Content-Type", "text/plain")
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 415 {
		t.Fatal(res.StatusCode)
	}
	e.scim("POST", "/scim/v2/Users", `{"userName":"`+strings.Repeat("a", 1<<20)+`"}`).want(t, 413)
	// Minimal user: e-mail from userName, active by default.
	min := e.scim("POST", "/scim/v2/Users", map[string]any{"userName": "Min@Example.se"}).want(t, 201)
	if min.body["active"] != true || min.body["emails"].([]any)[0].(map[string]any)["value"] != "min@example.se" {
		t.Fatal(min.raw)
	}

	// GET, PUT.
	e.scim("GET", "/scim/v2/Users/"+id, nil).want(t, 200)
	e.scim("GET", "/scim/v2/Users/nope", nil).want(t, 404)
	put := newSCIMUser("greta@corp.example", "greta@example.se", "")
	put["displayName"] = "G. Garbo"
	r = e.scim("PUT", "/scim/v2/Users/"+id, put).want(t, 200)
	if _, ok := r.body["externalId"]; ok || r.body["displayName"] != "G. Garbo" {
		t.Fatal(r.raw)
	}
	e.scim("PUT", "/scim/v2/Users/"+id, map[string]any{"emails": []any{}}).want(t, 400)
	e.scim("PUT", "/scim/v2/Users/"+id, "nope").want(t, 400)

	// PATCH the way Entra ID does it.
	patch := func(ops ...map[string]any) scimResp {
		return e.scim("PATCH", "/scim/v2/Users/"+id, map[string]any{"schemas": []string{scim.SchemaPatchOp}, "Operations": ops})
	}
	r = patch(
		map[string]any{"op": "Replace", "path": "externalId", "value": "ext-2"},
		map[string]any{"op": "Add", "path": "name.givenName", "value": "Greta L."},
		map[string]any{"op": "replace", "path": `emails[type eq "work"].value`, "value": "greta.garbo@example.se"},
		map[string]any{"op": "replace", "value": map[string]any{"displayName": "Greta Lovisa Garbo", "name.familyName": "Gustafsson",
			"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department": "Film", "title": "Actor"}},
	).want(t, 200)
	if r.body["externalId"] != "ext-2" || r.body["displayName"] != "Greta Lovisa Garbo" ||
		r.body["name"].(map[string]any)["familyName"] != "Gustafsson" || r.body["name"].(map[string]any)["givenName"] != "Greta L." {
		t.Fatal(r.raw)
	}
	if u, _ := e.st.GetUser(context.Background(), id); u.Email != "greta.garbo@example.se" {
		t.Fatal(u.Email)
	}
	r = patch(map[string]any{"op": "remove", "path": "externalId"}, map[string]any{"op": "remove", "path": "name.givenName"},
		map[string]any{"op": "add", "path": "emails", "value": []map[string]any{{"value": "gg@example.se", "type": "work"}}},
		map[string]any{"op": "remove", "path": "emails"}, map[string]any{"op": "remove", "path": "displayName"},
		map[string]any{"op": "replace", "path": "name", "value": map[string]any{"givenName": "Greta", "familyName": "G"}},
		map[string]any{"op": "add", "path": "name", "value": map[string]any{"formatted": "Greta G"}},
		map[string]any{"op": "replace", "path": "name.formatted", "value": "Greta Garbo"},
		map[string]any{"op": "replace", "path": "name.middleName", "value": "x"},
		map[string]any{"op": "replace", "path": "userName", "value": "gg@corp.example"},
	).want(t, 200)
	if _, ok := r.body["externalId"]; ok || r.body["userName"] != "gg@corp.example" || r.body["displayName"] != "Greta Garbo" {
		t.Fatal(r.raw)
	}
	for _, bad := range []struct {
		op   map[string]any
		code int
		typ  string
	}{
		{map[string]any{"op": "move", "path": "active", "value": true}, 400, "invalidSyntax"},
		{map[string]any{"op": "replace", "path": "active"}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": "id", "value": "x"}, 400, "mutability"},
		{map[string]any{"op": "remove", "path": "userName"}, 400, "mutability"},
		{map[string]any{"op": "replace", "path": "userName", "value": ""}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": "bogus", "value": "x"}, 400, "invalidPath"},
		{map[string]any{"op": "replace", "path": "name.bogus", "value": "x"}, 400, "invalidPath"},
		{map[string]any{"op": "replace", "path": "emails[type eq", "value": "x"}, 400, "invalidPath"},
		{map[string]any{"op": "remove"}, 400, "noTarget"},
		{map[string]any{"op": "replace", "value": "not an object"}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": "externalId", "value": 5}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": "displayName", "value": true}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": "name", "value": "x"}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": "name.givenName", "value": 1}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": "emails", "value": "x"}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": `emails[type eq "work"].value`, "value": 5}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": `emails[type eq "work"].value`, "value": "not-mail"}, 400, "invalidValue"},
		{map[string]any{"op": "replace", "path": "externalId", "value": strings.Repeat("x", 400)}, 400, "invalidValue"},
	} {
		r := patch(bad.op).want(t, bad.code)
		r.scimType(t, bad.typ)
	}
	e.scim("PATCH", "/scim/v2/Users/"+id, map[string]any{"Operations": []any{}}).want(t, 400)

	// Deactivation (Entra sends "False" as a string) ends sessions at once.
	c := e.user("teacher@example.se", "presenter")
	tid := ""
	list := e.scim("GET", "/scim/v2/Users?filter="+url.QueryEscape(`userName eq "teacher@example.se"`), nil).want(t, 200)
	tid = list.body["Resources"].([]any)[0].(map[string]any)["id"].(string)
	e.scim("PATCH", "/scim/v2/Users/"+tid, map[string]any{"Operations": []any{map[string]any{"op": "Replace", "path": "active", "value": "False"}}}).want(t, 200)
	if r := c.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatal("session survived deactivation", r.code)
	}
	r = e.scim("GET", "/scim/v2/Users/"+tid, nil).want(t, 200)
	if r.body["active"] != false || r.body["userName"] != "teacher@example.se" {
		t.Fatal(r.raw)
	}
	e.scim("PATCH", "/scim/v2/Users/"+tid, map[string]any{"Operations": []any{map[string]any{"op": "replace", "value": map[string]any{"active": true}}}}).want(t, 200)

	// DELETE deactivates by default.
	e.scim("DELETE", "/scim/v2/Users/"+id, nil).want(t, 204)
	if u, _ := e.st.GetUser(context.Background(), id); !u.Disabled {
		t.Fatal("not deactivated")
	}
	e.scim("POST", "/scim/v2/Users/"+id, "{}").want(t, 405)

	// Audit trail with the token name as actor.
	var evs []store.AuditEvent
	e.admin.do("GET", "/api/v1/admin/audit?target="+id, nil).json(t, &evs)
	actions := map[string]bool{}
	for _, ev := range evs {
		if ev.Actor != "scim:entra" {
			t.Fatalf("actor %q", ev.Actor)
		}
		actions[ev.Action] = true
	}
	for _, a := range []string{"scim.user.create", "scim.user.update", "scim.user.deactivate"} {
		if !actions[a] {
			t.Fatalf("%s not audited: %v", a, actions)
		}
	}
}

func TestSCIM_LogicDeleteMode(t *testing.T) {
	e := scimEnv(t, func(c *config.SCIM) { c.DeleteMode = "delete" })
	id := e.scim("POST", "/scim/v2/Users", newSCIMUser("del@example.se", "del@example.se", "")).want(t, 201).body["id"].(string)
	e.scim("DELETE", "/scim/v2/Users/"+id, nil).want(t, 204)
	e.scim("GET", "/scim/v2/Users/"+id, nil).want(t, 404)
	// The last administrator cannot be removed or deactivated.
	admin, _ := e.st.GetUserByEmail(context.Background(), "admin@example.com")
	e.scim("DELETE", "/scim/v2/Users/"+admin.ID, nil).want(t, 400).scimType(t, "mutability")
	e.scim("PATCH", "/scim/v2/Users/"+admin.ID, map[string]any{"Operations": []any{map[string]any{"op": "replace", "path": "active", "value": false}}}).
		want(t, 400).scimType(t, "mutability")
}

func TestSCIM_LogicFilterAndPaging(t *testing.T) {
	e := scimEnv(t, nil)
	for i, n := range []string{"anna", "bert", "cecilia", "david", "eva"} {
		e.scim("POST", "/scim/v2/Users", newSCIMUser(n+"@corp.example", n+"@example.se", "ext-"+string(rune('a'+i)))).want(t, 201)
	}
	q := func(f string, extra string) scimResp {
		return e.scim("GET", "/scim/v2/Users?filter="+url.QueryEscape(f)+extra, nil).want(t, 200)
	}
	total := func(r scimResp) int { return int(r.body["totalResults"].(float64)) }
	if r := q(`userName eq "ANNA@corp.example"`, ""); total(r) != 1 {
		t.Fatal(r.raw)
	}
	if r := q(`externalId eq "ext-b"`, ""); total(r) != 1 || r.body["Resources"].([]any)[0].(map[string]any)["userName"] != "bert@corp.example" {
		t.Fatal(r.raw)
	}
	if r := q(`externalId eq "EXT-B"`, ""); total(r) != 0 {
		t.Fatal("externalId must be case-exact")
	}
	if r := q(`emails[type eq "work"].value eq "cecilia@example.se"`, ""); total(r) != 1 {
		t.Fatal(r.raw)
	}
	if r := q(`userName eq "nobody@x"`, ""); total(r) != 0 || len(r.body["Resources"].([]any)) != 0 {
		t.Fatal(r.raw)
	}
	if r := q(`userName sw "a" or userName sw "b"`, ""); total(r) != 3 { // anna, bert, admin
		t.Fatal(r.raw)
	}
	e.scim("GET", "/scim/v2/Users?filter="+url.QueryEscape(`userName eq`), nil).want(t, 400).scimType(t, "invalidFilter")
	// Pagination: 6 users (admin + 5).
	r := e.scim("GET", "/scim/v2/Users?startIndex=2&count=2", nil).want(t, 200)
	if total(r) != 6 || r.body["startIndex"].(float64) != 2 || r.body["itemsPerPage"].(float64) != 2 {
		t.Fatal(r.raw)
	}
	r = e.scim("GET", "/scim/v2/Users?startIndex=6&count=10", nil).want(t, 200)
	if r.body["itemsPerPage"].(float64) != 1 {
		t.Fatal(r.raw)
	}
	r = e.scim("GET", "/scim/v2/Users?startIndex=0&count=0", nil).want(t, 200)
	if r.body["itemsPerPage"].(float64) != 0 || total(r) != 6 || r.body["startIndex"].(float64) != 1 {
		t.Fatal(r.raw)
	}
	r = e.scim("GET", "/scim/v2/Users?startIndex=99", nil).want(t, 200)
	if r.body["itemsPerPage"].(float64) != 0 {
		t.Fatal(r.raw)
	}
	e.scim("GET", "/scim/v2/Users?count=x", nil).want(t, 400)
	e.scim("GET", "/scim/v2/Users?startIndex=x", nil).want(t, 400)
	// Attribute projection.
	r = e.scim("GET", "/scim/v2/Users?count=1&attributes=userName,name.givenName", nil).want(t, 200)
	res := r.body["Resources"].([]any)[0].(map[string]any)
	if _, ok := res["emails"]; ok || res["userName"] == nil || res["id"] == nil || res["name"] == nil {
		t.Fatal(res)
	}
	r = e.scim("GET", "/scim/v2/Users?count=1&excludedAttributes=emails,urn:ietf:params:scim:schemas:core:2.0:User:groups,id", nil).want(t, 200)
	res = r.body["Resources"].([]any)[0].(map[string]any)
	if _, ok := res["emails"]; ok || res["id"] == nil {
		t.Fatal(res)
	}
	if _, ok := res["groups"]; ok {
		t.Fatal(res)
	}
}

func TestSCIM_LogicGroups(t *testing.T) {
	e := scimEnv(t, nil)
	mk := func(n string) string {
		return e.scim("POST", "/scim/v2/Users", newSCIMUser(n+"@corp.example", n+"@example.se", "")).want(t, 201).body["id"].(string)
	}
	a, b, c := mk("alma"), mk("bo"), mk("cleo")
	role := func(id string) string { u, _ := e.st.GetUser(context.Background(), id); return u.Role }
	r := e.scim("POST", "/scim/v2/Groups", map[string]any{"schemas": []string{scim.SchemaGroup}, "displayName": "Plenum Admins",
		"externalId": "g-ext", "members": []map[string]any{{"value": a}, {"value": a}}}).want(t, 201)
	gid := r.body["id"].(string)
	if role(a) != "admin" || len(r.body["members"].([]any)) != 1 || r.header.Get("Location") == "" {
		t.Fatal(role(a), r.raw)
	}
	e.scim("POST", "/scim/v2/Groups", map[string]any{"displayName": "plenum admins"}).want(t, 409).scimType(t, "uniqueness")
	e.scim("POST", "/scim/v2/Groups", map[string]any{"displayName": ""}).want(t, 400)
	e.scim("POST", "/scim/v2/Groups", map[string]any{"displayName": "X", "members": []map[string]any{{"value": "ghost"}}}).want(t, 400).scimType(t, "invalidValue")
	e.scim("POST", "/scim/v2/Groups", "[").want(t, 400)

	patch := func(ops ...map[string]any) scimResp {
		return e.scim("PATCH", "/scim/v2/Groups/"+gid, map[string]any{"schemas": []string{scim.SchemaPatchOp}, "Operations": ops})
	}
	patch(map[string]any{"op": "Add", "path": "members", "value": []map[string]any{{"value": b}, {"value": c}}}).want(t, 200)
	if role(b) != "admin" || role(c) != "admin" {
		t.Fatal("add did not map roles")
	}
	patch(map[string]any{"op": "Remove", "path": `members[value eq "` + b + `"]`}).want(t, 200)
	patch(map[string]any{"op": "Remove", "path": "members", "value": []map[string]any{{"value": c}}}).want(t, 200)
	if role(b) != "presenter" || role(c) != "presenter" || role(a) != "admin" {
		t.Fatal(role(a), role(b), role(c))
	}
	// Renaming changes the mapping for every member.
	r = patch(map[string]any{"op": "replace", "value": map[string]any{"displayName": "Plenum Analysts", "externalId": "x"}}).want(t, 200)
	if r.body["displayName"] != "Plenum Analysts" || role(a) != "analyst" {
		t.Fatal(r.raw, role(a))
	}
	patch(map[string]any{"op": "replace", "path": "members", "value": []map[string]any{{"value": b}}},
		map[string]any{"op": "remove", "path": "externalId"}).want(t, 200)
	if role(a) != "presenter" || role(b) != "analyst" {
		t.Fatal(role(a), role(b))
	}
	patch(map[string]any{"op": "add", "path": "members", "value": map[string]any{"value": c}}).want(t, 200)
	patch(map[string]any{"op": "remove", "path": "members"}).want(t, 200)
	for _, bad := range []map[string]any{
		{"op": "remove", "path": "displayName"},
		{"op": "replace", "path": "displayName", "value": 1},
		{"op": "replace", "path": "externalId", "value": 1},
		{"op": "replace", "path": "id", "value": "x"},
		{"op": "replace", "path": "bogus", "value": "x"},
		{"op": "add", "path": `members[value eq "x"]`, "value": []any{}},
		{"op": "add", "path": "members", "value": "x"},
		{"op": "add", "path": "members", "value": []map[string]any{{"value": ""}}},
		{"op": "add", "path": "members", "value": []map[string]any{{"value": "ghost"}}},
		{"op": "replace", "path": "displayName", "value": " "},
		{"op": "remove", "path": "members", "value": "x"},
	} {
		patch(bad).want(t, 400)
	}
	// PUT replaces everything.
	r = e.scim("PUT", "/scim/v2/Groups/"+gid, map[string]any{"displayName": "Plenum Admins", "members": []map[string]any{{"value": c}}}).want(t, 200)
	if role(c) != "admin" || role(b) != "presenter" || len(r.body["members"].([]any)) != 1 {
		t.Fatal(r.raw)
	}
	e.scim("PUT", "/scim/v2/Groups/"+gid, map[string]any{"externalId": "x"}).want(t, 400)
	e.scim("PUT", "/scim/v2/Groups/"+gid, "x").want(t, 400)
	// Users show their groups.
	if g := e.scim("GET", "/scim/v2/Users/"+c, nil).want(t, 200).body["groups"].([]any); len(g) != 1 {
		t.Fatal(g)
	}
	// List, filter, exclude members.
	e.scim("POST", "/scim/v2/Groups", map[string]any{"displayName": "Other"}).want(t, 201)
	r = e.scim("GET", "/scim/v2/Groups?filter="+url.QueryEscape(`displayName eq "plenum admins"`)+"&excludedAttributes=members", nil).want(t, 200)
	if r.body["totalResults"].(float64) != 1 {
		t.Fatal(r.raw)
	}
	if _, ok := r.body["Resources"].([]any)[0].(map[string]any)["members"]; ok {
		t.Fatal("members not excluded")
	}
	e.scim("GET", "/scim/v2/Groups/"+gid+"?attributes=displayName", nil).want(t, 200)
	e.scim("GET", "/scim/v2/Groups/nope", nil).want(t, 404)
	e.scim("PATCH", "/scim/v2/Groups/"+gid, map[string]any{"Operations": []any{map[string]any{"op": "x"}}}).want(t, 400)
	e.scim("POST", "/scim/v2/Groups/"+gid, "{}").want(t, 405)
	// Deleting the group reverts roles.
	e.scim("DELETE", "/scim/v2/Groups/"+gid, nil).want(t, 204)
	if role(c) != "presenter" {
		t.Fatal(role(c))
	}
	e.scim("DELETE", "/scim/v2/Groups/"+gid, nil).want(t, 404)
	var evs []store.AuditEvent
	e.admin.do("GET", "/api/v1/admin/audit?target="+gid, nil).json(t, &evs)
	if len(evs) < 3 || evs[0].Actor != "scim:entra" {
		t.Fatal(evs)
	}
}

func TestSCIM_SecurityLastAdminNotDemoted(t *testing.T) {
	e := scimEnv(t, nil)
	admin, _ := e.st.GetUserByEmail(context.Background(), "admin@example.com")
	gid := e.scim("POST", "/scim/v2/Groups", map[string]any{"displayName": "Plenum Analysts", "members": []map[string]any{{"value": admin.ID}}}).
		want(t, 201).body["id"].(string)
	if u, _ := e.st.GetUser(context.Background(), admin.ID); u.Role != "admin" {
		t.Fatal("last admin demoted")
	}
	e.scim("DELETE", "/scim/v2/Groups/"+gid, nil).want(t, 204)
}

func TestSCIM_LogicSSOKeepsSCIMRole(t *testing.T) {
	e := scimEnv(t, nil)
	id := e.scim("POST", "/scim/v2/Users", newSCIMUser("sso@example.com", "sso@example.com", "")).want(t, 201).body["id"].(string)
	e.scim("POST", "/scim/v2/Groups", map[string]any{"displayName": "Plenum Analysts", "members": []map[string]any{{"value": id}}}).want(t, 201)
	u, _ := e.st.GetUser(context.Background(), id)
	if got := e.srv.ssoRole(context.Background(), u, "admin"); got != "analyst" {
		t.Fatal(got)
	}
	other := &store.User{ID: "x", Role: "presenter"}
	if got := e.srv.ssoRole(context.Background(), other, "admin"); got != "admin" {
		t.Fatal(got)
	}
	e.srv.SetSCIMGroupDirectory(nil)
	e.srv.SetSCIMGroupDirectory(e.st)
	var ov map[string]any
	e.admin.do("GET", "/api/v1/admin/overview", nil).json(t, &ov)
	sc := ov["sso"].(map[string]any)["scim"].(map[string]any)
	if sc["enabled"] != true || len(sc["tokens"].([]any)) != 2 {
		t.Fatal(sc)
	}
	b, _ := json.Marshal(ov)
	if strings.Contains(string(b), scimTok1) {
		t.Fatal("token leaked")
	}
}

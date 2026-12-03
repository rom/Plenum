package server

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth/samltest"
)

func expectSCIM5xx(t *testing.T, name string, r scimResp) {
	t.Helper()
	if r.code < 500 {
		t.Errorf("%s: want 5xx, got %d %s", name, r.code, r.raw)
	}
	if strings.Contains(r.raw, "injected") || strings.Contains(strings.ToLower(r.raw), "sqlite") || strings.Contains(r.raw, "no such table") {
		t.Errorf("%s leaks internal error: %s", name, r.raw)
	}
}

func TestFaults_SCIMWritesFail_Resilience(t *testing.T) {
	e := scimEnv(t, nil)
	uid := e.scim("POST", "/scim/v2/Users", newSCIMUser("f@corp.example", "f@example.se", "")).want(t, 201).body["id"].(string)
	gid := e.scim("POST", "/scim/v2/Groups", map[string]any{"displayName": "Plenum Admins", "members": []map[string]any{{"value": uid}}}).want(t, 201).body["id"].(string)
	e.sqlExec(failTrigger("su", "UPDATE", "users"), failTrigger("si", "INSERT", "users"),
		failTrigger("ssu", "INSERT", "scim_users"), failTrigger("sgi", "INSERT", "scim_groups"),
		failTrigger("sgu", "UPDATE", "scim_groups"), failTrigger("sgd", "DELETE", "scim_groups"),
		failTrigger("smi", "INSERT", "scim_group_members"), failTrigger("smd", "DELETE", "scim_group_members"))
	expectSCIM5xx(t, "create user", e.scim("POST", "/scim/v2/Users", newSCIMUser("g@corp.example", "g@example.se", "")))
	expectSCIM5xx(t, "patch user", e.scim("PATCH", "/scim/v2/Users/"+uid, map[string]any{"Operations": []any{map[string]any{"op": "replace", "path": "active", "value": false}}}))
	expectSCIM5xx(t, "delete user", e.scim("DELETE", "/scim/v2/Users/"+uid, nil))
	expectSCIM5xx(t, "create group", e.scim("POST", "/scim/v2/Groups", map[string]any{"displayName": "New"}))
	expectSCIM5xx(t, "patch group", e.scim("PATCH", "/scim/v2/Groups/"+gid, map[string]any{"Operations": []any{map[string]any{"op": "remove", "path": "members"}}}))
	expectSCIM5xx(t, "delete group", e.scim("DELETE", "/scim/v2/Groups/"+gid, nil))
	// Role recompute failures are logged, not fatal.
	e.srv.scimRecomputeRoles(context.Background(), nil, []string{uid, uid, "ghost"}, "scim:test")
	e.sqlExec("DROP TABLE scim_groups")
	expectSCIM5xx(t, "list users", e.scim("GET", "/scim/v2/Users", nil))
	expectSCIM5xx(t, "list groups", e.scim("GET", "/scim/v2/Groups", nil))
	expectSCIM5xx(t, "get user", e.scim("GET", "/scim/v2/Users/"+uid, nil))
	e.srv.scimRecomputeRoles(context.Background(), nil, []string{uid}, "scim:test")
	e.sqlExec("DROP TABLE scim_users")
	expectSCIM5xx(t, "list users 2", e.scim("GET", "/scim/v2/Users", nil))
	e.sqlExec("DROP TABLE users")
	expectSCIM5xx(t, "list users 3", e.scim("GET", "/scim/v2/Users", nil))
}

func TestFaults_SAMLStateFails_Resilience(t *testing.T) {
	idp := samltest.New(samlIdPEntity, false)
	e := samlEnv(t, idp, nil)
	c := e.client()
	reqID, relay, ck := samlStart(t, c)
	e.sqlExec(failTrigger("sa", "INSERT", "saml_assertions"))
	r := samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(reqID)))}, "RelayState": {relay}})
	if !strings.Contains(r.header.Get("Location"), "sso_replay") {
		t.Fatal(r.header.Get("Location"))
	}
	e.sqlExec(failTrigger("sr", "INSERT", "saml_requests"))
	if r := c.raw("GET", "/api/v1/auth/saml/start", nil, nil); !strings.Contains(r.header.Get("Location"), "sso_unavailable") {
		t.Fatal(r.header.Get("Location"))
	}
	e.sqlExec("DROP TRIGGER sr", "DROP TRIGGER sa", failTrigger("ui", "INSERT", "users"))
	reqID, relay, ck = samlStart(t, c)
	r = samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(reqID)))}, "RelayState": {relay}})
	if !strings.Contains(r.header.Get("Location"), "sso_account") {
		t.Fatal(r.header.Get("Location"))
	}
	e.sqlExec("DROP TABLE saml_assertions")
	e.srv.purgeSSO(context.Background())
	if !strings.Contains(e.logText(), "purging saml state failed") {
		t.Fatal("purge failure not logged")
	}
}

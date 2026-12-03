package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// orgEnv is a small organisation:
//
//	District            (da: unit admin, analyst, home: District)
//	├── School A        (sa: unit admin, presenter, home: School A)
//	│   └── Class A1
//	└── School B
//
// with presenters pA (School A), pB (School B), pN (no unit), analyst aC
// (Class A1), an admin adA (School A) and a presenter "plain" with no
// assignments.
type orgEnv struct {
	*env
	units                             map[string]string // name → id
	sa, da, plain, pA, pB, pN, aC, ad *client
	ids                               map[string]string // client name → user id
}

func (e *env) mkUnit(name, parent string) string {
	e.t.Helper()
	r := e.admin.do("POST", "/api/v1/admin/units", map[string]string{"name": name, "parent_id": parent})
	if r.code != 201 {
		e.t.Fatalf("unit %s: %d %s", name, r.code, r.body)
	}
	var u store.Unit
	r.json(e.t, &u)
	return u.ID
}

// login signs an existing account in with a new client.
func (e *env) login(email string) *client {
	e.t.Helper()
	c := e.client()
	if r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword}); r.code != 200 {
		e.t.Fatalf("login %s: %d %s", email, r.code, r.body)
	}
	c.refreshCSRF()
	return c
}

func newOrgEnv(t *testing.T, opts ...envOpt) *orgEnv {
	e := newEnv(t, opts...)
	o := &orgEnv{env: e, units: map[string]string{}, ids: map[string]string{}}
	o.units["district"] = e.mkUnit("District", "")
	o.units["schoolA"] = e.mkUnit("School A", o.units["district"])
	o.units["classA1"] = e.mkUnit("Class A1", o.units["schoolA"])
	o.units["schoolB"] = e.mkUnit("School B", o.units["district"])
	mk := func(name, role, unit string) *client {
		c := e.user(name+"@example.com", role)
		id := c.me().User.ID
		o.ids[name] = id
		if unit != "" {
			if r := e.admin.do("PUT", "/api/v1/admin/users/"+id+"/unit", map[string]string{"unit_id": o.units[unit]}); r.code != 200 {
				t.Fatalf("set unit: %d %s", r.code, r.body)
			}
		}
		return c
	}
	o.sa, o.da, o.plain = mk("sa", "presenter", "schoolA"), mk("da", "analyst", "district"), mk("plain", "presenter", "schoolA")
	o.pA, o.pB, o.pN = mk("pa", "presenter", "schoolA"), mk("pb", "presenter", "schoolB"), mk("pn", "presenter", "")
	o.aC, o.ad = mk("ac", "analyst", "classA1"), mk("ada", "admin", "schoolA")
	for who, unit := range map[string]string{"sa": "schoolA", "da": "district"} {
		if r := e.admin.do("POST", "/api/v1/admin/unit-admins", map[string]string{"unit_id": o.units[unit], "email": who + "@example.com"}); r.code != 201 {
			t.Fatalf("assign: %d %s", r.code, r.body)
		}
	}
	// Permissions are read at login; refresh so the UI flag is present.
	o.sa.refreshCSRF()
	o.da.refreshCSRF()
	return o
}

// TestOrg_SecurityRBACMatrix runs every account action against every
// combination of actor kind and target kind and checks the exact status:
// in scope → success, out of scope → 404, no administration rights → 403.
func TestOrg_SecurityRBACMatrix(t *testing.T) {
	o := newOrgEnv(t, withMail)
	actors := map[string]*client{"admin": o.admin, "sa": o.sa, "da": o.da, "plain": o.plain, "pa": o.pA}
	targets := []string{"pa", "ac", "pb", "pn", "ada", "da", "sa"}
	// allowed[actor] lists the targets the actor may manage.
	allowed := map[string]string{
		"admin": "pa ac pb pn ada da sa",
		"sa":    "pa ac",       // not School B, no unit, admins, the district admin, or themselves
		"da":    "pa ac pb sa", // the whole district except admins, unit-less accounts and themselves
		"plain": "",
		"pa":    "",
	}
	unitOf := map[string]string{"pa": "schoolA", "ac": "classA1", "pb": "schoolB", "pn": "", "ada": "schoolA", "da": "district", "sa": "schoolA"}
	roleOf := map[string]string{"pa": "presenter", "ac": "analyst", "pb": "presenter", "pn": "presenter", "ada": "admin", "da": "analyst", "sa": "presenter"}
	type action struct {
		name   string
		method string
		path   func(id string) string
		body   func(target string) any
		ok     int
	}
	actions := []action{
		{"update", "PUT", func(id string) string { return "/api/v1/admin/users/" + id },
			func(tg string) any { return map[string]any{"name": "Same", "role": roleOf[tg]} }, 200},
		{"reset-mfa", "POST", func(id string) string { return "/api/v1/admin/users/" + id + "/reset-mfa" }, nil, 200},
		{"invite", "POST", func(id string) string { return "/api/v1/admin/users/" + id + "/invite" },
			func(string) any { return map[string]string{"language": "sv"} }, 202},
		{"set-unit", "PUT", func(id string) string { return "/api/v1/admin/users/" + id + "/unit" },
			func(tg string) any { return map[string]string{"unit_id": o.units[unitOf[tg]]} }, 200},
	}
	for an, c := range actors {
		for _, tg := range targets {
			want := 404
			if allowed[an] == "" {
				want = 403
			} else if strings.Contains(" "+allowed[an]+" ", " "+tg+" ") {
				want = 0
			}
			for _, a := range actions {
				var body any
				if a.body != nil {
					body = a.body(tg)
				}
				r := c.do(a.method, a.path(o.ids[tg]), body)
				exp := want
				if exp == 0 {
					exp = a.ok
				}
				if r.code != exp {
					t.Errorf("%s → %s %s: %d %s (want %d)", an, tg, a.name, r.code, r.body, exp)
				}
				// Resetting MFA signs the target out; sign actors back in.
				if victim, ok := actors[tg]; ok && a.name == "reset-mfa" && r.code == 200 {
					*victim = *o.login(tg + "@example.com")
				}
			}
			// Deleting accounts is for global admins only (route level).
			if an != "admin" {
				if r := c.do("DELETE", "/api/v1/admin/users/"+o.ids[tg], nil); r.code != 403 {
					t.Errorf("%s deletes %s: %d", an, tg, r.code)
				}
			}
		}
		// Unknown and malformed ids look the same as out-of-scope ones.
		if an != "plain" && an != "pa" {
			for _, id := range []string{"aaaaaaaaaaaaaaaa", "bad id!"} {
				if r := c.do("PUT", "/api/v1/admin/users/"+id, map[string]string{"name": "x"}); r.code != 404 {
					t.Errorf("%s unknown %q: %d", an, id, r.code)
				}
			}
		}
	}
	// The user list is filtered the same way.
	for an, c := range actors {
		r := c.do("GET", "/api/v1/admin/users", nil)
		if allowed[an] == "" {
			if r.code != 403 {
				t.Errorf("%s lists users: %d", an, r.code)
			}
			continue
		}
		var list []adminUser
		r.json(t, &list)
		got := map[string]bool{}
		for _, u := range list {
			got[strings.TrimSuffix(u.Email, "@example.com")] = true
		}
		for _, tg := range targets {
			in := strings.Contains(" "+allowed[an]+" ", " "+tg+" ")
			if got[tg] != in {
				t.Errorf("%s list contains %s = %v, want %v", an, tg, got[tg], in)
			}
		}
	}
}

func TestOrg_SecurityRoleCeiling(t *testing.T) {
	o := newOrgEnv(t)
	pa := o.ids["pa"]
	// Unit admins cannot make anyone an admin, or set passwords.
	if r := o.sa.do("PUT", "/api/v1/admin/users/"+pa, map[string]any{"role": "admin"}); r.code != 403 {
		t.Fatalf("escalation: %d %s", r.code, r.body)
	}
	if r := o.sa.do("PUT", "/api/v1/admin/users/"+pa, map[string]any{"role": "presenter", "password": "a long new passphrase"}); r.code != 403 {
		t.Fatalf("password: %d", r.code)
	}
	// Presenter ↔ analyst is fine, and disabling revokes the sessions.
	if r := o.sa.do("PUT", "/api/v1/admin/users/"+pa, map[string]any{"role": "analyst"}); r.code != 200 {
		t.Fatalf("demote: %d %s", r.code, r.body)
	}
	if r := o.sa.do("PUT", "/api/v1/admin/users/"+pa, map[string]any{"role": "analyst", "disabled": true}); r.code != 200 {
		t.Fatalf("disable: %d", r.code)
	}
	if r := o.pA.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatalf("disabled user still signed in: %d", r.code)
	}
	// Creating accounts: role ceiling and a unit in scope are required.
	mk := func(c *client, body map[string]any) resp { return c.do("POST", "/api/v1/admin/users", body) }
	if r := mk(o.sa, map[string]any{"email": "new1@example.com", "role": "admin", "unit_id": o.units["schoolA"]}); r.code != 403 {
		t.Fatalf("create admin: %d", r.code)
	}
	if r := mk(o.sa, map[string]any{"email": "new1@example.com", "role": "presenter"}); r.code != 400 {
		t.Fatalf("create without unit: %d", r.code)
	}
	if r := mk(o.sa, map[string]any{"email": "new1@example.com", "role": "presenter", "unit_id": o.units["schoolB"]}); r.code != 400 {
		t.Fatalf("create in foreign unit: %d", r.code)
	}
	if r := mk(o.sa, map[string]any{"email": "new1@example.com", "role": "presenter", "unit_id": "nope"}); r.code != 400 {
		t.Fatalf("create in unknown unit: %d", r.code)
	}
	r := mk(o.sa, map[string]any{"email": "new1@example.com", "role": "presenter", "unit_id": o.units["classA1"], "password": testPassword})
	if r.code != 201 {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	var nu adminUser
	r.json(t, &nu)
	if nu.UnitID != o.units["classA1"] {
		t.Fatalf("%+v", nu)
	}
	// Moving out of scope is refused.
	if r := o.sa.do("PUT", "/api/v1/admin/users/"+nu.ID+"/unit", map[string]string{"unit_id": o.units["schoolB"]}); r.code != 400 {
		t.Fatalf("move out: %d", r.code)
	}
	if r := o.sa.do("PUT", "/api/v1/admin/users/"+nu.ID+"/unit", map[string]string{"unit_id": ""}); r.code != 400 {
		t.Fatalf("remove unit: %d", r.code)
	}
	// Admins may create accounts without a unit and with any role.
	if r := mk(o.admin, map[string]any{"email": "new2@example.com", "role": "admin", "password": testPassword}); r.code != 201 {
		t.Fatalf("admin create: %d %s", r.code, r.body)
	}
	// The audit log names who did it.
	evs, _ := o.st.ListAudit(t.Context(), store.AuditFilter{Action: "user.create"})
	found := false
	for _, ev := range evs {
		if ev.Actor == "sa@example.com" && strings.Contains(ev.Detail, o.units["classA1"]) {
			found = true
		}
	}
	if !found {
		t.Fatal("unit admin's user.create not audited")
	}
}

func TestOrg_SecurityPresentationScope(t *testing.T) {
	o := newOrgEnv(t)
	presA := o.pA.createPres(quizDeck())
	presB := o.pB.createPres(quizDeck())
	presN := o.pN.createPres(quizDeck())
	type check struct {
		c    *client
		pres *model.Presentation
		read bool
	}
	for i, ck := range []check{
		{o.sa, presA, true}, {o.sa, presB, false}, {o.sa, presN, false},
		{o.da, presA, true}, {o.da, presB, true}, {o.da, presN, true}, // da is an analyst: reads everything anyway
		{o.plain, presA, false},
	} {
		want := 404
		if ck.read {
			want = 200
		}
		for _, path := range []string{"", "/results", "/permissions"} {
			if r := ck.c.do("GET", "/api/v1/presentations/"+ck.pres.ID+path, nil); r.code != want {
				t.Errorf("case %d %s: %d want %d", i, path, r.code, want)
			}
		}
		// Read access never includes writing, presenting, sharing or deleting.
		if r := ck.c.do("PUT", "/api/v1/presentations/"+ck.pres.ID, ck.pres); r.code != 404 {
			t.Errorf("case %d write: %d", i, r.code)
		}
		if r := ck.c.do("DELETE", "/api/v1/presentations/"+ck.pres.ID, nil); r.code != 404 {
			t.Errorf("case %d delete: %d", i, r.code)
		}
		if r := ck.c.do("GET", "/api/v1/presentations/"+ck.pres.ID+"/access", nil); r.code != 404 {
			t.Errorf("case %d access list: %d", i, r.code)
		}
	}
	var perms struct {
		Access string `json:"access"`
	}
	o.sa.do("GET", "/api/v1/presentations/"+presA.ID+"/permissions", nil).json(t, &perms)
	if perms.Access != "unit" {
		t.Fatal(perms.Access)
	}
	// The unit presentation list.
	var list []presSummary
	o.sa.do("GET", "/api/v1/admin/presentations", nil).json(t, &list)
	if len(list) != 1 || list[0].ID != presA.ID || list[0].OwnerEmail != "pa@example.com" {
		t.Fatalf("%+v", list)
	}
	o.da.do("GET", "/api/v1/admin/presentations?unit="+o.units["schoolB"], nil).json(t, &list)
	if len(list) != 1 || list[0].ID != presB.ID {
		t.Fatalf("filtered: %+v", list)
	}
	if r := o.sa.do("GET", "/api/v1/admin/presentations?unit="+o.units["schoolB"], nil); r.code != 404 {
		t.Fatalf("foreign unit filter: %d", r.code)
	}
	if r := o.plain.do("GET", "/api/v1/admin/presentations", nil); r.code != 403 {
		t.Fatalf("plain: %d", r.code)
	}
	o.admin.do("GET", "/api/v1/admin/presentations", nil).json(t, &list)
	if len(list) != 2 { // presentations of users with a unit
		t.Fatalf("admin: %d", len(list))
	}
}

func TestOrg_UnitsTree(t *testing.T) {
	o := newOrgEnv(t)
	// Unit admins see their subtree only, rooted at their unit.
	var view struct {
		Units  []unitView `json:"units"`
		Global bool       `json:"global"`
		Roles  []string   `json:"roles"`
	}
	o.sa.do("GET", "/api/v1/admin/units", nil).json(t, &view)
	if len(view.Units) != 2 || view.Global || strings.Join(view.Roles, ",") != "presenter,analyst" {
		t.Fatalf("%+v", view)
	}
	for _, u := range view.Units {
		if u.ID == o.units["schoolA"] && (u.ParentID != "" || u.Users != 4) {
			t.Fatalf("scope root: %+v", u)
		}
	}
	o.admin.do("GET", "/api/v1/admin/units", nil).json(t, &view)
	if len(view.Units) != 4 || !view.Global {
		t.Fatalf("%+v", view)
	}
	// Only admins shape the tree.
	for _, r := range []resp{
		o.sa.do("POST", "/api/v1/admin/units", map[string]string{"name": "X"}),
		o.sa.do("PUT", "/api/v1/admin/units/"+o.units["classA1"], map[string]string{"name": "X", "parent_id": o.units["schoolA"]}),
		o.sa.do("DELETE", "/api/v1/admin/units/"+o.units["classA1"], nil),
		o.sa.do("POST", "/api/v1/admin/unit-admins", map[string]string{"unit_id": o.units["classA1"], "email": "pa@example.com"}),
		o.sa.do("DELETE", "/api/v1/admin/units/"+o.units["schoolA"]+"/admins/"+o.ids["sa"], nil),
	} {
		if r.code != 403 {
			t.Errorf("unit admin changed the tree: %d %s", r.code, r.body)
		}
	}
	if r := o.plain.do("GET", "/api/v1/admin/units", nil); r.code != 403 {
		t.Fatal(r.code)
	}
	// Depth limit: District > School A > Class A1 > 4 > 5 is the deepest.
	l4 := o.mkUnit("Level 4", o.units["classA1"])
	l5 := o.mkUnit("Level 5", l4)
	if r := o.admin.do("POST", "/api/v1/admin/units", map[string]string{"name": "Level 6", "parent_id": l5}); r.code != 400 {
		t.Fatalf("depth 6: %d", r.code)
	}
	// Moving a subtree must respect the depth too: School B (1 level) under
	// Level 4 is fine, School A (4 levels) under School B is not.
	if r := o.admin.do("PUT", "/api/v1/admin/units/"+o.units["schoolB"], map[string]string{"name": "School B", "parent_id": l4}); r.code != 200 {
		t.Fatalf("move: %d %s", r.code, r.body)
	}
	if r := o.admin.do("PUT", "/api/v1/admin/units/"+o.units["schoolA"], map[string]string{"name": "School A", "parent_id": o.units["schoolB"]}); r.code != 400 {
		t.Fatalf("cycle: %d", r.code)
	}
	if r := o.admin.do("PUT", "/api/v1/admin/units/"+o.units["schoolA"], map[string]string{"name": "School A", "parent_id": o.units["schoolA"]}); r.code != 400 {
		t.Fatalf("self parent: %d", r.code)
	}
	if r := o.admin.do("PUT", "/api/v1/admin/units/"+o.units["schoolB"], map[string]string{"name": " ", "parent_id": ""}); r.code != 400 {
		t.Fatalf("blank name: %d", r.code)
	}
	if r := o.admin.do("PUT", "/api/v1/admin/units/nope", map[string]string{"name": "x"}); r.code != 404 {
		t.Fatalf("unknown: %d", r.code)
	}
	if r := o.admin.do("POST", "/api/v1/admin/units", map[string]string{"name": "x", "parent_id": "nope"}); r.code != 400 {
		t.Fatalf("unknown parent: %d", r.code)
	}
	// Non-empty units cannot be deleted; empty ones can.
	if r := o.admin.do("DELETE", "/api/v1/admin/units/"+o.units["schoolA"], nil); r.code != 409 {
		t.Fatalf("non-empty: %d", r.code)
	}
	if r := o.admin.do("DELETE", "/api/v1/admin/units/"+l5, nil); r.code != 204 {
		t.Fatalf("delete: %d", r.code)
	}
	if r := o.admin.do("DELETE", "/api/v1/admin/units/"+l5, nil); r.code != 404 {
		t.Fatalf("delete twice: %d", r.code)
	}
	if r := o.admin.do("DELETE", "/api/v1/admin/units/bad%20id", nil); r.code != 404 {
		t.Fatalf("bad id: %d", r.code)
	}
	// CSRF is required like everywhere else.
	o.admin.csrf = ""
	if r := o.admin.do("POST", "/api/v1/admin/units", map[string]string{"name": "x"}); r.code != 403 || r.errCode() != "csrf" {
		t.Fatalf("csrf: %d", r.code)
	}
	o.admin.refreshCSRF()
	for _, action := range []string{"unit.create", "unit.update", "unit.delete", "unit.admin_grant", "user.unit"} {
		if evs, _ := o.st.ListAudit(t.Context(), store.AuditFilter{Action: action}); len(evs) == 0 {
			t.Errorf("no audit entry for %s", action)
		}
	}
}

func TestOrg_UnitAdmins(t *testing.T) {
	o := newOrgEnv(t)
	me := o.sa.me()
	if !strings.Contains(fmt.Sprint(me.Permissions), string(auth.PermUsersManageUnit)) {
		t.Fatalf("unit admin flag missing: %v", me.Permissions)
	}
	if strings.Contains(fmt.Sprint(o.plain.me().Permissions), string(auth.PermUsersManageUnit)) {
		t.Fatal("plain user flagged")
	}
	var list []store.UnitAdmin
	o.sa.do("GET", "/api/v1/admin/unit-admins", nil).json(t, &list)
	if len(list) != 1 || list[0].Email != "sa@example.com" {
		t.Fatalf("sa sees: %+v", list)
	}
	o.admin.do("GET", "/api/v1/admin/unit-admins", nil).json(t, &list)
	if len(list) != 2 {
		t.Fatalf("admin sees: %+v", list)
	}
	add := func(unit, email string) resp {
		return o.admin.do("POST", "/api/v1/admin/unit-admins", map[string]string{"unit_id": unit, "email": email})
	}
	if r := add(o.units["schoolA"], "sa@example.com"); r.code != 409 {
		t.Fatalf("duplicate: %d", r.code)
	}
	if r := add(o.units["schoolA"], "ada@example.com"); r.code != 409 || r.errCode() != "already_admin" {
		t.Fatalf("admin as unit admin: %d", r.code)
	}
	if r := add(o.units["schoolA"], "ghost@example.com"); r.code != 404 {
		t.Fatalf("unknown user: %d", r.code)
	}
	if r := add("nope", "pa@example.com"); r.code != 400 {
		t.Fatalf("unknown unit: %d", r.code)
	}
	if r := o.admin.do("DELETE", "/api/v1/admin/units/"+o.units["schoolA"]+"/admins/"+o.ids["sa"], nil); r.code != 204 {
		t.Fatalf("revoke: %d", r.code)
	}
	if r := o.admin.do("DELETE", "/api/v1/admin/units/"+o.units["schoolA"]+"/admins/"+o.ids["sa"], nil); r.code != 404 {
		t.Fatalf("revoke twice: %d", r.code)
	}
	if r := o.admin.do("DELETE", "/api/v1/admin/units/x y/admins/z", nil); r.code != 404 {
		t.Fatalf("bad ids: %d", r.code)
	}
	// Revocation takes effect immediately.
	if r := o.sa.do("GET", "/api/v1/admin/users", nil); r.code != 403 {
		t.Fatalf("revoked unit admin: %d", r.code)
	}
	if evs, _ := o.st.ListAudit(t.Context(), store.AuditFilter{Action: "unit.admin_revoke"}); len(evs) != 1 {
		t.Fatal("revocation not audited")
	}
}

func TestOrg_Groups(t *testing.T) {
	o := newOrgEnv(t)
	mkGroup := func(c *client, name, unit string) resp {
		return c.do("POST", "/api/v1/admin/groups", map[string]string{"name": name, "unit_id": unit})
	}
	r := mkGroup(o.sa, "Matte", o.units["classA1"])
	if r.code != 201 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	var gA store.Group
	r.json(t, &gA)
	for name, unit := range map[string]string{"foreign": o.units["schoolB"], "global": "", "unknown": "nope", "parent": o.units["district"]} {
		if r := mkGroup(o.sa, name, unit); r.code != 400 {
			t.Errorf("sa creates %s group: %d", name, r.code)
		}
	}
	if r := mkGroup(o.sa, "  ", o.units["schoolA"]); r.code != 400 {
		t.Fatal("blank name")
	}
	var gB, gG store.Group
	mkGroup(o.admin, "B teachers", o.units["schoolB"]).json(t, &gB)
	mkGroup(o.admin, "Everyone", "").json(t, &gG)
	var list []store.Group
	o.sa.do("GET", "/api/v1/admin/groups", nil).json(t, &list)
	if len(list) != 1 || list[0].ID != gA.ID {
		t.Fatalf("sa sees %+v", list)
	}
	o.admin.do("GET", "/api/v1/admin/groups", nil).json(t, &list)
	if len(list) != 3 {
		t.Fatalf("admin sees %+v", list)
	}
	// Out-of-scope groups do not exist for sa.
	for _, g := range []store.Group{gB, gG} {
		for _, rr := range []resp{
			o.sa.do("PUT", "/api/v1/admin/groups/"+g.ID, map[string]string{"name": "x", "unit_id": o.units["schoolA"]}),
			o.sa.do("DELETE", "/api/v1/admin/groups/"+g.ID, nil),
			o.sa.do("GET", "/api/v1/admin/groups/"+g.ID+"/members", nil),
			o.sa.do("POST", "/api/v1/admin/groups/"+g.ID+"/members", map[string]string{"email": "pa@example.com"}),
			o.sa.do("DELETE", "/api/v1/admin/groups/"+g.ID+"/members/"+o.ids["pa"], nil),
		} {
			if rr.code != 404 {
				t.Errorf("foreign group %s: %d %s", g.Name, rr.code, rr.body)
			}
		}
	}
	if r := o.sa.do("PUT", "/api/v1/admin/groups/bad%20id", map[string]string{"name": "x"}); r.code != 404 {
		t.Fatal(r.code)
	}
	// Members: only accounts in scope can be added by a unit admin.
	add := func(c *client, g, email string) resp {
		return c.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]string{"email": email})
	}
	if r := add(o.sa, gA.ID, "pa@example.com"); r.code != 201 {
		t.Fatalf("add: %d %s", r.code, r.body)
	}
	if r := add(o.sa, gA.ID, "ac@example.com"); r.code != 201 {
		t.Fatalf("add analyst: %d", r.code)
	}
	for _, email := range []string{"pb@example.com", "pn@example.com", "ghost@example.com"} {
		if r := add(o.sa, gA.ID, email); r.code != 404 || r.errCode() != "no_user" {
			t.Errorf("add %s: %d", email, r.code)
		}
	}
	if r := add(o.admin, gB.ID, "pb@example.com"); r.code != 201 {
		t.Fatal(r.code)
	}
	var members []store.GroupMember
	o.sa.do("GET", "/api/v1/admin/groups/"+gA.ID+"/members", nil).json(t, &members)
	if len(members) != 2 || members[0].Email != "ac@example.com" {
		t.Fatalf("%+v", members)
	}
	if r := o.sa.do("PUT", "/api/v1/admin/groups/"+gA.ID, map[string]string{"name": "Mathematics", "unit_id": o.units["schoolA"]}); r.code != 200 {
		t.Fatalf("rename: %d", r.code)
	}
	if r := o.sa.do("PUT", "/api/v1/admin/groups/"+gA.ID, map[string]string{"name": "Mathematics", "unit_id": o.units["schoolB"]}); r.code != 400 {
		t.Fatalf("move out of scope: %d", r.code)
	}
	if r := o.sa.do("DELETE", "/api/v1/admin/groups/"+gA.ID+"/members/"+o.ids["ac"], nil); r.code != 204 {
		t.Fatalf("remove member: %d", r.code)
	}
	if r := o.sa.do("DELETE", "/api/v1/admin/groups/"+gA.ID+"/members/bad%20id", nil); r.code != 404 {
		t.Fatalf("bad member id: %d", r.code)
	}
	if r := o.sa.do("DELETE", "/api/v1/admin/groups/"+gA.ID, nil); r.code != 204 {
		t.Fatalf("delete: %d", r.code)
	}
	for _, action := range []string{"group.create", "group.update", "group.delete", "group.member_add", "group.member_remove"} {
		if evs, _ := o.st.ListAudit(t.Context(), store.AuditFilter{Action: action}); len(evs) == 0 {
			t.Errorf("no audit entry for %s", action)
		}
	}
}

func TestShareGroups_Security(t *testing.T) {
	o := newOrgEnv(t)
	var g store.Group
	o.admin.do("POST", "/api/v1/admin/groups", map[string]string{"name": "Exam board", "unit_id": ""}).json(t, &g)
	for _, email := range []string{"pb@example.com", "ac@example.com"} {
		if r := o.admin.do("POST", "/api/v1/admin/groups/"+g.ID+"/members", map[string]string{"email": email}); r.code != 201 {
			t.Fatal(r.code)
		}
	}
	pres := o.pA.createPres(quizDeck())
	base := "/api/v1/presentations/" + pres.ID
	if r := o.pB.do("GET", base, nil); r.code != 404 {
		t.Fatalf("before sharing: %d", r.code)
	}
	// Group search for the picker.
	var found []store.Group
	o.pA.do("GET", "/api/v1/groups/search?q=exam", nil).json(t, &found)
	if len(found) != 1 || found[0].ID != g.ID || found[0].Members != 2 {
		t.Fatalf("%+v", found)
	}
	o.pA.do("GET", "/api/v1/groups/search?q=e", nil).json(t, &found)
	if len(found) != 0 {
		t.Fatal("one character searches")
	}
	if r := o.aC.do("GET", "/api/v1/groups/search?q=exam", nil); r.code != 403 {
		t.Fatalf("analyst search: %d", r.code)
	}
	// Grant validation.
	for _, tc := range []struct {
		body map[string]string
		code int
	}{
		{map[string]string{"group_id": g.ID, "role": "owner"}, 400},
		{map[string]string{"group_id": "aaaaaaaaaaaaaaaa", "role": "viewer"}, 404},
		{map[string]string{"group_id": "bad id", "role": "viewer"}, 404},
	} {
		if r := o.pA.do("POST", base+"/access/groups", tc.body); r.code != tc.code {
			t.Errorf("%v: %d", tc.body, r.code)
		}
	}
	// Only people who may share can grant (others get 404).
	if r := o.pB.do("POST", base+"/access/groups", map[string]string{"group_id": g.ID, "role": "co-owner"}); r.code != 404 {
		t.Fatalf("outsider grants: %d", r.code)
	}
	if r := o.pA.do("POST", base+"/access/groups", map[string]string{"group_id": g.ID, "role": "editor"}); r.code != 201 {
		t.Fatalf("grant: %d %s", r.code, r.body)
	}
	if r := o.pA.do("POST", base+"/access/groups", map[string]string{"group_id": g.ID, "role": "viewer"}); r.code != 200 {
		t.Fatalf("re-grant: %d", r.code)
	}
	if r := o.pA.do("PUT", base+"/access/groups/"+g.ID, map[string]string{"role": "editor"}); r.code != 200 {
		t.Fatalf("update: %d", r.code)
	}
	// The presenter member can edit; the analyst member is capped at read.
	if r := o.pB.do("PUT", base, pres); r.code != 200 {
		t.Fatalf("group editor writes: %d %s", r.code, r.body)
	}
	var perms struct {
		Access  string          `json:"access"`
		Actions map[string]bool `json:"actions"`
	}
	o.aC.do("GET", base+"/permissions", nil).json(t, &perms)
	if perms.Access != "editor" || !perms.Actions["read"] || perms.Actions["write"] || perms.Actions["share"] {
		t.Fatalf("analyst member: %+v", perms)
	}
	// Shared list includes group shares; a personal grant and a group
	// grant merge to the strongest role.
	if r := o.pA.do("POST", base+"/access", map[string]string{"email": "pb@example.com", "role": "viewer"}); r.code != 201 {
		t.Fatal(r.code)
	}
	var shared []presSummary
	o.pB.do("GET", "/api/v1/presentations?scope=shared", nil).json(t, &shared)
	if len(shared) != 1 || shared[0].Access != "editor" {
		t.Fatalf("%+v", shared)
	}
	var access struct {
		Groups []store.GroupGrant `json:"groups"`
	}
	o.pA.do("GET", base+"/access", nil).json(t, &access)
	if len(access.Groups) != 1 || access.Groups[0].Name != "Exam board" || access.Groups[0].Role != "editor" {
		t.Fatalf("%+v", access.Groups)
	}
	if r := o.pA.do("PUT", base+"/access/groups/"+g.ID, map[string]string{"role": "boss"}); r.code != 400 {
		t.Fatal(r.code)
	}
	if r := o.pA.do("PUT", base+"/access/groups/aaaaaaaaaaaaaaaa", map[string]string{"role": "viewer"}); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := o.pA.do("PUT", base+"/access/groups/bad%20id", map[string]string{"role": "viewer"}); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := o.pA.do("DELETE", base+"/access/groups/"+g.ID, nil); r.code != 204 {
		t.Fatalf("revoke: %d", r.code)
	}
	if r := o.pA.do("DELETE", base+"/access/groups/"+g.ID, nil); r.code != 404 {
		t.Fatalf("revoke twice: %d", r.code)
	}
	if r := o.pA.do("DELETE", base+"/access/groups/bad%20id", nil); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := o.aC.do("GET", base, nil); r.code != 200 {
		// aC is an analyst and reads everything anyway (read.any).
		t.Fatalf("analyst: %d", r.code)
	}
	if r := o.pB.do("PUT", base, pres); r.code != 404 {
		t.Fatalf("after revoke, the personal viewer grant remains: %d", r.code)
	}
	for _, action := range []string{"share.group_grant", "share.group_update", "share.group_revoke"} {
		if evs, _ := o.st.ListAudit(t.Context(), store.AuditFilter{Action: action}); len(evs) == 0 {
			t.Errorf("no audit entry for %s", action)
		}
	}
}

func TestShareGroups_BoundaryLimit(t *testing.T) {
	o := newOrgEnv(t)
	pres := o.pA.createPres(quizDeck())
	for i := 0; i < store.MaxGroupGrantsPerPresentation; i++ {
		g := &store.Group{ID: model.NewID(), Name: fmt.Sprintf("G%03d", i)}
		if err := o.st.CreateGroup(t.Context(), g); err != nil {
			t.Fatal(err)
		}
		if _, err := o.st.PutGroupGrant(t.Context(), &store.GroupGrant{PresentationID: pres.ID, GroupID: g.ID, Role: "viewer"}); err != nil {
			t.Fatal(err)
		}
	}
	g := &store.Group{ID: model.NewID(), Name: "One too many"}
	_ = o.st.CreateGroup(t.Context(), g)
	r := o.pA.do("POST", "/api/v1/presentations/"+pres.ID+"/access/groups", map[string]string{"group_id": g.ID, "role": "viewer"})
	if r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("%d %s", r.code, r.body)
	}
}

func TestOrg_Malformed(t *testing.T) {
	o := newOrgEnv(t)
	for _, tc := range []struct{ method, path string }{
		{"POST", "/api/v1/admin/units"},
		{"PUT", "/api/v1/admin/units/" + o.units["schoolA"]},
		{"POST", "/api/v1/admin/unit-admins"},
		{"POST", "/api/v1/admin/groups"},
		{"PUT", "/api/v1/admin/users/" + o.ids["pa"] + "/unit"},
	} {
		if r := o.admin.do(tc.method, tc.path, `{"name": 1}`); r.code != 400 {
			t.Errorf("%s %s: %d", tc.method, tc.path, r.code)
		}
	}
	var g store.Group
	o.admin.do("POST", "/api/v1/admin/groups", map[string]string{"name": "x"}).json(t, &g)
	for _, path := range []string{"/api/v1/admin/groups/" + g.ID, "/api/v1/admin/groups/" + g.ID + "/members"} {
		method := "PUT"
		if strings.HasSuffix(path, "members") {
			method = "POST"
		}
		if r := o.admin.do(method, path, "{"); r.code != 400 {
			t.Errorf("%s: %d", path, r.code)
		}
	}
	pres := o.pA.createPres(quizDeck())
	for _, path := range []string{"/access/groups", "/access/groups/" + g.ID} {
		method := "POST"
		if strings.Count(path, "/") == 3 {
			method = "PUT"
		}
		if r := o.pA.do(method, "/api/v1/presentations/"+pres.ID+path, "[]"); r.code != 400 {
			t.Errorf("%s: %d", path, r.code)
		}
	}
	// Long names are truncated, not refused.
	r := o.admin.do("POST", "/api/v1/admin/units", map[string]string{"name": strings.Repeat("å", MaxOrgName+20)})
	var u store.Unit
	r.json(t, &u)
	if r.code != 201 || len([]rune(u.Name)) != MaxOrgName {
		t.Fatalf("%d %d", r.code, len([]rune(u.Name)))
	}
	b, _ := json.Marshal(u)
	if !strings.Contains(string(b), `"parent_id":""`) {
		t.Fatal(string(b))
	}
}

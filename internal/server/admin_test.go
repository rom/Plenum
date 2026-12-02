package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/store"
)

func TestAdmin_UserManagement(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.admin()
	var u struct {
		ID, Email, Name, Role string
		Disabled              bool
	}
	r := must(t, admin.post("/api/v1/admin/users", obj{"email": "  New.Person@Example.COM ", "name": " Nils\tNilsson ", "role": "presenter"}), http.StatusCreated)
	r.decode(t, &u)
	if u.Email != "new.person@example.com" || u.Name != "Nils Nilsson" || u.Role != "presenter" {
		t.Errorf("created: %+v", u)
	}
	for _, leak := range []string{"password", "totp_secret", "recovery", "argon2"} {
		if strings.Contains(string(r.body), leak) {
			t.Errorf("user JSON leaks %q: %s", leak, r.body)
		}
	}
	for name, in := range map[string]obj{
		"bad email":     {"email": "not-an-email", "role": "presenter"},
		"display name":  {"email": "Bob <bob@example.com>", "role": "presenter"},
		"bad role":      {"email": "x@example.com", "role": "root"},
		"empty role":    {"email": "x@example.com"},
		"weak password": {"email": "x@example.com", "role": "presenter", "password": "short"},
		"long email":    {"email": strings.Repeat("a", 250) + "@example.com", "role": "presenter"},
	} {
		expect(t, admin.post("/api/v1/admin/users", in), http.StatusBadRequest, name)
	}
	expect(t, admin.post("/api/v1/admin/users", obj{"email": "NEW.PERSON@example.com", "role": "auditor"}), http.StatusConflict, "duplicate email (case-insensitive)")
	// A user without password cannot log in with an empty one.
	_, lr := e.login("new.person@example.com", "")
	expect(t, lr, http.StatusUnauthorized, "login without password set")

	var list []struct{ Email string }
	must(t, admin.get("/api/v1/admin/users"), http.StatusOK).decode(t, &list)
	if len(list) != 2 {
		t.Errorf("users: %+v", list)
	}

	target := e.user("presenter")
	sess := e.as(target)
	U := "/api/v1/admin/users/"
	must(t, admin.put(U+target.ID, obj{"name": "Renamed", "email": " Renamed@Example.com"}), http.StatusOK).decode(t, &u)
	if u.Name != "Renamed" || u.Email != "renamed@example.com" {
		t.Errorf("update: %+v", u)
	}
	expect(t, sess.get("/api/v1/auth/me"), http.StatusOK, "session survives cosmetic change")
	expect(t, admin.put(U+target.ID, obj{"email": "bad"}), http.StatusBadRequest, "update bad email")
	expect(t, admin.put(U+target.ID, obj{"email": "new.person@example.com"}), http.StatusConflict, "update to taken email")
	expect(t, admin.put(U+target.ID, obj{"role": "god"}), http.StatusBadRequest, "update bad role")
	expect(t, admin.put(U+target.ID, obj{"password": "weak"}), http.StatusBadRequest, "update weak password")
	must(t, admin.put(U+target.ID, obj{"role": "auditor"}), http.StatusOK)
	expect(t, sess.get("/api/v1/auth/me"), http.StatusUnauthorized, "session after role change")
	sess = e.as(target)
	yes := true
	must(t, admin.put(U+target.ID, obj{"disabled": yes}), http.StatusOK).decode(t, &u)
	if !u.Disabled {
		t.Error("not disabled")
	}
	expect(t, sess.get("/api/v1/auth/me"), http.StatusUnauthorized, "session after disable")
	expect(t, admin.put(U+"nope", obj{}), http.StatusNotFound, "update unknown user")
	expect(t, admin.put(U+admin.u.ID, obj{"role": "presenter"}), http.StatusBadRequest, "change own role")
	expect(t, admin.put(U+admin.u.ID, obj{"disabled": yes}), http.StatusBadRequest, "disable self")
	expect(t, admin.put(U+admin.u.ID, obj{"role": "admin", "name": "Me"}), http.StatusOK, "same role is not a change")

	// Deleting a user removes their presentations too.
	owner := e.user("presenter")
	pc := e.as(owner)
	pr := pc.importDeck(t, deck("Owned", mc("Q", "A")))
	expect(t, admin.del(U+admin.u.ID), http.StatusBadRequest, "delete self")
	expect(t, admin.del(U+"nope"), http.StatusNotFound, "delete unknown")
	must(t, admin.del(U+owner.ID), http.StatusOK)
	if _, err := e.st.PresentationByID(context.Background(), pr.ID); err == nil {
		t.Error("presentation of deleted user survived")
	}
	expect(t, pc.get("/api/v1/auth/me"), http.StatusUnauthorized, "session of deleted user")
	for _, a := range []string{"user.create", "user.update", "user.delete"} {
		if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: a}); len(l) == 0 {
			t.Errorf("no %s audit entries", a)
		}
	}
}

func TestAudit_TrailFilterAndVerify(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.admin()
	u := e.user("presenter")
	before := store.Now()
	c, r := e.login(u.Email, testPassword)
	must(t, r, http.StatusOK)
	must(t, admin.post("/api/v1/admin/users", obj{"email": "audited@example.com", "role": "presenter"}), http.StatusCreated)
	pr := c.importDeck(t, deck("A", mc("Q", "A")))
	s := c.startSession(t, pr.ID)
	must(t, c.get("/api/v1/sessions/"+s.ID+"/export?format=xlsx"), http.StatusOK)
	must(t, c.del("/api/v1/presentations/"+pr.ID), http.StatusOK)

	var all []struct {
		ID       int64  `json:"id"`
		Action   string `json:"action"`
		ActorID  string `json:"actor_id"`
		IP       string `json:"ip"`
		Outcome  string `json:"outcome"`
		Hash     string `json:"hash"`
		PrevHash string `json:"prev_hash"`
	}
	must(t, admin.get("/api/v1/admin/audit"), http.StatusOK).decode(t, &all)
	seen := map[string]bool{}
	for _, x := range all {
		seen[x.Action] = true
		if x.Hash == "" {
			t.Errorf("entry %d without hash", x.ID)
		}
	}
	for _, want := range []string{"auth.login", "user.create", "presentation.delete", "session.export", "session.start", "presentation.import"} {
		if !seen[want] {
			t.Errorf("missing audit action %s (have %v)", want, seen)
		}
	}
	var one []struct{ Action, IP string }
	must(t, admin.get("/api/v1/admin/audit?action=auth.login&limit=1"), http.StatusOK).decode(t, &one)
	if len(one) != 1 || one[0].Action != "auth.login" || one[0].IP != "127.0.0.1" {
		t.Errorf("filtered: %+v", one)
	}
	var mine []struct {
		ActorID string `json:"actor_id"`
	}
	must(t, admin.get("/api/v1/admin/audit?actor="+u.ID+fmt.Sprintf("&since=%d&until=%d", before, store.Now()+1000)), http.StatusOK).decode(t, &mine)
	if len(mine) < 3 {
		t.Errorf("actor filter: %d", len(mine))
	}
	for _, m := range mine {
		if m.ActorID != u.ID {
			t.Errorf("actor filter leaked %s", m.ActorID)
		}
	}
	// Negative / garbage numbers are clamped, not errors.
	expect(t, admin.get("/api/v1/admin/audit?limit=-5&since=abc&until=-1"), http.StatusOK, "garbage filters")

	var v struct {
		OK       bool  `json:"ok"`
		Checked  int   `json:"checked"`
		BrokenAt int64 `json:"broken_at"`
	}
	must(t, admin.get("/api/v1/admin/audit/verify"), http.StatusOK).decode(t, &v)
	if !v.OK || v.Checked < 6 {
		t.Errorf("verify: %+v", v)
	}
	// Tampering is detected and reported, not a server error.
	if _, err := e.st.DB.Exec(`UPDATE audit_log SET actor='mallory' WHERE id=(SELECT MIN(id)+1 FROM audit_log)`); err != nil {
		t.Fatal(err)
	}
	must(t, admin.get("/api/v1/admin/audit/verify"), http.StatusOK).decode(t, &v)
	if v.OK || v.BrokenAt == 0 {
		t.Errorf("tampering not detected: %+v", v)
	}
}

func TestAdmin_Overview(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.admin()
	p := e.presenter()
	pr := p.importDeck(t, deck("O", mc("Q", "A")))
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "")
	must(t, a.answer(s.Code, pr.Slides[0].ID, obj{"choices": []string{"a"}}), http.StatusOK)
	e.srv.Engine().Flush()
	ov := must(t, admin.get("/api/v1/admin/overview"), http.StatusOK).m(t)
	if jget(ov, "database", "ok") != true || num(jget(ov, "counts", "users")) != 2 || num(jget(ov, "counts", "presentations")) != 1 ||
		num(jget(ov, "counts", "responses")) != 1 || num(jget(ov, "database", "schema")) != num(jget(ov, "database", "latest_schema")) {
		t.Errorf("overview: %v", ov)
	}
	if len(jget(ov, "live", "rooms").([]any)) != 1 || jget(ov, "runtime", "go_version") == nil {
		t.Errorf("overview live/runtime: %v", ov["live"])
	}
	m := must(t, admin.get("/metrics"), http.StatusOK)
	for _, want := range []string{"plenum_live_rooms 1", "plenum_live_participants 1", "plenum_votes_total", `route="POST /api/v1/join/{code}/answer"`} {
		if !strings.Contains(string(m.body), want) {
			t.Errorf("metrics missing %q", want)
		}
	}
}

// Not parallel: SetHardeningStatus writes a process-wide map that is set once at startup.
func TestAdmin_OverviewHardeningStatus(t *testing.T) {
	SetHardeningStatus(map[string]any{"landlock": "test"})
	defer SetHardeningStatus(map[string]any{})
	e := newEnv(t)
	ov := must(t, e.admin().get("/api/v1/admin/overview"), http.StatusOK).m(t)
	if jget(ov, "hardening", "landlock") != "test" {
		t.Errorf("hardening: %v", ov["hardening"])
	}
}

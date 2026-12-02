package server

// Graceful degradation under database faults: every handler must answer with
// a JSON error (typically 500) and never panic or leak internals when the
// database refuses a read or write. Faults are injected with SQLite triggers
// (RAISE(ABORT)) and table renames.

import (
	"net/http"
	"strings"
	"testing"
)

func (e *env) exec(t *testing.T, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := e.st.DB.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func failOn(op, table string) string {
	return "CREATE TRIGGER fail_" + strings.ToLower(op) + "_" + table + " BEFORE " + op + " ON " + table + " BEGIN SELECT RAISE(ABORT, 'injected fault'); END"
}

func expect500(t *testing.T, r *resp, what string) {
	t.Helper()
	if r.code != http.StatusInternalServerError {
		t.Errorf("%s: want 500, got %s", what, r)
		return
	}
	if strings.Contains(string(r.body), "injected") || strings.Contains(strings.ToLower(string(r.body)), "sql") {
		t.Errorf("%s: internal error leaked: %s", what, r.body)
	}
}

func TestResilience_UserWriteFaults(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.admin()
	victim := e.user("presenter")
	setupUser := e.user("presenter")
	setupClient := e.as(setupUser)
	must(t, setupClient.post("/api/v1/auth/mfa/setup", nil), http.StatusOK)
	enabled := e.user("presenter")
	enabledClient := e.as(enabled)
	g, _ := enroll(t, enabledClient)
	pending := e.user("presenter")
	pendingSetup := e.as(pending)
	_, prec := enroll(t, pendingSetup)
	pc, _ := e.login(pending.Email, testPassword)
	another := e.presenter()
	e.exec(t, failOn("INSERT", "users"), failOn("UPDATE", "users"), failOn("DELETE", "users"))

	expect500(t, admin.post("/api/v1/admin/users", obj{"email": "new@example.com", "role": "presenter"}), "create user")
	expect500(t, admin.put("/api/v1/admin/users/"+victim.ID, obj{"name": "x"}), "update user")
	expect500(t, admin.post("/api/v1/admin/users/"+victim.ID+"/reset-mfa", nil), "reset mfa")
	expect500(t, admin.del("/api/v1/admin/users/"+victim.ID), "delete user")
	expect500(t, another.post("/api/v1/auth/mfa/setup", nil), "mfa setup")
	stored, _ := e.st.UserByID(t.Context(), setupUser.ID)
	if sec, err := e.srv.sealer.Open(stored.TOTPSecret); err == nil {
		sg := &totpGen{secret: sec}
		expect500(t, setupClient.post("/api/v1/auth/mfa/enable", obj{"code": sg.code(t)}), "mfa enable")
	} else {
		t.Errorf("open secret: %v", err)
	}
	expect500(t, enabledClient.post("/api/v1/auth/mfa/disable", obj{"password": testPassword, "code": g.code(t)}), "mfa disable")
	expect500(t, enabledClient.post("/api/v1/auth/password", obj{"current": testPassword, "new": "Fresh-Password-77"}), "password change")
	// Recovery code consumption cannot be persisted: refuse rather than allow reuse.
	expect(t, pc.post("/api/v1/auth/mfa/verify", obj{"recovery_code": prec[0]}), http.StatusUnauthorized, "recovery code when DB read-only")
}

func TestResilience_ContentWriteFaults(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	pr := c.importDeck(t, deck("Faults", mc("Q", "A", "B"), openEnded("O")))
	var th struct{ ID string }
	must(t, c.post("/api/v1/themes", obj{"name": "T", "config": obj{}}), http.StatusCreated).decode(t, &th)
	var as struct{ ID string }
	must(t, c.upload("/api/v1/assets", "file", "a.png", tinyPNG(), nil), http.StatusCreated).decode(t, &as)
	ended := c.startSession(t, pr.ID)
	must(t, c.post("/api/v1/sessions/"+ended.ID+"/end", nil), http.StatusOK)
	e.exec(t,
		failOn("INSERT", "presentations"), failOn("UPDATE", "presentations"), failOn("DELETE", "presentations"),
		failOn("INSERT", "slides"), failOn("UPDATE", "slides"), failOn("DELETE", "slides"),
		failOn("INSERT", "themes"), failOn("UPDATE", "themes"), failOn("DELETE", "themes"),
		failOn("INSERT", "assets"), failOn("DELETE", "assets"),
		failOn("INSERT", "live_sessions"), failOn("DELETE", "live_sessions"),
	)
	P := "/api/v1/presentations/" + pr.ID
	sid := pr.Slides[0].ID
	expect500(t, c.post("/api/v1/presentations", obj{}), "create presentation")
	expect500(t, c.post("/api/v1/presentations/import", `{"title":"x","slides":[]}`), "import")
	expect500(t, c.post(P+"/duplicate", nil), "duplicate")
	expect500(t, c.post("/api/v1/templates/icebreaker/use", nil), "use template")
	expect500(t, c.post("/api/v1/generate/conversation", obj{"text": "A: hello there everyone"}), "generate")
	expect500(t, c.put(P, obj{"title": "x"}), "update presentation")
	expect500(t, c.del(P), "delete presentation")
	expect500(t, c.post(P+"/slides", obj{"type": "content", "config": obj{}}), "create slide")
	expect500(t, c.put(P+"/slides/"+sid, obj{"config": obj{"title": "x", "options": options("a")}}), "update slide")
	expect500(t, c.del(P+"/slides/"+sid), "delete slide")
	expect500(t, c.post(P+"/slides/"+sid+"/duplicate", nil), "duplicate slide")
	expect500(t, c.put(P+"/order", obj{"ids": []string{pr.Slides[1].ID, sid}}), "reorder")
	expect500(t, c.post("/api/v1/themes", obj{"config": obj{}}), "create theme")
	expect500(t, c.put("/api/v1/themes/"+th.ID, obj{"config": obj{}}), "update theme")
	expect500(t, c.del("/api/v1/themes/"+th.ID), "delete theme")
	expect500(t, c.upload("/api/v1/assets", "file", "b.png", tinyPNG(), nil), "upload asset")
	expect500(t, c.del("/api/v1/assets/"+as.ID), "delete asset")
	expect500(t, c.post(P+"/sessions", nil), "start session")
	expect500(t, c.del("/api/v1/sessions/"+ended.ID), "delete session")
	// The content is unchanged and still readable.
	var after presJSON
	must(t, c.get(P), http.StatusOK).decode(t, &after)
	if len(after.Slides) != 2 || after.Title != "Faults" {
		t.Errorf("content changed by failed writes: %+v", after)
	}
}

func TestResilience_LiveWriteFaults(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Live faults", qa("Ask", false), mc("Q", "A")))
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "")
	var q struct{ ID string }
	must(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": pr.Slides[0].ID, "text": "Q?"}), http.StatusCreated).decode(t, &q)
	e.exec(t, failOn("INSERT", "participants"), failOn("UPDATE", "participants"), failOn("INSERT", "questions"),
		failOn("INSERT", "question_votes"), failOn("UPDATE", "live_sessions"))
	expect500(t, e.client().post("/api/v1/join/"+s.Code, obj{}), "join")
	expect500(t, a.post("/api/v1/join/"+s.Code+"/nickname", obj{"nickname": "x"}), "nickname")
	expect500(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": pr.Slides[0].ID, "text": "Again?"}), "ask")
	expect500(t, a.post("/api/v1/join/"+s.Code+"/questions/"+q.ID+"/upvote", nil), "upvote")
	expect500(t, p.control(t, s.ID, obj{"action": "next"}), "control")
	expect500(t, p.control(t, s.ID, obj{"action": "qa", "question_id": q.ID, "status": "hidden"}), "qa moderation")
	expect500(t, p.post("/api/v1/sessions/"+s.ID+"/end", nil), "end")
	// Rejoin with an existing token and a new nickname fails cleanly too.
	expect500(t, a.post("/api/v1/join/"+s.Code, obj{"nickname": "Other"}), "rejoin rename")
	// Deleting the presentation still works although the session could not be marked ended.
	expect(t, p.del("/api/v1/presentations/"+pr.ID), http.StatusOK, "delete presentation with running session")
}

func TestResilience_ReadFaults(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	admin := e.admin()
	pr := p.importDeck(t, deck("Read faults", mc("Q", "A")))
	s := p.startSession(t, pr.ID)
	S := "/api/v1/sessions/" + s.ID
	e.exec(t, "ALTER TABLE responses RENAME TO responses_x")
	expect500(t, p.get(S+"/results"), "results")
	expect500(t, p.get(S+"/export"), "export")
	expect500(t, p.post(S+"/to-slides", nil), "to-slides")
	e.exec(t, "ALTER TABLE responses_x RENAME TO responses", "ALTER TABLE questions RENAME TO questions_x")
	expect500(t, p.get(S+"/results"), "results without questions")
	e.exec(t, "ALTER TABLE questions_x RENAME TO questions", "ALTER TABLE slides RENAME TO slides_x")
	// Lookups that cannot be answered fail closed as "not found".
	expect500(t, p.get(S+"/results"), "results without slides")
	expect(t, p.get("/api/v1/presentations/"+pr.ID), http.StatusNotFound, "presentation without slides")
	e.exec(t, "ALTER TABLE slides_x RENAME TO slides")
	e.exec(t, "ALTER TABLE themes RENAME TO themes_x", "ALTER TABLE assets RENAME TO assets_x", "ALTER TABLE audit_log RENAME TO audit_x")
	expect500(t, p.get("/api/v1/themes"), "list themes")
	expect500(t, p.get("/api/v1/assets"), "list assets")
	expect500(t, admin.get("/api/v1/admin/audit"), "audit list")
	expect500(t, admin.get("/api/v1/admin/audit/verify"), "audit verify")
	expect(t, admin.get("/api/v1/admin/overview"), http.StatusOK, "overview degrades instead of failing")
	e.exec(t, "ALTER TABLE live_sessions RENAME TO live_x")
	expect500(t, p.get("/api/v1/sessions"), "list sessions")
	e.exec(t, "ALTER TABLE presentations RENAME TO presentations_x")
	expect500(t, p.get("/api/v1/presentations"), "list presentations")
	e.exec(t, "ALTER TABLE users RENAME TO users_x")
	// Without the users table nobody is authenticated: fail closed.
	expect(t, admin.get("/api/v1/admin/users"), http.StatusUnauthorized, "users table gone")
}

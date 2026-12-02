package server

import (
	"bytes"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// sqlExec runs raw SQL against the test database through a second
// connection, used to inject faults (failing triggers, dropped tables).
func (e *env) sqlExec(stmts ...string) {
	e.t.Helper()
	db, err := sql.Open("sqlite", "file:"+e.db+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			e.t.Fatalf("%s: %v", s, err)
		}
	}
}

func failTrigger(name, event, table string) string {
	return "CREATE TRIGGER " + name + " BEFORE " + event + " ON " + table + " BEGIN SELECT RAISE(FAIL, 'injected fault'); END"
}

func expect5xx(t *testing.T, name string, r resp) {
	t.Helper()
	if r.code < 500 {
		t.Errorf("%s: want 5xx, got %d %s", name, r.code, r.body)
	}
	if strings.Contains(string(r.body), "injected") || strings.Contains(strings.ToLower(string(r.body)), "sqlite") {
		t.Errorf("%s leaks internal error: %s", name, r.body)
	}
}

func TestFaults_UserWritesFail_Resilience(t *testing.T) {
	e := newEnv(t)
	c := e.user("f@example.com", auth.RolePresenter)
	target := e.user("t@example.com", auth.RolePresenter)
	_ = target
	tu, _ := e.st.GetUserByEmail(t.Context(), "t@example.com")
	var setup map[string]string
	c.do("POST", "/api/v1/auth/mfa/setup", nil).json(t, &setup)
	e.sqlExec(failTrigger("fu", "UPDATE", "users"), failTrigger("fi", "INSERT", "users"))
	code, _ := auth.TOTPCode(setup["secret"], time.Now())
	expect5xx(t, "mfa enable", c.do("POST", "/api/v1/auth/mfa/enable", map[string]string{"code": code}))
	expect5xx(t, "mfa setup", c.do("POST", "/api/v1/auth/mfa/setup", nil))
	expect5xx(t, "password", c.do("POST", "/api/v1/auth/password", map[string]string{"current": testPassword, "new": "another long passphrase"}))
	expect5xx(t, "login", e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "f@example.com", "password": testPassword}))
	expect5xx(t, "admin create", e.admin.do("POST", "/api/v1/admin/users", userInput{Email: "z@example.com", Role: "analyst"}))
	expect5xx(t, "admin update", e.admin.do("PUT", "/api/v1/admin/users/"+tu.ID, userInput{Name: "x"}))
	expect5xx(t, "admin update pw", e.admin.do("PUT", "/api/v1/admin/users/"+tu.ID, userInput{Password: "another long passphrase"}))
	expect5xx(t, "reset mfa", e.admin.do("POST", "/api/v1/admin/users/"+tu.ID+"/reset-mfa", nil))
}

func TestFaults_MFAVerifyAndDisable_Resilience(t *testing.T) {
	e := newEnv(t)
	c := e.user("m@example.com", auth.RolePresenter)
	var setup map[string]string
	c.do("POST", "/api/v1/auth/mfa/setup", nil).json(t, &setup)
	now := time.Now()
	code, _ := auth.TOTPCode(setup["secret"], now)
	c.do("POST", "/api/v1/auth/mfa/enable", map[string]string{"code": code})
	c2 := e.client()
	c2.do("POST", "/api/v1/auth/login", map[string]string{"email": "m@example.com", "password": testPassword})
	c2.refreshCSRF()
	e.srv.now = func() time.Time { return now.Add(time.Minute) }
	next, _ := auth.TOTPCode(setup["secret"], now.Add(time.Minute))
	e.sqlExec(failTrigger("fu", "UPDATE", "users"))
	expect5xx(t, "mfa verify", c2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": next}))
	expect5xx(t, "mfa disable", c.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"password": testPassword}))
	e.sqlExec("DROP TRIGGER fu", failTrigger("fs", "UPDATE", "auth_sessions"))
	e.srv.now = func() time.Time { return now.Add(2 * time.Minute) }
	next, _ = auth.TOTPCode(setup["secret"], now.Add(2*time.Minute))
	expect5xx(t, "mark session", c2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": next}))
	e.sqlExec(failTrigger("fsi", "INSERT", "auth_sessions"))
	expect5xx(t, "create session", e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "admin@example.com", "password": testPassword}))
}

func TestFaults_PresentationsTableGone_Resilience(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.sqlExec("DROP TABLE presentations")
	id := p.ID
	for name, r := range map[string]resp{
		"list":      e.admin.do("GET", "/api/v1/presentations", nil),
		"create":    e.admin.do("POST", "/api/v1/presentations", map[string]string{"title": "x"}),
		"import":    e.admin.do("POST", "/api/v1/presentations/import", quizDeck()),
		"get":       e.admin.do("GET", "/api/v1/presentations/"+id, nil),
		"join":      e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code}),
		"state":     e.client().do("GET", "/api/v1/live/"+p.Code+"/state", nil),
		"duplicate": e.admin.do("POST", "/api/v1/presentations/"+id+"/duplicate", nil),
	} {
		expect5xx(t, name, r)
	}
}

func TestFaults_LiveLoadFails_Resilience(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	// Results cannot be loaded → every endpoint that needs the live session fails cleanly.
	e.sqlExec("DROP TABLE responses")
	id := p.ID
	for name, r := range map[string]resp{
		"snapshot": e.admin.do("GET", "/api/v1/presentations/"+id+"/live", nil),
		"stream":   e.admin.do("GET", "/api/v1/presentations/"+id+"/live/stream", nil),
		"control":  e.admin.control(id, live.Control{Action: "start"}),
		"results":  e.admin.do("GET", "/api/v1/presentations/"+id+"/results", nil),
		"export":   e.admin.do("GET", "/api/v1/presentations/"+id+"/results/export/csv", nil),
		"recap":    e.admin.do("POST", "/api/v1/presentations/"+id+"/recap", nil),
		"join":     e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code}),
		"erase":    e.admin.do("DELETE", "/api/v1/presentations/"+id+"/results", nil),
		"delete":   e.admin.do("DELETE", "/api/v1/presentations/"+id, nil),
	} {
		expect5xx(t, name, r)
	}
}

func TestFaults_WritesFail_Resilience(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.join(p.Code).respond("mc", model.Answer{Choices: []string{"a"}})
	e.sqlExec(failTrigger("pu", "UPDATE", "presentations"), failTrigger("pi", "INSERT", "presentations"))
	expect5xx(t, "update", e.admin.do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": "x", "slides": p.Slides}))
	expect5xx(t, "create", e.admin.do("POST", "/api/v1/presentations", map[string]string{"title": "x"}))
	e.sqlExec("DROP TABLE text_entries")
	expect5xx(t, "export", e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/xlsx", nil))
	expect5xx(t, "erase", e.admin.do("DELETE", "/api/v1/presentations/"+p.ID+"/results", nil))
	expect5xx(t, "delete", e.admin.do("DELETE", "/api/v1/presentations/"+p.ID, nil))
}

func TestFaults_MediaAndAudit_Resilience(t *testing.T) {
	e := newEnv(t)
	r := e.admin.raw("POST", "/api/v1/media", bytes.NewReader(pngBytes(2, 2)), nil)
	var m map[string]any
	r.json(t, &m)
	id := strings.TrimPrefix(m["url"].(string), "/media/")
	e.sqlExec(failTrigger("md", "DELETE", "media"), failTrigger("mi", "INSERT", "media"))
	expect5xx(t, "delete media", e.admin.do("DELETE", "/api/v1/media/"+id, nil))
	expect5xx(t, "upload", e.admin.raw("POST", "/api/v1/media", bytes.NewReader(pngBytes(2, 2)), nil))
	e.sqlExec("DROP TABLE media")
	expect5xx(t, "list media", e.admin.do("GET", "/api/v1/media", nil))
	expect5xx(t, "get media", e.client().do("GET", "/media/"+id, nil))
	e.sqlExec("DROP TABLE audit_log")
	expect5xx(t, "audit", e.admin.do("GET", "/api/v1/admin/audit", nil))
	expect5xx(t, "overview", e.admin.do("GET", "/api/v1/admin/overview", nil))
	// Audit write failures are logged but never block the action.
	if r := e.admin.do("POST", "/api/v1/presentations", map[string]string{"title": "still works"}); r.code != 201 {
		t.Fatalf("action blocked by audit failure: %d", r.code)
	}
	if !strings.Contains(e.logText(), "audit write failed") {
		t.Fatal("audit failure not logged")
	}
}

func TestFaults_UsersAdmin_Resilience(t *testing.T) {
	e := newEnv(t)
	other := e.user("o@example.com", auth.RoleAdmin)
	ou, _ := e.st.GetUserByEmail(t.Context(), "o@example.com")
	_ = other
	e.sqlExec(failTrigger("ud", "DELETE", "users"))
	expect5xx(t, "delete user", e.admin.do("DELETE", "/api/v1/admin/users/"+ou.ID, nil))
	e.sqlExec("DROP TABLE presentations")
	// Dashboard data needs presentations; users list still works.
	if r := e.admin.do("GET", "/api/v1/admin/users", nil); r.code != 200 {
		t.Fatal(r.code)
	}
}

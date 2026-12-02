package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/config"
)

// Regression: metrics were labelled "api_unmatched"/"static" for every
// request because the mux records the pattern on a copy of the request.
func TestRegression_MetricsUseRoutePatterns(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	c.get("/api/v1/presentations/abc")
	c.get("/api/v1/nope")
	c.get("/some/spa/route")
	m := string(must(t, c.get("/metrics", withHeader("Authorization", "Bearer "+e.cfg.Monitoring.Token)), http.StatusOK).body)
	for _, want := range []string{`route="GET /api/v1/presentations/{id}",code="404"`, `route="/api/"`, `route="/"`} {
		if !strings.Contains(m, want) {
			t.Errorf("metrics missing %s", want)
		}
	}
	if strings.Contains(m, "api_unmatched") {
		t.Error("routes still reported as api_unmatched")
	}
	// Path values never become labels (bounded cardinality).
	if strings.Contains(m, "/abc") {
		t.Error("raw path leaked into metric labels")
	}
}

// Regression: a JSON body that fits but is followed by bytes beyond
// max_body_bytes was reported as 400 "trailing data" instead of 413.
func TestRegression_OversizedTrailingBytesAre413(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Server.MaxBodyBytes = 256 })
	c := e.presenter()
	r := c.post("/api/v1/presentations", `{"title":"x"}`+strings.Repeat(" ", 300))
	expect(t, r, http.StatusRequestEntityTooLarge, "small JSON + whitespace beyond limit")
}

// Regression: the answer response and /me revealed whether a quiz answer was
// correct (and its points) before show_correct, letting a throwaway identity
// find the right option. Redaction must not alter the stored score.
func TestRegression_QuizScoreRedactedButKept(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Q", quiz("2+2?", 1, "3", "4"), obj{"type": "leaderboard", "title": "Top"}))
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "Ann")
	r := must(t, a.answer(s.Code, pr.Slides[0].ID, obj{"choices": []string{"b"}}), http.StatusOK)
	for _, leak := range []string{`"correct"`, `"points"`, `"time_ms"`} {
		if strings.Contains(string(r.body), leak) {
			t.Errorf("answer response leaks %s: %s", leak, r.body)
		}
	}
	if strings.Contains(string(must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).body), `"points"`) {
		t.Error("/me leaks quiz points before reveal")
	}
	// The presenter still sees the real score; it was not zeroed by redaction.
	snap := must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK).m(t)
	if pts := num(jget(snap, "leaderboard", 0, "points")); pts <= 0 {
		t.Errorf("stored quiz points lost: %v", snap["leaderboard"])
	}
	// Once the quiz slide is no longer on screen, participants may see their score.
	if !strings.Contains(string(must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).body), `"points"`) {
		t.Error("score not visible after the quiz moved on")
	}
}

func TestNegative_UnknownResources(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	admin := e.admin()
	for _, rt := range []route{
		{"GET", "/api/v1/presentations/nope"}, {"PUT", "/api/v1/presentations/nope"}, {"DELETE", "/api/v1/presentations/nope"},
		{"POST", "/api/v1/presentations/nope/duplicate"}, {"GET", "/api/v1/presentations/nope/export"},
		{"POST", "/api/v1/presentations/nope/slides"}, {"PUT", "/api/v1/presentations/nope/order"},
		{"POST", "/api/v1/presentations/nope/sessions"},
		{"GET", "/api/v1/sessions/nope"}, {"DELETE", "/api/v1/sessions/nope"}, {"POST", "/api/v1/sessions/nope/control"},
		{"POST", "/api/v1/sessions/nope/end"}, {"GET", "/api/v1/sessions/nope/stream"}, {"GET", "/api/v1/sessions/nope/results"},
		{"GET", "/api/v1/sessions/nope/export"}, {"POST", "/api/v1/sessions/nope/to-slides"},
		{"PUT", "/api/v1/themes/nope"}, {"DELETE", "/api/v1/themes/nope"}, {"DELETE", "/api/v1/assets/nope"},
		{"POST", "/api/v1/templates/nope/use"},
	} {
		r := p.do(rt.method, rt.path, `{}`)
		if r.code != http.StatusNotFound {
			t.Errorf("%s %s: want 404, got %s", rt.method, rt.path, r)
		}
	}
	for _, rt := range []route{{"PUT", "/api/v1/admin/users/nope"}, {"DELETE", "/api/v1/admin/users/nope"}, {"POST", "/api/v1/admin/users/nope/reset-mfa"}} {
		expect(t, admin.do(rt.method, rt.path, `{}`), http.StatusNotFound, rt.method+" "+rt.path)
	}
	// Negative: logged-out client cannot log out; second logout of a session fails.
	c := e.presenter()
	must(t, c.post("/api/v1/auth/logout", nil), http.StatusOK)
	expect(t, c.post("/api/v1/auth/logout", nil), http.StatusUnauthorized, "second logout")
}

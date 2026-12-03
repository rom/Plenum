package server

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/analytics"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type analyticsView struct {
	MinGroup int                        `json:"min_group"`
	Sessions []analytics.SessionSummary `json:"sessions"`
	Cohorts  []analytics.CohortSummary  `json:"cohorts"`
	Question []analyticsQuestion        `json:"questions"`
	CanEdit  bool                       `json:"can_edit"`
	CanPres  bool                       `json:"can_present"`
}

func minGroup(n int) envOpt { return func(c *config.Config) { c.Privacy.MinGroupSize = n } }

func (e *env) analytics(c *client, id string) analyticsView {
	e.t.Helper()
	r := c.do("GET", "/api/v1/presentations/"+id+"/analytics", nil)
	if r.code != 200 {
		e.t.Fatalf("analytics: %d %s", r.code, r.body)
	}
	var v analyticsView
	r.json(e.t, &v)
	return v
}

// vote lets n new participants pick choice on the current multiple-choice
// slide "mc".
func (e *env) vote(code string, n int, choice string) {
	e.t.Helper()
	for i := 0; i < n; i++ {
		if r := e.join(code).respond("mc", model.Answer{Choices: []string{choice}}); r.code != 200 {
			e.t.Fatalf("respond: %d %s", r.code, r.body)
		}
	}
}

func mustControl(t *testing.T, c *client, id, action string) {
	t.Helper()
	if r := c.control(id, live.Control{Action: action}); r.code != 200 {
		t.Fatalf("%s: %d %s", action, r.code, r.body)
	}
}

func rowsOf(c *analytics.Comparison, slide string) map[string]analytics.Row {
	out := map[string]analytics.Row{}
	for _, q := range c.Questions {
		if q.SlideID == slide {
			for _, r := range q.Rows {
				out[r.Key] = r
			}
		}
	}
	return out
}

func TestAnalytics_LogicSessionsCompareTrendExport(t *testing.T) {
	e := newEnv(t, minGroup(2))
	p := e.admin.createPres(quizDeck())
	base := "/api/v1/presentations/" + p.ID

	if v := e.analytics(e.admin, p.ID); len(v.Sessions) != 0 || v.MinGroup != 2 || len(v.Question) != 4 || !v.CanEdit || !v.CanPres {
		t.Fatalf("fresh analytics %+v", v)
	}
	// Session 1: three votes for "a".
	mustControl(t, e.admin, p.ID, "start")
	e.vote(p.Code, 3, "a")
	mustControl(t, e.admin, p.ID, "stop")
	v := e.analytics(e.admin, p.ID)
	if len(v.Sessions) != 1 || v.Sessions[0].Participants != 3 || v.Sessions[0].EndedAt == 0 || v.Sessions[0].Open {
		t.Fatalf("session 1 %+v", v.Sessions)
	}
	// Starting again without a reset resumes the same session.
	mustControl(t, e.admin, p.ID, "start")
	mustControl(t, e.admin, p.ID, "stop")
	if v := e.analytics(e.admin, p.ID); len(v.Sessions) != 1 {
		t.Fatalf("resume created a session: %+v", v.Sessions)
	}
	// Reset everything, then start: session 2 with two votes for "b".
	mustControl(t, e.admin, p.ID, "reset_all")
	mustControl(t, e.admin, p.ID, "start")
	e.vote(p.Code, 2, "b")
	v = e.analytics(e.admin, p.ID)
	if len(v.Sessions) != 2 || !v.Sessions[0].Closed || !v.Sessions[1].Open || v.Sessions[1].Participants != 2 || v.Sessions[1].Seq != 2 {
		t.Fatalf("sessions %+v", v.Sessions)
	}
	s1, s2 := v.Sessions[0].ID, v.Sessions[1].ID

	// Label and cohort.
	if r := e.admin.do("PUT", base+"/sessions/"+s1, map[string]string{"label": "  Pilot‮ run ", "cohort": "Spring 2027"}); r.code != 200 {
		t.Fatalf("label: %d %s", r.code, r.body)
	} else {
		var rs store.RunSession
		r.json(t, &rs)
		if rs.Label != "Pilot run" || rs.Cohort != "Spring 2027" {
			t.Fatalf("label not cleaned: %q", rs.Label)
		}
	}
	e.admin.do("PUT", base+"/sessions/"+s2, map[string]string{"cohort": "Spring 2027"})
	v = e.analytics(e.admin, p.ID)
	if len(v.Cohorts) != 1 || v.Cohorts[0].Sessions != 2 || v.Cohorts[0].Participants != 5 || v.Sessions[0].Label != "Pilot run" {
		t.Fatalf("cohorts %+v", v.Cohorts)
	}

	// Compare.
	r := e.admin.do("GET", base+"/analytics/compare?a=session:"+s1+"&b=session:"+s2, nil)
	if r.code != 200 {
		t.Fatalf("compare: %d %s", r.code, r.body)
	}
	var c analytics.Comparison
	r.json(t, &c)
	rows := rowsOf(&c, "mc")
	if a := rows["share:a"]; *a.A != 100 || *a.B != 0 || *a.Delta != -100 {
		t.Fatalf("share row %+v", a)
	}
	if c.A.Label != "Pilot run" || c.B.Label != "#2" {
		t.Fatalf("labels %q %q", c.A.Label, c.B.Label)
	}
	r = e.admin.do("GET", base+"/analytics/compare?a=round:"+s1+":1&b="+url.QueryEscape("cohort:Spring 2027"), nil)
	if r.code != 200 {
		t.Fatalf("round vs cohort: %d %s", r.code, r.body)
	}

	// Trend.
	r = e.admin.do("GET", base+"/analytics/trend?slide=mc", nil)
	var tr struct {
		By     string                 `json:"by"`
		Points []analytics.TrendPoint `json:"points"`
	}
	r.json(t, &tr)
	if r.code != 200 || tr.By != "session" || len(tr.Points) != 2 {
		t.Fatalf("trend %d %s", r.code, r.body)
	}
	r = e.admin.do("GET", base+"/analytics/trend?slide=mc&by=cohort", nil)
	r.json(t, &tr)
	if len(tr.Points) != 1 || tr.Points[0].Group.Participants != 5 {
		t.Fatalf("cohort trend %s", r.body)
	}

	// Export.
	q := "?a=session:" + s1 + "&b=session:" + s2
	r = e.admin.do("GET", base+"/analytics/export/csv"+q, nil)
	if r.code != 200 || !strings.Contains(string(r.body), "# Comparison") || !strings.Contains(string(r.body), "'=cmd") ||
		!strings.Contains(r.header.Get("Content-Disposition"), "-comparison-") {
		t.Fatalf("csv %d %s", r.code, r.body)
	}
	if strings.Contains(string(r.body), ",=cmd") {
		t.Fatal("formula injection in the comparison export")
	}
	if r = e.admin.do("GET", base+"/analytics/export/xlsx"+q, nil); r.code != 200 || !bytes.HasPrefix(r.body, []byte("PK")) {
		t.Fatalf("xlsx %d", r.code)
	}
	ev, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "analytics.export"})
	if len(ev) != 2 {
		t.Fatalf("export audit %d", len(ev))
	}

	// The Markdown report has a trend section.
	if r = e.admin.do("GET", base+"/results/export/md", nil); r.code != 200 || !strings.Contains(string(r.body), "## Trend across sessions") ||
		!strings.Contains(string(r.body), "Pilot run") {
		t.Fatalf("md report %s", r.body)
	}

	// Reset while presenting opens the next session at once.
	mustControl(t, e.admin, p.ID, "reset_all")
	if v := e.analytics(e.admin, p.ID); len(v.Sessions) != 3 || !v.Sessions[1].Closed || !v.Sessions[2].Open {
		t.Fatalf("reset while presenting %+v", v.Sessions)
	}

	// "Start new session" resets the results and opens session 4.
	r = e.admin.do("POST", base+"/sessions", map[string]string{"label": "Run 4", "cohort": "Autumn"})
	var rs store.RunSession
	r.json(t, &rs)
	if r.code != 201 || rs.Seq != 4 || rs.Label != "Run 4" {
		t.Fatalf("new session %d %s", r.code, r.body)
	}
	e.vote(p.Code, 1, "a")
	v = e.analytics(e.admin, p.ID)
	if len(v.Sessions) != 4 || !v.Sessions[2].Closed || v.Sessions[3].Participants != 1 || !v.Sessions[3].Suppressed {
		t.Fatalf("after new session %+v", v.Sessions)
	}
	ev, _ = e.st.ListAudit(context.Background(), store.AuditFilter{Action: "analytics.session_start"})
	if len(ev) != 1 {
		t.Fatal("new session not audited")
	}
	// Session 4 has one participant: its breakdown is suppressed.
	r = e.admin.do("GET", base+"/analytics/compare?a=session:"+s1+"&b=session:"+rs.ID, nil)
	r.json(t, &c)
	if !c.B.Suppressed || rowsOf(&c, "mc")["share:a"].B != nil || rowsOf(&c, "mc")["respondents"].B == nil {
		t.Fatalf("small session not suppressed: %s", r.body)
	}

	// Erasing results removes the session history too.
	mustControl(t, e.admin, p.ID, "stop")
	if r := e.admin.do("DELETE", base+"/results", nil); r.code != 204 {
		t.Fatalf("erase %d", r.code)
	}
	if v := e.analytics(e.admin, p.ID); len(v.Sessions) != 0 {
		t.Fatalf("erase kept sessions %+v", v.Sessions)
	}
}

func TestAnalytics_EdgeAnswersWithoutSession(t *testing.T) {
	e := newEnv(t, minGroup(1))
	p := e.admin.createPres(quizDeck())
	mustControl(t, e.admin, p.ID, "start")
	e.vote(p.Code, 2, "a")
	// Simulate answers from before sessions were tracked.
	e.lm.Flush()
	eraseSessions(t, e, p.ID)
	v := e.analytics(e.admin, p.ID)
	if len(v.Sessions) != 1 || !v.Sessions[0].Open || v.Sessions[0].Participants != 2 {
		t.Fatalf("lazy session %+v", v.Sessions)
	}
	mustControl(t, e.admin, p.ID, "stop")
	eraseSessions(t, e, p.ID)
	if v := e.analytics(e.admin, p.ID); len(v.Sessions) != 1 || v.Sessions[0].EndedAt == 0 {
		t.Fatalf("lazy ended session %+v", v.Sessions)
	}
}

// eraseSessions removes the session rows of a presentation but keeps its
// answers, like a database from before sessions were tracked.
func eraseSessions(t *testing.T, e *env, pid string) {
	t.Helper()
	res, _ := e.st.LoadResults(context.Background(), pid)
	if err := e.st.DeleteResults(context.Background(), pid); err != nil {
		t.Fatal(err)
	}
	var ops []store.Op
	for _, r := range res.Responses {
		r.PresentationID = pid
		ops = append(ops, store.PutResponse{R: r})
	}
	if err := e.st.Apply(context.Background(), ops); err != nil {
		t.Fatal(err)
	}
}

func TestAnalytics_SecurityAccess(t *testing.T) {
	e := newEnv(t, minGroup(1))
	owner := e.user("owner@example.com", auth.RolePresenter)
	other := e.user("other@example.com", auth.RolePresenter)
	analyst := e.user("analyst@example.com", auth.RoleAnalyst)
	p := owner.createPres(quizDeck())
	base := "/api/v1/presentations/" + p.ID
	mustControl(t, owner, p.ID, "start")
	e.vote(p.Code, 1, "a")
	sid := e.analytics(owner, p.ID).Sessions[0].ID
	ref := "?a=session:" + sid + "&b=session:" + sid

	// The analyst may read and export but not change anything.
	if v := e.analytics(analyst, p.ID); v.CanEdit || v.CanPres || len(v.Sessions) != 1 {
		t.Fatalf("analyst view %+v", v)
	}
	for _, path := range []string{"/analytics/compare" + ref, "/analytics/trend?slide=mc", "/analytics/export/csv" + ref} {
		if r := analyst.do("GET", base+path, nil); r.code != 200 {
			t.Fatalf("analyst %s: %d", path, r.code)
		}
	}
	if r := analyst.do("POST", base+"/sessions", map[string]string{}); r.code != 404 {
		t.Fatalf("analyst new session: %d", r.code)
	}
	if r := analyst.do("PUT", base+"/sessions/"+sid, map[string]string{"label": "x"}); r.code != 404 {
		t.Fatalf("analyst label: %d", r.code)
	}
	// Another presenter cannot see that the presentation exists (IDOR).
	for _, path := range []string{"/analytics", "/analytics/compare" + ref, "/analytics/trend?slide=mc", "/analytics/export/xlsx" + ref} {
		if r := other.do("GET", base+path, nil); r.code != 404 {
			t.Fatalf("other %s: %d", path, r.code)
		}
	}
	if r := other.do("POST", base+"/sessions", map[string]string{}); r.code != 404 {
		t.Fatalf("other new session: %d", r.code)
	}
	// A session id of another presentation is not found.
	p2 := other.createPres(quizDeck())
	if r := other.do("PUT", "/api/v1/presentations/"+p2.ID+"/sessions/"+sid, map[string]string{"label": "x"}); r.code != 404 {
		t.Fatalf("cross-presentation session: %d", r.code)
	}
	// CSRF: state-changing requests need the token.
	owner.csrf = ""
	if r := owner.do("POST", base+"/sessions", map[string]string{}); r.code != 403 {
		t.Fatalf("missing csrf new session: %d", r.code)
	}
	if r := owner.do("PUT", base+"/sessions/"+sid, map[string]string{"label": "x"}); r.code != 403 {
		t.Fatalf("missing csrf label: %d", r.code)
	}
	// Anonymous.
	if r := e.client().do("GET", base+"/analytics", nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	// No participant identifiers in any output.
	owner.refreshCSRF()
	for _, path := range []string{"/analytics", "/analytics/compare" + ref, "/analytics/trend?slide=mc", "/analytics/export/csv" + ref} {
		body := string(owner.do("GET", base+path, nil).body)
		res, _ := e.st.LoadResults(context.Background(), p.ID)
		for _, pt := range res.Participants {
			if strings.Contains(body, pt.ID) {
				t.Fatalf("%s leaks a participant id", path)
			}
		}
	}
}

func TestAnalytics_Malformed(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	base := "/api/v1/presentations/" + p.ID
	mustControl(t, e.admin, p.ID, "start")
	e.vote(p.Code, 1, "a")
	sid := e.analytics(e.admin, p.ID).Sessions[0].ID
	long := strings.Repeat("x", maxRefLen)
	cases := []struct {
		path string
		code int
	}{
		{"/analytics/compare", 400},
		{"/analytics/compare?a=session:" + sid, 400},
		{"/analytics/compare?a=session:" + sid + "&b=session:" + long, 400},
		{"/analytics/compare?a=session:" + sid + "&b=session:nope", 404},
		{"/analytics/compare?a=bogus&b=session:" + sid, 404},
		{"/analytics/trend", 400},
		{"/analytics/trend?slide=../x", 400},
		{"/analytics/trend?slide=mc&by=year", 400},
		{"/analytics/trend?slide=lb", 404},
		{"/analytics/trend?slide=zz", 404},
		{"/analytics/export/html?a=session:" + sid + "&b=session:" + sid, 404},
		{"/analytics/export/csv?a=session:" + sid, 400},
	}
	for _, c := range cases {
		if r := e.admin.do("GET", base+c.path, nil); r.code != c.code {
			t.Errorf("%s: %d want %d (%s)", c.path, r.code, c.code, r.body)
		}
	}
	for _, body := range []string{"{", `{"label":1}`, `{"nope":"x"}`, `{} {}`} {
		if r := e.admin.do("POST", base+"/sessions", body); r.code != 400 {
			t.Errorf("new session %s: %d", body, r.code)
		}
		if r := e.admin.do("PUT", base+"/sessions/"+sid, body); r.code != 400 {
			t.Errorf("update %s: %d", body, r.code)
		}
	}
	for _, id := range []string{"nope", "bad%20id"} {
		if r := e.admin.do("PUT", base+"/sessions/"+id, map[string]string{"label": "x"}); r.code != 404 {
			t.Errorf("update %s: %d", id, r.code)
		}
	}
	if r := e.admin.do("GET", "/api/v1/presentations/nope/analytics", nil); r.code != 404 {
		t.Errorf("unknown presentation %d", r.code)
	}
}

func TestAnalytics_BoundaryLabelLength(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	label := strings.Repeat("å", analytics.MaxLabel+10)
	r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/sessions", map[string]string{"label": label, "cohort": "\t Kurs\nvår \t"})
	var rs store.RunSession
	r.json(t, &rs)
	if r.code != 201 || len([]rune(rs.Label)) != analytics.MaxLabel || rs.Cohort != "Kurs vår" {
		t.Fatalf("labels %d %q %q", r.code, rs.Label, rs.Cohort)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/sessions", strings.Repeat(" ", 5000)); r.code != 413 && r.code != 400 {
		t.Fatalf("oversized body %d", r.code)
	}
}

func TestAnalytics_SizeTooManySessions(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	for i := 0; i < store.MaxRunSessions; i++ {
		if err := e.st.CreateRunSession(context.Background(), &store.RunSession{PresentationID: p.ID, StartedAt: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/sessions", map[string]string{}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("limit %d %s", r.code, r.body)
	}
	// Implicit tracking never blocks the presenter.
	mustControl(t, e.admin, p.ID, "reset_all")
	mustControl(t, e.admin, p.ID, "start")
}

func TestAnalytics_ResilienceDatabaseDown(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	sess, err := e.lm.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.st.Close()
	// Tracking failures are logged, never fatal.
	e.srv.trackRun(context.Background(), nil, p, sess, "start")
	if !strings.Contains(e.logText(), "session tracking failed") {
		t.Fatal("tracking failure not logged")
	}
	if e.srv.reportTrend(context.Background(), p) != nil {
		t.Fatal("trend without a database")
	}
	if _, err := e.srv.analyticsIndex(context.Background(), p); err == nil {
		t.Fatal("index without a database")
	}
}

func TestAnalytics_RegressionRemoteStartOpensSession(t *testing.T) {
	re := newRemoteEnv(t)
	if r := re.remote("POST", "/api/v1/remote/control", re.link.Token, live.Control{Action: "start"}); r.code != 200 {
		t.Fatalf("remote start %d %s", r.code, r.body)
	}
	l, _ := re.st.ListRunSessions(context.Background(), re.pres.ID)
	if len(l) != 1 || l[0].EndedAt != 0 {
		t.Fatalf("remote start did not open a session: %+v", l)
	}
	re.remote("POST", "/api/v1/remote/control", re.link.Token, live.Control{Action: "stop"})
	if l, _ := re.st.ListRunSessions(context.Background(), re.pres.ID); l[0].EndedAt == 0 {
		t.Fatal("remote stop did not end the session")
	}
}

func TestAnalytics_ConcurrencyStarts(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	sess, _ := e.lm.Get(context.Background(), p.ID)
	done := make(chan struct{})
	for i := 0; i < 10; i++ {
		go func() {
			e.srv.trackRun(context.Background(), nil, p, sess, "start")
			done <- struct{}{}
		}()
	}
	for i := 0; i < 10; i++ {
		<-done
	}
	if l, _ := e.st.ListRunSessions(context.Background(), p.ID); len(l) != 1 {
		t.Fatalf("concurrent starts opened %d sessions", len(l))
	}
	// Commands other than start, stop and reset_all are ignored.
	e.srv.trackRun(context.Background(), nil, p, sess, "next")
	if l, _ := e.st.ListRunSessions(context.Background(), p.ID); len(l) != 1 {
		t.Fatal(fmt.Sprint(l))
	}
}

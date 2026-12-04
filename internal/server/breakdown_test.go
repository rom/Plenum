package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/analytics"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func breakdownDeck() *model.Presentation {
	return &model.Presentation{Title: "Staff survey", Settings: model.Settings{QAEnabled: true},
		Slides: []model.Slide{
			{ID: "dept", Type: model.MultipleChoice, Title: "Department", Options: []model.Option{{ID: "hr", Label: "HR"}, {ID: "it", Label: "IT"}, {ID: "lg", Label: "Legal"}}},
			{ID: "pref", Type: model.MultipleChoice, Title: "Preferred option", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}},
			{ID: "nps", Type: model.NPS, Title: "Recommend?"},
			{ID: "qz", Type: model.Quiz, Title: "Quiz", Options: []model.Option{{ID: "a", Label: "Yes"}, {ID: "b", Label: "No"}}, Correct: []string{"a"}},
			{ID: "ot", Type: model.OpenText, Title: "Thoughts?"},
		}}
}

func bdMin(n int) envOpt { return func(c *config.Config) { c.Privacy.BreakdownMinGroupSize = n } }

// answerAll lets participants answer the department and preference.
func answerAll(t *testing.T, e *env, c *client, id, code string, groups map[string]int) []string {
	t.Helper()
	var pids []string
	for _, dept := range []string{"hr", "it", "lg"} {
		for i := 0; i < groups[dept]; i++ {
			pt := e.join(code)
			pids = append(pids, pt.id)
			mustGoto(t, c, id, 0)
			if r := pt.respond("dept", model.Answer{Choices: []string{dept}}); r.code != 200 {
				t.Fatalf("dept: %d %s", r.code, r.body)
			}
			mustGoto(t, c, id, 1)
			pref := "a"
			if i%2 == 1 {
				pref = "b"
			}
			if r := pt.respond("pref", model.Answer{Choices: []string{pref}}); r.code != 200 {
				t.Fatalf("pref: %d %s", r.code, r.body)
			}
			mustGoto(t, c, id, 2)
			if r := pt.respond("nps", model.Answer{Number: fl(float64(5 + i%5))}); r.code != 200 {
				t.Fatalf("nps: %d %s", r.code, r.body)
			}
		}
	}
	return pids
}

func fl(v float64) *float64 { return &v }

func mustGoto(t *testing.T, c *client, id string, idx int) {
	t.Helper()
	if r := c.control(id, live.Control{Action: "goto", Index: idx}); r.code != 200 {
		t.Fatalf("goto: %d %s", r.code, r.body)
	}
}

func TestBreakdown_LogicEndToEnd(t *testing.T) {
	e := newEnv(t, bdMin(3))
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	mustControl(t, e.admin, p.ID, "start")

	// No answers yet: an empty table.
	if r := e.admin.do("GET", base+"/breakdown?source=dept&target=pref", nil); r.code != 200 || !strings.Contains(string(r.body), `"rows":[]`) {
		t.Fatalf("empty: %d %s", r.code, r.body)
	}
	pids := answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 4, "it": 3, "lg": 1})

	var opts struct {
		Sources  []analytics.BreakdownQuestion `json:"sources"`
		Targets  []analytics.BreakdownTargetQ  `json:"targets"`
		Sessions []sessionRef                  `json:"sessions"`
		MinGroup int                           `json:"min_group"`
		OrgMin   int                           `json:"org_min_group"`
		CanEdit  bool                          `json:"can_edit"`
	}
	e.admin.do("GET", base+"/breakdown/options", nil).json(t, &opts)
	if len(opts.Sources) != 2 || len(opts.Targets) != 4 || opts.MinGroup != 3 || opts.OrgMin != 3 || !opts.CanEdit {
		t.Fatalf("options %+v", opts)
	}

	r := e.admin.do("GET", base+"/breakdown?source=dept&target=pref", nil)
	if r.code != 200 {
		t.Fatalf("breakdown: %d %s", r.code, r.body)
	}
	for _, pid := range pids {
		if bytes.Contains(r.body, []byte(pid)) {
			t.Fatal("participant id in breakdown output")
		}
	}
	var b analytics.Breakdown
	r.json(t, &b)
	// Legal (1) is merged with IT (3, the smallest visible) into Other.
	if b.Total.N != 8 || len(b.Rows) != 2 || b.Rows[0].Label != "HR" || b.Rows[0].N != 4 || b.Rows[1].Kind != analytics.RowOther || b.Rows[1].N != 4 {
		t.Fatalf("rows %+v", b.Rows)
	}
	// Scale target with mean and median.
	var nb analytics.Breakdown
	e.admin.do("GET", base+"/breakdown?source=dept&target=nps", nil).json(t, &nb)
	if nb.Kind != analytics.BreakdownScale || nb.Rows[0].Median == nil || nb.Rows[0].NPS == nil {
		t.Fatalf("nps %+v", nb.Rows)
	}
	// Raising the threshold on the presentation hides more.
	full, _ := e.st.GetPresentation(t.Context(), p.ID)
	full.Settings.BreakdownMinGroup = 5
	if r := e.admin.do("PUT", base, full); r.code != 200 {
		t.Fatalf("put: %d %s", r.code, r.body)
	}
	e.admin.do("GET", base+"/breakdown?source=dept&target=pref", nil).json(t, &b)
	if b.MinGroup != 5 || len(b.Rows) != 1 || b.Rows[0].Kind != analytics.RowOther {
		t.Fatalf("raised %+v", b)
	}
	// It can never lower the organisation minimum.
	full, _ = e.st.GetPresentation(t.Context(), p.ID)
	full.Settings.BreakdownMinGroup = 2
	e.admin.do("PUT", base, full)
	e.admin.do("GET", base+"/breakdown?source=dept&target=pref", nil).json(t, &b)
	if b.MinGroup != 3 {
		t.Fatalf("lowered below the organisation minimum: %d", b.MinGroup)
	}

	// CSV export carries the same suppressed rows and is audited.
	r = e.admin.do("GET", base+"/breakdown/export/csv?source=dept&target=pref", nil)
	if r.code != 200 || !strings.Contains(string(r.body), "Other (small groups)") || strings.Contains(string(r.body), "Legal,1") {
		t.Fatalf("csv: %d %s", r.code, r.body)
	}
	if r := e.admin.do("GET", base+"/breakdown/export/xlsx?source=dept&target=pref", nil); r.code != 200 || !bytes.HasPrefix(r.body, []byte("PK")) {
		t.Fatalf("xlsx %d", r.code)
	}
	if !strings.Contains(e.logText(), `"kind":"breakdown"`) && !strings.Contains(e.logText(), "results.export") {
		t.Fatal("export not audited")
	}
	evs, _ := e.st.ListAudit(t.Context(), store.AuditFilter{Limit: 50})
	found := false
	for _, ev := range evs {
		if ev.Action == "results.export" && strings.Contains(ev.Detail, "breakdown") {
			found = true
		}
	}
	if !found {
		t.Fatal("breakdown export not in the audit log")
	}
	// Session selection.
	if r := e.admin.do("GET", base+"/breakdown?source=dept&target=pref&session="+opts.Sessions[0].ID, nil); r.code != 200 {
		t.Fatalf("session: %d", r.code)
	}
}

func TestBreakdown_NegativeRequests(t *testing.T) {
	e := newEnv(t, bdMin(2))
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	mustControl(t, e.admin, p.ID, "start")
	answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 2})
	for _, c := range []struct {
		q    string
		code int
	}{
		{"source=dept&target=dept", 422},
		{"source=pref&target=ot", 422},
		{"source=nps&target=pref", 422},
		{"source=dept", 400},
		{"source=dept&target=pref&session=" + strings.Repeat("x", 40), 400},
		{"source=dept&target=pref&session=nope", 404},
		{"source=dept&target=pref&statement=%3Cx%3E", 400},
	} {
		if r := e.admin.do("GET", base+"/breakdown?"+c.q, nil); r.code != c.code {
			t.Errorf("%s: %d %s", c.q, r.code, r.body)
		}
	}
	if r := e.admin.do("GET", base+"/breakdown/export/pptx?source=dept&target=pref", nil); r.code != 404 {
		t.Errorf("format: %d", r.code)
	}
}

func TestBreakdown_SecurityAccess(t *testing.T) {
	e := newEnv(t, bdMin(2))
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	other := e.user("other@example.com", auth.RolePresenter)
	viewer := e.user("viewer@example.com", auth.RolePresenter)
	if r := e.admin.do("POST", base+"/access", map[string]any{"email": "viewer@example.com", "role": "viewer"}); r.code != 201 && r.code != 200 {
		t.Fatalf("share: %d %s", r.code, r.body)
	}
	mustControl(t, e.admin, p.ID, "start")
	answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 2, "it": 2})
	for _, path := range []string{"/breakdown/options", "/breakdown?source=dept&target=pref", "/breakdown/export/csv?source=dept&target=pref",
		"/insights", "/insights/export/csv", "/reports"} {
		if r := other.do("GET", base+path, nil); r.code != 404 {
			t.Errorf("stranger %s: %d", path, r.code)
		}
		if r := viewer.do("GET", base+path, nil); r.code != 200 {
			t.Errorf("viewer %s: %d %s", path, r.code, r.body)
		}
	}
	// Viewers may not put a breakdown on the big screen.
	if r := viewer.do("POST", base+"/live/breakdown", map[string]string{"source": "dept", "target": "pref"}); r.code != 404 {
		t.Errorf("viewer screen: %d", r.code)
	}
	// Participants have no access at all.
	pt := e.join(p.Code)
	if r := pt.do("GET", base+"/breakdown?source=dept&target=pref", nil); r.code != 401 && r.code != 403 && r.code != 404 {
		t.Errorf("participant: %d", r.code)
	}
}

func TestBreakdown_LogicBigScreen(t *testing.T) {
	e := newEnv(t, bdMin(2))
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	mustControl(t, e.admin, p.ID, "start")
	answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 2, "it": 2, "lg": 1})
	r := e.admin.do("POST", base+"/live/breakdown", map[string]string{"source": "dept", "target": "pref"})
	if r.code != 200 {
		t.Fatalf("show: %d %s", r.code, r.body)
	}
	sess, err := e.lm.Get(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	scr := sess.ScreenSnapshot()
	if scr.Overlay == nil || scr.Overlay.Kind != "breakdown" {
		t.Fatalf("overlay %+v", scr.Overlay)
	}
	var b analytics.Breakdown
	if err := json.Unmarshal(scr.Overlay.Data, &b); err != nil || b.Rows[len(b.Rows)-1].Kind != analytics.RowOther {
		t.Fatalf("screen data must be suppressed: %v %+v", err, b.Rows)
	}
	if r := e.admin.do("POST", base+"/live/breakdown", map[string]string{"source": "dept", "target": "dept"}); r.code != 422 {
		t.Fatalf("invalid: %d", r.code)
	}
	if r := e.admin.do("DELETE", base+"/live/breakdown", nil); r.code != 200 || sess.ScreenSnapshot().Overlay != nil {
		t.Fatalf("hide: %d", r.code)
	}
}

func TestInsights_LogicEndpoint(t *testing.T) {
	e := newEnv(t, minGroup(2))
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	if r := e.admin.do("GET", base+"/insights", nil); r.code != 404 {
		t.Fatalf("no session: %d", r.code)
	}
	mustControl(t, e.admin, p.ID, "start")
	answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 3})
	var in analytics.Insights
	r := e.admin.do("GET", base+"/insights", nil)
	if r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	r.json(t, &in)
	if in.Participants != 3 || len(in.Questions) != 5 || in.Questions[0].ResponseRate != 100 || in.Questions[4].Respondents != 0 || len(in.Timeline) == 0 {
		t.Fatalf("insights %+v", in)
	}
	if r := e.admin.do("GET", base+"/insights?session=nope", nil); r.code != 404 {
		t.Fatalf("unknown session %d", r.code)
	}
	if r := e.admin.do("GET", base+"/insights?session=%3C", nil); r.code != 404 {
		t.Fatalf("bad session %d", r.code)
	}
	r = e.admin.do("GET", base+"/insights/export/csv", nil)
	if r.code != 200 || !strings.Contains(string(r.body), "Response rate %") {
		t.Fatalf("csv %d %s", r.code, r.body)
	}
	if r := e.admin.do("GET", base+"/insights/export/doc", nil); r.code != 404 {
		t.Fatalf("format %d", r.code)
	}
}

func TestReports_LogicSavedDefinitionsAndBuild(t *testing.T) {
	e := newEnv(t, bdMin(2), minGroup(2))
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	mustControl(t, e.admin, p.ID, "start")
	answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 3, "it": 2})
	pt := e.join(p.Code)
	mustGoto(t, e.admin, p.ID, 4)
	pt.respond("ot", model.Answer{Text: "More coffee breaks please"})
	pt.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"body": "When is lunch?"})

	var sessions struct {
		Sessions []sessionRef `json:"sessions"`
	}
	e.admin.do("GET", base+"/breakdown/options", nil).json(t, &sessions)
	all := []string{"summary", "questions", "breakdowns", "quiz", "qa", "themes", "insights", "ai"}
	spec := map[string]any{"format": "pdf", "sections": all, "sessions": []string{"current", sessions.Sessions[0].ID},
		"breakdowns": []map[string]string{{"source": "dept", "target": "pref"}, {"source": "dept", "target": "nps"}}, "data_tables": true}
	for _, f := range []string{"pdf", "pptx", "md", "xlsx", "csv"} {
		spec["format"] = f
		r := e.admin.do("POST", base+"/reports/build", spec)
		if r.code != 200 || len(r.body) < 100 {
			t.Fatalf("%s: %d %s", f, r.code, r.body)
		}
		if f == "md" || f == "csv" {
			s := string(r.body)
			if !strings.Contains(s, "HR") || strings.Contains(s, pt.id) {
				t.Fatalf("%s content: %s", f, s)
			}
		}
		if f == "pdf" && !bytes.Contains(r.body, []byte("/Lang")) {
			t.Fatal("pdf language missing")
		}
	}
	// Save, list, update, download and delete a definition.
	r := e.admin.do("POST", base+"/reports", map[string]any{"name": "Board pack", "spec": spec})
	if r.code != 201 {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	var d reportDefView
	r.json(t, &d)
	var list struct {
		Reports []reportDefView `json:"reports"`
		CanEdit bool            `json:"can_edit"`
	}
	e.admin.do("GET", base+"/reports", nil).json(t, &list)
	if len(list.Reports) != 1 || list.Reports[0].Spec.Format != "csv" || !list.CanEdit {
		t.Fatalf("list %+v", list)
	}
	spec["format"] = "md"
	if r := e.admin.do("PUT", base+"/reports/"+d.ID, map[string]any{"name": "Board pack 2", "spec": spec}); r.code != 200 {
		t.Fatalf("update: %d %s", r.code, r.body)
	}
	if r := e.admin.do("GET", base+"/reports/"+d.ID+"/download", nil); r.code != 200 || !strings.Contains(string(r.body), "# ") {
		t.Fatalf("download: %d", r.code)
	}
	if r := e.admin.do("DELETE", base+"/reports/"+d.ID, nil); r.code != 204 {
		t.Fatalf("delete: %d", r.code)
	}
	if r := e.admin.do("GET", base+"/reports/"+d.ID+"/download", nil); r.code != 404 {
		t.Fatalf("deleted download: %d", r.code)
	}
}

func TestReports_NegativeSpecs(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	many := make([]string, MaxReportSessions+1)
	for i := range many {
		many[i] = fmt.Sprintf("s%d", i)
	}
	bad := []map[string]any{
		{"format": "exe", "sections": []string{"summary"}},
		{"format": "pdf", "sections": []string{}},
		{"format": "pdf", "sections": []string{"secrets"}},
		{"format": "pdf", "sections": []string{"summary"}, "sessions": many},
		{"format": "pdf", "sections": []string{"summary"}, "sessions": []string{"<x>"}},
		{"format": "pdf", "sections": []string{"breakdowns"}, "breakdowns": []map[string]string{{"source": "pref", "target": "ot"}}},
		{"format": "pdf", "sections": []string{"breakdowns"}, "breakdowns": []map[string]string{{"source": "dept", "target": "dept"}}},
	}
	for i, sp := range bad {
		if r := e.admin.do("POST", base+"/reports/build", sp); r.code != 400 && r.code != 422 {
			t.Errorf("%d: %d %s", i, r.code, r.body)
		}
	}
	if r := e.admin.do("POST", base+"/reports/build", map[string]any{"format": "pdf", "sections": []string{"summary"}, "sessions": []string{"unknownsession"}}); r.code != 404 {
		t.Errorf("unknown session: %d", r.code)
	}
	if r := e.admin.do("POST", base+"/reports", map[string]any{"name": " ", "spec": map[string]any{"format": "pdf", "sections": []string{"summary"}}}); r.code != 400 && r.code != 422 {
		t.Errorf("empty name: %d", r.code)
	}
	if r := e.admin.do("PUT", base+"/reports/nope", map[string]any{"name": "x", "spec": map[string]any{"format": "pdf", "sections": []string{"summary"}}}); r.code != 404 {
		t.Errorf("unknown report: %d", r.code)
	}
	if r := e.admin.do("DELETE", base+"/reports/%3C", nil); r.code != 404 {
		t.Errorf("bad id: %d", r.code)
	}
	if r := e.admin.do("GET", base+"/reports/%3C/download", nil); r.code != 404 {
		t.Errorf("bad id: %d", r.code)
	}
	// Viewers can build but not save.
	viewer := e.user("v@example.com", auth.RolePresenter)
	e.admin.do("POST", base+"/access", map[string]any{"email": "v@example.com", "role": "viewer"})
	ok := map[string]any{"format": "csv", "sections": []string{"summary"}}
	if r := viewer.do("POST", base+"/reports/build", ok); r.code != 200 {
		t.Errorf("viewer build: %d %s", r.code, r.body)
	}
	if r := viewer.do("POST", base+"/reports", map[string]any{"name": "x", "spec": ok}); r.code != 404 {
		t.Errorf("viewer save: %d", r.code)
	}
}

func TestUsage_SecurityScopedAggregates(t *testing.T) {
	o := newOrgEnv(t)
	// One session each for presenters in School A, School B and no unit.
	for _, c := range []*client{o.pA, o.pB, o.pN} {
		p := c.createPres(breakdownDeck())
		mustControl(t, c, p.ID, "start")
		for i := 0; i < 2; i++ {
			e := o.env
			pt := e.join(p.Code)
			pt.respond("dept", model.Answer{Choices: []string{"hr"}})
		}
		// Sessions are tracked by analytics; touch them.
		c.do("GET", "/api/v1/presentations/"+p.ID+"/analytics", nil)
	}
	var u usageReport
	r := o.admin.do("GET", "/api/v1/admin/usage?interval=day", nil)
	if r.code != 200 {
		t.Fatalf("admin: %d %s", r.code, r.body)
	}
	r.json(t, &u)
	units := map[string]usageRow{}
	for _, row := range u.Rows {
		units[row.Unit] = row
	}
	if len(u.Rows) != 3 || units["School A"].Sessions != 1 || units["School A"].Participants != 2 || units["School A"].Presenters != 1 || units[""].Sessions != 1 {
		t.Fatalf("admin rows %+v", u.Rows)
	}
	tot := u.Totals[len(u.Totals)-1]
	if tot.Sessions != 3 || tot.Participants != 6 || tot.Presenters != 3 {
		t.Fatalf("totals %+v", u.Totals)
	}
	// The School A unit admin sees School A only.
	o.sa.do("GET", "/api/v1/admin/usage?interval=week", nil).json(t, &u)
	if len(u.Rows) != 1 || u.Rows[0].Unit != "School A" {
		t.Fatalf("unit admin rows %+v", u.Rows)
	}
	if r := o.sa.do("GET", "/api/v1/admin/usage?unit="+o.units["schoolB"], nil); r.code != 404 {
		t.Fatalf("out of scope unit: %d", r.code)
	}
	// Plain presenters have no access.
	if r := o.plain.do("GET", "/api/v1/admin/usage", nil); r.code != 403 {
		t.Fatalf("presenter: %d", r.code)
	}
	for _, q := range []string{"interval=year", "from=2020-01-01&to=2026-01-01", "from=bad", "from=2026-02-01&to=2026-01-01"} {
		if r := o.admin.do("GET", "/api/v1/admin/usage?"+q, nil); r.code != 400 {
			t.Errorf("%s: %d", q, r.code)
		}
	}
	// Export is aggregate and audited.
	r = o.sa.do("GET", "/api/v1/admin/usage/export/csv?interval=month&unit="+o.units["schoolA"], nil)
	if r.code != 200 || !strings.Contains(string(r.body), "School A") || strings.Contains(string(r.body), "School B") || strings.Contains(string(r.body), "@example.com") {
		t.Fatalf("export: %d %s", r.code, r.body)
	}
	evs, _ := o.st.ListAudit(t.Context(), store.AuditFilter{Limit: 20})
	found := false
	for _, ev := range evs {
		if ev.Action == "admin.usage_export" && strings.Contains(ev.Detail, `"scope":"units"`) {
			found = true
		}
	}
	if !found {
		t.Fatal("usage export not audited")
	}
	if r := o.admin.do("GET", "/api/v1/admin/usage/export/xlsx", nil); r.code != 200 {
		t.Fatalf("xlsx: %d", r.code)
	}
	if r := o.admin.do("GET", "/api/v1/admin/usage/export/html", nil); r.code != 404 {
		t.Fatalf("html: %d", r.code)
	}
}

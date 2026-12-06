package server

import (
	"context"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type resultsView struct {
	Slides []struct {
		Slide   model.Slide `json:"slide"`
		Results *struct {
			Respondents int `json:"respondents"`
			Options     []struct {
				ID    string `json:"id"`
				Count int    `json:"count"`
			} `json:"options"`
		} `json:"results"`
	} `json:"slides"`
	Questions    []struct{ Body string } `json:"questions"`
	Participants int                     `json:"participants"`
	Run          *runRef                 `json:"run"`
}

func (v resultsView) count(slide, opt string) int {
	for _, s := range v.Slides {
		if s.Slide.ID == slide && s.Results != nil {
			for _, o := range s.Results.Options {
				if o.ID == opt {
					return o.Count
				}
			}
		}
	}
	return 0
}

type runsList struct {
	Items    []runItem `json:"items"`
	Total    int       `json:"total"`
	Page     int       `json:"page"`
	Limit    int       `json:"limit"`
	ScopeAll bool      `json:"scope_all"`
}

func (c *client) runs(t *testing.T, q string) runsList {
	t.Helper()
	r := c.do("GET", "/api/v1/sessions"+q, nil)
	if r.code != 200 {
		t.Fatalf("sessions%s: %d %s", q, r.code, r.body)
	}
	var out runsList
	r.json(t, &out)
	return out
}

func TestRuns_RerunKeepsEarlierResults(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@example.com", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	base := "/api/v1/presentations/" + p.ID

	// Run 1: three votes for a, one Q&A question.
	mustControl(t, owner, p.ID, "start")
	e.vote(p.Code, 3, "a")
	if r := e.join(p.Code).do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"text": "First run question"}); r.code/100 != 2 {
		t.Fatalf("ask: %d %s", r.code, r.body)
	}
	mustControl(t, owner, p.ID, "stop")
	// Re-run: a new session that starts without results.
	if r := owner.do("POST", base+"/sessions", map[string]any{}); r.code != 201 {
		t.Fatalf("new run: %d %s", r.code, r.body)
	}
	mustControl(t, owner, p.ID, "start")
	e.vote(p.Code, 2, "b")

	var cur resultsView
	owner.do("GET", base+"/results", nil).json(t, &cur)
	if cur.count("mc", "a") != 0 || cur.count("mc", "b") != 2 || cur.Run != nil {
		t.Fatalf("current results %+v", cur)
	}
	list := owner.runs(t, "")
	if list.Total != 2 || list.ScopeAll || list.Items[0].Seq != 2 || list.Items[0].Status != "live" || list.Items[0].Responses != 2 || list.Items[0].Participants != 2 {
		t.Fatalf("runs %+v", list)
	}
	r1 := list.Items[1]
	if r1.Seq != 1 || r1.Status != "ended" || r1.Participants != 3 || r1.Responses != 3 || r1.DurationMS < 0 || r1.Access != "owner" || !r1.CanPresent || r1.PresentationTitle != p.Title {
		t.Fatalf("run 1 %+v", r1)
	}
	var old resultsView
	owner.do("GET", base+"/results?run="+r1.ID, nil).json(t, &old)
	if old.count("mc", "a") != 3 || old.count("mc", "b") != 0 || old.Run == nil || old.Run.Seq != 1 || old.Participants != 4 || len(old.Questions) != 1 {
		t.Fatalf("run 1 results %+v", old)
	}
	var two resultsView
	owner.do("GET", base+"/results?run="+list.Items[0].ID, nil).json(t, &two)
	if two.count("mc", "b") != 2 || two.count("mc", "a") != 0 || len(two.Questions) != 0 {
		t.Fatalf("run 2 results %+v", two)
	}
	// The live session was not touched by reading an earlier run.
	owner.do("GET", base+"/results", nil).json(t, &cur)
	if cur.count("mc", "b") != 2 {
		t.Fatalf("live results changed %+v", cur)
	}

	// Exports of one run, in every family of formats.
	for _, f := range []string{"csv", "xlsx", "md", "pdf"} {
		r := owner.do("GET", base+"/results/export/"+f+"?run="+r1.ID, nil)
		if r.code != 200 || !strings.Contains(r.header.Get("Content-Disposition"), "-session-1-") {
			t.Fatalf("export %s: %d %s", f, r.code, r.header.Get("Content-Disposition"))
		}
		if f == "csv" && (strings.Count(string(r.body), "\n") < 2) {
			t.Fatalf("csv %s", r.body)
		}
	}
	if r := owner.do("GET", base+"/results/export/csv?run="+r1.ID+"&spread=1", nil); r.code != 200 {
		t.Fatalf("spread export: %d", r.code)
	}
	ev, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "results.export"})
	found := false
	for _, a := range ev {
		if strings.Contains(a.Detail, r1.ID) {
			found = true
		}
	}
	if !found {
		t.Fatal("export of a run not audited with the run")
	}

	// Bad and foreign runs.
	if r := owner.do("GET", base+"/results?run=../x", nil); r.code != 400 {
		t.Fatalf("bad run: %d", r.code)
	}
	if r := owner.do("GET", base+"/results/export/csv?run="+model.NewID(), nil); r.code != 404 {
		t.Fatalf("unknown run: %d", r.code)
	}
	other := owner.createPres(quizDeck())
	if r := owner.do("GET", "/api/v1/presentations/"+other.ID+"/results?run="+r1.ID, nil); r.code != 404 {
		t.Fatalf("run of another presentation: %d", r.code)
	}
	stranger := e.user("stranger@example.com", auth.RolePresenter)
	if r := stranger.do("GET", base+"/results?run="+r1.ID, nil); r.code != 404 {
		t.Fatalf("stranger: %d", r.code)
	}
	if l := stranger.runs(t, ""); l.Total != 0 || len(l.Items) != 0 {
		t.Fatalf("stranger sees runs %+v", l)
	}
}

func TestRuns_ListFiltersAccessAndPaging(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@example.com", auth.RolePresenter)
	viewer := e.user("viewer@example.com", auth.RolePresenter)
	a := owner.createPres(simpleDeck("Alpha course"))
	b := owner.createPres(simpleDeck("Beta workshop"))
	for i := 0; i < 3; i++ {
		mustControl(t, owner, a.ID, "start")
		mustControl(t, owner, a.ID, "stop")
		if r := owner.do("POST", "/api/v1/presentations/"+a.ID+"/sessions", map[string]any{"label": "Term " + string(rune('A'+i))}); r.code != 201 {
			t.Fatalf("new run: %d %s", r.code, r.body)
		}
	}
	mustControl(t, owner, b.ID, "start")
	mustControl(t, owner, b.ID, "stop")
	all := owner.runs(t, "")
	if all.Total != 5 || all.Page != 1 || all.Limit != defaultRunPage {
		t.Fatalf("all %+v", all)
	}
	// The newest run of a was created but never started.
	for _, it := range all.Items {
		if it.PresentationID == a.ID && it.Seq == 4 && (it.Status != "open" || it.Label != "Term C") {
			t.Fatalf("open run %+v", it)
		}
	}
	if l := owner.runs(t, "?q=beta"); l.Total != 1 || l.Items[0].PresentationID != b.ID {
		t.Fatalf("search %+v", l)
	}
	if l := owner.runs(t, "?q=term+b"); l.Total != 1 || l.Items[0].Label != "Term B" {
		t.Fatalf("label search %+v", l)
	}
	if l := owner.runs(t, "?presentation="+a.ID+"&status=ended"); l.Total != 3 {
		t.Fatalf("filter %+v", l)
	}
	if l := owner.runs(t, "?status=open"); l.Total != 1 {
		t.Fatalf("open %+v", l)
	}
	p1, p2 := owner.runs(t, "?limit=2&sort=oldest"), owner.runs(t, "?limit=2&page=3&sort=oldest")
	if len(p1.Items) != 2 || p1.Items[0].Seq != 1 || len(p2.Items) != 1 || p2.Total != 5 {
		t.Fatalf("paging %+v %+v", p1, p2)
	}
	if l := owner.runs(t, "?page=9"); len(l.Items) != 0 || l.Total != 5 {
		t.Fatalf("past the end %+v", l)
	}
	if l := owner.runs(t, "?sort=title"); l.Items[0].PresentationID != a.ID || l.Items[0].Seq != 4 || l.Items[4].PresentationID != b.ID {
		t.Fatalf("title sort %+v", l.Items)
	}
	if l := owner.runs(t, "?sort=longest&from=2000-01-01&to=2999-12-31"); l.Total != 5 {
		t.Fatalf("dates %+v", l)
	}
	if l := owner.runs(t, "?to=2000-01-01"); l.Total != 0 {
		t.Fatalf("to %+v", l)
	}
	for _, q := range []string{"?sort=x", "?status=x", "?limit=0", "?limit=101", "?page=-1", "?from=yesterday", "?presentation=..", "?page=x"} {
		if r := owner.do("GET", "/api/v1/sessions"+q, nil); r.code != 400 {
			t.Fatalf("%s: %d", q, r.code)
		}
	}
	// Shared with a viewer: they see b's run, not a's.
	if r := owner.do("POST", "/api/v1/presentations/"+b.ID+"/access", map[string]any{"email": "viewer@example.com", "role": "viewer"}); r.code/100 != 2 {
		t.Fatalf("share: %d", r.code)
	}
	if l := viewer.runs(t, ""); l.Total != 1 || l.Items[0].Access != "viewer" || l.Items[0].CanPresent {
		t.Fatalf("viewer %+v", l)
	}
	// Analysts see everything with scope=all, their own otherwise.
	analyst := e.user("analyst@example.com", auth.RoleAnalyst)
	if l := analyst.runs(t, "?scope=all"); l.Total != 5 || !l.ScopeAll {
		t.Fatalf("analyst %+v", l)
	}
	if l := analyst.runs(t, ""); l.Total != 0 {
		t.Fatalf("analyst own %+v", l)
	}
	// scope=all is ignored for presenters.
	if l := viewer.runs(t, "?scope=all"); l.Total != 1 {
		t.Fatalf("viewer scope=all %+v", l)
	}
	if r := e.client().do("GET", "/api/v1/sessions", nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
}

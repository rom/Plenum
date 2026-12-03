package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

const branchYAML = `title: Branching survey
settings:
  pace: audience
slides:
  - id: role
    type: multiple_choice
    title: What is your role?
    options:
      - {id: dev, label: Developer}
      - {id: pm, label: Product}
    branching:
      rules:
        - {option: pm, goto: "@end"}
      otherwise: rate
  - id: skipped
    type: open_text
    title: Never reached by default
  - id: rate
    type: scale
    title: Rate us
    options: [{id: s, label: Overall}]
    branching:
      rules:
        - {min: 4, goto: done}
  - id: why
    type: open_text
    title: Why not higher?
  - id: done
    type: multiple_choice
    title: Again?
    options: [{id: y, label: Yes}]
`

func TestBranching_HTTPEndToEnd(t *testing.T) {
	e := newEnv(t)
	r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(branchYAML), map[string]string{"Content-Type": "application/yaml"})
	if r.code != 201 {
		t.Fatalf("import: %d %s", r.code, r.body)
	}
	var p model.Presentation
	r.json(t, &p)
	if p.Slides[0].Branching == nil || p.Slides[0].Branching.Rules[0].Goto != model.EndSurvey {
		t.Fatalf("branching not imported: %+v", p.Slides[0].Branching)
	}
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)

	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if strings.Join(mine.Path, ",") != "role,rate,why,done" {
		t.Fatalf("path %v", mine.Path)
	}
	if r := a.respond("skipped", model.Answer{Text: "sneaky"}); r.code != 409 || r.errCode() != "not_on_path" {
		t.Fatalf("bypass: %d %s", r.code, r.body)
	}
	var rc live.Receipt
	r = a.respond("rate", model.Answer{Scores: map[string]int{"s": 5}})
	r.json(t, &rc)
	if r.code != 200 || rc.Next != "done" {
		t.Fatalf("rate: %d %s", r.code, r.body)
	}
	if r := a.respond("why", model.Answer{Text: "x"}); r.errCode() != "not_on_path" {
		t.Fatalf("why must be skipped: %s", r.body)
	}
	a.respond("done", model.Answer{Choices: []string{"y"}})
	r = a.respond("role", model.Answer{Choices: []string{"pm"}})
	r.json(t, &rc)
	if rc.Next != model.EndSurvey {
		t.Fatalf("pm ends: %s", r.body)
	}

	// Export: paths per pseudonymous participant.
	csv := string(e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/csv", nil).body)
	if !strings.Contains(csv, "# Paths") || !strings.Contains(csv, "P-") || strings.Contains(csv, a.id) {
		t.Fatalf("paths sheet:\n%s", csv)
	}
	// "pm" ends the survey at once: the path is slide 1 only, and it was answered.
	if !strings.Contains(csv, ",1,1,1,yes") {
		t.Fatalf("path row:\n%s", csv)
	}

	// YAML round trip keeps the rules.
	y := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/document?format=yaml", nil)
	if !strings.Contains(string(y.body), "goto: '@end'") || !strings.Contains(string(y.body), "otherwise: rate") {
		t.Fatalf("yaml:\n%s", y.body)
	}
	if r := e.admin.raw("POST", "/api/v1/presentations/import", bytes.NewReader(y.body), map[string]string{"Content-Type": "application/yaml"}); r.code != 201 {
		t.Fatalf("re-import: %d %s", r.code, r.body)
	}
}

func TestBranching_HTTPValidation(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct{ doc, field string }{
		{strings.Replace(branchYAML, "otherwise: rate", "otherwise: role", 1), "slides[0].branching.otherwise"},
		{strings.Replace(branchYAML, "goto: done", "goto: nowhere", 1), "slides[2].branching.rules[0].goto"},
		{strings.Replace(branchYAML, "{min: 4, goto: done}", "{min: 9, goto: done}", 1), "slides[2].branching.rules[0].min"},
		{strings.Replace(branchYAML, "{option: pm, goto: \"@end\"}", "{option: qa, goto: \"@end\"}", 1), "slides[0].branching.rules[0].option"},
	} {
		r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(c.doc), map[string]string{"Content-Type": "application/yaml"})
		var body struct {
			Error apiError `json:"error"`
		}
		r.json(t, &body)
		if r.code != 400 || body.Error.Field != c.field {
			t.Errorf("want 400 on %s, got %d %s", c.field, r.code, r.body)
		}
	}
	bad := strings.Replace(branchYAML, "goto: done}", "goto: done, nonsense: 1}", 1)
	if r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(bad), map[string]string{"Content-Type": "application/yaml"}); r.code != 400 {
		t.Fatalf("unknown rule field: %d", r.code)
	}
}

func teamQuizDeck(assign string) *model.Presentation {
	p := quizDeck()
	p.Settings.Teams = &model.TeamSettings{Enabled: true, Assign: assign, Teams: []model.Team{
		{ID: "red", Name: "<b>Red</b>"}, {ID: "blue", Name: "Blå laget"}}}
	return p
}

func TestTeams_HTTPEndToEnd(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(teamQuizDeck(""))
	if p.Settings.Teams.Scoring != model.TeamAverage || p.Settings.Teams.Teams[0].Color == "" {
		t.Fatalf("defaults: %+v", p.Settings.Teams)
	}
	e.admin.control(p.ID, live.Control{Action: "start"})
	a, b := e.join(p.Code), e.join(p.Code)
	path := "/api/v1/live/" + p.Code + "/team"
	if r := a.do("POST", path, map[string]string{"team": "red"}); r.code != 200 || !strings.Contains(string(r.body), `"red"`) {
		t.Fatalf("pick: %d %s", r.code, r.body)
	}
	for _, c := range []struct {
		body any
		code int
		err  string
	}{
		{map[string]string{"team": "purple"}, 400, "invalid"},
		{map[string]any{"team": 7}, 400, "bad_request"},
		{`{"team":"red","x":1}`, 400, "bad_request"},
		{`{"team":`, 400, "bad_request"},
	} {
		if r := b.do("POST", path, c.body); r.code != c.code || r.errCode() != c.err {
			t.Errorf("%v: %d %s", c.body, r.code, r.body)
		}
	}
	anon := e.client()
	if r := anon.do("POST", path, map[string]string{"team": "red"}); r.code != 401 {
		t.Fatalf("no token: %d", r.code)
	}
	// The quiz starts: teams lock; b gets balanced into the smaller team.
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 3})
	if r := b.do("POST", path, map[string]string{"team": "red"}); r.code != 409 || r.errCode() != "teams_locked" {
		t.Fatalf("locked: %d %s", r.code, r.body)
	}
	a.respond("qz", model.Answer{Choices: []string{"a"}})
	b.respond("qz", model.Answer{Choices: []string{"b"}})
	var mine live.MyAnswers
	b.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if mine.Team != "blue" {
		t.Fatalf("auto-balanced: %q", mine.Team)
	}
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 4})
	var st live.ParticipantFrame
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if st.Results == nil || len(st.Results.Teams) != 2 || st.Results.Teams[0].ID != "red" || st.Results.Teams[0].Score == 0 || st.Results.Teams[1].Score != 0 {
		t.Fatalf("team leaderboard: %+v", st.Results)
	}

	csv := string(e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/csv", nil).body)
	for _, want := range []string{"# Teams", "# Team members", "Score (average)", "Blå laget", "<b>Red</b>"} {
		if !strings.Contains(csv, want) {
			t.Errorf("csv missing %q", want)
		}
	}
	if strings.Contains(csv, a.id) || strings.Contains(csv, b.id) {
		t.Fatal("raw participant ids in export")
	}

	// Disabled team play.
	p2 := e.admin.createPres(quizDeck())
	e.admin.control(p2.ID, live.Control{Action: "start"})
	c := e.join(p2.Code)
	if r := c.do("POST", "/api/v1/live/"+p2.Code+"/team", map[string]string{"team": "red"}); r.code != 409 || r.errCode() != "teams_disabled" {
		t.Fatalf("disabled: %d %s", r.code, r.body)
	}
	if r := e.admin.do("GET", "/api/v1/presentations/"+p2.ID+"/results/export/csv", nil); strings.Contains(string(r.body), "# Teams") {
		t.Fatal("team sheets without team play")
	}
}

func TestTeams_HTTPValidation(t *testing.T) {
	e := newEnv(t)
	p := teamQuizDeck("random")
	if r := e.admin.do("POST", "/api/v1/presentations/import", p); r.code != 400 || !strings.Contains(string(r.body), "settings.teams.assign") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	p = teamQuizDeck("")
	p.Settings.Teams.Teams = p.Settings.Teams.Teams[:1]
	if r := e.admin.do("POST", "/api/v1/presentations/import", p); r.code != 400 {
		t.Fatalf("one team: %d", r.code)
	}
	// Auto mode: picking is refused.
	ap := e.admin.createPres(teamQuizDeck(model.TeamsAutoFill))
	e.admin.control(ap.ID, live.Control{Action: "start"})
	x := e.join(ap.Code)
	if r := x.do("POST", "/api/v1/live/"+ap.Code+"/team", map[string]string{"team": "blue"}); r.code != 409 || r.errCode() != "teams_locked" {
		t.Fatalf("auto: %d %s", r.code, r.body)
	}
}

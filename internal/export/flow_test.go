package export

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func flowDeck() *model.Presentation {
	p := &model.Presentation{ID: "p1", Title: "S", Settings: model.Settings{Pace: "audience", Teams: &model.TeamSettings{
		Enabled: true, Scoring: model.TeamAverage, Teams: []model.Team{{ID: "r", Name: "Red"}, {ID: "b", Name: "Blue"}}}},
		Slides: []model.Slide{
			{ID: "q1", Type: model.MultipleChoice, Title: "Q1", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "x", Label: "X"}},
				Branching: &model.Branching{Rules: []model.BranchRule{{Option: "x", Goto: model.EndSurvey}}}},
			{ID: "wc", Type: model.WordCloud, Title: "Words"},
			{ID: "qz", Type: model.Quiz, Title: "Quiz", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Correct: []string{"a"}},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestPathSheet_LogicAndPseudonyms(t *testing.T) {
	p := flowDeck()
	res := &store.Results{
		Responses: []store.Response{
			{SlideID: "q1", ParticipantID: "alice", Answer: model.Answer{Choices: []string{"x"}}},
			{SlideID: "q1", ParticipantID: "bob", Answer: model.Answer{Choices: []string{"a"}}},
			{SlideID: "q1", ParticipantID: "old", Round: 0, Answer: model.Answer{Choices: []string{"a"}}},
		},
		Entries: []store.Entry{{SlideID: "wc", ParticipantID: "carol", Body: "hi"}, {SlideID: "wc", ParticipantID: "bob", Body: "yo"}},
	}
	rounds := map[string]int{}
	sh, ok := PathSheet(p, res, rounds)
	if !ok || len(sh.Rows) != 5 {
		t.Fatalf("%v %v", ok, sh.Rows)
	}
	all := ""
	for _, r := range sh.Rows {
		all += strings.Join(r, ",") + "\n"
	}
	for _, want := range []string{pseudonym("p1", "alice") + ",1,1,1,yes", pseudonym("p1", "bob") + ",1 → 2,2,2,yes", pseudonym("p1", "carol") + ",1 → 2,2,1,yes"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "alice") || strings.Contains(all, "bob,") {
		t.Fatal("raw ids exported")
	}
	// Round filter: an answer from an older round does not count.
	rounds["q1"] = 1
	sh, _ = PathSheet(p, &store.Results{Responses: res.Responses[:1]}, rounds)
	if len(sh.Rows) != 1 {
		t.Fatalf("old round exported: %v", sh.Rows)
	}
	p.Settings.Pace = "presenter"
	if _, ok := PathSheet(p, res, rounds); ok {
		t.Fatal("presenter pace has no paths")
	}
	if sh, ok := PathSheet(flowDeck(), nil, nil); !ok || len(sh.Rows) != 1 {
		t.Fatal("nil results")
	}
}

func TestTeamSheets_Logic(t *testing.T) {
	p := flowDeck()
	res := &store.Results{Responses: []store.Response{
		{SlideID: "qz", ParticipantID: "alice", Score: 900},
		{SlideID: "qz", ParticipantID: "bob", Score: 0},
		{SlideID: "q1", ParticipantID: "bob", Score: 50}, // not a quiz
	}}
	members := map[string]string{"alice": "r", "bob": "r", "ghost": "deleted"}
	standings := []live.TeamEntry{{Rank: 1, ID: "r", Name: "Red", Score: 450, Total: 900, Members: 2}, {Rank: 2, ID: "b", Name: "Blue"}}
	sheets := TeamSheets(p, res, map[string]int{}, members, standings)
	if len(sheets) != 2 {
		t.Fatal(len(sheets))
	}
	if got := strings.Join(sheets[0].Rows[1], ","); got != "1,Red,2,900,450,450" {
		t.Fatalf("totals %q", got)
	}
	if got := strings.Join(sheets[0].Rows[2], ","); got != "2,Blue,0,0,,0" {
		t.Fatalf("empty team %q", got)
	}
	if len(sheets[1].Rows) != 3 || sheets[1].Rows[1][1] != "Red" || sheets[1].Rows[1][2] == "50" {
		t.Fatalf("members %v", sheets[1].Rows)
	}
	for _, r := range sheets[1].Rows {
		if r[0] == "alice" || r[0] == "bob" {
			t.Fatal("raw ids exported")
		}
	}
	p.Settings.Teams.Enabled = false
	if TeamSheets(p, nil, nil, members, standings) != nil {
		t.Fatal("team play off")
	}
	p.Settings.Teams.Enabled = true
	if s := TeamSheets(p, nil, nil, nil, nil); len(s) != 2 || len(s[1].Rows) != 1 {
		t.Fatal("no members")
	}
}

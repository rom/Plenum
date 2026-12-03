package live

import (
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

func TestGradebook(t *testing.T) {
	_, s, ck, _ := started(t, questionDeck())
	pids := join(t, s, 3)
	// Speed does not change grades: half the time gone still gives full
	// credit.
	answerQuiz(t, s, ck, "tf", pids[:2], []model.Answer{{Choices: []string{model.TrueID}}, {Choices: []string{model.FalseID}}}, 5*time.Second)
	goTo(t, s, "gr")
	respondOK(t, s, pids[0], "gr", model.Answer{Text: "Light to sugar"})
	respondOK(t, s, pids[1], "gr", model.Answer{Text: "Plants eat sunlight"})
	g := s.Gradebook()
	// Seven quiz questions of 1000 points each.
	if g.Questions != 7 || g.Max != 7000 {
		t.Fatalf("questions %d max %v", g.Questions, g.Max)
	}
	if e := g.Entries[pids[0]]; e.Score != 2000 || e.Answered != 2 || e.PendingManual != 0 {
		t.Fatalf("p0 %+v", e)
	}
	if e := g.Entries[pids[1]]; e.Score != 0 || e.PendingManual != 1 {
		t.Fatalf("p1 %+v", e)
	}
	if _, ok := g.Entries[pids[2]]; ok {
		t.Fatal("no answers: no entry")
	}
	var key string
	for _, it := range s.Snapshot().Results.Quiz.Grading {
		if it.Text == "Plants eat sunlight" {
			key = it.Key
		}
	}
	if err := s.Control(Control{Action: "grade", Target: key, Status: model.GradePartial, Points: 250}); err != nil {
		t.Fatal(err)
	}
	if e := s.Gradebook().Entries[pids[1]]; e.Score != 250 || e.PendingManual != 0 {
		t.Fatalf("graded %+v", e)
	}
}

func TestNicknames(t *testing.T) {
	_, s, _, _ := started(t, questionDeck())
	pids := join(t, s, 2)
	s.SetNickname(pids[0], "Ada")
	n := s.Nicknames()
	if len(n) != 2 || n[pids[0]] != "Ada" || n[pids[1]] == "" {
		t.Fatalf("nicknames = %v", n)
	}
}

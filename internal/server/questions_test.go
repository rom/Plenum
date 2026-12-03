package server

import (
	"context"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// TestGrading_API grades a free-text quiz answer over HTTP: only the
// presenter can, the grade is audited without the comment, participants
// cannot set a grade themselves and see theirs only after the reveal.
func TestGrading_API(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(&model.Presentation{Title: "Graded", Slides: []model.Slide{
		{ID: "gr", Type: model.Quiz, QuizKind: model.QuizGraded, Title: "Explain", Points: 1000},
		{ID: "lb", Type: model.Leaderboard, Title: "Top"},
	}})
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	if r := a.respond("gr", model.Answer{Text: "Light becomes sugar", Grade: &model.Grade{Status: model.GradeCorrect, Points: 1000}}); r.code != 200 {
		t.Fatalf("respond: %d %s", r.code, r.body)
	}
	var snap live.PresenterFrame
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	q := snap.Results.Quiz
	if q == nil || q.Pending != 1 || len(q.Grading) != 1 || q.Grading[0].Grade != nil {
		t.Fatalf("a self-assigned grade must be ignored: %+v", q)
	}
	key := q.Grading[0].Key
	if strings.Contains(key, a.id) {
		t.Fatal("the grading key exposes the participant id")
	}

	// Participants cannot grade: the control endpoint needs an operator.
	if r := a.do("POST", "/api/v1/presentations/"+p.ID+"/live", live.Control{Action: "grade", Target: key, Status: model.GradeCorrect}); r.code == 200 {
		t.Fatal("a participant graded an answer")
	}
	if r := e.admin.control(p.ID, live.Control{Action: "grade", Target: key, Status: model.GradePartial, Points: 10000}); r.code != 400 {
		t.Fatalf("points above the slide's points: %d", r.code)
	}
	// Over-long comments are cut to 500 characters.
	if r := e.admin.control(p.ID, live.Control{Action: "grade", Target: key, Status: model.GradeIncorrect, Comment: strings.Repeat("x", 900)}); r.code != 200 {
		t.Fatalf("long comment: %d", r.code)
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if g := snap.Results.Quiz.Grading[0].Grade; g == nil || len([]rune(g.Comment)) > model.MaxGradeComment || g.Points != 0 {
		t.Fatalf("long comment grade %+v", g)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "grade", Target: "nope", Status: model.GradeCorrect}); r.code != 404 {
		t.Fatalf("unknown key: %d", r.code)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "grade", Target: key, Status: model.GradePartial, Points: 600, Comment: "Secret feedback"}); r.code != 200 {
		t.Fatalf("grade: %d %s", r.code, r.body)
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "live.grade"})
	if len(evs) != 2 || strings.Contains(evs[0].Detail+evs[1].Detail, "Secret") || !strings.Contains(evs[0].Detail+evs[1].Detail, "600") {
		t.Fatalf("grade audit %+v", evs)
	}

	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if mine.Answers["gr"].Grade != nil || mine.Quiz != nil {
		t.Fatalf("grade visible before the reveal: %+v", mine)
	}
	e.admin.control(p.ID, live.Control{Action: "reveal"})
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if g := mine.Answers["gr"].Grade; g == nil || g.Comment != "Secret feedback" || mine.Quiz["gr"].Score != 600 || !mine.Quiz["gr"].Partial {
		t.Fatalf("grade after the reveal: %+v", mine)
	}
	if mine.Score != 600 {
		t.Fatalf("score %d", mine.Score)
	}
}

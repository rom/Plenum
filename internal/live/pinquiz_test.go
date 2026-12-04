package live

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

// pinQuizDeck is a pin quiz with two correct areas, played in teams, and
// a leaderboard.
func pinQuizDeck(partial bool) *model.Presentation {
	p := &model.Presentation{ID: "pinq", Title: "Map quiz", Code: "777777", Settings: model.Settings{ResultsOnPhones: true,
		Teams: &model.TeamSettings{Enabled: true, Assign: model.TeamsAutoFill, Teams: []model.Team{{ID: "red", Name: "Red"}, {ID: "blue", Name: "Blue"}}}},
		Slides: []model.Slide{
			{ID: "pq", Type: model.Quiz, QuizKind: model.QuizPin, Title: "Where is Stockholm?", Image: "/media/abcdefgh", ImageAlt: "A map of Scandinavia",
				TimeLimit: 10, PartialCredit: partial, Explanation: "On the east coast.",
				Areas: []model.Area{{Shape: model.AreaCircle, X: 0.6, Y: 0.6, W: 0.1, H: 0.1}, {Shape: model.AreaRect, X: 0.2, Y: 0.2, W: 0.2, H: 0.2}}},
			{ID: "lb", Type: model.Leaderboard, Title: "LB"},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func pinAnswer(x, y float64) model.Answer { return model.Answer{Pins: []model.Point{{X: x, Y: y}}} }

func TestPinQuiz_FullRound(t *testing.T) {
	_, s, ck, _ := started(t, pinQuizDeck(false))
	pids := join(t, s, 4)
	goTo(t, s, "pq")

	// Before the reveal nobody but the presenter sees the areas or pins.
	leaks := func(what string, v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		for _, l := range []string{`"areas"`, `"area_hits"`, `"pins"`, "east coast"} {
			if strings.Contains(string(b), l) {
				t.Fatalf("%s leaks %s before the reveal: %s", what, l, b)
			}
		}
	}
	pf := s.ParticipantSnapshot()
	if pf.Slide.ImageAlt != "A map of Scandinavia" || pf.Slide.Image == "" || pf.Slide.QuizKind != model.QuizPin {
		t.Fatalf("participant slide %+v", pf.Slide)
	}
	leaks("phones", pf)

	ck.add(5 * time.Second)                               // half the time gone: 75 % of the points
	respondOK(t, s, pids[0], "pq", pinAnswer(0.6, 0.6))   // circle
	respondOK(t, s, pids[1], "pq", pinAnswer(0.29, 0.11)) // rectangle corner
	respondOK(t, s, pids[2], "pq", pinAnswer(0.9, 0.9))   // outside
	if _, err := s.Respond(pids[3], "pq", model.Answer{Pins: []model.Point{{X: 0.6, Y: 0.6}, {X: 0.2, Y: 0.2}}}); !model.IsValidation(err) {
		t.Fatalf("two pins: %v", err)
	}
	if _, err := s.Respond(pids[3], "pq", pinAnswer(1.2, 0.5)); !model.IsValidation(err) {
		t.Fatalf("pin outside the image: %v", err)
	}
	if _, err := s.Respond(pids[0], "pq", pinAnswer(0.2, 0.2)); !errors.Is(err, ErrAlreadyAnswered) {
		t.Fatalf("second pin: %v", err)
	}
	if scoreOf(s, pids[0]) != 750 || scoreOf(s, pids[1]) != 750 || scoreOf(s, pids[2]) != 0 {
		t.Fatalf("scores %d %d %d", scoreOf(s, pids[0]), scoreOf(s, pids[1]), scoreOf(s, pids[2]))
	}
	leaks("phones", s.ParticipantSnapshot())
	leaks("big screen", s.ScreenSnapshot())
	if m, _ := s.Mine(pids[0]); m.Quiz != nil {
		t.Fatalf("verdict before the reveal: %+v", m.Quiz)
	}

	// The presenter sees the pins and their verdicts all along.
	q := s.Snapshot().Results.Quiz
	if q == nil || len(q.Pins) != 3 || q.Pins[0].Hit != HitCorrect || q.Pins[2].Hit != HitWrong || len(q.AreaHits) != 2 || q.AreaHits[0] != 1 || q.AreaHits[1] != 1 || *q.Correct != 2 {
		t.Fatalf("presenter results %+v", q)
	}

	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	pf = s.ParticipantSnapshot()
	if len(pf.Slide.Areas) != 2 || pf.Slide.Explanation == "" || pf.Results.Quiz == nil || len(pf.Results.Quiz.Pins) != 3 || *pf.Results.Quiz.Correct != 2 {
		t.Fatalf("after the reveal %+v %+v", pf.Slide, pf.Results)
	}
	if sc := s.ScreenSnapshot(); len(sc.Slide.Areas) != 2 || len(sc.Results.Quiz.AreaHits) != 2 {
		t.Fatalf("big screen after the reveal %+v", sc.Results)
	}
	if m, _ := s.Mine(pids[1]); !m.Quiz["pq"].Correct || m.Quiz["pq"].Score != 750 {
		t.Fatalf("verdict %+v", m.Quiz)
	}
	if m, _ := s.Mine(pids[2]); m.Quiz["pq"].Correct || m.Quiz["pq"].Partial {
		t.Fatalf("wrong verdict %+v", m.Quiz)
	}

	// The leaderboard and the team standings count pin quiz points.
	goTo(t, s, "lb")
	r := s.ParticipantSnapshot().Results
	if len(r.Leaderboard) != 3 || r.Leaderboard[0].Score != 750 || len(r.Teams) != 2 {
		t.Fatalf("leaderboard %+v teams %+v", r.Leaderboard, r.Teams)
	}
	total := 0
	for _, tm := range r.Teams {
		total += tm.Total
	}
	if total != 1500 {
		t.Fatalf("team totals %+v", r.Teams)
	}
}

func TestPinQuiz_PartialCredit(t *testing.T) {
	_, s, _, _ := started(t, pinQuizDeck(true))
	pids := join(t, s, 2)
	goTo(t, s, "pq")
	// 0.1 below the circle's edge: 60 % of the points.
	respondOK(t, s, pids[0], "pq", pinAnswer(0.6, 0.75))
	respondOK(t, s, pids[1], "pq", pinAnswer(1, 1))
	if got := scoreOf(s, pids[0]); got != 600 {
		t.Fatalf("partial score %d", got)
	}
	q := s.Snapshot().Results.Quiz
	if q.Pins[0].Hit != HitPartial || q.Pins[1].Hit != HitWrong || *q.Partial != 1 || *q.Correct != 0 {
		t.Fatalf("partial results %+v", q)
	}
}

func TestPinQuiz_Simulated(t *testing.T) {
	p := pinQuizDeck(false)
	sl := &p.Slides[0]
	sm := &Simulator{ability: []float64{0.5, 0.5}}
	r := rand.New(rand.NewPCG(1, 2))
	prof := newProfile(sl, r)
	right, n := 0, 0
	for i := 0; i < 40; i++ {
		a, ok := sm.genQuiz(sl, r, i%2, &prof, "seed")
		if !ok || len(a.Pins) != 1 {
			t.Fatalf("simulated answer %+v", a)
		}
		if _, err := model.NormalizeAnswer(sl, a); err != nil {
			t.Fatalf("simulated answer invalid: %v", err)
		}
		n++
		if model.QuizCorrect(sl, a) {
			right++
		}
	}
	if right == 0 || right == n {
		t.Fatalf("simulated pins all right or all wrong: %d of %d", right, n)
	}
}

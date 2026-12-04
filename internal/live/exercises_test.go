package live

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// exerciseDeck has one slide of every exercise type.
func exerciseDeck() *model.Presentation {
	items := func(n int) []model.Option {
		out := make([]model.Option, n)
		for i := range out {
			out[i] = opt(string(rune('a'+i)), strings.ToUpper(string(rune('a'+i))))
		}
		return out
	}
	p := &model.Presentation{ID: "pres9", Title: "Exercises", Code: "999999", Settings: model.Settings{ResultsOnPhones: true},
		Slides: []model.Slide{
			{ID: "qn", Type: model.QuadrantNotes, Title: "SWOT", Preset: "swot", MaxEntries: 2},
			{ID: "pr", Type: model.Prediction, Title: "Which wins?", Options: items(3), Correct: []string{"b"}, Explanation: "B is fastest"},
			{ID: "pn", Type: model.Prediction, Title: "How many?", Format: model.FormatNumber, MaxValue: 100, CorrectValue: f64(40), Tolerance: f64(5)},
			{ID: "ba", Type: model.BeforeAfter, Title: "Confidence", Format: model.FormatConfidence},
			{ID: "bc", Type: model.BeforeAfter, Title: "Which is right?", Options: items(3), Correct: []string{"a"}},
			{ID: "bw", Type: model.BestWorst, Title: "Priorities", Options: items(6), SetSize: 3, Rounds: 4},
			{ID: "pw", Type: model.Pairwise, Title: "Prefer", Options: items(4), Rounds: 6},
			{ID: "qc", Type: model.Quiz, Title: "Capital?", Options: items(2), Correct: []string{"a"}, Confidence: true, TimeLimit: 30},
			{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: items(2), Confidence: true},
			{ID: "mx", Type: model.Matrix, Title: "Place", Options: items(2), Preset: "effort_impact"},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestExercises_QuadrantNotes(t *testing.T) {
	_, s, ck, _ := started(t, exerciseDeck())
	pids := join(t, s, 2)
	respondOK(t, s, pids[0], "qn", model.Answer{Area: "a1", Text: "Strong team"})
	ck.add(1)
	respondOK(t, s, pids[0], "qn", model.Answer{Area: "a4", Text: "Budget cuts"})
	if _, err := s.Respond(pids[0], "qn", model.Answer{Area: "a2", Text: "third"}); !errors.Is(err, ErrLimit) {
		t.Fatalf("limit: %v", err)
	}
	if _, err := s.Respond(pids[1], "qn", model.Answer{Area: "zz", Text: "x"}); !model.IsValidation(err) {
		t.Fatalf("bad area: %v", err)
	}
	r := s.Snapshot().Results
	if r.Respondents != 1 || len(r.Entries) != 2 || r.Entries[0].Area != "a4" || r.Areas[0].Count != 1 || r.Areas[3].Count != 1 || r.Areas[0].Label != "Strengths" {
		t.Fatalf("notes %+v %+v", r.Entries, r.Areas)
	}

	// With text moderation notes wait for approval and stay off public views.
	s.mu.Lock()
	s.pres.Settings.TextModeration = true
	s.mu.Unlock()
	rc, err := s.Respond(pids[1], "qn", model.Answer{Area: "a2", Text: "Slow releases"})
	if err != nil || !rc.Pending || rc.Remaining != 1 {
		t.Fatalf("pending: %v %+v", err, rc)
	}
	pub := s.ParticipantSnapshot()
	if pub.Results == nil || len(pub.Results.Entries) != 2 || pub.Results.Areas[1].Count != 0 {
		t.Fatalf("public %+v", pub.Results)
	}
	if pres := s.Snapshot().Results; len(pres.Entries) != 3 || pres.Entries[0].Status != store.StatusPending {
		t.Fatalf("presenter %+v", pres.Entries)
	}
	if pub.Slide.Categories[2].Label != "Opportunities" || pub.Slide.MaxEntries != 2 {
		t.Fatalf("public slide %+v", pub.Slide)
	}
}

func TestExercises_Prediction(t *testing.T) {
	_, s, _, st := started(t, exerciseDeck())
	pids := join(t, s, 3)
	goTo(t, s, "pr")
	for i, c := range []string{"a", "b", "b"} {
		respondOK(t, s, pids[i], "pr", model.Answer{Choices: []string{c}})
	}
	if _, err := s.Respond(pids[0], "pr", model.Answer{Text: "too early"}); !model.IsValidation(err) {
		t.Fatalf("reflection before reveal: %v", err)
	}
	pub := s.ParticipantSnapshot()
	if pub.Slide.Phase != model.PhasePredict || pub.Slide.Correct != nil || pub.Slide.Explanation != "" {
		t.Fatalf("hidden before reveal: %+v", pub.Slide)
	}
	r := s.Snapshot().Results.Prediction
	if r.Count != 3 || r.Right != nil || r.Options[1].Count != 2 || r.Options[1].Correct {
		t.Fatalf("before reveal %+v", r)
	}
	ctl(t, s, "reveal")
	if _, err := s.Respond(pids[0], "pr", model.Answer{Choices: []string{"c"}}); !errors.Is(err, ErrLocked) {
		t.Fatalf("prediction after reveal: %v", err)
	}
	respondOK(t, s, pids[0], "pr", model.Answer{Text: "I guessed A because it looked bigger"})
	if _, err := s.Respond(pids[0], "pr", model.Answer{Text: "again"}); !errors.Is(err, ErrLimit) {
		t.Fatalf("one reflection: %v", err)
	}
	pub = s.ParticipantSnapshot()
	if pub.Slide.Phase != model.PhaseReflect || len(pub.Slide.Correct) != 1 || pub.Slide.Explanation != "B is fastest" || !pub.ResultsVisible {
		t.Fatalf("after reveal: %+v", pub.Slide)
	}
	full := s.Snapshot()
	r = full.Results.Prediction
	if *r.Right != 2 || !r.Options[1].Correct || r.Reflections != 1 || full.Results.Respondents != 3 || full.Phase != model.PhaseReflect {
		t.Fatalf("after reveal %+v", r)
	}
	if len(full.Results.Entries) != 1 {
		t.Fatalf("reflections %+v", full.Results.Entries)
	}
	// The phase survives navigation and is cleared by a reset.
	goTo(t, s, "qn")
	goTo(t, s, "pr")
	if s.Snapshot().Phase != model.PhaseReflect {
		t.Fatal("phase lost")
	}
	if err := s.Control(Control{Action: "phase", Status: model.PhasePredict}); err != nil || s.Snapshot().Phase != model.PhasePredict {
		t.Fatalf("back to predict: %v", err)
	}
	ctl(t, s, "reveal")
	ctl(t, s, "reset")
	if s.Snapshot().Phase != model.PhasePredict {
		t.Fatal("reset keeps phase")
	}
	_ = st
}

func TestExercises_PredictionNumber(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	pids := join(t, s, 3)
	goTo(t, s, "pn")
	for i, v := range []float64{38, 45, 90} {
		respondOK(t, s, pids[i], "pn", model.Answer{Number: f64(v)})
	}
	if r := s.ParticipantSnapshot(); r.Slide.CorrectValue != nil || r.Slide.Tolerance != nil {
		t.Fatal("target leaked")
	}
	if err := s.Control(Control{Action: "phase", Status: model.PhaseReflect}); err != nil {
		t.Fatal(err)
	}
	p := s.Snapshot().Results.Prediction
	if p.Number == nil || *p.Number.Correct != 40 || *p.Right != 2 || p.Count != 3 {
		t.Fatalf("number %+v %+v", p, p.Number)
	}
}

func TestExercises_BeforeAfter(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	pids := join(t, s, 6)
	goTo(t, s, "ba")
	for i, v := range []float64{1, 2, 2, 3, 3, 4} {
		respondOK(t, s, pids[i], "ba", model.Answer{Number: f64(v)})
	}
	respondOK(t, s, pids[0], "ba", model.Answer{Number: f64(2)}) // change of mind before
	if err := s.Control(Control{Action: "phase", Status: "reflect"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("wrong phase: %v", err)
	}
	if err := s.Control(Control{Action: "phase", Status: model.PhaseAfter}); err != nil {
		t.Fatal(err)
	}
	// Only four answer after: fewer than the minimum group of five.
	for i, v := range []float64{4, 4, 3, 5} {
		respondOK(t, s, pids[i], "ba", model.Answer{Number: f64(v)})
	}
	sh := s.Snapshot().Results.Shift
	if sh.Paired != 4 || !sh.Suppressed || sh.Up != nil || sh.Transitions != nil || sh.MinGroup != 5 || sh.Before.Count != 6 || sh.After.Count != 4 {
		t.Fatalf("suppressed %+v", sh)
	}
	if *sh.Before.Mean != 2.7 || *sh.After.Mean != 4 {
		t.Fatalf("means %+v %+v", sh.Before, sh.After)
	}
	respondOK(t, s, pids[4], "ba", model.Answer{Number: f64(3)})
	sh = s.Snapshot().Results.Shift
	if sh.Paired != 5 || sh.Suppressed || *sh.Up != 4 || *sh.Same != 1 || *sh.Down != 0 || *sh.Changed != 4 || *sh.MeanShift != 1.4 {
		t.Fatalf("shift %+v", sh)
	}
	// Transitions 2 → 4 (twice) and 3 → 3 (once) are below five: hidden.
	if sh.Transitions[1][3] != -1 || sh.Transitions[2][2] != -1 || sh.Transitions[0][0] != 0 {
		t.Fatalf("transitions %+v", sh.Transitions)
	}
	mine, _ := s.Mine(pids[0])
	if a := mine.Answers["ba"]; a.Before == nil || *a.Before.Number != 2 || *a.After.Number != 4 {
		t.Fatalf("mine %+v", a)
	}
	if s.ParticipantSnapshot().Slide.Phase != model.PhaseAfter {
		t.Fatal("phase not public")
	}
	// A presentation can raise the minimum group.
	s.mu.Lock()
	s.pres.Settings.BreakdownMinGroup = 10
	s.mu.Unlock()
	if sh := s.Snapshot().Results.Shift; !sh.Suppressed || sh.MinGroup != 10 {
		t.Fatalf("raised minimum %+v", sh)
	}
}

func TestExercises_BeforeAfterChoice(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	s.m.cfg.MinGroup = 2
	pids := join(t, s, 3)
	goTo(t, s, "bc")
	for i, c := range []string{"b", "c", "a"} {
		respondOK(t, s, pids[i], "bc", model.Answer{Choices: []string{c}})
	}
	if err := s.Control(Control{Action: "phase", Target: "bc", Status: model.PhaseAfter}); err != nil {
		t.Fatal(err)
	}
	for i, c := range []string{"a", "b", "b"} {
		respondOK(t, s, pids[i], "bc", model.Answer{Choices: []string{c}})
	}
	sh := s.Snapshot().Results.Shift
	if *sh.Before.Correct != 1 || *sh.After.Correct != 1 || *sh.Up != 1 || *sh.Down != 1 || *sh.Same != 1 || *sh.Changed != 3 || sh.MeanShift != nil {
		t.Fatalf("choice shift %+v", sh)
	}
	if err := s.Control(Control{Action: "phase", Status: model.PhaseBefore}); err != nil || s.Snapshot().Phase != model.PhaseBefore {
		t.Fatalf("back: %v", err)
	}
}

func TestExercises_BestWorst(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	pids := join(t, s, 2)
	goTo(t, s, "bw")
	sl, _ := s.pres.SlideByID("bw")
	for _, pid := range pids {
		var picks []model.BestWorstPick
		for _, set := range model.BestWorstSets(sl, pid) {
			best, worst := set[0], set[1]
			for _, id := range set {
				if id == "a" {
					best = "a"
				}
			}
			if best == worst {
				worst = set[2]
			}
			picks = append(picks, model.BestWorstPick{Best: best, Worst: worst})
		}
		respondOK(t, s, pid, "bw", model.Answer{Picks: picks})
	}
	// Someone else's sets do not fit.
	other := model.BestWorstSets(sl, "nobody")
	var bad []model.BestWorstPick
	for _, set := range other {
		bad = append(bad, model.BestWorstPick{Best: set[0], Worst: set[1]})
	}
	if err := model.CheckSchedule(sl, pids[0], model.Answer{Picks: bad}); err == nil {
		t.Skip("schedules happen to coincide")
	}
	if _, err := s.Respond(pids[0], "bw", model.Answer{Picks: bad}); !model.IsValidation(err) {
		t.Fatalf("foreign sets: %v", err)
	}
	r := s.Snapshot().Results.BestWorst
	if len(r) != 6 || r[0].ID != "a" || r[0].Score != 1 || r[0].Shown != r[0].Best {
		t.Fatalf("best-worst %+v", r)
	}
	shown := 0
	for _, x := range r {
		shown += x.Shown
	}
	if shown != 2*4*3 {
		t.Fatalf("shown %d", shown)
	}
}

func TestExercises_Pairwise(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	pids := join(t, s, 3)
	goTo(t, s, "pw")
	sl, _ := s.pres.SlideByID("pw")
	rank := map[string]int{"c": 0, "a": 1, "d": 2, "b": 3}
	for _, pid := range pids {
		var pairs []model.PairPick
		for _, p := range model.PairwiseSchedule(sl, pid) {
			w := p[0]
			if rank[p[1]] < rank[p[0]] {
				w = p[1]
			}
			pairs = append(pairs, model.PairPick{A: p[0], B: p[1], Winner: w})
		}
		respondOK(t, s, pid, "pw", model.Answer{Pairs: pairs})
	}
	r := s.Snapshot().Results.Pairwise
	order := ""
	total := 0.0
	for _, x := range r {
		order += x.ID
		total += x.Strength
	}
	if order != "cadb" || r[0].WinRate != 100 || r[3].WinRate != 0 || r[0].Comparisons != 9 || math.Abs(total-100) > 0.5 {
		t.Fatalf("pairwise %+v", r)
	}
	if _, err := s.Respond(pids[0], "pw", model.Answer{Pairs: []model.PairPick{{A: "a", B: "b", Winner: "a"}}}); !model.IsValidation(err) {
		t.Fatalf("short: %v", err)
	}
}

func TestExercises_BradleyTerry(t *testing.T) {
	p := bradleyTerry([][]int{{0, 3, 3}, {1, 0, 2}, {0, 1, 0}})
	if !(p[0] > p[1] && p[1] > p[2]) {
		t.Fatalf("strengths %v", p)
	}
	if p := bradleyTerry([][]int{{0, 0}, {0, 0}}); p[0] != 1 || p[1] != 1 {
		t.Fatalf("no data %v", p)
	}
}

func TestExercises_Confidence(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	pids := join(t, s, 4)
	goTo(t, s, "qc")
	for i, a := range []model.Answer{
		{Choices: []string{"a"}, Confidence: 4}, {Choices: []string{"b"}, Confidence: 4},
		{Choices: []string{"b"}, Confidence: 1}, {Choices: []string{"a"}},
	} {
		respondOK(t, s, pids[i], "qc", a)
	}
	if _, err := s.Respond(pids[0], "qc", model.Answer{Choices: []string{"a"}, Confidence: 9}); err == nil {
		t.Fatal("bad confidence accepted")
	}
	if pub := s.ParticipantSnapshot(); pub.Results != nil && pub.Results.Confidence != nil && pub.Results.Confidence.Grid != nil {
		t.Fatal("grid before reveal")
	}
	c := s.Snapshot().Results.Confidence
	if c.Rated != 3 || c.Grid == nil || c.Grid.ConfidentRight != 1 || c.Grid.ConfidentWrong != 1 || c.Grid.UnsureWrong != 1 || c.Levels[3] != 2 {
		t.Fatalf("presenter confidence %+v %+v", c, c.Grid)
	}
	if c.Options[1].Mean != 2.5 || c.Options[1].Count != 2 {
		t.Fatalf("per option %+v", c.Options)
	}
	ctl(t, s, "reveal")
	if pub := s.ParticipantSnapshot(); pub.Results.Confidence.Grid == nil || !pub.Slide.Confidence {
		t.Fatal("grid after reveal")
	}
	goTo(t, s, "mc")
	respondOK(t, s, pids[0], "mc", model.Answer{Choices: []string{"b"}, Confidence: 3})
	if c := s.Snapshot().Results.Confidence; c.Grid != nil || c.Options[1].Mean != 3 {
		t.Fatalf("poll confidence %+v", c)
	}
}

func TestExercises_PositioningPlane(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	pids := join(t, s, 2)
	goTo(t, s, "mx")
	respondOK(t, s, pids[0], "mx", model.Answer{Positions: map[string]model.Point{"a": {X: 2, Y: 8}, "b": {X: 9, Y: 1}}})
	respondOK(t, s, pids[1], "mx", model.Answer{Positions: map[string]model.Point{"a": {X: 6, Y: 6}}})
	r := s.Snapshot().Results
	if len(r.Plane.Dots) != 3 || r.Plane.Quadrants[0] != 1 || r.Plane.Quadrants[1] != 1 || r.Plane.Quadrants[3] != 1 {
		t.Fatalf("plane %+v", r.Plane)
	}
	if r.Matrix[0].XQ1 != 3 || r.Matrix[0].XQ3 != 5 {
		t.Fatalf("quartiles %+v", r.Matrix[0])
	}
	if pub := s.ParticipantSnapshot(); pub.Slide.XLabel != "Effort" || pub.Slide.XMaxLabel != "High" || pub.Slide.Preset != "effort_impact" {
		t.Fatalf("public %+v", pub.Slide)
	}
	sl, _ := s.pres.SlideByID("mx")
	many := make([]*store.Response, 0, MaxPlaneDots)
	for i := 0; i < MaxPlaneDots; i++ {
		many = append(many, &store.Response{Answer: model.Answer{Positions: map[string]model.Point{"a": {X: 1, Y: 1}, "b": {X: 1, Y: 1}}}})
	}
	if p := tallyPlane(sl, many); len(p.Dots) != MaxPlaneDots || p.More != MaxPlaneDots {
		t.Fatalf("bounded %d %d", len(p.Dots), p.More)
	}
	if quartile(nil, 0.5) != 0 {
		t.Fatal("empty quartile")
	}
}

func TestExercises_PhaseControlErrors(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	if err := s.Control(Control{Action: "phase", Status: model.PhaseAfter}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("phase on quadrant notes: %v", err)
	}
	if err := s.Control(Control{Action: "phase", Target: "nope", Status: model.PhaseAfter}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("unknown slide: %v", err)
	}
	if s.phase(&model.Slide{Type: model.Quiz}) != "" {
		t.Fatal("phase of other types")
	}
	if err := s.Control(Control{Action: "reset_all"}); err != nil {
		t.Fatal(err)
	}
}

// Keyed (durable) note submissions are idempotent, and notes keep their
// area through a restart from the store.
func TestExercises_DurableNotes(t *testing.T) {
	m, s, _, st := started(t, exerciseDeck())
	pid := join(t, s, 1)[0]
	a := model.Answer{Area: "a3", Text: "New market"}
	if _, rep, err := s.RespondKeyed(pid, "key-qqqqqqqqqqqqqqqq", "qn", a); err != nil || rep {
		t.Fatalf("first: %v %v", err, rep)
	}
	if _, rep, err := s.RespondKeyed(pid, "key-qqqqqqqqqqqqqqqq", "qn", a); err != nil || !rep {
		t.Fatalf("replay: %v %v", err, rep)
	}
	if n := len(s.Snapshot().Results.Entries); n != 1 {
		t.Fatalf("entries %d", n)
	}
	s.mu.Lock()
	s.idem = idemCache{max: 10}
	s.mu.Unlock()
	if _, rep, err := s.RespondKeyed(pid, "key-qqqqqqqqqqqqqqqq", "qn", a); err != nil || !rep {
		t.Fatalf("replay from entry id: %v %v", err, rep)
	}
	m.Flush()
	if es := st.entriesOf("qn"); len(es) != 1 || es[0].Tag != "a3" {
		t.Fatalf("stored %+v", es)
	}
	_ = context.Background()
}

// entriesOf returns the distinct text entries written for a slide.
func (f *fakeStore) entriesOf(slide string) []store.Entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := map[string]bool{}
	var out []store.Entry
	for _, op := range f.ops {
		if e, ok := op.(store.PutEntry); ok && e.E.SlideID == slide && !seen[e.E.ID] {
			seen[e.E.ID] = true
			out = append(out, e.E)
		}
	}
	return out
}

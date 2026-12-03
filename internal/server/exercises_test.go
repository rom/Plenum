package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func exerciseDeck() *model.Presentation {
	return &model.Presentation{Title: "Exercises", Settings: model.Settings{ResultsOnPhones: true},
		Slides: []model.Slide{
			{ID: "qn", Type: model.QuadrantNotes, Title: "SWOT", Preset: "swot"},
			{ID: "pr", Type: model.Prediction, Title: "Turnout?", Options: []model.Option{{ID: "a", Label: "Low"}, {ID: "b", Label: "High"}}, Correct: []string{"b"}},
			{ID: "ba", Type: model.BeforeAfter, Title: "Confident?", Format: model.FormatScale},
			{ID: "bw", Type: model.BestWorst, Title: "Priorities", SetSize: 3, Rounds: 2, Options: []model.Option{
				{ID: "o1", Label: "Price"}, {ID: "o2", Label: "Speed"}, {ID: "o3", Label: "Support"}, {ID: "o4", Label: "Design"}}},
			{ID: "pw", Type: model.Pairwise, Title: "Versus", Rounds: 3, Options: []model.Option{
				{ID: "o1", Label: "Tea"}, {ID: "o2", Label: "Coffee"}, {ID: "o3", Label: "Water"}}},
			{ID: "qz", Type: model.Quiz, Title: "2+2?", Confidence: true, Options: []model.Option{{ID: "x", Label: "3"}, {ID: "y", Label: "4"}}, Correct: []string{"y"}},
		}}
}

func TestParticipant_ExerciseTypesFlow(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(exerciseDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	b := e.join(p.Code)
	send := func(pt *participant, slide, answer string) resp {
		return pt.do("POST", "/api/v1/live/"+p.Code+"/respond", `{"slide_id":"`+slide+`","answer":`+answer+`}`)
	}

	// Quadrant notes: an area is required, notes are entries tagged with it.
	if r := send(a, "qn", `{"text":"Strong team"}`); r.code != 400 {
		t.Fatalf("note without area: %d", r.code)
	}
	if r := send(a, "qn", `{"text":"Strong team","area":"zz"}`); r.code != 400 {
		t.Fatalf("unknown area: %d", r.code)
	}
	if r := send(a, "qn", `{"text":"`+strings.Repeat("x", 1000)+`","area":"a1"}`); r.code != 400 {
		t.Fatalf("too long: %d", r.code)
	}
	if r := send(a, "qn", `{"text":"Strong team","area":"a1"}`); r.code != 200 {
		t.Fatalf("note: %d %s", r.code, r.body)
	}
	send(b, "qn", `{"text":"Few staff","area":"a2"}`)
	var res struct {
		Slides []struct {
			Results *live.Results `json:"results"`
		} `json:"slides"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &res)
	qn := res.Slides[0].Results
	if len(qn.Areas) != 4 || qn.Areas[0].Count != 1 || len(qn.Entries) != 2 || qn.Entries[0].Area == "" {
		t.Fatalf("areas %+v entries %+v", qn.Areas, qn.Entries)
	}
	// Moderation hides a note and audits it.
	if r := e.admin.control(p.ID, live.Control{Action: "entry_status", Target: qn.Entries[0].ID, Status: store.StatusHidden}); r.code != 200 {
		t.Fatalf("hide note: %d", r.code)
	}

	// Prediction: predict, the presenter reveals, then reflect.
	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := send(a, "pr", `{"text":"too early"}`); r.code != 400 {
		t.Fatalf("reflection before reveal: %d", r.code)
	}
	if r := send(a, "pr", `{"choices":["a"]}`); r.code != 200 {
		t.Fatalf("predict: %d %s", r.code, r.body)
	}
	var st live.ParticipantFrame
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if len(st.Slide.Correct) != 0 || (st.Results != nil && st.Results.Prediction != nil && st.Results.Prediction.Right != nil) {
		t.Fatalf("actual answer leaked before the reveal: %+v", st.Slide.Correct)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "reveal"}); r.code != 200 {
		t.Fatalf("reveal: %d %s", r.code, r.body)
	}
	if r := send(b, "pr", `{"choices":["b"]}`); r.code != 409 || r.errCode() != "locked" {
		t.Fatalf("prediction after reveal: %d %s", r.code, r.body)
	}
	if r := send(a, "pr", `{"text":"I underestimated"}`); r.code != 200 {
		t.Fatalf("reflect: %d %s", r.code, r.body)
	}
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if st.Slide.Phase != model.PhaseReflect || len(st.Slide.Correct) != 1 {
		t.Fatalf("after reveal: %+v", st.Slide)
	}

	// Before/after: the phase control is checked and answers are merged.
	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := e.admin.control(p.ID, live.Control{Action: "phase", Status: "sideways"}); r.code != 400 {
		t.Fatalf("bad phase: %d", r.code)
	}
	send(a, "ba", `{"number":2}`)
	if r := send(a, "ba", `{"number":9}`); r.code != 400 {
		t.Fatalf("out of scale: %d", r.code)
	}
	if r := send(a, "ba", `{"before":{"number":1}}`); r.code != 400 {
		t.Fatalf("client-set phase: %d", r.code)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "phase", Status: model.PhaseAfter}); r.code != 200 {
		t.Fatalf("after: %d %s", r.code, r.body)
	}
	if r := send(a, "ba", `{"number":4}`); r.code != 200 {
		t.Fatalf("after answer: %d %s", r.code, r.body)
	}
	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if ba := mine.Answers["ba"]; ba.Before == nil || ba.After == nil || *ba.Before.Number != 2 || *ba.After.Number != 4 {
		t.Fatalf("before/after %+v", mine.Answers["ba"])
	}

	// Best–worst and pairwise must follow the participant's own schedule.
	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := send(a, "bw", `{"picks":[{"best":"o1","worst":"o1"},{"best":"o1","worst":"o2"}]}`); r.code != 400 {
		t.Fatalf("same best and worst: %d", r.code)
	}
	deck := exerciseDeck()
	// A pick of an item that was not in the participant's set is refused.
	tampered := schedulePicks(model.BestWorstSets(&deck.Slides[3], a.id))
	for _, o := range deck.Slides[3].Options {
		if !strings.Contains(strings.Join(model.BestWorstSets(&deck.Slides[3], a.id)[0], ","), o.ID) {
			tampered[0].Best = o.ID
		}
	}
	if r := a.respond("bw", model.Answer{Picks: tampered}); r.code != 400 {
		t.Fatalf("someone else's schedule: %d", r.code)
	}
	for _, pt := range []*participant{a, b} {
		sl := deck.Slides[3]
		if r := pt.respond("bw", model.Answer{Picks: schedulePicks(model.BestWorstSets(&sl, pt.id))}); r.code != 200 {
			t.Fatalf("best-worst: %d %s", r.code, r.body)
		}
	}
	e.admin.control(p.ID, live.Control{Action: "next"})
	for _, pt := range []*participant{a, b} {
		sl := deck.Slides[4]
		var pairs []model.PairPick
		for _, pr := range model.PairwiseSchedule(&sl, pt.id) {
			pairs = append(pairs, model.PairPick{A: pr[0], B: pr[1], Winner: pr[0]})
		}
		if r := pt.respond("pw", model.Answer{Pairs: pairs[:1]}); r.code != 400 {
			t.Fatalf("incomplete pairs: %d", r.code)
		}
		bad := append([]model.PairPick(nil), pairs...)
		bad[0].Winner = "nope"
		if r := pt.respond("pw", model.Answer{Pairs: bad}); r.code != 400 {
			t.Fatalf("bad winner: %d", r.code)
		}
		if r := pt.respond("pw", model.Answer{Pairs: pairs}); r.code != 200 {
			t.Fatalf("pairwise: %d %s", r.code, r.body)
		}
	}

	// Confidence travels with a quiz answer and is range-checked.
	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := send(a, "qz", `{"choices":["y"],"confidence":5}`); r.code != 400 {
		t.Fatalf("confidence out of range: %d", r.code)
	}
	if r := send(a, "qz", `{"choices":["y"],"confidence":4}`); r.code != 200 {
		t.Fatalf("quiz with confidence: %d %s", r.code, r.body)
	}

	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &res)
	if r := res.Slides[1].Results.Prediction; r == nil || r.Count != 1 || r.Reflections != 1 {
		t.Fatalf("prediction %+v", r)
	}
	if r := res.Slides[2].Results.Shift; r == nil || r.Paired != 1 || !r.Suppressed || r.Changed != nil {
		t.Fatalf("shift of one person must be suppressed: %+v", r)
	}
	if r := res.Slides[3].Results.BestWorst; len(r) != 4 {
		t.Fatalf("best-worst %+v", r)
	}
	if r := res.Slides[4].Results.Pairwise; len(r) != 3 || r[0].Comparisons == 0 {
		t.Fatalf("pairwise %+v", r)
	}
	if r := res.Slides[5].Results.Confidence; r == nil || r.Rated != 1 {
		t.Fatalf("confidence %+v", r)
	}
	r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/csv", nil)
	for _, want := range []string{"Strong team", "I underestimated", "Price"} {
		if !bytes.Contains(r.body, []byte(want)) {
			t.Errorf("csv missing %q", want)
		}
	}
	for _, f := range []string{"xlsx", "pdf", "pptx"} {
		if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/"+f, nil); r.code != 200 || len(r.body) < 100 {
			t.Errorf("%s export: %d", f, r.code)
		}
	}
	if !strings.Contains(e.logText(), "live.entry_status") {
		t.Error("note moderation not audited")
	}
}

func TestRemote_Phase(t *testing.T) {
	re := newRemoteEnv(t)
	l := re.create(re.owner)
	if r := re.remote("POST", "/api/v1/remote/control", l.Token, live.Control{Action: "phase", Status: "after"}); r.code == 403 {
		t.Fatalf("phase is a presenter action the remote may use: %d", r.code)
	}
}

func schedulePicks(sets [][]string) []model.BestWorstPick {
	out := make([]model.BestWorstPick, len(sets))
	for i, s := range sets {
		out[i] = model.BestWorstPick{Best: s[0], Worst: s[len(s)-1]}
	}
	return out
}

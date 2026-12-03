package analytics

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func exerciseSlides(t *testing.T) []model.Slide {
	o := func(id, l string) model.Option { return model.Option{ID: id, Label: l} }
	p := &model.Presentation{Title: "T", Slides: []model.Slide{
		{ID: "pr", Type: model.Prediction, Title: "Which?", Options: []model.Option{o("a", "A"), o("b", "B")}, Correct: []string{"b"}},
		{ID: "pn", Type: model.Prediction, Title: "How many?", Format: model.FormatNumber, MaxValue: 100, CorrectValue: f(40)},
		{ID: "ba", Type: model.BeforeAfter, Title: "Confidence", Format: model.FormatConfidence},
		{ID: "bc", Type: model.BeforeAfter, Title: "Which?", Options: []model.Option{o("a", "A"), o("b", "B")}},
		{ID: "bw", Type: model.BestWorst, Title: "Priorities", Options: []model.Option{o("a", "A"), o("b", "B"), o("c", "C")}},
		{ID: "pw", Type: model.Pairwise, Title: "Prefer", Options: []model.Option{o("a", "A"), o("b", "B"), o("c", "C")}, Rounds: 1},
		{ID: "mx", Type: model.Matrix, Title: "Place", Options: []model.Option{o("a", "Idea")}, Preset: "effort_impact"},
		{ID: "qn", Type: model.QuadrantNotes, Title: "SWOT", Preset: "swot"},
		{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{o("a", "A"), o("b", "B")}, Confidence: true},
	}}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	return p.Slides
}

func value(vs []Value, key string) *float64 {
	for _, v := range vs {
		if v.Key == key {
			return v.Value
		}
	}
	return nil
}

func TestAggregate_Exercises(t *testing.T) {
	sl := exerciseSlides(t)
	check := func(i int, rs []store.Response, ent []store.Entry, want map[string]float64) Question {
		t.Helper()
		q := aggregate(&sl[i], i+1, rs, ent, 10, 1)
		vs := Values(&sl[i], &q)
		for k, w := range want {
			if v := value(vs, k); v == nil || *v != w {
				t.Errorf("%s %s = %v, want %v (%+v)", sl[i].ID, k, v, w, vs)
			}
		}
		return q
	}
	check(0, []store.Response{resp("a", model.Answer{Choices: []string{"b"}}, 0), resp("b", model.Answer{Choices: []string{"a"}}, 0), resp("c", model.Answer{}, 0)}, nil,
		map[string]float64{"share:b": 50, "share:a": 50, MetricCorrect: 50})
	check(1, []store.Response{resp("a", model.Answer{Number: f(30)}, 0), resp("b", model.Answer{Number: f(50)}, 0)}, nil, map[string]float64{"number": 40})
	bv := func(n float64) *model.BeforeAfterValue { return &model.BeforeAfterValue{Number: &n} }
	check(2, []store.Response{resp("a", model.Answer{Before: bv(2), After: bv(4)}, 0), resp("b", model.Answer{Before: bv(3)}, 0)}, nil,
		map[string]float64{"before": 2.5, "after": 4})
	bc := func(c string) *model.BeforeAfterValue { return &model.BeforeAfterValue{Choice: c} }
	check(3, []store.Response{resp("a", model.Answer{Before: bc("a"), After: bc("b")}, 0), resp("b", model.Answer{Before: bc("a"), After: bc("a")}, 0)}, nil,
		map[string]float64{"before:a": 100, "before:b": 0, "after:a": 50, "after:b": 50})
	check(4, []store.Response{resp("a", model.Answer{Picks: []model.BestWorstPick{{Best: "a", Worst: "c"}}}, 0), resp("b", model.Answer{Picks: []model.BestWorstPick{{Best: "a", Worst: "b"}}}, 0)}, nil,
		map[string]float64{"bw:a": 100, "bw:b": -50, "bw:c": -50})
	check(5, []store.Response{resp("a", model.Answer{Pairs: []model.PairPick{{A: "a", B: "b", Winner: "a"}}}, 0), resp("b", model.Answer{Pairs: []model.PairPick{{A: "c", B: "a", Winner: "a"}}}, 0)}, nil,
		map[string]float64{"win:a": 100, "win:b": 0, "win:c": 0})
	check(6, []store.Response{resp("a", model.Answer{Positions: map[string]model.Point{"a": {X: 2, Y: 8}}}, 0), resp("b", model.Answer{Positions: map[string]model.Point{"a": {X: 4, Y: 6}}}, 0)}, nil,
		map[string]float64{"x:a": 30, "y:a": 70})
	check(7, nil, []store.Entry{{ParticipantID: "a", Tag: "a1", Status: store.StatusVisible}, {ParticipantID: "b", Tag: "a1", Status: store.StatusVisible}, {ParticipantID: "c", Tag: "a2", Status: "pending"}},
		map[string]float64{"area:a1": 2, "area:a2": 0})
	q := check(8, []store.Response{resp("a", model.Answer{Choices: []string{"a"}, Confidence: 4}, 0), resp("b", model.Answer{Choices: []string{"b"}, Confidence: 1}, 0), resp("c", model.Answer{Choices: []string{"b"}}, 0)}, nil,
		map[string]float64{MetricConfident: 50, "share:a": 33.3})
	if len(q.Exercise) != 1 {
		t.Errorf("confidence items %+v", q.Exercise)
	}

	// Suppressed groups keep the keys with nil values.
	sq := aggregate(&sl[4], 5, []store.Response{resp("a", model.Answer{Picks: []model.BestWorstPick{{Best: "a", Worst: "c"}}}, 0)}, nil, 10, 5)
	vs := Values(&sl[4], &sq)
	if !sq.Suppressed || len(vs) != 5 || vs[2].Value != nil || vs[2].Key != "bw:a" {
		t.Fatalf("suppressed %+v", vs)
	}
}

func TestBreakdown_PredictionTargets(t *testing.T) {
	sl := exerciseSlides(t)
	if BreakdownTarget(&sl[0]) != BreakdownChoice || BreakdownTarget(&sl[1]) != BreakdownScale || BreakdownTarget(&sl[4]) != "" {
		t.Fatal("prediction targets")
	}
	v := choiceValuer(&sl[0])
	if v.columns[0].Correct || !v.columns[1].Correct {
		t.Fatalf("columns %+v", v.columns)
	}
	sv, err := scaleValuer(&sl[1], "")
	if err != nil {
		t.Fatal(err)
	}
	if cols, x, ok := sv.read(model.Answer{Number: f(40)}); !ok || x != 40 || len(cols) != 1 {
		t.Fatalf("read %v %v %v", cols, x, ok)
	}
}

func TestExerciseRows(t *testing.T) {
	sl := exerciseSlides(t)
	q := aggregate(&sl[5], 6, []store.Response{resp("a", model.Answer{Pairs: []model.PairPick{{A: "a", B: "b", Winner: "b"}}}, 0)}, nil, 1, 1)
	for _, lang := range []string{"en", "sv", "nb", "da", "fi", "xx"} {
		rows := exerciseRows(&sl[5], &q, lang)
		if len(rows) != 2 || !strings.HasPrefix(rows[0][0], "A · ") || rows[1][1] != "100" {
			t.Errorf("%s: %v", lang, rows)
		}
	}
	for lang, m := range exerciseMetricText {
		if len(m) != len(exerciseMetricText["en"]) {
			t.Errorf("%s: %d names", lang, len(m))
		}
	}
}

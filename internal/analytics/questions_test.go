package analytics

import (
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func f(v float64) *float64 { return &v }

func newTypeSlides(t *testing.T) []model.Slide {
	p := &model.Presentation{Title: "T", Slides: []model.Slide{
		{ID: "np", Type: model.NPS, Title: "NPS"},
		{ID: "ca", Type: model.Categorize, Title: "Sort", Categories: []model.Option{{ID: "f", Label: "Fruit"}, {ID: "v", Label: "Veg"}}, Options: []model.Option{{ID: "t", Label: "Tomato"}, {ID: "c", Label: "Carrot"}}},
		{ID: "fb", Type: model.FillBlanks, Title: "Fill", Cloze: "A ___ B ___"},
		{ID: "or", Type: model.Quiz, QuizKind: model.QuizOrder, Title: "Order", PartialCredit: true, Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}},
		{ID: "nu", Type: model.Quiz, QuizKind: model.QuizNumber, Title: "Num", MaxValue: 10, Step: 1, CorrectValue: f(5)},
		{ID: "cq", Type: model.Quiz, QuizKind: model.QuizCategorize, Title: "Cat", Categories: []model.Option{{ID: "m", Label: "M"}, {ID: "b", Label: "B"}}, Options: []model.Option{{ID: "x", Label: "X", Match: "m"}, {ID: "y", Label: "Y", Match: "b"}}},
		{ID: "yn", Type: model.YesNo, Title: "YN"},
		{ID: "pq", Type: model.Quiz, QuizKind: model.QuizPin, Title: "Where?", Image: "/media/abcdefgh", ImageAlt: "Map",
			Areas: []model.Area{{Shape: model.AreaCircle, X: 0.5, Y: 0.5, W: 0.2, H: 0.2}, {Shape: model.AreaRect, X: 0.2, Y: 0.2, W: 0.2, H: 0.2}}},
	}}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	return p.Slides
}

func resp(pid string, a model.Answer, score int) store.Response {
	return store.Response{ParticipantID: pid, Answer: a, Score: score}
}

func TestAggregate_NewTypes(t *testing.T) {
	sl := newTypeSlides(t)
	q := aggregate(&sl[0], 1, []store.Response{resp("a", model.Answer{Number: f(10)}, 0), resp("b", model.Answer{Number: f(8)}, 0),
		resp("c", model.Answer{Number: f(2)}, 0), resp("d", model.Answer{Number: f(9)}, 0), resp("e", model.Answer{}, 0)}, nil, 5, 1)
	if n := q.NPS; n == nil || n.Count != 4 || n.Score != 25 || n.Promoters != 50 || n.Detractors != 25 || n.Mean != 7.3 {
		t.Fatalf("nps %+v", q.NPS)
	}
	vs := Values(&sl[0], &q)
	if len(vs) != 7 || *vs[2].Value != 25 {
		t.Fatalf("nps values %+v", vs)
	}

	q = aggregate(&sl[1], 2, []store.Response{resp("a", model.Answer{Buckets: map[string]string{"t": "f"}}, 0), resp("b", model.Answer{Buckets: map[string]string{"t": "v"}}, 0)}, nil, 2, 1)
	if len(q.Sorted) != 4 || q.Sorted[0].Value != 50 || q.Sorted[0].Correct {
		t.Fatalf("sorted %+v", q.Sorted)
	}
	if vs := Values(&sl[1], &q); len(vs) != 6 || *vs[2].Value != 50 {
		t.Fatalf("sorted values %+v", vs)
	}

	q = aggregate(&sl[2], 3, []store.Response{resp("a", model.Answer{Blanks: []string{"Cat", "x"}}, 0), resp("b", model.Answer{Blanks: []string{"cat!", ""}}, 0)}, nil, 2, 1)
	if len(q.Blanks) != 2 || q.Blanks[0].Label != "1: cat" || q.Blanks[0].Count != 2 {
		t.Fatalf("blanks %+v", q.Blanks)
	}
	if vs := Values(&sl[2], &q); len(vs) != 4 {
		t.Fatalf("blank values %+v", vs)
	}

	q = aggregate(&sl[3], 4, []store.Response{resp("a", model.Answer{Order: []string{"a", "b"}}, 900), resp("b", model.Answer{Order: []string{"b", "a"}}, 0)}, nil, 2, 1)
	if q.Quiz == nil || q.Quiz.Correct != 1 || q.Quiz.CorrectShare != 50 || q.Quiz.MeanScore != 450 || q.Quiz.Kind != model.QuizOrder || q.Options != nil {
		t.Fatalf("order quiz %+v", q.Quiz)
	}
	if vs := Values(&sl[3], &q); len(vs) != 4 {
		t.Fatalf("order quiz values %+v", vs)
	}

	q = aggregate(&sl[4], 5, []store.Response{resp("a", model.Answer{Number: f(5)}, 1000), resp("b", model.Answer{Number: f(4)}, 300)}, nil, 2, 1)
	if q.Num == nil || q.Num.Mean != 4.5 || q.Quiz.Partial != 1 {
		t.Fatalf("number quiz %+v %+v", q.Num, q.Quiz)
	}
	if vs := Values(&sl[4], &q); *vs[len(vs)-1].Value != 4.5 {
		t.Fatalf("number quiz values %+v", vs)
	}

	q = aggregate(&sl[5], 6, []store.Response{resp("a", model.Answer{Buckets: map[string]string{"x": "m", "y": "b"}}, 1000)}, nil, 1, 1)
	if len(q.Sorted) != 4 || !q.Sorted[0].Correct || q.Quiz.Correct != 1 {
		t.Fatalf("categorize quiz %+v", q)
	}
	if vs := Values(&sl[5], &q); len(vs) != 8 {
		t.Fatalf("categorize quiz values %+v", vs)
	}

	q = aggregate(&sl[6], 7, []store.Response{resp("a", model.Answer{Choices: []string{model.YesID}}, 0)}, nil, 1, 1)
	if len(q.Options) != 2 || q.Options[0].Value != 100 {
		t.Fatalf("yes/no %+v", q.Options)
	}

	pin := func(x, y float64) model.Answer { return model.Answer{Pins: []model.Point{{X: x, Y: y}}} }
	q = aggregate(&sl[7], 8, []store.Response{resp("a", pin(0.5, 0.5), 1000), resp("b", pin(0.15, 0.25), 800), resp("c", pin(0.9, 0.9), 0), resp("d", model.Answer{}, 0)}, nil, 4, 1)
	if q.Quiz == nil || q.Quiz.Correct != 2 || q.Quiz.CorrectShare != 50 || len(q.Sorted) != 2 || q.Sorted[0].Count != 1 || q.Sorted[1].Value != 25 || !q.Sorted[1].Correct || q.Sorted[0].ID != "area:1" {
		t.Fatalf("pin quiz %+v %+v", q.Quiz, q.Sorted)
	}
	vs = Values(&sl[7], &q)
	var areaVals []Value
	for _, v := range vs {
		if v.Key == "pin_area:1" || v.Key == "pin_area:2" {
			areaVals = append(areaVals, v)
		}
	}
	if len(areaVals) != 2 || *areaVals[1].Value != 25 {
		t.Fatalf("pin quiz values %+v", vs)
	}

	// Suppressed groups yield the keys without values.
	q = aggregate(&sl[0], 1, []store.Response{resp("a", model.Answer{Number: f(10)}, 0)}, nil, 1, 5)
	for _, v := range Values(&sl[0], &q)[2:] {
		if v.Value != nil {
			t.Fatalf("suppressed value %+v", v)
		}
	}
}

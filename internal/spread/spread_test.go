package spread

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func num(v float64) *float64 { return &v }

func near(a, b float64) bool { return math.Abs(a-b) < 0.006 }

func TestSummarizeEdgeCases(t *testing.T) {
	if Summarize(nil) != nil || Summarize([]float64{math.NaN(), math.Inf(1)}) != nil {
		t.Fatal("no finite values must give nil")
	}
	one := Summarize([]float64{7})
	if one.N != 1 || one.Min != 7 || one.Max != 7 || one.Median != 7 || one.Q1 != 7 || one.Q3 != 7 || one.Mean != 7 || one.SD != nil {
		t.Fatalf("one value: %+v", one)
	}
	ties := Summarize([]float64{3, 3, 3, 3})
	if ties.SD == nil || *ties.SD != 0 || ties.IQR() != 0 || ties.Median != 3 {
		t.Fatalf("ties: %+v", ties)
	}
	s := Summarize([]float64{4, 1, 3, 2, math.NaN()})
	if s.N != 4 || s.Min != 1 || s.Max != 4 || s.Median != 2.5 || s.Q1 != 1.75 || s.Q3 != 3.25 || s.Mean != 2.5 {
		t.Fatalf("summary: %+v", s)
	}
	if !near(*s.SD, 1.29) {
		t.Fatalf("sd %v", *s.SD)
	}
	odd := Summarize([]float64{1, 2, 3, 4, 100})
	if odd.Median != 3 || odd.Q1 != 2 || odd.Q3 != 4 || odd.IQR() != 2 {
		t.Fatalf("odd: %+v", odd)
	}
}

func TestQuantile(t *testing.T) {
	if Quantile(nil, 0.5) != 0 {
		t.Fatal("empty")
	}
	vs := []float64{10, 20, 30}
	for q, want := range map[float64]float64{-1: 10, 0: 10, 0.5: 20, 0.75: 25, 1: 30, 2: 30} {
		if got := Quantile(vs, q); got != want {
			t.Errorf("q%v = %v, want %v", q, got, want)
		}
	}
}

func TestDistribution(t *testing.T) {
	b := Distribution([]float64{1, 1, 5, 9}, 1, 5)
	if len(b) != 5 || b[0].Count != 2 || b[4].Count != 2 || b[0].From != 1 || b[0].To != 1 {
		t.Fatalf("whole bins: %+v", b)
	}
	b = Distribution([]float64{0.5, 9.9, 10}, 0, 10)
	if len(b) != EqualBins || b[0].Count != 1 || b[9].Count != 2 || b[9].To != 10 {
		t.Fatalf("equal bins: %+v", b)
	}
	b = Distribution([]float64{2, 2}, 2, 2)
	if len(b) != 1 || b[0].Count != 2 {
		t.Fatalf("single bin: %+v", b)
	}
	b = Distribution([]float64{-5, math.NaN()}, 10, 0) // swapped range
	if len(b) != 11 || b[0].Count != 1 {
		t.Fatalf("swapped: %+v", b)
	}
	b = Distribution([]float64{0, 1000}, 0, 1000)
	if len(b) != EqualBins || b[0].Count != 1 || b[9].Count != 1 {
		t.Fatalf("wide whole range must use equal bins: %+v", b)
	}
}

func TestWilson(t *testing.T) {
	p, lo, hi := Wilson(0, 0)
	if p != 0 || lo != 0 || hi != 0 {
		t.Fatal("n=0")
	}
	p, lo, hi = Wilson(5, 10)
	if p != 0.5 || !near(lo, 0.2366) || !near(hi, 0.7634) {
		t.Fatalf("5/10: %v %v %v", p, lo, hi)
	}
	p, lo, hi = Wilson(0, 1)
	if p != 0 || lo != 0 || !near(hi, 0.7935) {
		t.Fatalf("0/1: %v %v %v", p, lo, hi)
	}
	p, lo, hi = Wilson(12, 10) // clamped
	if p != 1 || hi != 1 || lo <= 0.6 {
		t.Fatalf("clamped: %v %v %v", p, lo, hi)
	}
}

func TestAgreementAndConsensus(t *testing.T) {
	if Agreement([]int{5}) != nil || Agreement([]int{0, 0}) != nil {
		t.Fatal("agreement needs two options and answers")
	}
	if a := Agreement([]int{10, 0, 0}); *a != 1 {
		t.Fatalf("unanimous %v", *a)
	}
	if a := Agreement([]int{4, 4, 4, 4}); *a != 0 {
		t.Fatalf("even %v", *a)
	}
	if a := Agreement([]int{8, 2}); !near(*a, 0.28) {
		t.Fatalf("8/2 %v", *a)
	}
	if Consensus(nil, 1, 5) != nil || Consensus([]float64{1}, 3, 3) != nil {
		t.Fatal("consensus needs values and a scale")
	}
	if c := Consensus([]float64{4, 4, 4}, 1, 5); *c != 1 {
		t.Fatalf("same %v", *c)
	}
	if c := Consensus([]float64{1, 5}, 1, 5); *c != 0 {
		t.Fatalf("split %v", *c)
	}
	if c := Consensus([]float64{3, 4, 4, 5}, 1, 5); *c < 0.7 || *c > 1 {
		t.Fatalf("close %v", *c)
	}
}

func choiceSlide(multi bool) *model.Slide {
	return &model.Slide{Type: model.MultipleChoice, MultiSelect: multi, MaxChoices: map[bool]int{true: 3, false: 1}[multi],
		Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "c", Label: "", Alt: "Picture C"}}}
}

func TestComputeChoice(t *testing.T) {
	var ans []model.Answer
	for i := 0; i < 6; i++ {
		ans = append(ans, model.Answer{Choices: []string{"a"}})
	}
	ans = append(ans, model.Answer{Choices: []string{"b", "b"}}, model.Answer{Choices: []string{"b"}})
	r := Compute(choiceSlide(false), ans, 5)
	if r.Kind != KindChoice || r.N != 8 || r.Suppressed || len(r.Items) != 3 || r.Agreement == nil {
		t.Fatalf("%+v", r)
	}
	if r.Items[0].Count != 6 || *r.Items[0].Share != 75 || *r.Items[0].Low >= 75 || *r.Items[0].High <= 75 || r.Items[1].Count != 2 {
		t.Fatalf("items %+v", r.Items)
	}
	if r.Items[2].Label != "Picture C" || *r.Items[2].Share != 0 || *r.Items[2].Low != 0 {
		t.Fatalf("empty option %+v", r.Items[2])
	}
	if m := Compute(choiceSlide(true), ans, 5); m.Agreement != nil {
		t.Fatal("multi-select must not have an agreement index")
	}
	if s := Compute(choiceSlide(false), ans[:3], 5); !s.Suppressed || s.Items[0].Share != nil || s.Agreement != nil {
		t.Fatalf("small group must be suppressed: %+v", s)
	}
	if e := Compute(choiceSlide(false), nil, 5); e.Suppressed || e.N != 0 || e.Items[0].Share != nil {
		t.Fatalf("no answers: %+v", e)
	}
}

func TestComputeScaleSuppressesItems(t *testing.T) {
	sl := &model.Slide{Type: model.Scale, ScaleMin: 1, ScaleMax: 5, Options: []model.Option{{ID: "s1", Label: "One"}, {ID: "s2", Label: "Two"}}}
	var ans []model.Answer
	for i := 0; i < 5; i++ {
		sc := map[string]int{"s1": 1 + i%5}
		if i < 2 {
			sc["s2"] = 4
		}
		if i == 4 {
			sc["s1"] = 9 // out of range: ignored
		}
		ans = append(ans, model.Answer{Scores: sc})
	}
	r := Compute(sl, ans, 3)
	if r.Lo != 1 || r.Hi != 5 || r.Suppressed {
		t.Fatalf("%+v", r)
	}
	a := r.Items[0]
	if a.Stats == nil || a.Stats.N != 4 || a.Stats.Min != 1 || a.Stats.Max != 4 || len(a.Bins) != 5 || a.Consensus == nil {
		t.Fatalf("s1 %+v", a)
	}
	if b := r.Items[1]; !b.Suppressed || b.Stats != nil || b.Bins != nil {
		t.Fatalf("s2 answered by 2 < 3 must be suppressed: %+v", b)
	}
	if r2 := Compute(sl, ans, 1); r2.Items[1].Suppressed || r2.Items[1].Stats.N != 2 {
		t.Fatalf("threshold 1: %+v", r2.Items[1])
	}
}

func TestComputeNumericTypes(t *testing.T) {
	opts := []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}
	rank := Compute(&model.Slide{Type: model.Ranking, Options: opts}, []model.Answer{{Order: []string{"a", "b"}}, {Order: []string{"b", "a"}}, {Order: []string{"a", "b"}}}, 1)
	if !rank.Lower || rank.Hi != 2 || rank.Items[0].Stats.Median != 1 || rank.Items[1].Stats.Mean != 1.67 {
		t.Fatalf("ranking %+v", rank.Items)
	}
	pts := Compute(&model.Slide{Type: model.Points, Budget: 100, Options: opts}, []model.Answer{{Points: map[string]int{"a": 100}}, {Points: map[string]int{"b": 60, "a": 40}}}, 1)
	if pts.Hi != 100 || pts.Items[1].Stats.Min != 0 || pts.Items[1].Stats.Max != 60 || pts.Items[0].Stats.N != 2 {
		t.Fatalf("points %+v", pts.Items)
	}
	nr := Compute(&model.Slide{Type: model.Number}, []model.Answer{{Number: num(3)}, {Number: num(10)}, {}, {Number: num(math.NaN())}}, 1)
	if nr.Lo != 3 || nr.Hi != 10 || nr.Items[0].Stats.N != 2 || nr.N != 4 {
		t.Fatalf("number %+v", nr)
	}
	sld := Compute(&model.Slide{Type: model.Slider, MinValue: 0, MaxValue: 50}, []model.Answer{{Number: num(12.5)}}, 1)
	if sld.Lo != 0 || sld.Hi != 50 || len(sld.Items[0].Bins) != EqualBins {
		t.Fatalf("slider %+v", sld)
	}
	qn := Compute(&model.Slide{Type: model.Quiz, QuizKind: model.QuizNumber}, []model.Answer{{Number: num(1)}}, 1)
	if qn.Kind != KindNumeric || qn.Items[0].Stats.N != 1 {
		t.Fatalf("quiz number %+v", qn)
	}
	nps := Compute(&model.Slide{Type: model.NPS}, []model.Answer{{Number: num(10)}, {Number: num(0)}, {Number: num(11)}}, 1)
	if nps.Hi != 10 || nps.Items[0].Stats.N != 2 || len(nps.Items[0].Bins) != 11 || nps.Items[0].Consensus == nil || *nps.Items[0].Consensus != 0 {
		t.Fatalf("nps %+v", nps.Items[0])
	}
	mx := Compute(&model.Slide{Type: model.Matrix, Options: opts}, []model.Answer{{Positions: map[string]model.Point{"a": {X: 2, Y: 8}}}, {Positions: map[string]model.Point{"a": {X: 4, Y: 6}}}}, 2)
	if len(mx.Items) != 4 || mx.Items[0].Axis != AxisX || mx.Items[1].Axis != AxisY || mx.Items[0].Stats.Mean != 3 || mx.Items[1].Stats.Mean != 7 {
		t.Fatalf("matrix %+v", mx.Items)
	}
	if mx.Items[2].Stats != nil || mx.Items[2].Suppressed {
		t.Fatalf("unplaced matrix item has no figures but is not suppressed: %+v", mx.Items[2])
	}
}

func TestComputeUnsupportedAndJSON(t *testing.T) {
	for _, sl := range []*model.Slide{{Type: model.OpenText}, {Type: model.Quiz, QuizKind: model.QuizTypeAnswer}, {Type: model.Content}} {
		if Supported(sl) || Compute(sl, nil, 5) != nil {
			t.Errorf("%s/%s must not have a spread", sl.Type, sl.QuizKind)
		}
	}
	if !Supported(&model.Slide{Type: model.Quiz, QuizKind: model.QuizTrueFalse}) {
		t.Error("true/false quiz has a spread")
	}
	r := Compute(&model.Slide{Type: model.Number}, []model.Answer{{Number: num(1)}}, 0)
	if r.MinGroup != 1 {
		t.Fatalf("min group %d", r.MinGroup)
	}
	b, _ := json.Marshal(r)
	if string(b) == "" || json.Valid(b) == false {
		t.Fatal("json")
	}
}

func TestRange(t *testing.T) {
	if lo, hi := Range(nil); lo != 0 || hi != 0 {
		t.Fatal("empty")
	}
	if lo, hi := Range([]float64{math.NaN(), 3, -2, math.Inf(1), 7}); lo != -2 || hi != 7 {
		t.Fatalf("%v %v", lo, hi)
	}
}

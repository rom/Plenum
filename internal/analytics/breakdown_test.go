package analytics

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func opts(l ...string) []model.Option {
	out := make([]model.Option, len(l))
	for i, s := range l {
		out[i] = model.Option{ID: fmt.Sprintf("o%d", i), Label: s}
	}
	return out
}

func bdDeck() *model.Presentation {
	return &model.Presentation{ID: "pres1", Title: "Survey", Slides: []model.Slide{
		{ID: "dept", Type: model.MultipleChoice, Title: "Department", Options: opts("HR", "IT", "Legal", "Sales"), MaxChoices: 1},
		{ID: "pref", Type: model.MultipleChoice, Title: "Preferred option", Options: opts("A", "B", "C"), MaxChoices: 1},
		{ID: "multi", Type: model.MultipleChoice, Title: "Many", Options: opts("X", "Y"), MultiSelect: true, MaxChoices: 2},
		{ID: "yn", Type: model.YesNo, Title: "Remote?", Options: []model.Option{{ID: "yes", Label: "Yes"}, {ID: "no", Label: "No"}}, MaxChoices: 1},
		{ID: "sc", Type: model.Scale, Title: "Rate", Options: opts("Food", "Room"), ScaleMin: 1, ScaleMax: 5},
		{ID: "nps", Type: model.NPS, Title: "Recommend"},
		{ID: "sl", Type: model.Slider, Title: "Slide", MinValue: 0, MaxValue: 100, Step: 1},
		{ID: "nu", Type: model.Number, Title: "Count", MinValue: 0, MaxValue: 5, Step: 1},
		{ID: "qz", Type: model.Quiz, Title: "Quiz", Options: opts("T", "F"), Correct: []string{"o0"}},
		{ID: "wc", Type: model.WordCloud, Title: "Words"},
	}}
}

// bd builds an index of one session from (pid, slide, answer) triples.
type bdb struct{ b builder }

func (x *bdb) choice(slide, pid string, round int, at int64, c ...string) {
	x.b.resp(slide, round, pid, at, model.Answer{Choices: c}, 0)
}

func (x *bdb) index(minGroup int) *Index {
	return NewIndex(bdDeck(), []store.RunSession{{ID: "s1", Seq: 1, StartedAt: 0}}, &x.b.res, minGroup)
}

// fill gives n participants of a department the target choice.
func (x *bdb) fill(prefix, dept, pref string, n int) {
	for i := 0; i < n; i++ {
		pid := fmt.Sprintf("%s%d", prefix, i)
		if dept != "" {
			x.choice("dept", pid, 1, 10, dept)
		}
		if pref != "" {
			x.choice("pref", pid, 1, 10, pref)
		}
	}
}

func rowByKey(b *Breakdown, key string) *BreakdownRow {
	for i := range b.Rows {
		if b.Rows[i].Key == key {
			return &b.Rows[i]
		}
	}
	return nil
}

func TestBreakdown_LogicCountsAndPercentages(t *testing.T) {
	var x bdb
	x.fill("hr", "o0", "o0", 6)  // HR: 6 × A
	x.fill("it", "o1", "o1", 4)  // IT: 4 × B
	x.fill("it2", "o1", "o0", 6) // IT: 6 × A
	x.fill("na", "", "o2", 5)    // no department: 5 × C
	x.fill("so", "o0", "", 2)    // answered the department only
	b, err := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Kind != BreakdownChoice || len(b.Columns) != 3 || b.SourceOnly != 2 || b.TargetOnly != 5 || b.Suppressed {
		t.Fatalf("breakdown %+v", b)
	}
	hr, it, na := rowByKey(b, "o0"), rowByKey(b, "o1"), rowByKey(b, RowNoAnswer)
	if hr == nil || it == nil || na == nil || len(b.Rows) != 3 {
		t.Fatalf("rows %+v", b.Rows)
	}
	if hr.N != 6 || hr.Counts[0] != 6 || hr.RowPct[0] != 100 || hr.ColPct[0] != 50 {
		t.Errorf("HR %+v", hr)
	}
	if it.N != 10 || it.Counts[0] != 6 || it.Counts[1] != 4 || it.RowPct[1] != 40 || it.ColPct[1] != 100 {
		t.Errorf("IT %+v", it)
	}
	if na.Kind != RowNoAnswer || na.Counts[2] != 5 {
		t.Errorf("no answer %+v", na)
	}
	if b.Total.N != 21 || b.Total.Counts[0] != 12 || b.Total.ColPct[0] != 100 {
		t.Errorf("total %+v", b.Total)
	}
}

func TestBreakdown_LogicFinalAnswerWins(t *testing.T) {
	var x bdb
	for i := 0; i < 5; i++ {
		pid := fmt.Sprintf("p%d", i)
		x.choice("dept", pid, 1, 1, "o0")
		x.choice("pref", pid, 1, 1, "o0")
		// Round 2 changes the preference; only it counts.
		x.choice("pref", pid, 2, 5, "o1")
	}
	b, err := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if err != nil {
		t.Fatal(err)
	}
	if r := rowByKey(b, "o0"); r == nil || r.Counts[0] != 0 || r.Counts[1] != 5 {
		t.Fatalf("rows %+v", b.Rows)
	}
}

func TestBreakdown_SecuritySmallGroupsMerged(t *testing.T) {
	var x bdb
	x.fill("hr", "o0", "o0", 10)
	x.fill("it", "o1", "o1", 3)
	x.fill("lg", "o2", "o2", 2)
	b, err := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if err != nil {
		t.Fatal(err)
	}
	if rowByKey(b, "o1") != nil || rowByKey(b, "o2") != nil {
		t.Fatalf("small groups shown: %+v", b.Rows)
	}
	o := rowByKey(b, RowOther)
	if o == nil || o.N != 5 || len(o.Merged) != 2 || o.Merged[0] != "IT" || o.Merged[1] != "Legal" {
		t.Fatalf("other %+v", o)
	}
}

func TestBreakdown_SecurityDifferencingBlocked(t *testing.T) {
	// One small group alone in Other could be recovered as total minus the
	// visible rows: the smallest visible group must be merged with it.
	var x bdb
	x.fill("hr", "o0", "o0", 10)
	x.fill("it", "o1", "o1", 6)
	x.fill("lg", "o2", "o2", 1) // a single person
	b, err := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if err != nil {
		t.Fatal(err)
	}
	o := rowByKey(b, RowOther)
	if o == nil || o.N < b.MinGroup {
		t.Fatalf("other below threshold: %+v", b.Rows)
	}
	if rowByKey(b, "o1") != nil || rowByKey(b, "o0") == nil {
		t.Fatalf("expected IT merged with Legal: %+v", b.Rows)
	}
	// Every visible row and the merged row are at least k, so total minus
	// visible rows equals a row of at least k.
	sum := 0
	for _, r := range b.Rows {
		if r.N < b.MinGroup {
			t.Fatalf("row below k: %+v", r)
		}
		if r.Kind != RowOther {
			sum += r.N
		}
	}
	if b.Total.N-sum < b.MinGroup {
		t.Fatalf("differencing reveals %d participants", b.Total.N-sum)
	}
}

func TestBreakdown_SecurityNoAnswerGroupSuppressed(t *testing.T) {
	var x bdb
	x.fill("hr", "o0", "o0", 8)
	x.fill("na", "", "o2", 1)
	b, _ := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if rowByKey(b, RowNoAnswer) != nil {
		t.Fatalf("small no-answer group shown: %+v", b.Rows)
	}
	// Everything merged into Other: still at least k.
	if o := rowByKey(b, RowOther); o == nil || o.N != 9 {
		t.Fatalf("rows %+v", b.Rows)
	}
}

func TestBreakdown_SecurityWholeTableSuppressed(t *testing.T) {
	var x bdb
	x.fill("hr", "o0", "o0", 2)
	x.fill("it", "o1", "o1", 2)
	b, _ := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if !b.Suppressed || len(b.Rows) != 0 || b.Total.N != 4 || b.Total.Counts != nil {
		t.Fatalf("expected suppression: %+v", b)
	}
}

func TestBreakdown_BoundaryThresholdExactlyK(t *testing.T) {
	var x bdb
	x.fill("hr", "o0", "o0", 5)
	x.fill("it", "o1", "o1", 5)
	b, _ := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if len(b.Rows) != 2 || rowByKey(b, RowOther) != nil {
		t.Fatalf("groups of exactly k must be shown: %+v", b.Rows)
	}
	b, _ = x.index(6).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if len(b.Rows) != 1 || b.Rows[0].Kind != RowOther || b.Rows[0].N != 10 {
		t.Fatalf("k=6: %+v", b.Rows)
	}
}

func TestBreakdown_LogicMultiSelectTarget(t *testing.T) {
	var x bdb
	for i := 0; i < 5; i++ {
		pid := fmt.Sprintf("p%d", i)
		x.choice("yn", pid, 1, 1, "yes")
		x.choice("multi", pid, 1, 1, "o0", "o1")
	}
	b, err := x.index(5).Breakdown(0, BreakdownSpec{Source: "yn", Target: "multi"})
	if err != nil {
		t.Fatal(err)
	}
	r := rowByKey(b, "yes")
	if r == nil || r.N != 5 || r.Counts[0] != 5 || r.Counts[1] != 5 || r.RowPct[1] != 100 {
		t.Fatalf("multi %+v", b.Rows)
	}
}

func TestBreakdown_LogicScaleTargets(t *testing.T) {
	var x bdb
	for i := 0; i < 6; i++ {
		pid := fmt.Sprintf("p%d", i)
		x.choice("dept", pid, 1, 1, "o0")
		x.b.resp("sc", 1, pid, 1, model.Answer{Scores: map[string]int{"o0": 1 + i%5, "o1": 5}}, 0)
		x.b.resp("nps", 1, pid, 1, model.Answer{Number: fl(float64(4 + i))}, 0) // 4..9
		x.b.resp("sl", 1, pid, 1, model.Answer{Number: fl(float64(i * 20))}, 0) // 0..100
		x.b.resp("nu", 1, pid, 1, model.Answer{Number: fl(float64(i))}, 0)      // 0..5
	}
	ix := x.index(5)
	b, err := ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: "sc", Statement: "o1"})
	if err != nil {
		t.Fatal(err)
	}
	r := rowByKey(b, "o0")
	if b.Kind != BreakdownScale || b.StatementLabel != "Room" || len(b.Columns) != 5 || r.Counts[4] != 6 || *r.Mean != 5 || *r.Median != 5 {
		t.Fatalf("scale %+v %+v", b, r)
	}
	b, _ = ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: "sc"})
	if r := rowByKey(b, "o0"); b.Statement != "o0" || *r.Mean != 2.67 || *r.Median != 2.5 {
		t.Fatalf("first statement %+v", r)
	}
	b, _ = ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: "nps"})
	r = rowByKey(b, "o0")
	// 4,5,6 detractors, 7,8 passive, 9 promoter: NPS = (1-3)/6 = -33.3
	if len(b.Columns) != 11 || r.NPS == nil || *r.NPS != -33.3 || *r.Median != 6.5 {
		t.Fatalf("nps %+v", r)
	}
	b, _ = ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: "sl"})
	r = rowByKey(b, "o0")
	if len(b.Columns) != 10 || b.Columns[0].Label != "0–10" || r.Counts[9] != 1 || r.Counts[0] != 1 {
		t.Fatalf("slider %+v %+v", b.Columns, r)
	}
	b, _ = ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: "nu"})
	if r := rowByKey(b, "o0"); len(b.Columns) != 6 || b.Columns[5].Label != "5" || r.Counts[5] != 1 || *r.Mean != 2.5 {
		t.Fatalf("number %+v %+v", b.Columns, r)
	}
	if _, err := ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: "sc", Statement: "nope"}); !errors.Is(err, ErrBreakdownTarget) {
		t.Fatalf("unknown statement: %v", err)
	}
}

func TestBreakdown_NegativeInvalidSpecs(t *testing.T) {
	ix := (&bdb{}).index(5)
	cases := []struct {
		spec BreakdownSpec
		err  error
	}{
		{BreakdownSpec{Source: "dept", Target: "dept"}, ErrBreakdownSame},
		{BreakdownSpec{Source: "multi", Target: "pref"}, ErrBreakdownSource},
		{BreakdownSpec{Source: "sc", Target: "pref"}, ErrBreakdownSource},
		{BreakdownSpec{Source: "missing", Target: "pref"}, ErrBreakdownSource},
		{BreakdownSpec{Source: "dept", Target: "wc"}, ErrBreakdownTarget},
		{BreakdownSpec{Source: "dept", Target: "missing"}, ErrBreakdownTarget},
	}
	for _, c := range cases {
		if _, err := ix.Breakdown(0, c.spec); !errors.Is(err, c.err) {
			t.Errorf("%+v: %v", c.spec, err)
		}
	}
	if _, err := ix.Breakdown(3, BreakdownSpec{Source: "dept", Target: "pref"}); !errors.Is(err, ErrUnknownRef) {
		t.Errorf("bad session: %v", err)
	}
	if ix.SessionIndex("s1") != 0 || ix.SessionIndex("x") != -1 {
		t.Error("SessionIndex")
	}
}

func TestBreakdown_LogicChoices(t *testing.T) {
	c := BreakdownChoices(bdDeck())
	if len(c.Sources) != 3 || c.Sources[0].SlideID != "dept" || c.Sources[2].SlideID != "yn" {
		t.Fatalf("sources %+v", c.Sources)
	}
	kinds := map[string]string{}
	for _, tq := range c.Targets {
		kinds[tq.SlideID] = tq.Kind
		if tq.SlideID == "sc" && len(tq.Statements) != 2 {
			t.Error("scale statements")
		}
	}
	if kinds["pref"] != BreakdownChoice || kinds["qz"] != BreakdownChoice || kinds["nps"] != BreakdownScale || kinds["wc"] != "" {
		t.Fatalf("targets %v", kinds)
	}
}

func TestBreakdown_LogicQuizTargetMarksCorrect(t *testing.T) {
	var x bdb
	for i := 0; i < 5; i++ {
		pid := fmt.Sprintf("p%d", i)
		x.choice("dept", pid, 1, 1, "o3")
		x.choice("qz", pid, 1, 1, "o0")
	}
	b, err := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "qz"})
	if err != nil || !b.Columns[0].Correct || b.Columns[1].Correct || rowByKey(b, "o3").Label != "Sales" {
		t.Fatalf("%v %+v", err, b)
	}
}

func TestBreakdown_LogicSessionsAreSeparate(t *testing.T) {
	var x bdb
	x.fill("a", "o0", "o0", 5) // at t=10: session 1
	for i := 0; i < 5; i++ {
		pid := fmt.Sprintf("b%d", i)
		x.choice("dept", pid, 1, 1000, "o1")
		x.choice("pref", pid, 1, 1000, "o1")
	}
	ix := NewIndex(bdDeck(), []store.RunSession{{ID: "s1", Seq: 1}, {ID: "s2", Seq: 2, StartedAt: 500}}, &x.b.res, 5)
	b1, _ := ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	b2, _ := ix.Breakdown(1, BreakdownSpec{Source: "dept", Target: "pref"})
	if b1.Total.N != 5 || rowByKey(b1, "o0") == nil || b2.Total.N != 5 || rowByKey(b2, "o1") == nil || b2.SessionID != "s2" {
		t.Fatalf("%+v %+v", b1.Rows, b2.Rows)
	}
}

// TestBreakdown_Performance10k joins 10 000 participants (generated data)
// and must stay well within an interactive response time.
func TestBreakdown_Performance10k(t *testing.T) {
	var x bdb
	const n = 10000
	x.b.res.Responses = make([]store.Response, 0, 4*n)
	for i := 0; i < n; i++ {
		pid := fmt.Sprintf("p%05d", i)
		x.choice("dept", pid, 1, int64(i), fmt.Sprintf("o%d", i%4))
		x.choice("pref", pid, 1, int64(i), fmt.Sprintf("o%d", (i/7)%3))
		x.b.resp("nps", 1, pid, int64(i), model.Answer{Number: fl(float64(i % 11))}, 0)
		x.b.resp("sl", 1, pid, int64(i), model.Answer{Number: fl(float64(i % 101))}, 0)
	}
	start := time.Now()
	ix := x.index(5)
	for _, tgt := range []string{"pref", "nps", "sl"} {
		b, err := ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: tgt})
		if err != nil || b.Total.N != n || len(b.Rows) != 4 {
			t.Fatalf("%s: %v %+v", tgt, err, b.Total)
		}
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("10k breakdown took %v", d)
	}
}

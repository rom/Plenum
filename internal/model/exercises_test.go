package model

import (
	"fmt"
	"strings"
	"testing"
)

func items(n int) []Option {
	out := make([]Option, n)
	for i := range out {
		out[i] = Option{ID: fmt.Sprintf("o%d", i+1), Label: fmt.Sprintf("Item %d", i+1)}
	}
	return out
}

func TestExercise_NormalizeSlides(t *testing.T) {
	qn := Slide{Type: QuadrantNotes, Title: "SWOT", Preset: "swot"}
	if err := NormalizeSlideIn(&qn, 0, "sv"); err != nil {
		t.Fatal(err)
	}
	if len(qn.Categories) != 4 || qn.Categories[0].Label != "Styrkor" || qn.MaxEntries != 5 || qn.MaxLength != 140 {
		t.Fatalf("quadrant defaults: %+v", qn)
	}
	pr := Slide{Type: Prediction, Title: "Guess", Options: items(3), Correct: []string{"o2"}, Explanation: "Because"}
	if err := NormalizeSlide(&pr, 0); err != nil || pr.Format != FormatChoice || pr.Explanation != "Because" || len(pr.Correct) != 1 || pr.MaxEntries != 1 {
		t.Fatalf("prediction: %v %+v", err, pr)
	}
	pn := Slide{Type: Prediction, Title: "How many", MaxValue: 100, CorrectValue: fp(42), Tolerance: fp(5)}
	if err := NormalizeSlide(&pn, 0); err != nil || pn.Format != FormatNumber || pn.Step != 1 || pn.Tolerance == nil || *pn.CorrectValue != 42 {
		t.Fatalf("number prediction: %v %+v", err, pn)
	}
	ba := Slide{Type: BeforeAfter, Title: "Confidence", Format: FormatConfidence}
	if err := NormalizeSlideIn(&ba, 0, "fi"); err != nil || ba.ScaleMin != 1 || ba.ScaleMax != 5 || ba.MinLabel != "En lainkaan varma" {
		t.Fatalf("before/after: %v %+v", err, ba)
	}
	bc := Slide{Type: BeforeAfter, Title: "Which", Options: items(3), Correct: []string{"o1"}, ScaleMax: 7}
	if err := NormalizeSlide(&bc, 0); err != nil || bc.Format != FormatChoice || bc.ScaleMax != 0 || len(bc.Correct) != 1 {
		t.Fatalf("choice before/after: %v %+v", err, bc)
	}
	bw := Slide{Type: BestWorst, Title: "Priorities", Options: items(10)}
	if err := NormalizeSlide(&bw, 0); err != nil || bw.SetSize != 4 || bw.Rounds != 5 || bw.MaxLabel != "Most important" {
		t.Fatalf("best-worst: %v %+v", err, bw)
	}
	small := Slide{Type: BestWorst, Title: "All", Options: items(5), Rounds: 9}
	if err := NormalizeSlide(&small, 0); err != nil || small.SetSize != 5 || small.Rounds != 1 {
		t.Fatalf("best-worst all: %v %+v", err, small)
	}
	pw := Slide{Type: Pairwise, Title: "Which", Options: items(4)}
	if err := NormalizeSlide(&pw, 0); err != nil || pw.Rounds != 6 {
		t.Fatalf("pairwise: %v %+v", err, pw)
	}
	mc := Slide{Type: MultipleChoice, Title: "Q", Options: items(2), Confidence: true, Format: "x", Rounds: 3, Preset: "swot"}
	if err := NormalizeSlide(&mc, 0); err != nil || !mc.Confidence || mc.Format != "" || mc.Rounds != 0 || mc.Preset != "" {
		t.Fatalf("confidence on choice: %v %+v", err, mc)
	}
	sc := Slide{Type: Scale, Title: "Q", Options: items(1), Confidence: true}
	if err := NormalizeSlide(&sc, 0); err != nil || sc.Confidence {
		t.Fatalf("confidence kept on scale: %+v", sc)
	}
}

func TestExercise_Boundary(t *testing.T) {
	bad := []Slide{
		{Type: QuadrantNotes, Title: "x", Preset: "nope"},
		{Type: QuadrantNotes, Title: "x", Categories: items(3)},
		{Type: QuadrantNotes, Title: "x", Categories: []Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "c", Label: "C"}, {ID: "d", Image: "/media/abc", Alt: "x"}}},
		{Type: Prediction, Title: "x", Options: items(2)},
		{Type: Prediction, Title: "x", Options: items(2), Correct: []string{"o1", "o2"}},
		{Type: Prediction, Title: "x", Format: FormatNumber, MaxValue: 10},
		{Type: Prediction, Title: "x", Format: "slider"},
		{Type: BeforeAfter, Title: "x", Format: "nope"},
		{Type: BeforeAfter, Title: "x", ScaleMin: 2, ScaleMax: 5},
		{Type: BeforeAfter, Title: "x", Options: items(1)},
		{Type: BeforeAfter, Title: "x", Options: items(3), Correct: []string{"o1", "o2"}},
		{Type: BeforeAfter, Title: "x", Options: items(3), Correct: []string{"zz"}},
		{Type: BestWorst, Title: "x", Options: items(2)},
		{Type: BestWorst, Title: "x", Options: items(10), SetSize: 2},
		{Type: BestWorst, Title: "x", Options: items(10), SetSize: 9},
		{Type: BestWorst, Title: "x", Options: items(10), Rounds: MaxBWRounds + 1},
		{Type: BestWorst, Title: "x", Options: items(MaxExerciseItems + 1)},
		{Type: Pairwise, Title: "x", Options: items(2)},
		{Type: Pairwise, Title: "x", Options: items(3), Rounds: 4},
		{Type: Pairwise, Title: "x", Options: items(20), Rounds: MaxPairRounds + 1},
		{Type: Pairwise, Title: "x", Options: items(3), Rounds: -1},
	}
	for i, s := range bad {
		if err := NormalizeSlide(&s, 0); err == nil {
			t.Errorf("%d: %s accepted: %+v", i, s.Type, s)
		}
	}
}

func TestExercise_Answers(t *testing.T) {
	qn := Slide{Type: QuadrantNotes, Title: "Retro", Preset: "four_ls"}
	if err := NormalizeSlide(&qn, 0); err != nil {
		t.Fatal(err)
	}
	if a, err := NormalizeAnswer(&qn, Answer{Area: "a2", Text: "  Pairing  ", Choices: []string{"x"}}); err != nil || a.Text != "Pairing" || a.Area != "a2" || a.Choices != nil {
		t.Fatalf("note: %v %+v", err, a)
	}
	for _, a := range []Answer{{Area: "zz", Text: "x"}, {Area: "a1", Text: "  "}, {Area: "a1", Text: strings.Repeat("x", 2000)}} {
		if _, err := NormalizeAnswer(&qn, a); err == nil {
			t.Errorf("note accepted: %+v", a)
		}
	}

	pr := Slide{Type: Prediction, Title: "Guess", Options: items(3), Correct: []string{"o2"}}
	_ = NormalizeSlide(&pr, 0)
	if a, err := NormalizeAnswer(&pr, Answer{Choices: []string{"o1"}}); err != nil || a.Choices[0] != "o1" {
		t.Fatalf("prediction: %v", err)
	}
	if a, err := NormalizeAnswer(&pr, Answer{Text: "I was wrong"}); err != nil || a.Text != "I was wrong" {
		t.Fatalf("reflection: %v", err)
	}
	for _, a := range []Answer{{Choices: []string{"o1", "o2"}}, {Text: "x", Choices: []string{"o1"}}, {Text: " "}, {}} {
		if _, err := NormalizeAnswer(&pr, a); err == nil {
			t.Errorf("prediction accepted: %+v", a)
		}
	}
	pn := Slide{Type: Prediction, Title: "How many", MaxValue: 100, CorrectValue: fp(42)}
	_ = NormalizeSlide(&pn, 0)
	if a, err := NormalizeAnswer(&pn, Answer{Number: fp(40)}); err != nil || *a.Number != 40 {
		t.Fatalf("number prediction: %v", err)
	}
	if _, err := NormalizeAnswer(&pn, Answer{Number: fp(400)}); err == nil {
		t.Fatal("out of range accepted")
	}

	ba := Slide{Type: BeforeAfter, Title: "Scale"}
	_ = NormalizeSlide(&ba, 0)
	if a, err := NormalizeAnswer(&ba, Answer{Number: fp(4), Before: &BeforeAfterValue{Choice: "x"}}); err != nil || *a.Number != 4 || a.Before != nil {
		t.Fatalf("before/after: %v %+v", err, a)
	}
	for _, v := range []float64{0, 6, 2.5} {
		if _, err := NormalizeAnswer(&ba, Answer{Number: fp(v)}); err == nil {
			t.Errorf("%v accepted", v)
		}
	}
	if _, err := NormalizeAnswer(&ba, Answer{}); err == nil {
		t.Fatal("empty accepted")
	}
	bc := Slide{Type: BeforeAfter, Title: "Choice", Options: items(3)}
	_ = NormalizeSlide(&bc, 0)
	if _, err := NormalizeAnswer(&bc, Answer{Choices: []string{"o3"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := NormalizeAnswer(&bc, Answer{Choices: []string{"o3", "o1"}}); err == nil {
		t.Fatal("two choices accepted")
	}

	bw := Slide{Type: BestWorst, Title: "P", Options: items(6), SetSize: 3, Rounds: 2}
	_ = NormalizeSlide(&bw, 0)
	ok := Answer{Picks: []BestWorstPick{{Best: "o1", Worst: "o2"}, {Best: "o3", Worst: "o4"}}}
	if _, err := NormalizeAnswer(&bw, ok); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Answer{
		{Picks: ok.Picks[:1]},
		{Picks: []BestWorstPick{{Best: "o1", Worst: "o1"}, {Best: "o3", Worst: "o4"}}},
		{Picks: []BestWorstPick{{Best: "zz", Worst: "o1"}, {Best: "o3", Worst: "o4"}}},
	} {
		if _, err := NormalizeAnswer(&bw, a); err == nil {
			t.Errorf("best-worst accepted: %+v", a)
		}
	}

	pw := Slide{Type: Pairwise, Title: "P", Options: items(3), Rounds: 2}
	_ = NormalizeSlide(&pw, 0)
	if _, err := NormalizeAnswer(&pw, Answer{Pairs: []PairPick{{A: "o1", B: "o2", Winner: "o2"}, {A: "o3", B: "o1", Winner: "o3"}}}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Answer{
		{Pairs: []PairPick{{A: "o1", B: "o2", Winner: "o2"}}},
		{Pairs: []PairPick{{A: "o1", B: "o2", Winner: "o3"}, {A: "o3", B: "o1", Winner: "o3"}}},
		{Pairs: []PairPick{{A: "o1", B: "o2", Winner: "o2"}, {A: "o2", B: "o1", Winner: "o1"}}},
		{Pairs: []PairPick{{A: "o1", B: "o1", Winner: "o1"}, {A: "o3", B: "o1", Winner: "o3"}}},
		{Pairs: []PairPick{{A: "zz", B: "o1", Winner: "o1"}, {A: "o3", B: "o1", Winner: "o3"}}},
	} {
		if _, err := NormalizeAnswer(&pw, a); err == nil {
			t.Errorf("pairwise accepted: %+v", a)
		}
	}
}

func TestExercise_Confidence(t *testing.T) {
	q := Slide{Type: Quiz, Title: "Q", Options: items(2), Correct: []string{"o1"}, Confidence: true}
	if err := NormalizeSlide(&q, 0); err != nil {
		t.Fatal(err)
	}
	if a, err := NormalizeAnswer(&q, Answer{Choices: []string{"o1"}, Confidence: 4}); err != nil || a.Confidence != 4 {
		t.Fatalf("confidence: %v %+v", err, a)
	}
	if a, err := NormalizeAnswer(&q, Answer{Choices: []string{"o1"}}); err != nil || a.Confidence != 0 {
		t.Fatalf("no rating: %v", err)
	}
	for _, c := range []int{-1, 5} {
		if _, err := NormalizeAnswer(&q, Answer{Choices: []string{"o1"}, Confidence: c}); err == nil {
			t.Errorf("confidence %d accepted", c)
		}
	}
	q.Confidence = false
	if a, _ := NormalizeAnswer(&q, Answer{Choices: []string{"o1"}, Confidence: 3}); a.Confidence != 0 {
		t.Fatal("confidence kept when off")
	}
	if !Confident(3) || Confident(2) {
		t.Fatal("confident threshold")
	}
}

func TestExercise_Schedules(t *testing.T) {
	bw := Slide{ID: "s1", Type: BestWorst, Title: "P", Options: items(7), SetSize: 3, Rounds: 7}
	if err := NormalizeSlide(&bw, 0); err != nil {
		t.Fatal(err)
	}
	sets := BestWorstSets(&bw, "p1")
	if len(sets) != 7 {
		t.Fatalf("rounds %d", len(sets))
	}
	cnt := map[string]int{}
	for _, set := range sets {
		seen := map[string]bool{}
		for _, id := range set {
			if seen[id] {
				t.Fatalf("duplicate in set %v", set)
			}
			seen[id] = true
			cnt[id]++
		}
	}
	for _, o := range bw.Options {
		if cnt[o.ID] != 3 {
			t.Fatalf("unbalanced %v", cnt)
		}
	}
	if fmt.Sprint(BestWorstSets(&bw, "p1")) != fmt.Sprint(sets) || fmt.Sprint(BestWorstSets(&bw, "p2")) == fmt.Sprint(sets) {
		t.Fatal("not deterministic per participant")
	}

	pw := Slide{ID: "s2", Type: Pairwise, Title: "P", Options: items(5), Rounds: 10}
	_ = NormalizeSlide(&pw, 0)
	pairs := PairwiseSchedule(&pw, "p1")
	if len(pairs) != 10 {
		t.Fatalf("pairs %d", len(pairs))
	}
	seen := map[[2]string]bool{}
	for _, p := range pairs {
		k := pairKey(p[0], p[1])
		if seen[k] || p[0] == p[1] {
			t.Fatalf("bad pair %v", p)
		}
		seen[k] = true
	}
	part := Slide{ID: "s2", Type: Pairwise, Title: "P", Options: items(6), Rounds: 6}
	_ = NormalizeSlide(&part, 0)
	c := map[string]int{}
	for _, p := range PairwiseSchedule(&part, "p9") {
		c[p[0]]++
		c[p[1]]++
	}
	for _, o := range part.Options {
		if c[o.ID] != 2 {
			t.Fatalf("pairs unbalanced %v", c)
		}
	}
	if BestWorstSets(&pw, "p1") != nil || PairwiseSchedule(&bw, "p1") != nil {
		t.Fatal("schedule for wrong type")
	}
}

// TestExercise_ScheduleParity pins the generator output that
// web/tests/exercises.test.ts expects from its mirror implementation.
func TestExercise_ScheduleParity(t *testing.T) {
	bw := Slide{ID: "slide1", Type: BestWorst, Title: "P", Options: items(6), SetSize: 3, Rounds: 4}
	pw := Slide{ID: "slide2", Type: Pairwise, Title: "P", Options: items(4), Rounds: 4}
	_ = NormalizeSlide(&bw, 0)
	_ = NormalizeSlide(&pw, 0)
	got := fmt.Sprint(BestWorstSets(&bw, "abc"), PairwiseSchedule(&pw, "abc"))
	const want = "[[o2 o3 o5] [o1 o6 o4] [o4 o6 o1] [o5 o3 o2]] [[o4 o2] [o3 o1] [o2 o1] [o3 o4]]"
	if got != want {
		t.Fatalf("schedule changed (update the web test too):\n%s", got)
	}
}

func TestExercise_CheckSchedule(t *testing.T) {
	bw := Slide{ID: "s1", Type: BestWorst, Title: "P", Options: items(6), SetSize: 3, Rounds: 2}
	_ = NormalizeSlide(&bw, 0)
	sets := BestWorstSets(&bw, "p")
	good := Answer{Picks: []BestWorstPick{{Best: sets[0][0], Worst: sets[0][1]}, {Best: sets[1][2], Worst: sets[1][0]}}}
	if err := CheckSchedule(&bw, "p", good); err != nil {
		t.Fatal(err)
	}
	outside := ""
	for _, o := range bw.Options {
		in := false
		for _, id := range sets[0] {
			in = in || id == o.ID
		}
		if !in {
			outside = o.ID
		}
	}
	bad := Answer{Picks: []BestWorstPick{{Best: outside, Worst: sets[0][1]}, good.Picks[1]}}
	if err := CheckSchedule(&bw, "p", bad); err == nil {
		t.Fatal("item outside the set accepted")
	}
	if err := CheckSchedule(&bw, "p", Answer{Picks: good.Picks[:1]}); err == nil {
		t.Fatal("short answer accepted")
	}

	pw := Slide{ID: "s2", Type: Pairwise, Title: "P", Options: items(5), Rounds: 2}
	_ = NormalizeSlide(&pw, 0)
	pairs := PairwiseSchedule(&pw, "p")
	ok := Answer{Pairs: []PairPick{{A: pairs[0][1], B: pairs[0][0], Winner: pairs[0][0]}, {A: pairs[1][0], B: pairs[1][1], Winner: pairs[1][1]}}}
	if err := CheckSchedule(&pw, "p", ok); err != nil {
		t.Fatal(err)
	}
	if err := CheckSchedule(&pw, "other", ok); err == nil {
		// Another participant's schedule differs (with overwhelming
		// probability for these ids).
		t.Log("schedules coincide")
	}
	var foreign [2]string
	mine := map[[2]string]bool{pairKey(pairs[0][0], pairs[0][1]): true, pairKey(pairs[1][0], pairs[1][1]): true}
	for i := range pw.Options {
		for j := i + 1; j < len(pw.Options); j++ {
			if k := pairKey(pw.Options[i].ID, pw.Options[j].ID); !mine[k] {
				foreign = k
			}
		}
	}
	if err := CheckSchedule(&pw, "p", Answer{Pairs: []PairPick{{A: foreign[0], B: foreign[1], Winner: foreign[0]}, ok.Pairs[1]}}); err == nil {
		t.Fatal("pair outside the schedule accepted")
	}
	if err := CheckSchedule(&pw, "p", Answer{}); err == nil {
		t.Fatal("empty accepted")
	}
}

func TestPositioning(t *testing.T) {
	s := Slide{Type: Matrix, Title: "Prioritize", Options: items(2), Preset: "effort_impact", Steps: 5}
	if err := NormalizeSlideIn(&s, 0, "nb"); err != nil {
		t.Fatal(err)
	}
	if s.XLabel != "Innsats" || s.YLabel != "Forventet effekt" || s.XMinLabel != "Lav" || s.YMaxLabel != "Høy" {
		t.Fatalf("preset labels: %+v", s)
	}
	a, err := NormalizeAnswer(&s, Answer{Positions: map[string]Point{"o1": {X: 3.4, Y: 9.9}}})
	if err != nil || a.Positions["o1"] != (Point{X: 2.5, Y: 10}) {
		t.Fatalf("snap: %v %+v", err, a)
	}
	s.Steps = 0
	a, _ = NormalizeAnswer(&s, Answer{Positions: map[string]Point{"o1": {X: 3.44, Y: 9.96}}})
	if a.Positions["o1"] != (Point{X: 3.4, Y: 10}) {
		t.Fatalf("continuous: %+v", a)
	}
	custom := Slide{Type: Matrix, Title: "C", Options: items(1), XLabel: "Mine"}
	if err := NormalizeSlide(&custom, 0); err != nil || custom.XLabel != "Mine" || custom.XMinLabel != "" {
		t.Fatalf("custom: %v %+v", err, custom)
	}
	for _, b := range []Slide{
		{Type: Matrix, Title: "x", Options: items(1), Preset: "nope"},
		{Type: Matrix, Title: "x", Options: items(1), Steps: 1},
		{Type: Matrix, Title: "x", Options: items(1), Steps: MaxMatrixSteps + 1},
		{Type: Matrix, Title: "x", Options: []Option{{ID: "a", Image: "/media/abc"}}},
		{Type: BestWorst, Title: "x", Options: append(items(3), Option{ID: "i", Image: "/media/abc"})},
		{Type: Pairwise, Title: "x", Options: append(items(3), Option{ID: "i", Image: "/media/abc"})},
	} {
		if err := NormalizeSlide(&b, 0); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
	other := Slide{Type: Number, Title: "n", Steps: 4, XMinLabel: "x", Preset: "effort_impact"}
	if err := NormalizeSlide(&other, 0); err != nil || other.Steps != 0 || other.XMinLabel != "" || other.Preset != "" {
		t.Fatalf("not cleared: %+v", other)
	}
	if x, _, ok := PresetAxes("detection_impact", "xx"); !ok || x != "Detection capability" {
		t.Fatal("preset fallback")
	}
	if _, _, ok := PresetAxes("nope", "en"); ok {
		t.Fatal("unknown preset")
	}
	for p, q := range map[Point]int{{X: 1, Y: 9}: 0, {X: 9, Y: 9}: 1, {X: 1, Y: 1}: 2, {X: 9, Y: 1}: 3, {X: 5, Y: 5}: 1} {
		if Quadrant(p) != q {
			t.Errorf("quadrant %v = %d", p, Quadrant(p))
		}
	}
	if len(MatrixPresets) != 10 {
		t.Fatal("presets")
	}
}

func TestMatchImages(t *testing.T) {
	s := Slide{Type: Quiz, QuizKind: QuizMatch, Title: "Match", Options: []Option{
		{ID: "a", Label: "Phishing", MatchImage: "/media/img1", MatchAlt: "A fake login page"},
		{ID: "b", Image: "/media/img2", Alt: "A padlock", Match: "Encryption"},
	}}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	if got := QuizAnswerText(&s, Answer{Buckets: map[string]string{"a": "a", "b": "b"}}); got != "Phishing → A fake login page; A padlock → Encryption" {
		t.Fatalf("text: %q", got)
	}
	for _, b := range []Slide{
		{Type: Quiz, QuizKind: QuizMatch, Title: "x", Options: []Option{{ID: "a", Label: "A", MatchImage: "/media/i"}, {ID: "b", Label: "B", Match: "x"}}},
		{Type: Quiz, QuizKind: QuizMatch, Title: "x", Options: []Option{{ID: "a", Label: "A", MatchImage: "javascript:x", MatchAlt: "x"}, {ID: "b", Label: "B", Match: "x"}}},
		{Type: Quiz, QuizKind: QuizMatch, Title: "x", Options: []Option{{ID: "a", Image: "/media/i", Match: "y"}, {ID: "b", Label: "B", Match: "x"}}},
	} {
		if err := NormalizeSlide(&b, 0); err == nil {
			t.Errorf("accepted %+v", b.Options)
		}
	}
	mc := Slide{Type: MultipleChoice, Title: "x", Options: []Option{{ID: "a", Label: "A", MatchImage: "/media/i", MatchAlt: "y"}}}
	if err := NormalizeSlide(&mc, 0); err != nil || mc.Options[0].MatchImage != "" || mc.Options[0].MatchAlt != "" {
		t.Fatalf("match image kept: %+v", mc.Options)
	}
}

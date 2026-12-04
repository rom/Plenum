package export

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func exercisePres(lang string) *model.Presentation {
	o := func(id, l string) model.Option { return model.Option{ID: id, Label: l} }
	p := &model.Presentation{ID: "p", Title: "Exercises", Settings: model.Settings{Language: lang}, Slides: []model.Slide{
		{ID: "qn", Type: model.QuadrantNotes, Title: "SWOT", Preset: "swot"},
		{ID: "pr", Type: model.Prediction, Title: "Which?", Options: []model.Option{o("a", "A"), o("b", "B")}, Correct: []string{"b"}, Explanation: "B wins"},
		{ID: "pn", Type: model.Prediction, Title: "How many?", Format: model.FormatNumber, MaxValue: 100, CorrectValue: fptr(40), Unit: "kg"},
		{ID: "ba", Type: model.BeforeAfter, Title: "Confidence", Format: model.FormatConfidence},
		{ID: "bc", Type: model.BeforeAfter, Title: "Which is right?", Options: []model.Option{o("a", "A"), o("b", "B")}, Correct: []string{"a"}},
		{ID: "bw", Type: model.BestWorst, Title: "Priorities", Options: []model.Option{o("a", "A"), o("b", "B"), o("c", "C")}},
		{ID: "pw", Type: model.Pairwise, Title: "Prefer", Options: []model.Option{o("a", "A"), o("b", "B"), o("c", "C")}, Rounds: 2},
		{ID: "qc", Type: model.Quiz, Title: "Capital?", Options: []model.Option{o("a", "Stockholm"), o("b", "Oslo")}, Correct: []string{"a"}, Confidence: true},
		{ID: "mx", Type: model.Matrix, Title: "Place", Options: []model.Option{o("a", "Idea")}, Preset: "urgency_importance",
			Quadrants: []string{"Plan", "Do", "Drop", "Delegate"}},
	}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func exerciseResults() map[string]*live.Results {
	return map[string]*live.Results{
		"qn": {Respondents: 2, Areas: []live.AreaCount{{ID: "a1", Label: "Strengths", Count: 1}, {ID: "a2", Label: "Weaknesses"}, {ID: "a3", Label: "Opportunities"}, {ID: "a4", Label: "Threats", Count: 1}},
			Entries: []live.EntryView{{ID: "e1", Body: "Team", Area: "a1", Status: "visible"}, {ID: "e2", Body: "Pending", Area: "a1", Status: "pending"}, {ID: "e3", Body: "Cuts", Area: "a4"}}},
		"pr": {Respondents: 3, Prediction: &live.PredictionResult{Format: "choice", Phase: "reflect", Count: 3, Right: ip(2), Reflections: 1,
			Options: []live.OptionResult{{ID: "a", Label: "A", Count: 1, Percent: 33.3}, {ID: "b", Label: "B", Count: 2, Percent: 66.7, Correct: true}}},
			Entries: []live.EntryView{{ID: "r1", Body: "I was surprised"}}},
		"pn": {Respondents: 2, Prediction: &live.PredictionResult{Format: "number", Count: 2, Number: &live.NumberResult{Count: 2, Mean: 45, Median: 45, Min: 40, Max: 50, Correct: fptr(40)}}},
		"ba": {Respondents: 6, Shift: &live.ShiftResult{Format: "confidence", Paired: 5, MinGroup: 5,
			Before: live.PhaseDist{Count: 6, Counts: []int{1, 2, 2, 1, 0}, Mean: fptr(2.5)}, After: live.PhaseDist{Count: 5, Counts: []int{0, 0, 2, 2, 1}, Mean: fptr(3.8)},
			Changed: ip(4), Up: ip(4), Same: ip(1), Down: ip(0), MeanShift: fptr(1.4)}},
		"bc": {Respondents: 2, Shift: &live.ShiftResult{Format: "choice", Paired: 2, MinGroup: 5, Suppressed: true,
			Before: live.PhaseDist{Count: 2, Counts: []int{1, 1}, Correct: ip(1)}, After: live.PhaseDist{Count: 2, Counts: []int{2, 0}, Correct: ip(2)}}},
		"bw": {Respondents: 2, BestWorst: []live.BWResult{{ID: "a", Label: "A", Shown: 2, Best: 2, Score: 1}, {ID: "c", Label: "C", Shown: 2}, {ID: "b", Label: "B", Shown: 2, Worst: 2, Score: -1}}},
		"pw": {Respondents: 2, Pairwise: []live.PairResult{{ID: "a", Label: "A", Wins: 2, Comparisons: 2, WinRate: 100, Strength: 60}, {ID: "b", Label: "B", Comparisons: 2, Strength: 40}}},
		"qc": {Respondents: 2, Options: []live.OptionResult{{ID: "a", Label: "Stockholm", Count: 1, Percent: 50, Correct: true}, {ID: "b", Label: "Oslo", Count: 1, Percent: 50}},
			Confidence: &live.ConfidenceResult{Rated: 2, Levels: []int{0, 0, 1, 1}, Options: []live.OptionConfidence{{ID: "a", Count: 1, Mean: 4}, {ID: "b", Count: 1, Mean: 3}},
				Grid: &live.ConfidenceGrid{ConfidentRight: 1, ConfidentWrong: 1}}},
		"mx": {Respondents: 2, Matrix: []live.MatrixResult{{ID: "a", Label: "Idea", X: 2.5, Y: 8, Count: 2, XQ1: 2, XQ3: 3, YQ1: 7.5, YQ3: 8.5}},
			Plane: &live.PlaneResult{Dots: []live.PlaneDot{{Item: "a", X: 2, Y: 7.5}, {Item: "a", X: 3, Y: 8.5}}, Quadrants: []int{2, 0, 0, 0}}},
	}
}

func TestBuild_Exercises(t *testing.T) {
	p := exercisePres("en")
	res := &store.Results{
		Responses: []store.Response{
			{SlideID: "pr", ParticipantID: "x", Answer: model.Answer{Choices: []string{"b"}}},
			{SlideID: "pn", ParticipantID: "x", Answer: model.Answer{Number: fptr(42)}},
			{SlideID: "ba", ParticipantID: "x", Answer: model.Answer{Before: &model.BeforeAfterValue{Number: fptr(2)}, After: &model.BeforeAfterValue{Number: fptr(4)}}},
			{SlideID: "bc", ParticipantID: "x", Answer: model.Answer{Before: &model.BeforeAfterValue{Choice: "b"}}},
			{SlideID: "bw", ParticipantID: "x", Answer: model.Answer{Picks: []model.BestWorstPick{{Best: "a", Worst: "b"}}}},
			{SlideID: "pw", ParticipantID: "x", Answer: model.Answer{Pairs: []model.PairPick{{A: "a", B: "c", Winner: "c"}}}},
			{SlideID: "qc", ParticipantID: "x", Answer: model.Answer{Choices: []string{"a"}, Confidence: 3}},
		},
		Entries: []store.Entry{{SlideID: "qn", ParticipantID: "x", Body: "Strong team", Tag: "a1", Status: "visible"}, {SlideID: "pr", ParticipantID: "x", Body: "Hmm", Status: "visible"}},
	}
	sheets := Build(p, res, map[string]int{}, exerciseResults())
	join := func(s Sheet) string {
		var b strings.Builder
		for _, r := range s.Rows {
			b.WriteString(strings.Join(r, "|") + "\n")
		}
		return b.String()
	}
	sum, resp, texts := join(sheets[0]), join(sheets[1]), join(sheets[2])
	for _, want := range []string{"quadrant_notes|SWOT|Strengths|1", "prediction|Which?|B ✓|2||66.7", "Predicted correctly|2", "Reflections|1",
		"Actual value||40 kg", "Before: 2|2", "Before: mean|6|2.5", "Mean change|5|1.4", "After: correct ✓|2", "Changes hidden (fewer than 5)",
		"A (best 2, worst 0)|2|1", "A (2 of 2)|2|60|100", "Confidence 3/4|1", "Confidence: Stockholm|1|4", "Confident but wrong|1",
		"Idea|2|x 25, y 80", "Quadrant: Plan|2"} {
		if !strings.Contains(sum, want) {
			t.Errorf("summary missing %q:\n%s", want, sum)
		}
	}
	for _, want := range []string{"|B|", "42 kg", "before: 2; after: 4", "before: B; after: –", "1. best A, worst B", "A vs C → C", "Stockholm (confidence 3/4)"} {
		if !strings.Contains(resp, want) {
			t.Errorf("responses missing %q:\n%s", want, resp)
		}
	}
	if !strings.Contains(texts, "[Strengths] Strong team") || !strings.Contains(texts, "|Hmm|") {
		t.Errorf("texts:\n%s", texts)
	}
}

func TestReport_Exercises(t *testing.T) {
	if exerciseLabelsFor("xx").Before != "Before" {
		t.Fatal("label fallback")
	}
	for _, lang := range []string{"en", "sv", "nb", "da", "fi"} {
		p := exercisePres(lang)
		rep := BuildReport(ReportInput{Presentation: p, Results: exerciseResults(), Participants: 6, Now: time.Unix(0, 0)})
		if len(rep.Slides) != len(p.Slides) {
			t.Fatalf("%s: slides %d", lang, len(rep.Slides))
		}
		AddDataTables(rep)
		for _, w := range []func(*bytes.Buffer) error{
			func(b *bytes.Buffer) error { return WritePDF(b, rep) },
			func(b *bytes.Buffer) error { return WritePPTX(b, rep) },
			func(b *bytes.Buffer) error { return WriteMarkdown(b, rep) },
		} {
			var b bytes.Buffer
			if err := w(&b); err != nil || b.Len() == 0 {
				t.Fatalf("%s: write: %v", lang, err)
			}
		}
	}
	rep := BuildReport(ReportInput{Presentation: exercisePres("en"), Results: exerciseResults(), Participants: 6, Now: time.Unix(0, 0)})
	var md bytes.Buffer
	if err := WriteMarkdown(&md, rep); err != nil {
		t.Fatal(err)
	}
	s := md.String()
	for _, want := range []string{"Strengths", "Team", "Predicted correctly", "I was surprised", "B wins", "Mean change", "Changes are hidden for fewer than 5",
		"Best − worst", "Strength", "Confident but wrong", "Middle half (x, y)", "20–30, 75–85", "Placements per quadrant"} {
		if !strings.Contains(s, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
	if strings.Contains(s, "Pending") {
		t.Error("pending note in report")
	}
}

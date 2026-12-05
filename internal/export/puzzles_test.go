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

func puzzlePres(lang string) *model.Presentation {
	o := func(id, l, m string) model.Option { return model.Option{ID: id, Label: l, Match: m} }
	p := &model.Presentation{ID: "p", Title: "Puzzles", Settings: model.Settings{Language: lang}, Slides: []model.Slide{
		{ID: "cw", Type: model.Crossword, Title: "Capitals", Options: []model.Option{o("no", "Norway", "Oslo"), o("se", "Sweden", "Stockholm")}},
		{ID: "bg", Type: model.Bingo, Title: "Bingo", CardSize: 3, Options: []model.Option{o("a", "Synergy", ""), o("b", "Agile", ""), o("c", "Pivot", ""),
			o("d", "Scale", ""), o("e", "Cloud", ""), o("f", "Lean", ""), o("g", "Disrupt", ""), o("h", "Growth", ""), o("i", "Impact", "")}},
		{ID: "ws", Type: model.WordSearch, Title: "Find", GridSize: 6, Options: []model.Option{o("w1", "fika", ""), o("w2", "bulle", "")}},
		{ID: "ng", Type: model.Nonogram, Title: "Pic", NonoPicture: "heart"},
		{ID: "sd", Type: model.Sudoku, Title: "Digits", SudokuSize: 4, SudokuGivens: "1234341221434000"},
		{ID: "jg", Type: model.Jigsaw, Title: "Boat", Image: "/media/aaaaaaaaaaaaaaaa", ImageAlt: "A red boat", JigsawSize: 3},
	}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func puzzleResults() map[string]*live.Results {
	return map[string]*live.Results{
		"cw": {Respondents: 2, Puzzle: &live.PuzzleResult{Players: 2, Need: 1, Completed: 1,
			Parts:     []live.PuzzlePart{{ID: "no", Label: "Norway", Count: 2, Shown: true, Value: "OSLO"}, {ID: "se", Label: "Sweden", Count: 1, Shown: true}},
			Finishers: []live.Finisher{{Name: "Ada", Ms: 75000}}}},
		"bg": {Respondents: 2, Puzzle: &live.PuzzleResult{Players: 2, Completed: 1, CardSize: 3, Mode: "classic",
			Parts:     []live.PuzzlePart{{ID: "a", Label: "Synergy", Count: 1, Called: true}, {ID: "b", Label: "Agile", Count: 2}},
			Finishers: []live.Finisher{{Name: "Bo", Ms: 3000}}}},
		"ws": {Respondents: 2, Puzzle: &live.PuzzleResult{Players: 2, Completed: 1,
			Parts:     []live.PuzzlePart{{ID: "w1", Label: "fika", Count: 2, Shown: true}, {ID: "w2", Label: "bulle", Count: 1}},
			Finishers: []live.Finisher{{Name: "Cy", Ms: 61000}}}},
		"jg": {Respondents: 2, Puzzle: &live.PuzzleResult{Players: 2, Completed: 1, Size: 3,
			Parts:     []live.PuzzlePart{{ID: "0", Label: "0", Count: 2}, {ID: "1", Label: "1", Count: 1}, {ID: "2", Label: "2"}, {ID: "3", Label: "3"}, {ID: "4", Label: "4"}, {ID: "5", Label: "5"}, {ID: "6", Label: "6"}, {ID: "7", Label: "7"}, {ID: "8", Label: "8", Count: 1}},
			Finishers: []live.Finisher{{Name: "Di", Ms: 42000}}}},
		"ng": {Respondents: 2, Puzzle: &live.PuzzleResult{Players: 2, Completed: 1,
			Parts:     []live.PuzzlePart{{ID: "1", Label: "1,2", Count: 2, Shown: true}, {ID: "2", Label: "1,3", Count: 1}},
			Finishers: []live.Finisher{{Name: "Fi", Ms: 90000}}}},
		"sd": {Respondents: 2, Puzzle: &live.PuzzleResult{Players: 2, Completed: 1,
			Parts:     []live.PuzzlePart{{ID: "13", Label: "4,2", Count: 2, Shown: true}, {ID: "14", Label: "4,3", Count: 1, Shown: true}, {ID: "15", Label: "4,4", Count: 1, Shown: true}},
			Finishers: []live.Finisher{{Name: "Ed", Ms: 30000}}}},
	}
}

func TestBuild_Puzzles(t *testing.T) {
	p := puzzlePres("en")
	res := &store.Results{Responses: []store.Response{
		{SlideID: "cw", ParticipantID: "x", Answer: model.Answer{Clues: map[string]string{"no": "oslo", "se": "stokholm"}, Solved: []string{"no"}}},
		{SlideID: "bg", ParticipantID: "x", Answer: model.Answer{Marks: []string{"a", "pool-1"}, Bingo: true}},
		{SlideID: "ws", ParticipantID: "x", Answer: model.Answer{Solved: []string{"w2", "pool-2"}}},
		{SlideID: "jg", ParticipantID: "x", Answer: model.Answer{Solved: []string{"0", "1"}, StartAt: 1000, DoneAt: 43000}},
		{SlideID: "jg", ParticipantID: "y", Answer: model.Answer{Solved: []string{"0"}}},
		{SlideID: "ng", ParticipantID: "x", Answer: model.Answer{Cells: []int{0, 1, 1, 2}, Checks: 2}},
		{SlideID: "sd", ParticipantID: "x", Answer: model.Answer{Cells: []int{1, 2, 3, 4, 3, 4, 1, 2, 2, 1, 4, 3, 4, 3, 0, 0}}},
		{SlideID: "sd", ParticipantID: "y", Answer: model.Answer{Cells: []int{1, 2, 3, 4, 3, 4, 1, 2, 2, 1, 4, 3, 4, 3, 2, 1}, StartAt: 1000, DoneAt: 31000}},
	}}
	sheets := Build(p, res, map[string]int{}, puzzleResults())
	var b strings.Builder
	for _, s := range sheets[:2] {
		for _, r := range s.Rows {
			b.WriteString(strings.Join(r, "|") + "\n")
		}
	}
	all := b.String()
	for _, want := range []string{"crossword|Capitals|Completed|1||50", "Norway|2||100", "Synergy (called)|1", "Norway: oslo ✓; Sweden: stokholm ✗", "Synergy; pool-1; BINGO", "bulle; pool-2", "word_search|Find|fika|2||100", "jigsaw|Boat|piece 1,1|2||100", "2/9 ✓ 0:42", "1/9 ✗", "sudoku|Digits|cell 4,2|2||100", "14/16 ✗", "16/16 ✓ 0:30", "nonogram|Pic|cell 1,2|2||100", "2 ■ ✗; checks: 2"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q:\n%s", want, all)
		}
	}
}

func TestReport_Puzzles(t *testing.T) {
	if puzzleLabelsFor("xx").Players != "Players" || durationText(75000) != "1:15" {
		t.Fatal("helpers")
	}
	if crosswordRows(nil) != nil || puzzleBlocks(&model.Slide{Type: model.Bingo}, &live.Results{}, reportLabels["en"], "en") != nil {
		t.Fatal("empty")
	}
	for _, lang := range []string{"en", "sv", "nb", "da", "fi"} {
		rep := BuildReport(ReportInput{Presentation: puzzlePres(lang), Results: puzzleResults(), Participants: 2, Now: time.Unix(0, 0)})
		AddDataTables(rep)
		for _, w := range []func(*bytes.Buffer) error{
			func(b *bytes.Buffer) error { return WritePDF(b, rep) },
			func(b *bytes.Buffer) error { return WritePPTX(b, rep) },
			func(b *bytes.Buffer) error { return WriteMarkdown(b, rep) },
		} {
			var b bytes.Buffer
			if err := w(&b); err != nil || b.Len() == 0 {
				t.Fatalf("%s: %v", lang, err)
			}
		}
	}
	rep := BuildReport(ReportInput{Presentation: puzzlePres("en"), Results: puzzleResults(), Participants: 2, Now: time.Unix(0, 0)})
	var md bytes.Buffer
	if err := WriteMarkdown(&md, rep); err != nil {
		t.Fatal(err)
	}
	s := md.String()
	for _, want := range []string{"Crossword", "Solved by", "Stockholm", "Finished first", "Ada", "1:15", "Bingo winners", "Synergy ✓", "Marked by", "Letter grid", "Found by", "Cy", "1:01", "Picture", "A red boat", "Pieces placed correctly", "2 (100", "Di", "0:42", "Solution", "Right digits", "Ed", "0:30", "Column clues", "Filled by", "■", "2 2", "Fi", "1:30", "| S | T | O | C | K |", "| 2 (100 %) | 1 (50 %) | 0 (0 %) |", "| 1 | 2 | 3 | 4 |", "| · | · | · | · |"} {
		if !strings.Contains(s, want) {
			t.Errorf("markdown missing %q\n%s", want, s)
		}
	}
}

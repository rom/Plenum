package live

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

func puzzleDeck() *model.Presentation {
	terms := func(n int) []model.Option {
		out := make([]model.Option, n)
		for i := range out {
			out[i] = opt(fmt.Sprintf("t%d", i), fmt.Sprintf("Term %d", i))
		}
		return out
	}
	clue := func(id, c, a string) model.Option { return model.Option{ID: id, Label: c, Match: a} }
	p := &model.Presentation{ID: "pz", Title: "Puzzles", Code: "424242", Settings: model.Settings{Nicknames: true, ResultsOnPhones: true},
		Slides: []model.Slide{
			{ID: "cw", Type: model.Crossword, Title: "Capitals", Options: []model.Option{clue("no", "Norway", "Oslo"), clue("se", "Sweden", "Stockholm"), clue("dk", "Denmark", "København")}},
			{ID: "bg", Type: model.Bingo, Title: "Bingo", CardSize: 3, Options: terms(9)},
			{ID: "bz", Type: model.Bingo, Title: "Buzz", CardSize: 3, FreeCenter: true, BingoMode: model.BingoBuzzword, Options: terms(10)},
			{ID: "wc", Type: model.WordCloud, Title: "Words", MaxEntries: 3},
			{ID: "bp", Type: model.Bingo, Title: "Pool", CardSize: 3, BingoMode: model.BingoBuzzword, PoolFrom: "wc", Options: terms(2)},
			{ID: "ws", Type: model.WordSearch, Title: "Find", GridSize: 8, SolveShare: 50, Options: []model.Option{opt("w1", "fika"), opt("w2", "smörgås"), opt("w3", "älg")}},
			{ID: "wp", Type: model.WordSearch, Title: "Pool search", GridSize: 6, PoolFrom: "wc", Options: []model.Option{opt("w1", "hav")}},
			{ID: "jg", Type: model.Jigsaw, Title: "Picture", Image: "/media/aaaaaaaaaaaaaaaa", ImageAlt: "A boat", JigsawSize: 3, Points: 1000},
			{ID: "jr", Type: model.Jigsaw, Title: "Turned", Image: "/media/aaaaaaaaaaaaaaaa", ImageAlt: "A boat", JigsawSize: 3, Rotation: true, Points: 500, Timer: 100},
			{ID: "sd", Type: model.Sudoku, Title: "Sudoku", SudokuSize: 4, SudokuGivens: "1234341221434000", Points: 100},
			{ID: "ng", Type: model.Nonogram, Title: "Picture", NonoRows: 5, NonoCols: 5, NonoCells: strings.Repeat("11000", 5), NonoCheck: true, Points: 1000,
				NonoColors: []string{"#112233", "#112233", "", "", "", "#112233", "#112233", "", "", "", "#112233", "#112233", "", "", "", "#112233", "#112233", "", "", "", "#112233", "#112233", "", "", ""}},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestPuzzles_Crossword(t *testing.T) {
	_, s, ck, _ := started(t, puzzleDeck())
	pids := join(t, s, 3)
	// Phones get the grid without its letters, and no answers.
	pub := s.ParticipantSnapshot()
	if pub.Slide.Crossword == nil || len(pub.Slide.Crossword.Entries) != 3 {
		t.Fatalf("grid %+v", pub.Slide)
	}
	for _, e := range pub.Slide.Crossword.Entries {
		if e.Answer != "" {
			t.Fatal("letters leaked")
		}
	}
	for _, o := range pub.Slide.Options {
		if o.Match != "" {
			t.Fatal("answer leaked")
		}
	}
	rc, err := s.Respond(pids[0], "cw", model.Answer{Clues: map[string]string{"no": "oslo", "se": "stokholm"}})
	if err != nil || rc.Answer == nil || strings.Join(rc.Answer.Solved, ",") != "no" || rc.Answer.DoneAt != 0 {
		t.Fatalf("%v %+v", err, rc.Answer)
	}
	ck.add(5 * time.Second)
	// Answers merge: one clue at a time, and an empty answer clears one.
	rc, _ = s.Respond(pids[0], "cw", model.Answer{Clues: map[string]string{"se": "Stock-holm", "dk": "kobenhavn"}})
	if strings.Join(rc.Answer.Solved, ",") != "no,se" || rc.Answer.Clues["no"] != "oslo" {
		t.Fatalf("%+v", rc.Answer)
	}
	ck.add(5 * time.Second)
	rc, _ = s.Respond(pids[0], "cw", model.Answer{Clues: map[string]string{"dk": "KØBENHAVN"}})
	if len(rc.Answer.Solved) != 3 || rc.Answer.DoneAt == 0 {
		t.Fatalf("complete %+v", rc.Answer)
	}
	respondOK(t, s, pids[1], "cw", model.Answer{Clues: map[string]string{"no": "Oslo"}})
	rc, _ = s.Respond(pids[1], "cw", model.Answer{Clues: map[string]string{"no": ""}})
	if len(rc.Answer.Solved) != 0 {
		t.Fatalf("cleared %+v", rc.Answer)
	}
	pr := s.Snapshot().Results.Puzzle
	if pr.Players != 2 || pr.Need != 1 || pr.Completed != 1 || len(pr.Finishers) != 1 || pr.Finishers[0].Ms != 10000 {
		t.Fatalf("board %+v", pr)
	}
	for _, p := range pr.Parts {
		if !p.Shown || p.Value == "" || p.Count != 1 {
			t.Fatalf("part %+v", p)
		}
	}
	// A share of 100 % needs every player.
	s.mu.Lock()
	s.pres.Slides[0].SolveShare = 100
	s.mu.Unlock()
	pr = s.Snapshot().Results.Puzzle
	if pr.Need != 2 || pr.Parts[0].Shown || pr.Parts[0].Value != "" {
		t.Fatalf("share %+v", pr)
	}
	for _, e := range pr.Crossword.Entries {
		if e.Answer != "" {
			t.Fatal("unsolved letters on the board")
		}
	}
	// The reveal shows everything and closes answers.
	if err := s.Control(Control{Action: "puzzle_reveal"}); err != nil {
		t.Fatal(err)
	}
	pr = s.Snapshot().Results.Puzzle
	if !pr.Revealed || !pr.Parts[1].Shown {
		t.Fatalf("revealed %+v", pr)
	}
	if pub := s.ParticipantSnapshot(); !pub.Slide.Revealed || pub.Slide.Crossword.Entries[0].Answer == "" {
		t.Fatalf("phones after reveal %+v", pub.Slide)
	}
	if _, err := s.Respond(pids[2], "cw", model.Answer{Clues: map[string]string{"no": "oslo"}}); !errors.Is(err, ErrLocked) {
		t.Fatalf("after reveal: %v", err)
	}
	if err := s.Control(Control{Action: "bingo_call"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("call on a crossword: %v", err)
	}
	if err := s.Control(Control{Action: "puzzle_reveal", Status: "off"}); err != nil || s.Snapshot().Results.Puzzle.Revealed {
		t.Fatal("hide again", err)
	}
	if _, err := s.Respond(pids[2], "cw", model.Answer{Clues: map[string]string{"xx": "oslo"}}); !model.IsValidation(err) {
		t.Fatalf("unknown clue: %v", err)
	}
	// Reset starts over.
	if err := s.Control(Control{Action: "reset"}); err != nil {
		t.Fatal(err)
	}
	if pr := s.Snapshot().Results.Puzzle; pr.Players != 0 || pr.Completed != 0 {
		t.Fatalf("reset %+v", pr)
	}
}

func TestPuzzles_ClassicBingo(t *testing.T) {
	_, s, ck, _ := started(t, puzzleDeck())
	pids := join(t, s, 2)
	goTo(t, s, "bg")
	sl, _ := s.pres.SlideByID("bg")
	card := model.BingoCard(sl, pids[0])
	row := card[:3]
	// Marks must be on the participant's own card.
	other := ""
	for _, o := range sl.Options {
		if !strings.Contains(strings.Join(card, ","), o.ID) {
			other = o.ID
		}
	}
	if other != "" {
		if _, err := s.Respond(pids[0], "bg", model.Answer{Marks: []string{other}}); !model.IsValidation(err) {
			t.Fatalf("foreign mark: %v", err)
		}
	}
	// A claim before the terms are called is refused, the marks kept.
	rc, err := s.Respond(pids[0], "bg", model.Answer{Marks: row, Bingo: true})
	if err != nil || rc.Answer.Bingo || len(rc.Answer.Marks) != 3 {
		t.Fatalf("early claim %v %+v", err, rc.Answer)
	}
	for _, id := range row[:2] {
		if err := s.Control(Control{Action: "bingo_call", Target: id}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Control(Control{Action: "bingo_call", Target: row[0]}); !errors.Is(err, ErrBadAction) {
		t.Fatal("called twice")
	}
	if err := s.Control(Control{Action: "bingo_call", Target: "nope"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("unknown term")
	}
	if rc, _ := s.Respond(pids[0], "bg", model.Answer{Marks: row, Bingo: true}); rc.Answer.Bingo {
		t.Fatal("one square not called")
	}
	if err := s.Control(Control{Action: "bingo_call", Target: row[2]}); err != nil {
		t.Fatal(err)
	}
	ck.add(time.Second)
	rc, _ = s.Respond(pids[0], "bg", model.Answer{Marks: row, Bingo: true})
	if !rc.Answer.Bingo || rc.Answer.DoneAt == 0 {
		t.Fatalf("bingo %+v", rc.Answer)
	}
	// Unmarking later keeps the win.
	if rc, _ := s.Respond(pids[0], "bg", model.Answer{Marks: row[:1]}); !rc.Answer.Bingo {
		t.Fatal("win lost")
	}
	// Random calls pick terms not called yet, then run out.
	for i := 0; i < 6; i++ {
		if err := s.Control(Control{Action: "bingo_call"}); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := s.Control(Control{Action: "bingo_call"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("all called")
	}
	if err := s.Control(Control{Action: "bingo_uncall", Target: row[0]}); err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "bingo_uncall", Target: row[0]}); !errors.Is(err, ErrBadAction) {
		t.Fatal("uncall twice")
	}
	if err := s.Control(Control{Action: "puzzle_reveal"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("no reveal on bingo")
	}
	pr := s.Snapshot().Results.Puzzle
	if pr.CardSize != 3 || pr.Mode != model.BingoClassic || len(pr.Called) != 8 || pr.Completed != 1 || pr.Finishers[0].Name == "" {
		t.Fatalf("board %+v", pr)
	}
	marked := 0
	for _, p := range pr.Parts {
		marked += p.Count
	}
	if marked != 1 {
		t.Fatalf("heat %+v", pr.Parts)
	}
	if pub := s.ParticipantSnapshot(); len(pub.Slide.Called) != 8 || pub.Slide.CardSize != 3 {
		t.Fatalf("phones %+v", pub.Slide)
	}
}

func TestPuzzles_BuzzwordAndPool(t *testing.T) {
	_, s, _, _ := started(t, puzzleDeck())
	pids := join(t, s, 3)
	goTo(t, s, "bz")
	sl, _ := s.pres.SlideByID("bz")
	card := model.BingoCard(sl, pids[0])
	// Buzzword bingo: no calling, the centre is free.
	if err := s.Control(Control{Action: "bingo_call"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("no calls in buzzword bingo")
	}
	col := []string{card[1], card[7]} // middle column through the free centre
	rc, err := s.Respond(pids[0], "bz", model.Answer{Marks: col, Bingo: true})
	if err != nil || !rc.Answer.Bingo {
		t.Fatalf("%v %+v", err, rc)
	}

	// The pool slide takes the most frequent words of the word cloud.
	goTo(t, s, "wc")
	respondOK(t, s, pids[0], "wc", model.Answer{Words: []string{"synergy", "agile"}})
	respondOK(t, s, pids[1], "wc", model.Answer{Words: []string{"agile", "pivot"}})
	respondOK(t, s, pids[2], "wc", model.Answer{Words: []string{"agile", "synergy", "term 0"}})
	goTo(t, s, "bp")
	pub := s.ParticipantSnapshot()
	var labels []string
	for _, o := range pub.Slide.Options {
		labels = append(labels, o.Label)
	}
	if strings.Join(labels, ",") != "agile,synergy,pivot,term 0,Term 1" {
		t.Fatalf("pool %v", labels)
	}
	// Later words do not change the cards.
	goTo(t, s, "wc")
	respondOK(t, s, pids[1], "wc", model.Answer{Words: []string{"blockchain"}})
	goTo(t, s, "bp")
	if n := len(s.ParticipantSnapshot().Slide.Options); n != 5 {
		t.Fatalf("pool changed: %d", n)
	}
	sl2 := s.puzzleSlideLocked("bp")
	card = model.BingoCard(sl2, pids[2])
	free := 0
	for _, id := range card {
		if id == "" {
			free++
		}
	}
	if free != 4 {
		t.Fatalf("short pool card %v", card)
	}
	var marks []string
	for _, id := range card {
		if id != "" {
			marks = append(marks, id)
		}
	}
	rc, err = s.Respond(pids[2], "bp", model.Answer{Marks: marks, Bingo: true})
	if err != nil || !rc.Answer.Bingo {
		t.Fatalf("pool bingo %v %+v", err, rc)
	}
	if s.Snapshot().Slide.Options[0].Label != "agile" {
		t.Fatal("presenter sees the pool")
	}
	// Reset unfreezes the pool.
	if err := s.Control(Control{Action: "reset"}); err != nil {
		t.Fatal(err)
	}
	if n := len(s.ParticipantSnapshot().Slide.Options); n != 6 {
		t.Fatalf("refrozen pool: %d", n)
	}
}

func (s *Session) puzzleSlideLocked(id string) *model.Slide {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, _ := s.pres.SlideByID(id)
	return s.puzzleSlide(sl)
}

func TestPuzzles_Helpers(t *testing.T) {
	if need(0, 10) != 1 || need(50, 3) != 2 || need(100, 0) != 1 || need(30, 10) != 3 {
		t.Fatal("need")
	}
	if itoa(0) != "0" || itoa(120) != "120" {
		t.Fatal("itoa")
	}
	opts := poolOptions([]string{"A", "b"}, []model.Option{opt("pool-1", "c"), opt("x", "a"), opt("y", "d")}, model.MaxBingoTerms)
	if len(opts) != 3 || opts[2].ID != "y" {
		t.Fatalf("%+v", opts)
	}
}

func TestPuzzles_WordSearch(t *testing.T) {
	_, s, ck, _ := started(t, puzzleDeck())
	pids := join(t, s, 3)
	goTo(t, s, "ws")
	sl, _ := s.pres.SlideByID("ws")
	place := map[string]model.WordPlace{}
	for _, w := range sl.WordGrid.Words {
		place[w.ID] = w
	}
	// Phones get the letters, not where the words lie.
	pub := s.ParticipantSnapshot()
	if pub.Slide.WordGrid == nil || len(pub.Slide.WordGrid.Rows) != 8 || len(pub.Slide.WordGrid.Words) != 0 {
		t.Fatalf("public grid %+v", pub.Slide.WordGrid)
	}
	w1, w2, w3 := place["w1"], place["w2"], place["w3"]
	// A wrong find is dropped; a find either way round counts.
	rc, err := s.Respond(pids[0], "ws", model.Answer{Finds: []model.GridFind{{Row: w1.Row2, Col: w1.Col2, Row2: w1.Row, Col2: w1.Col}, {Row: 0, Col: 0, Row2: 0, Col2: 1}}})
	if err != nil || strings.Join(rc.Answer.Solved, ",") != "w1" || len(rc.Answer.Finds) != 1 || rc.Answer.Finds[0].Word != "w1" {
		t.Fatalf("%v %+v", err, rc.Answer)
	}
	ck.add(4 * time.Second)
	// The typed alternative: a word and the cell where it starts.
	rc, _ = s.Respond(pids[0], "ws", model.Answer{Finds: []model.GridFind{{Word: "w2", Row: w2.Row, Col: w2.Col}, {Row: w3.Row, Col: w3.Col, Row2: w3.Row2, Col2: w3.Col2}}})
	if strings.Join(rc.Answer.Solved, ",") != "w1,w2,w3" || rc.Answer.DoneAt == 0 {
		t.Fatalf("all found %+v", rc.Answer)
	}
	respondOK(t, s, pids[1], "ws", model.Answer{Finds: []model.GridFind{{Row: w2.Row, Col: w2.Col, Row2: w2.Row2, Col2: w2.Col2}}})
	pr := s.Snapshot().Results.Puzzle
	// Half of the two players must find a word before it is shown.
	if pr.Need != 1 || pr.Completed != 1 || len(pr.WordGrid.Words) != 3 || pr.Parts[1].Count != 2 || pr.Finishers[0].Ms != 4000 {
		t.Fatalf("board %+v", pr)
	}
	if err := s.Control(Control{Action: "puzzle_reveal"}); err != nil {
		t.Fatal(err)
	}
	if len(s.ParticipantSnapshot().Slide.WordGrid.Words) != 3 {
		t.Fatal("revealed grid")
	}
	if _, err := s.Respond(pids[2], "ws", model.Answer{Finds: []model.GridFind{{Row: 0, Col: 0, Row2: 0, Col2: 1}}}); !errors.Is(err, ErrLocked) {
		t.Fatalf("after the reveal: %v", err)
	}

	// A pooled word search builds its grid from the word cloud's words.
	goTo(t, s, "wc")
	respondOK(t, s, pids[0], "wc", model.Answer{Words: []string{"fjord", "no way at all", "r2d2"}})
	respondOK(t, s, pids[1], "wc", model.Answer{Words: []string{"fjord", "sauna", "lingonberry"}})
	goTo(t, s, "wp")
	pub = s.ParticipantSnapshot()
	var labels []string
	for _, o := range pub.Slide.Options {
		labels = append(labels, o.Label)
	}
	if strings.Join(labels, ",") != "fjord,sauna,hav" || len(pub.Slide.WordGrid.Rows) != 6 || len(pub.Slide.WordGrid.Words) != 0 {
		t.Fatalf("pool words %v %+v", labels, pub.Slide.WordGrid)
	}
	eff := s.puzzleSlideLocked("wp")
	if len(eff.WordGrid.Words) != 3 {
		t.Fatalf("pool grid %+v", eff.WordGrid)
	}
	p := eff.WordGrid.Words[0]
	rc, err = s.Respond(pids[2], "wp", model.Answer{Finds: []model.GridFind{{Row: p.Row, Col: p.Col, Row2: p.Row2, Col2: p.Col2}}})
	if err != nil || len(rc.Answer.Solved) != 1 {
		t.Fatalf("pool find %v %+v", err, rc)
	}
}

func TestPuzzles_PoolGrid(t *testing.T) {
	// Words that do not fit are left out; no words leave a filler grid.
	sl := &model.Slide{Type: model.WordSearch, GridSize: 6, Options: []model.Option{opt("a", "abcdef"), opt("b", "ghijkl"), opt("c", "mnopqr"),
		opt("d", "stuvwx"), opt("e", "yzabcd"), opt("f", "efghij"), opt("g", "klmnop"), opt("h", "qrstuv"), opt("i", "toolongword")}}
	g := poolGrid(sl, "en")
	if len(g.Words) == 0 || len(g.Words) >= 8 {
		t.Fatalf("pool grid kept %d", len(g.Words))
	}
	g = poolGrid(&model.Slide{Type: model.WordSearch, GridSize: 6}, "sv")
	if len(g.Rows) != 6 || len(g.Words) != 0 {
		t.Fatalf("filler grid %+v", g)
	}
}

func TestPuzzles_Jigsaw(t *testing.T) {
	_, s, ck, _ := started(t, puzzleDeck())
	pids := join(t, s, 3)
	goTo(t, s, "jg")
	sl, _ := s.pres.SlideByID("jg")
	solved := []int{0, 1, 2, 3, 4, 5, 6, 7, 8}
	if pub := s.ParticipantSnapshot(); pub.Slide.JigsawSize != 3 || pub.Slide.Image == "" || pub.Slide.PuzzlePoints != 1000 {
		t.Fatalf("public %+v", pub.Slide)
	}
	// A solved arrangement sent at once is not a solve.
	rc, err := s.Respond(pids[0], "jg", model.Answer{Pieces: solved})
	if err != nil || rc.Answer.DoneAt != 0 || len(rc.Answer.Solved) != 9 {
		t.Fatalf("instant %v %+v", err, rc.Answer)
	}
	ck.add(20 * time.Second)
	rc, _ = s.Respond(pids[0], "jg", model.Answer{Pieces: solved})
	if rc.Answer.DoneAt == 0 {
		t.Fatalf("solve %+v", rc.Answer)
	}
	// The second finisher gets 5 % less.
	start, _ := model.JigsawStart(sl, pids[1])
	respondOK(t, s, pids[1], "jg", model.Answer{Pieces: start})
	ck.add(10 * time.Second)
	respondOK(t, s, pids[1], "jg", model.Answer{Pieces: solved})
	ck.add(time.Second)
	respondOK(t, s, pids[0], "jg", model.Answer{Pieces: solved}) // the score stays
	respondOK(t, s, pids[2], "jg", model.Answer{Pieces: []int{1, 0, 2, 3, 4, 5, 6, 7, 8}})
	sc := s.scoresLocked()
	if sc[pids[0]] != 1000 || sc[pids[1]] != 950 || sc[pids[2]] != 0 {
		t.Fatalf("scores %v", sc)
	}
	pr := s.Snapshot().Results.Puzzle
	if pr.Size != 3 || len(pr.Parts) != 9 || pr.Parts[0].Count != 2 || pr.Parts[2].Count != 3 || pr.Completed != 2 || !pr.Parts[0].Shown {
		t.Fatalf("board %+v", pr)
	}
	if _, err := s.Respond(pids[0], "jg", model.Answer{Pieces: []int{0, 1}}); err == nil {
		t.Fatal("wrong size accepted")
	}
	if err := s.Control(Control{Action: "puzzle_reveal"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Respond(pids[2], "jg", model.Answer{Pieces: solved}); !errors.Is(err, ErrLocked) {
		t.Fatalf("after the reveal: %v", err)
	}

	// With a countdown, points shrink with the time taken (to half at the end).
	goTo(t, s, "jr")
	jr, _ := s.pres.SlideByID("jr")
	p0, t0 := model.JigsawStart(jr, pids[0])
	respondOK(t, s, pids[0], "jr", model.Answer{Pieces: p0, Turns: t0})
	ck.add(50 * time.Second)
	up := make([]int, 9)
	respondOK(t, s, pids[0], "jr", model.Answer{Pieces: solved, Turns: up})
	if sc := s.scoresLocked(); sc[pids[0]] != 1000+375 {
		t.Fatalf("timed score %v", sc)
	}
	turned := append([]int(nil), up...)
	turned[4] = 2
	rc, _ = s.Respond(pids[1], "jr", model.Answer{Pieces: solved, Turns: turned})
	if len(rc.Answer.Solved) != 8 || rc.Answer.DoneAt != 0 {
		t.Fatalf("turned piece %+v", rc.Answer)
	}
}

func (s *Session) scoresLocked() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scores()
}

func TestPuzzles_Sudoku(t *testing.T) {
	_, s, ck, _ := started(t, puzzleDeck())
	pids := join(t, s, 2)
	goTo(t, s, "sd")
	pub := s.ParticipantSnapshot()
	if pub.Slide.Sudoku == nil || pub.Slide.Sudoku.Puzzle != "1234341221434000" || pub.Slide.Sudoku.Solution != "" {
		t.Fatalf("public sudoku %+v", pub.Slide.Sudoku)
	}
	if f := s.ScreenSnapshot(); f.Slide.Sudoku.Solution != "" || f.Slide.SudokuGivens != "" {
		t.Fatalf("screen sudoku %+v", f.Slide.Sudoku)
	}
	start := []int{1, 2, 3, 4, 3, 4, 1, 2, 2, 1, 4, 3, 4, 0, 0, 0}
	solved := []int{1, 2, 3, 4, 3, 4, 1, 2, 2, 1, 4, 3, 4, 3, 2, 1}
	rc, err := s.Respond(pids[0], "sd", model.Answer{Cells: start})
	if err != nil || rc.Answer.Solved != nil || rc.Answer.StartAt == 0 {
		t.Fatalf("start %v %+v", err, rc.Answer)
	}
	// The receipt never says which digits are right.
	rc, _ = s.Respond(pids[0], "sd", model.Answer{Cells: []int{1, 2, 3, 4, 3, 4, 1, 2, 2, 1, 4, 3, 4, 3, 1, 0}})
	if rc.Answer.Solved != nil || rc.Answer.DoneAt != 0 {
		t.Fatalf("progress receipt %+v", rc.Answer)
	}
	if m, _ := s.Mine(pids[0]); m.Answers["sd"].Solved != nil || len(m.Answers["sd"].Cells) != 16 {
		t.Fatalf("mine %+v", m.Answers["sd"])
	}
	if pr := s.Snapshot().Results.Puzzle; len(pr.Parts) != 3 || pr.Parts[0].Count != 1 || pr.Parts[1].Count != 0 || pr.Sudoku.Puzzle != "1234341221434300" || pr.Sudoku.Solution != "" {
		t.Fatalf("board %+v %+v", pr, pr.Sudoku)
	}
	// Too fast: three cells need 750 ms.
	rc, _ = s.Respond(pids[0], "sd", model.Answer{Cells: solved})
	if rc.Answer.DoneAt != 0 {
		t.Fatal("instant solve counted")
	}
	ck.add(time.Second)
	rc, _ = s.Respond(pids[0], "sd", model.Answer{Cells: solved})
	if rc.Answer.DoneAt == 0 {
		t.Fatal("solve not counted")
	}
	if sc := s.scoresLocked(); sc[pids[0]] != 100 {
		t.Fatalf("scores %v", sc)
	}
	if _, err := s.Respond(pids[1], "sd", model.Answer{Cells: append([]int{2}, solved[1:]...)}); err == nil {
		t.Fatal("changed given accepted")
	}
	if err := s.Control(Control{Action: "puzzle_reveal"}); err != nil {
		t.Fatal(err)
	}
	if pub := s.ParticipantSnapshot(); pub.Slide.Sudoku.Solution != "1234341221434321" {
		t.Fatalf("revealed %+v", pub.Slide.Sudoku)
	}
	if pr := s.Snapshot().Results.Puzzle; pr.Sudoku.Puzzle != "1234341221434321" {
		t.Fatalf("revealed board %+v", pr.Sudoku)
	}
	if _, err := s.Respond(pids[1], "sd", model.Answer{Cells: solved}); !errors.Is(err, ErrLocked) {
		t.Fatalf("after the reveal: %v", err)
	}
}

func TestPuzzles_Nonogram(t *testing.T) {
	_, s, ck, _ := started(t, puzzleDeck())
	pids := join(t, s, 2)
	goTo(t, s, "ng")
	pub := s.ParticipantSnapshot()
	if g := pub.Slide.Nonogram; g == nil || g.Cells != "" || g.Colors != nil || len(g.RowClues) != 5 || g.RowClues[0][0] != 2 || !pub.Slide.NonoCheck {
		t.Fatalf("public nonogram %+v", pub.Slide.Nonogram)
	}
	if f := s.ScreenSnapshot(); f.Slide.NonoCells != "" || f.Slide.NonoColors != nil || f.Slide.Nonogram.Cells != "" {
		t.Fatalf("screen nonogram %+v", f.Slide)
	}
	empty := make([]int, 25)
	rc, err := s.Respond(pids[0], "ng", model.Answer{Cells: empty})
	if err != nil || rc.Answer.StartAt == 0 || rc.Answer.Solved != nil {
		t.Fatalf("start %v %+v", err, rc.Answer)
	}
	// An error check lists the wrong cells and counts.
	part := append([]int(nil), empty...)
	part[0], part[2], part[5] = model.NonoMarked, model.NonoFilled, model.NonoFilled
	rc, _ = s.Respond(pids[0], "ng", model.Answer{Cells: part, Check: true})
	if len(rc.Answer.WrongRows) != 1 || rc.Answer.WrongRows[0] != 0 || len(rc.Answer.WrongCols) != 2 || rc.Answer.WrongCols[1] != 2 || rc.Answer.Checks != 1 || rc.Answer.Solved != nil {
		t.Fatalf("check %+v", rc.Answer)
	}
	rc, _ = s.Respond(pids[0], "ng", model.Answer{Cells: part})
	if rc.Answer.WrongRows != nil || rc.Answer.Checks != 1 {
		t.Fatalf("progress after a check %+v", rc.Answer)
	}
	for k := 0; k < 2; k++ {
		respondOK(t, s, pids[0], "ng", model.Answer{Cells: part, Check: true})
	}
	if _, err := s.Respond(pids[0], "ng", model.Answer{Cells: part, Check: true}); err == nil {
		t.Fatal("a fourth check")
	}
	if pr := s.Snapshot().Results.Puzzle; len(pr.Parts) != 10 || pr.Parts[2].Count != 1 || pr.Nonogram.Cells != "0000010000000000000000000" || pr.Nonogram.Colors != nil {
		t.Fatalf("board %+v %+v", pr.Parts, pr.Nonogram)
	}
	// Any grid with the clues counts, after a plausible time.
	solved := make([]int, 25)
	for r := 0; r < 5; r++ {
		solved[r*5], solved[r*5+1] = 1, 1
	}
	rc, _ = s.Respond(pids[1], "ng", model.Answer{Cells: solved})
	if rc.Answer.DoneAt != 0 {
		t.Fatal("instant solve counted")
	}
	ck.add(2 * time.Second)
	rc, _ = s.Respond(pids[1], "ng", model.Answer{Cells: solved})
	if rc.Answer.DoneAt == 0 {
		t.Fatal("solve not counted")
	}
	rc, _ = s.Respond(pids[0], "ng", model.Answer{Cells: solved})
	if rc.Answer.DoneAt == 0 {
		t.Fatal("solve with checks not counted")
	}
	// Three checks cost 60 % (after the 5 % for finishing second).
	if sc := s.scoresLocked(); sc[pids[1]] != 1000 || sc[pids[0]] != 380 {
		t.Fatalf("scores %v", sc)
	}
	if err := s.Control(Control{Action: "puzzle_reveal"}); err != nil {
		t.Fatal(err)
	}
	if g := s.ParticipantSnapshot().Slide.Nonogram; g.Cells != strings.Repeat("11000", 5) || g.Colors[0] != "#112233" {
		t.Fatalf("revealed %+v", g)
	}
	if pr := s.Snapshot().Results.Puzzle; pr.Nonogram.Cells != strings.Repeat("11000", 5) || pr.Nonogram.Colors == nil {
		t.Fatalf("revealed board %+v", pr.Nonogram)
	}
	if _, err := s.Respond(pids[1], "ng", model.Answer{Cells: solved}); !errors.Is(err, ErrLocked) {
		t.Fatalf("after the reveal: %v", err)
	}
}

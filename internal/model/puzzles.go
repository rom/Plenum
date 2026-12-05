package model

// Validation of the puzzle types: crossword and bingo (classic and
// buzzword).
//
// A crossword's clues are options (Label is the clue, Match the answer);
// the server lays the answers out into a grid (LayoutCrossword) whenever
// the slide is saved. The layout is deterministic: the same input always
// gives the same grid. A bingo slide's terms are
// options; every participant gets their own card (BingoCard), a seeded
// shuffle the web app mirrors so a phone can draw its card offline and the
// server can check every mark and claim against it.
//
// Bingo can take its terms from the answers to an
// earlier word cloud or open text slide (PoolFrom): the live session
// freezes that pool when the slide is first shown (see live/puzzles.go).

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	unorm "golang.org/x/text/unicode/norm"

	"github.com/rom/plenum/internal/textutil"
)

// Puzzle slide types.
const (
	Crossword SlideType = "crossword"
	Bingo     SlideType = "bingo"
)

// Limits of the puzzle types.
const (
	MinCrosswordWords   = 2
	MaxCrosswordWords   = 30
	MinPuzzleLetters    = 2
	MaxCrosswordLetters = 20
	// MaxCrosswordSide bounds the width and height of a crossword grid.
	MaxCrosswordSide = 60
	MaxBingoTerms    = 75
	// MaxPuzzlePoints bounds the points for finishing a puzzle.
	MaxPuzzlePoints = 10000
	MaxBingoRunes   = 60
)

// Bingo variants and win rules.
const (
	BingoClassic  = "classic"
	BingoBuzzword = "buzzword"
	BingoLine     = "line"
	BingoFull     = "full"
)

// BingoSizes are the allowed card sizes (squares per side).
var BingoSizes = []int{3, 4, 5}

// CrosswordGrid is the laid-out grid of a crossword slide. Width and Height
// count cells; every entry is one answer.
type CrosswordGrid struct {
	Width   int          `json:"width"`
	Height  int          `json:"height"`
	Entries []CrossEntry `json:"entries"`
}

// CrossEntry is one answer in a crossword grid: the clue (option) id, its
// clue number, the start cell, the direction and the length. Answer holds
// the grid letters (never sent to participants before the reveal).
type CrossEntry struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	Down   bool   `json:"down,omitempty"`
	Row    int    `json:"row"`
	Col    int    `json:"col"`
	Length int    `json:"length"`
	Answer string `json:"answer,omitempty"`
}

// IsPuzzle reports whether t is one of the puzzle types.
func (t SlideType) IsPuzzle() bool {
	return t == Crossword || t == Bingo || t == WordSearch || t == Jigsaw || t == Sudoku || t == Nonogram
}

// PuzzleLetters returns the grid letters of an answer or word: upper case,
// NFC, with spaces, hyphens and apostrophes left out. ok is false when it
// holds anything else than letters.
func PuzzleLetters(s string) (letters []rune, ok bool) {
	for _, r := range unorm.NFC.String(textutil.Line(s, 0)) {
		switch {
		case unicode.IsLetter(r):
			letters = append(letters, unicode.ToUpper(r))
		case unicode.IsSpace(r) || r == '-' || r == '‐' || r == '‑' || r == '\'' || r == '’':
		default:
			return letters, false
		}
	}
	return letters, true
}

// looseLetters is PuzzleLetters that drops anything else instead of
// failing (typed answers).
func looseLetters(s string) string {
	var b strings.Builder
	for _, r := range unorm.NFC.String(textutil.Line(s, 0)) {
		if unicode.IsLetter(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// CrosswordMatches reports whether a typed answer solves a clue: case,
// spaces and hyphens never matter; with fuzzy also accents and small
// typos (as in the type-answer quiz).
func CrosswordMatches(answer, typed string, fuzzy bool) bool {
	want, got := looseLetters(answer), looseLetters(typed)
	if got == "" {
		return false
	}
	if want == got {
		return true
	}
	if !fuzzy {
		return false
	}
	wk, gk := textutil.AnswerKey(want), textutil.AnswerKey(got)
	if wk == gk {
		return true
	}
	b := textutil.TypoBudget(wk)
	return b > 0 && textutil.Distance(wk, gk, 2*MaxCrosswordLetters) <= b
}

// BingoCells is how many terms a card holds (the free centre square is
// not a term).
func (s *Slide) BingoCells() int {
	n := s.CardSize * s.CardSize
	if s.FreeCenter {
		n--
	}
	return n
}

// normalizePuzzle validates the settings of the puzzle types.
func normalizePuzzle(s *Slide, f func(string) string, lang string) error {
	if s.SolveShare < 0 || s.SolveShare > 100 {
		return verr(f("solve_share"), "must be between 0 and 100 %%")
	}
	if s.Points < 0 || s.Points > MaxPuzzlePoints {
		return verr(f("points"), "must be between 0 and %d", MaxPuzzlePoints)
	}
	if s.PoolFrom != "" && !ValidID(s.PoolFrom) {
		return verr(f("pool_from"), "invalid slide id")
	}
	switch s.Type {
	case Crossword:
		return normalizeCrossword(s, f)
	case Bingo:
		return normalizeBingo(s, f)
	case WordSearch:
		return normalizeWordSearch(s, f, lang)
	case Jigsaw:
		return normalizeJigsaw(s, f)
	case Sudoku:
		return normalizeSudoku(s, f)
	case Nonogram:
		return normalizeNonogram(s, f)
	}
	return nil
}

func normalizeCrossword(s *Slide, f func(string) string) error {
	s.PoolFrom = ""
	var err error
	if s.Options, err = normalizeOptions(f("options"), s.Options, MinCrosswordWords, MaxCrosswordWords); err != nil {
		return err
	}
	ids := make([]string, len(s.Options))
	words := make([][]rune, len(s.Options))
	for i := range s.Options {
		o := &s.Options[i]
		o.Image, o.Alt, o.MatchImage, o.MatchAlt = "", "", "", ""
		if o.Label == "" {
			return verr(fmt.Sprintf("%s[%d].label", f("options"), i), "write a clue")
		}
		w, ok := PuzzleLetters(o.Match)
		if !ok {
			return verr(fmt.Sprintf("%s[%d].match", f("options"), i), "use letters only (spaces and hyphens are left out)")
		}
		if len(w) < MinPuzzleLetters || len(w) > MaxCrosswordLetters {
			return verr(fmt.Sprintf("%s[%d].match", f("options"), i), "answers have %d to %d letters", MinPuzzleLetters, MaxCrosswordLetters)
		}
		ids[i], words[i] = o.ID, w
	}
	s.Crossword = LayoutCrossword(ids, words)
	if s.Crossword.Width > MaxCrosswordSide || s.Crossword.Height > MaxCrosswordSide {
		return verr(f("options"), "the crossword grows too large: use fewer or shorter answers")
	}
	return nil
}

func normalizeBingo(s *Slide, f func(string) string) error {
	if s.CardSize == 0 {
		s.CardSize = 4
	}
	ok := false
	for _, n := range BingoSizes {
		ok = ok || n == s.CardSize
	}
	if !ok {
		return verr(f("card_size"), "cards are 3×3, 4×4 or 5×5")
	}
	if s.CardSize%2 == 0 {
		s.FreeCenter = false
	}
	if s.BingoMode == "" {
		s.BingoMode = BingoClassic
	}
	if s.BingoMode != BingoClassic && s.BingoMode != BingoBuzzword {
		return verr(f("bingo_mode"), "must be classic or buzzword")
	}
	if s.BingoWin == "" {
		s.BingoWin = BingoLine
	}
	if s.BingoWin != BingoLine && s.BingoWin != BingoFull {
		return verr(f("bingo_win"), "must be line or full")
	}
	need := s.BingoCells()
	if s.PoolFrom != "" {
		need = 0 // the answers of the earlier slide fill the cards
	}
	var err error
	if s.Options, err = normalizeOptions(f("options"), s.Options, need, MaxBingoTerms); err != nil {
		if len(s.Options) < need {
			return verr(f("options"), "a %d×%d card needs at least %d terms", s.CardSize, s.CardSize, need)
		}
		return err
	}
	seen := map[string]bool{}
	for i := range s.Options {
		o := &s.Options[i]
		o.Image, o.Alt = "", ""
		o.Label = textutil.Line(o.Label, MaxBingoRunes)
		if o.Label == "" {
			return verr(fmt.Sprintf("%s[%d].label", f("options"), i), "write a term")
		}
		k := textutil.AnswerKey(o.Label)
		if seen[k] {
			return verr(fmt.Sprintf("%s[%d].label", f("options"), i), "the term %q is there twice", o.Label)
		}
		seen[k] = true
	}
	return nil
}

// clearPuzzle drops puzzle settings that do not apply to the slide and
// the grids the server computes (they are rebuilt from the clues and
// words on every save).
func clearPuzzle(s *Slide) {
	if s.Type != Bingo {
		s.CardSize, s.FreeCenter, s.BingoMode, s.BingoWin = 0, false, "", ""
	}
	if s.Type != Bingo && s.Type != WordSearch {
		s.PoolFrom = ""
	}
	if s.Type != Crossword {
		s.Crossword = nil
	}
	if s.Type != WordSearch {
		s.GridSize, s.Backwards, s.WordGrid = 0, false, nil
	}
	if s.Type != Jigsaw {
		s.JigsawSize, s.Rotation = 0, false
	}
	if s.Type != Sudoku {
		s.SudokuSize, s.Difficulty, s.SudokuSeed, s.SudokuGivens, s.Sudoku = 0, "", 0, "", nil
	}
	if s.Type != Nonogram {
		s.NonoRows, s.NonoCols, s.NonoCells, s.NonoPicture, s.NonoColors, s.NonoImage, s.NonoCheck, s.Nonogram = 0, 0, "", "", nil, "", false, nil
	}
	if !s.Type.IsPuzzle() || s.Type == Bingo {
		s.SolveShare = 0
	}
}

// normalizePools checks that every pool_from names an earlier word cloud
// or open text slide.
func normalizePools(p *Presentation) error {
	idx := make(map[string]int, len(p.Slides))
	for i, sl := range p.Slides {
		idx[sl.ID] = i
	}
	for i, sl := range p.Slides {
		if sl.PoolFrom == "" {
			continue
		}
		j, ok := idx[sl.PoolFrom]
		if !ok || j >= i || (p.Slides[j].Type != WordCloud && p.Slides[j].Type != OpenText) {
			return verr(fmt.Sprintf("slides[%d].pool_from", i), "choose an earlier word cloud or open text slide")
		}
	}
	return nil
}

// normalizePuzzleAnswer validates answers to the puzzle types. It does not
// know the participant or the live state: the live session checks bingo
// marks against the participant's card, claims against the called terms
// and word search finds against the grid.
func normalizePuzzleAnswer(s *Slide, a Answer) (Answer, error) {
	switch s.Type {
	case Crossword:
		if len(a.Clues) == 0 {
			return Answer{}, verr("clues", "answer a clue")
		}
		valid := optionSet(s.Options)
		out := make(map[string]string, len(a.Clues))
		for id, v := range a.Clues {
			if !valid[id] {
				return Answer{}, verr("clues", "unknown clue")
			}
			if textutil.RuneLen(v) > 4*MaxCrosswordLetters {
				return Answer{}, verr("clues", "too long")
			}
			out[id] = textutil.Line(v, 2*MaxCrosswordLetters)
		}
		return Answer{Clues: out}, nil
	case Bingo:
		marks, err := uniqueValid("marks", a.Marks, optionSet(s.Options), 0, s.CardSize*s.CardSize)
		if err != nil {
			return Answer{}, err
		}
		return Answer{Marks: marks, Bingo: a.Bingo}, nil
	case WordSearch:
		return normalizeWordSearchAnswer(s, a)
	case Jigsaw:
		return normalizeJigsawAnswer(s, a)
	case Sudoku:
		return normalizeSudokuAnswer(s, a)
	case Nonogram:
		return normalizeNonogramAnswer(s, a)
	}
	return Answer{}, verr("slide", "this slide does not accept answers")
}

// ---------- crossword layout ----------

type cwCell struct {
	r            rune
	across, down bool
}

type cwBoard struct {
	cells                  map[[2]int]*cwCell
	order                  [][2]int // cells in the order they were filled
	minR, maxR, minC, maxC int
}

func (b *cwBoard) at(r, c int) *cwCell { return b.cells[[2]int{r, c}] }

func dir(down bool) (int, int) {
	if down {
		return 1, 0
	}
	return 0, 1
}

// fit checks whether w can go at (r, c) and counts the letters it would
// share with words already there. Classic rules: the cells before and
// after the word stay empty, a shared cell holds the same letter and runs
// the other way, and new cells never touch a parallel neighbour.
func (b *cwBoard) fit(w []rune, r, c int, down bool) (int, bool) {
	dr, dc := dir(down)
	if b.at(r-dr, c-dc) != nil || b.at(r+len(w)*dr, c+len(w)*dc) != nil {
		return 0, false
	}
	cross := 0
	for k, ch := range w {
		rr, cc := r+k*dr, c+k*dc
		if x := b.at(rr, cc); x != nil {
			if x.r != ch || (down && x.down) || (!down && x.across) {
				return 0, false
			}
			cross++
			continue
		}
		if b.at(rr+dc, cc+dr) != nil || b.at(rr-dc, cc-dr) != nil {
			return 0, false
		}
	}
	return cross, true
}

func (b *cwBoard) place(w []rune, r, c int, down bool) {
	dr, dc := dir(down)
	for k, ch := range w {
		p := [2]int{r + k*dr, c + k*dc}
		x := b.cells[p]
		if x == nil {
			x = &cwCell{r: ch}
			b.cells[p] = x
			b.order = append(b.order, p)
		}
		if down {
			x.down = true
		} else {
			x.across = true
		}
	}
	er, ec := r+(len(w)-1)*dr, c+(len(w)-1)*dc
	if len(b.order) == len(w) && len(b.cells) == len(w) && b.minR == 0 && b.maxR == 0 && b.minC == 0 && b.maxC == 0 {
		b.minR, b.maxR, b.minC, b.maxC = r, er, c, ec
		return
	}
	b.minR, b.maxR = min(b.minR, r), max(b.maxR, er)
	b.minC, b.maxC = min(b.minC, c), max(b.maxC, ec)
}

// area is the bounding box area once w is placed at (r, c).
func (b *cwBoard) area(n, r, c int, down bool) int {
	dr, dc := dir(down)
	er, ec := r+(n-1)*dr, c+(n-1)*dc
	return (max(b.maxR, er) - min(b.minR, r) + 1) * (max(b.maxC, ec) - min(b.minC, c) + 1)
}

type cwSpot struct {
	r, c  int
	down  bool
	cross int
	area  int
}

// bestSpot finds the interlocking placement of w with the most shared
// letters, then the smallest grid; ties keep the first found.
func (b *cwBoard) bestSpot(w []rune) (cwSpot, bool) {
	var best cwSpot
	found := false
	for _, p := range b.order {
		x := b.cells[p]
		if x.across && x.down {
			continue
		}
		down := x.across // cross the word that is there
		dr, dc := dir(down)
		for k, ch := range w {
			if ch != x.r {
				continue
			}
			r, c := p[0]-k*dr, p[1]-k*dc
			cross, ok := b.fit(w, r, c, down)
			if !ok || cross == 0 {
				continue
			}
			s := cwSpot{r: r, c: c, down: down, cross: cross, area: b.area(len(w), r, c, down)}
			if !found || s.cross > best.cross || (s.cross == best.cross && s.area < best.area) {
				best, found = s, true
			}
		}
	}
	return best, found
}

// LayoutCrossword lays answers out into a compact crossword: the longest
// first, then repeatedly the next answer (longest first) that can
// interlock, where it shares the most letters and keeps the grid
// smallest. An answer that cannot interlock with anything goes on its own
// below the grid (later answers may still cross it). The result only
// depends on the input, so the same clues always give the same grid.
func LayoutCrossword(ids []string, words [][]rune) *CrosswordGrid {
	out := &CrosswordGrid{Entries: []CrossEntry{}}
	if len(words) == 0 {
		return out
	}
	order := make([]int, len(words))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return len(words[order[a]]) > len(words[order[b]]) })
	b := &cwBoard{cells: map[[2]int]*cwCell{}}
	type placed struct {
		i    int
		r, c int
		down bool
	}
	var done []placed
	b.place(words[order[0]], 0, 0, false)
	done = append(done, placed{i: order[0]})
	rest := order[1:]
	for len(rest) > 0 {
		chosen := -1
		var spot cwSpot
		for k, i := range rest {
			if s, ok := b.bestSpot(words[i]); ok {
				chosen, spot = k, s
				break
			}
		}
		if chosen < 0 {
			// Nothing interlocks: start a new island below the grid.
			chosen = 0
			spot = cwSpot{r: b.maxR + 2, c: b.minC}
		}
		i := rest[chosen]
		b.place(words[i], spot.r, spot.c, spot.down)
		done = append(done, placed{i: i, r: spot.r, c: spot.c, down: spot.down})
		rest = append(rest[:chosen:chosen], rest[chosen+1:]...)
	}
	out.Width, out.Height = b.maxC-b.minC+1, b.maxR-b.minR+1
	// Number the start cells row by row, as in printed crosswords.
	starts := map[[2]int]int{}
	var keys [][2]int
	for _, p := range done {
		k := [2]int{p.r - b.minR, p.c - b.minC}
		if _, ok := starts[k]; !ok {
			starts[k] = 0
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(a, c int) bool {
		if keys[a][0] != keys[c][0] {
			return keys[a][0] < keys[c][0]
		}
		return keys[a][1] < keys[c][1]
	})
	for n, k := range keys {
		starts[k] = n + 1
	}
	for _, p := range done {
		k := [2]int{p.r - b.minR, p.c - b.minC}
		out.Entries = append(out.Entries, CrossEntry{ID: ids[p.i], Number: starts[k], Down: p.down, Row: k[0], Col: k[1],
			Length: len(words[p.i]), Answer: string(words[p.i])})
	}
	sort.SliceStable(out.Entries, func(a, c int) bool {
		if out.Entries[a].Number != out.Entries[c].Number {
			return out.Entries[a].Number < out.Entries[c].Number
		}
		return !out.Entries[a].Down && out.Entries[c].Down
	})
	return out
}

// ---------- bingo cards ----------

// BingoCard returns participant pid's card, row by row: CardSize² term
// ids in a seeded shuffle of the slide's terms (web/src/lib/puzzles.ts
// draws the same card). "" is a free square: the free centre, and any
// square left over when an answer pool has fewer terms than the card.
func BingoCard(s *Slide, pid string) []string {
	n := s.CardSize
	if s.Type != Bingo || n <= 0 {
		return nil
	}
	ids := make([]string, len(s.Options))
	for i, o := range s.Options {
		ids[i] = o.ID
	}
	g := newRNG(scheduleKey(s, pid, "bingo"))
	for i := len(ids) - 1; i > 0; i-- {
		j := int(g.next() % uint32(i+1))
		ids[i], ids[j] = ids[j], ids[i]
	}
	cells := s.BingoCells()
	if len(ids) > cells {
		ids = ids[:cells]
	}
	card := make([]string, 0, n*n)
	centre := -1
	if s.FreeCenter {
		centre = n * n / 2
	}
	k := 0
	for i := 0; i < n*n; i++ {
		if i == centre || k >= len(ids) {
			card = append(card, "")
			continue
		}
		card = append(card, ids[k])
		k++
	}
	return card
}

// BingoLines returns the square indexes of every line of an n×n card:
// rows, columns and both diagonals.
func BingoLines(n int) [][]int {
	var out [][]int
	for r := 0; r < n; r++ {
		row, col := make([]int, n), make([]int, n)
		for c := 0; c < n; c++ {
			row[c], col[c] = r*n+c, c*n+r
		}
		out = append(out, row, col)
	}
	d1, d2 := make([]int, n), make([]int, n)
	for i := 0; i < n; i++ {
		d1[i], d2[i] = i*n+i, i*n+n-1-i
	}
	return append(out, d1, d2)
}

// BingoWon reports whether a card is a bingo: a complete line (or the
// whole card with BingoWin "full") of squares that count. A square counts
// when it is free, or marked and (classic bingo) called.
func BingoWon(s *Slide, card []string, marked, called map[string]bool) bool {
	counts := func(id string) bool {
		if id == "" {
			return true
		}
		return marked[id] && (s.BingoMode == BingoBuzzword || called[id])
	}
	if s.BingoWin == BingoFull {
		for _, id := range card {
			if !counts(id) {
				return false
			}
		}
		return len(card) > 0
	}
	for _, line := range BingoLines(s.CardSize) {
		all := true
		for _, i := range line {
			if i >= len(card) || !counts(card[i]) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

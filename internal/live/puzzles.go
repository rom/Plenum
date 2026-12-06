package live

// Live handling of the puzzle types (see model/puzzles.go). Participants
// keep sending their progress (a crossword's typed answers, a bingo
// card's marks); the server checks it against the solution, which never
// reaches phones before the reveal, and the big screen builds up from the
// audience: a part (a crossword word) is filled in once enough players
// solved it (Slide.SolveShare, default the first), with the order of the
// players who completed the puzzle. Bingo shows the shared card: how many
// players marked each term, the called terms (classic bingo) and the
// winners in order.

import (
	"math"
	"sort"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// MaxFinishers bounds the finishers (winners) sent to clients.
const MaxFinishers = 50

// PuzzleState is the live state of a puzzle slide: the frozen answer pool
// of a slide that takes its terms from an earlier slide, the called bingo
// terms in order, whether the presenter revealed the solution and when the
// slide was first shown (Unix ms).
type PuzzleState struct {
	Terms    []string `json:"terms,omitempty"`
	Frozen   bool     `json:"frozen,omitempty"`
	Called   []string `json:"called,omitempty"`
	Revealed bool     `json:"revealed,omitempty"`
	OpenedAt int64    `json:"opened_at,omitempty"`
	// Grid is a word search's grid built from its answer pool.
	Grid *model.WordGrid `json:"grid,omitempty"`
}

// PuzzlePart is one part of a puzzle's shared board: a crossword clue or a
// bingo term, with how many players solved (marked) it, whether the big
// screen shows it, whether it was called (bingo) and, once shown, its
// solution (crossword letters).
type PuzzlePart struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Count  int    `json:"count"`
	Shown  bool   `json:"shown,omitempty"`
	Called bool   `json:"called,omitempty"`
	Value  string `json:"value,omitempty"`
}

// Finisher is a player who completed the puzzle (or won the bingo): the
// nickname, when (Unix ms) and how long it took from the slide opening or
// their first answer (ms).
type Finisher struct {
	Name string `json:"name"`
	// Avatar is the player's library avatar id when the presentation asks
	// for avatars.
	Avatar string `json:"avatar,omitempty"`
	At     int64  `json:"at"`
	Ms     int64  `json:"ms"`
}

// PuzzleResult is the shared board of a puzzle slide. Need is how many
// players must solve a part before it is shown; Completed counts the
// players who finished (bingo: winners). Crossword carries the grid with
// the letters of shown words only; bingo the card size, variant and the
// called terms in order.
type PuzzleResult struct {
	Players   int                  `json:"players"`
	Need      int                  `json:"need"`
	Revealed  bool                 `json:"revealed,omitempty"`
	Completed int                  `json:"completed"`
	Parts     []PuzzlePart         `json:"parts"`
	Finishers []Finisher           `json:"finishers,omitempty"`
	Crossword *model.CrosswordGrid `json:"crossword,omitempty"`
	CardSize  int                  `json:"card_size,omitempty"`
	Free      bool                 `json:"free_center,omitempty"`
	Mode      string               `json:"mode,omitempty"`
	Win       string               `json:"win,omitempty"`
	Called    []string             `json:"called,omitempty"`
	WordGrid  *model.WordGrid      `json:"word_grid,omitempty"`
	// Size is a jigsaw's pieces per side.
	Size int `json:"size,omitempty"`
	// Sudoku is the puzzle with the digits of the shown cells filled in
	// (never the rest of the solution before the reveal).
	Sudoku *model.SudokuGrid `json:"sudoku,omitempty"`
	// Nonogram is the clues with the cells shown so far (and, after the
	// reveal, the whole picture with its colours).
	Nonogram *model.NonogramClues `json:"nonogram,omitempty"`
}

// puzzle returns the live state of a puzzle slide. Caller holds s.mu.
func (s *Session) puzzle(id string) *PuzzleState {
	ps := s.state.Puzzles[id]
	if ps == nil {
		ps = &PuzzleState{}
		s.state.Puzzles[id] = ps
	}
	return ps
}

// puzzleRevealed reports whether the presenter revealed the solution.
// Caller holds s.mu.
func (s *Session) puzzleRevealed(sl *model.Slide) bool {
	ps := s.state.Puzzles[sl.ID]
	return ps != nil && ps.Revealed
}

// openPuzzle notes when a puzzle slide is first shown and freezes its
// answer pool. Caller holds s.mu.
func (s *Session) openPuzzle(sl *model.Slide) {
	if !sl.Type.IsPuzzle() {
		return
	}
	ps := s.puzzle(sl.ID)
	if ps.OpenedAt == 0 {
		ps.OpenedAt = s.m.now().UnixMilli()
	}
	if sl.PoolFrom != "" && !ps.Frozen {
		s.freezePool(sl, ps)
	}
}

// freezePool takes the most frequent answers to the earlier slide as the
// slide's terms, once: cards must not change while people play. Caller
// holds s.mu.
func (s *Session) freezePool(sl *model.Slide, ps *PuzzleState) {
	src, _ := s.pres.SlideByID(sl.PoolFrom)
	if src == nil {
		ps.Frozen = true
		return
	}
	type term struct {
		label string
		n     int
		first int
	}
	byKey := map[string]*term{}
	var order []*term
	limit := model.MaxBingoTerms
	if sl.Type == model.WordSearch {
		limit = model.MaxPoolSearchWords
	}
	for i, e := range s.data(src.ID).entries {
		if e.Status != store.StatusVisible {
			continue
		}
		label := textutil.Line(e.Body, 0)
		if textutil.RuneLen(label) > model.MaxBingoRunes {
			continue
		}
		k := textutil.AnswerKey(label)
		if sl.Type == model.WordSearch {
			// A word search takes single words that fit the grid.
			w, ok := model.PuzzleLetters(label)
			if !ok || len(w) < model.MinPuzzleLetters || len(w) > sl.GridSize {
				continue
			}
			k = string(w)
		}
		if k == "" {
			continue
		}
		t := byKey[k]
		if t == nil {
			t = &term{label: label, first: i}
			byKey[k] = t
			order = append(order, t)
		}
		t.n++
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].n > order[j].n })
	ps.Terms = nil
	for _, t := range order {
		if len(ps.Terms) >= limit {
			break
		}
		ps.Terms = append(ps.Terms, t.label)
	}
	ps.Frozen = true
}

// puzzleSlide returns the slide as played: a slide with an answer pool
// gets the frozen pool as its terms (topped up with the presenter's own
// terms). Caller holds s.mu.
func (s *Session) puzzleSlide(sl *model.Slide) *model.Slide {
	if !sl.Type.IsPuzzle() || sl.PoolFrom == "" {
		return sl
	}
	ps := s.puzzle(sl.ID)
	if !ps.Frozen {
		s.freezePool(sl, ps)
	}
	c := *sl
	if sl.Type != model.WordSearch {
		c.Options = poolOptions(ps.Terms, sl.Options, model.MaxBingoTerms)
		return &c
	}
	c.Options = poolOptions(ps.Terms, sl.Options, model.MaxSearchWords)
	if ps.Grid == nil {
		ps.Grid = poolGrid(&c, s.pres.Settings.Language)
	}
	// The words that made it into the grid, in their order.
	in := map[string]bool{}
	for _, w := range ps.Grid.Words {
		in[w.ID] = true
	}
	kept := c.Options[:0:0]
	for _, o := range c.Options {
		if in[o.ID] {
			kept = append(kept, o)
		}
	}
	c.Options, c.WordGrid = kept, ps.Grid
	return &c
}

// poolGrid builds the grid of a word search from its pooled words,
// leaving out words that do not fit (an empty grid when none does).
func poolGrid(sl *model.Slide, lang string) *model.WordGrid {
	opts := sl.Options
	for {
		ids := make([]string, 0, len(opts))
		words := make([][]rune, 0, len(opts))
		for _, o := range opts {
			if w, ok := model.PuzzleLetters(o.Label); ok && len(w) >= model.MinPuzzleLetters && len(w) <= sl.GridSize {
				ids = append(ids, o.ID)
				words = append(words, w)
			}
		}
		if len(words) == 0 {
			return &model.WordGrid{Size: sl.GridSize, Rows: model.FillerRows(sl.GridSize, lang)}
		}
		g, failed := model.GenerateWordSearch(ids, words, sl.GridSize, sl.Backwards, lang)
		if g != nil {
			return g
		}
		drop := ids[failed]
		next := opts[:0:0]
		for _, o := range opts {
			if o.ID != drop {
				next = append(next, o)
			}
		}
		opts = next
	}
}

// poolOptions turns pool terms into options (ids pool-1…) followed by the
// slide's own terms that are not already there.
func poolOptions(pool []string, own []model.Option, limit int) []model.Option {
	seen := map[string]bool{}
	ids := map[string]bool{}
	out := make([]model.Option, 0, len(pool)+len(own))
	for i, t := range pool {
		id := "pool-" + itoa(i+1)
		out = append(out, model.Option{ID: id, Label: t})
		seen[textutil.AnswerKey(t)] = true
		ids[id] = true
	}
	for _, o := range own {
		if len(out) >= limit {
			break
		}
		if k := textutil.AnswerKey(o.Label); !seen[k] && !ids[o.ID] {
			seen[k] = true
			out = append(out, o)
		}
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// checkPuzzle applies the live rules of the puzzle types to a normalised
// answer and fills in what the server decides: the solved clues of a
// crossword (merged with the earlier answers), whether a bingo claim is
// accepted, and when the puzzle was completed. Caller holds s.mu.
func (s *Session) checkPuzzle(sl *model.Slide, pid string, a *model.Answer, d *slideData, now int64) error {
	var prev model.Answer
	if r, ok := d.responses[pid]; ok {
		prev = r.Answer
	}
	out := model.Answer{StartAt: prev.StartAt, DoneAt: prev.DoneAt}
	if out.StartAt == 0 {
		out.StartAt = now
	}
	switch sl.Type {
	case model.Crossword:
		if s.puzzleRevealed(sl) {
			return ErrLocked
		}
		out.Clues = map[string]string{}
		for k, v := range prev.Clues {
			out.Clues[k] = v
		}
		for k, v := range a.Clues {
			if v == "" {
				delete(out.Clues, k)
			} else {
				out.Clues[k] = v
			}
		}
		for _, o := range sl.Options {
			if model.CrosswordMatches(o.Match, out.Clues[o.ID], sl.Fuzzy) {
				out.Solved = append(out.Solved, o.ID)
			}
		}
		if out.DoneAt == 0 && len(out.Solved) == len(sl.Options) {
			out.DoneAt = now
		}
	case model.Bingo:
		card := model.BingoCard(sl, pid)
		on := map[string]bool{}
		for _, id := range card {
			on[id] = true
		}
		marked := map[string]bool{}
		for _, m := range a.Marks {
			if !on[m] {
				return &model.ValidationError{Field: "marks", Message: "that term is not on your card"}
			}
			marked[m] = true
		}
		out.Marks = a.Marks
		out.Bingo = prev.Bingo
		if a.Bingo && !out.Bingo {
			called := map[string]bool{}
			for _, c := range s.puzzle(sl.ID).Called {
				called[c] = true
			}
			if model.BingoWon(sl, card, marked, called) {
				out.Bingo, out.DoneAt = true, now
			}
		}
	case model.WordSearch:
		if s.puzzleRevealed(sl) {
			return ErrLocked
		}
		words := model.SearchWords(sl)
		found := map[string]bool{}
		for _, f := range prev.Finds {
			if f.Word != "" && words[f.Word] != nil && !found[f.Word] {
				found[f.Word] = true
				out.Finds = append(out.Finds, f)
			}
		}
		// Finds that mark no word are dropped: the receipt shows which
		// words the participant has found.
		for _, f := range a.Finds {
			if p, ok := model.FindWord(sl.WordGrid, words, f); ok && !found[p.ID] {
				found[p.ID] = true
				out.Finds = append(out.Finds, model.GridFind{Word: p.ID, Row: p.Row, Col: p.Col, Row2: p.Row2, Col2: p.Col2})
			}
		}
		for _, o := range sl.Options {
			if found[o.ID] {
				out.Solved = append(out.Solved, o.ID)
			}
		}
		if out.DoneAt == 0 && len(sl.Options) > 0 && len(out.Solved) == len(sl.Options) {
			out.DoneAt = now
		}
	case model.Jigsaw:
		if s.puzzleRevealed(sl) {
			return ErrLocked
		}
		out.Pieces, out.Turns = a.Pieces, a.Turns
		out.Solved = model.JigsawPlaced(sl, *a)
		n := sl.JigsawSize * sl.JigsawSize
		// A completion counts once it is plausible: not a solved
		// arrangement sent at once (see model.JigsawMinMsPerPiece).
		if out.DoneAt == 0 && len(out.Solved) == n && now-out.StartAt >= int64(n*model.JigsawMinMsPerPiece) {
			out.DoneAt = now
		}
	case model.Sudoku:
		if s.puzzleRevealed(sl) {
			return ErrLocked
		}
		out.Cells = a.Cells
		var blanks int
		out.Solved, blanks = model.SudokuCorrect(sl.Sudoku, a.Cells)
		// As for the jigsaw: the solution can be computed from the
		// givens, so a completion must take a plausible time.
		if out.DoneAt == 0 && len(out.Solved) == blanks && now-out.StartAt >= int64(blanks*model.SudokuMinMsPerCell) {
			out.DoneAt = now
		}
	case model.Nonogram:
		if s.puzzleRevealed(sl) {
			return ErrLocked
		}
		out.Cells, out.Checks = a.Cells, prev.Checks
		var wrong []int
		out.Solved, _, wrong = model.NonogramRight(sl, a.Cells)
		if a.Check {
			if out.Checks >= model.MaxNonogramChecks {
				return &model.ValidationError{Field: "check", Message: "no error checks left"}
			}
			out.Checks++
			out.WrongRows, out.WrongCols = model.NonogramWrongLines(sl.NonoCols, wrong)
			if out.WrongRows == nil {
				out.WrongRows, out.WrongCols = []int{}, []int{}
			}
		}
		filled := strings.Count(sl.NonoCells, "1")
		if out.DoneAt == 0 && model.NonogramMatches(sl.Nonogram, a.Cells) && now-out.StartAt >= int64(filled*model.NonogramMinMsPerCell) {
			out.DoneAt = now
		}
	}
	*a = out
	return nil
}

// phoneAnswer is a stored puzzle answer as its participant may see it:
// the solved cells of a sudoku or nonogram would tell which cells are
// right, so only the completion (and a nonogram's error check) is kept.
func phoneAnswer(sl *model.Slide, a model.Answer) model.Answer {
	if sl != nil && (sl.Type == model.Sudoku || sl.Type == model.Nonogram) {
		a.Solved = nil
	}
	return a
}

// puzzleControl applies a presenter command on the current puzzle slide:
// reveal (Status "on"/"off") and, on a classic bingo, call a term
// (Target, or "" for a random one not called yet) or take a call back.
// Caller holds s.mu.
func (s *Session) puzzleControl(c Control) error {
	cur := s.current()
	if cur == nil || !cur.Type.IsPuzzle() {
		return ErrBadAction
	}
	sl := s.puzzleSlide(cur)
	ps := s.puzzle(sl.ID)
	switch c.Action {
	case "puzzle_reveal":
		if sl.Type == model.Bingo {
			return ErrBadAction
		}
		ps.Revealed = c.Status != "off"
		if ps.Revealed {
			s.state.ResultsVisible = true
		}
		return nil
	case "bingo_call", "bingo_uncall":
		if sl.Type != model.Bingo || sl.BingoMode != model.BingoClassic {
			return ErrBadAction
		}
	default:
		return ErrBadAction
	}
	called := map[string]bool{}
	for _, id := range ps.Called {
		called[id] = true
	}
	if c.Action == "bingo_uncall" {
		out := ps.Called[:0:0]
		for _, id := range ps.Called {
			if id != c.Target {
				out = append(out, id)
			}
		}
		if len(out) == len(ps.Called) {
			return ErrBadAction
		}
		ps.Called = out
		return nil
	}
	id := c.Target
	if id == "" {
		var left []string
		for _, o := range sl.Options {
			if !called[o.ID] {
				left = append(left, o.ID)
			}
		}
		if len(left) == 0 {
			return ErrBadAction
		}
		g := newPick(s.state.QuizSeed + "\x00" + sl.ID + "\x00" + itoa(len(ps.Called)))
		id = left[g%uint32(len(left))]
	}
	known := false
	for _, o := range sl.Options {
		known = known || o.ID == id
	}
	if !known || called[id] {
		return ErrBadAction
	}
	ps.Called = append(ps.Called, id)
	return nil
}

// newPick draws a number from a key (FNV-1a): random calls stay
// reproducible for the session.
func newPick(key string) uint32 {
	x := uint32(0x811c9dc5)
	for _, r := range key {
		x = (x ^ uint32(r)) * 0x01000193
	}
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	return x
}

// need is how many players must solve a part before the board shows it.
func need(share, players int) int {
	if share <= 0 {
		return 1
	}
	return max(1, int(math.Ceil(float64(share)*float64(players)/100-1e-9)))
}

// finishers lists the players who completed the puzzle, first first.
// Caller holds s.mu.
func (s *Session) finishers(sl *model.Slide, resp []*store.Response) ([]Finisher, int) {
	opened := s.puzzle(sl.ID).OpenedAt
	var out []Finisher
	for _, r := range resp {
		a := r.Answer
		if a.DoneAt == 0 || (sl.Type == model.Bingo && !a.Bingo) {
			continue
		}
		start := a.StartAt
		if opened > 0 && opened < start && s.pres.Settings.Pace != "audience" {
			start = opened
		}
		f := Finisher{Name: s.nickname(r.ParticipantID), At: a.DoneAt, Ms: max(0, a.DoneAt-start)}
		if av := s.avatarFor(); av != nil {
			f.Avatar = av(r.ParticipantID)
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At < out[j].At
		}
		return out[i].Name < out[j].Name
	})
	n := len(out)
	if len(out) > MaxFinishers {
		out = out[:MaxFinishers]
	}
	return out, n
}

// puzzleResults builds the shared board of a puzzle slide. Caller holds
// s.mu.
func (s *Session) puzzleResults(sl *model.Slide, d *slideData, r *Results) {
	sl = s.puzzleSlide(sl)
	ps := s.puzzle(sl.ID)
	resp := sortedResponses(d)
	pr := &PuzzleResult{Players: len(resp), Need: need(sl.SolveShare, len(resp)), Revealed: ps.Revealed, Parts: []PuzzlePart{}}
	pr.Finishers, pr.Completed = s.finishers(sl, resp)
	switch sl.Type {
	case model.Crossword:
		solved := map[string]int{}
		for _, x := range resp {
			for _, id := range x.Answer.Solved {
				solved[id]++
			}
		}
		shown := map[string]bool{}
		for _, o := range sl.Options {
			p := PuzzlePart{ID: o.ID, Label: o.Label, Count: solved[o.ID]}
			p.Shown = ps.Revealed || p.Count >= pr.Need
			shown[o.ID] = p.Shown
			pr.Parts = append(pr.Parts, p)
		}
		if sl.Crossword != nil {
			g := *sl.Crossword
			g.Entries = make([]model.CrossEntry, len(sl.Crossword.Entries))
			for i, e := range sl.Crossword.Entries {
				if !shown[e.ID] {
					e.Answer = ""
				}
				g.Entries[i] = e
			}
			pr.Crossword = &g
			for i := range pr.Parts {
				for _, e := range sl.Crossword.Entries {
					if e.ID == pr.Parts[i].ID && pr.Parts[i].Shown {
						pr.Parts[i].Value = e.Answer
					}
				}
			}
		}
	case model.WordSearch:
		found := map[string]int{}
		for _, x := range resp {
			for _, id := range x.Answer.Solved {
				found[id]++
			}
		}
		shown := map[string]bool{}
		for _, o := range sl.Options {
			p := PuzzlePart{ID: o.ID, Label: o.Label, Count: found[o.ID]}
			p.Shown = ps.Revealed || p.Count >= pr.Need
			shown[o.ID] = p.Shown
			pr.Parts = append(pr.Parts, p)
		}
		if sl.WordGrid != nil {
			g := *sl.WordGrid
			g.Words = nil
			for _, w := range sl.WordGrid.Words {
				if shown[w.ID] {
					g.Words = append(g.Words, w)
				}
			}
			pr.WordGrid = &g
		}
	case model.Jigsaw:
		placed := map[string]int{}
		for _, x := range resp {
			for _, id := range x.Answer.Solved {
				placed[id]++
			}
		}
		for slot := 0; slot < sl.JigsawSize*sl.JigsawSize; slot++ {
			id := itoa(slot)
			p := PuzzlePart{ID: id, Label: id, Count: placed[id]}
			p.Shown = ps.Revealed || p.Count >= pr.Need
			pr.Parts = append(pr.Parts, p)
		}
		pr.Size = sl.JigsawSize
	case model.Sudoku:
		if sl.Sudoku == nil {
			break
		}
		right := map[string]int{}
		for _, x := range resp {
			for _, id := range x.Answer.Solved {
				right[id]++
			}
		}
		g := *sl.Sudoku
		cells := []byte(g.Puzzle)
		n := g.Size
		for i := range cells {
			if g.Puzzle[i] != '0' {
				continue
			}
			id := itoa(i)
			p := PuzzlePart{ID: id, Label: itoa(i/n+1) + "," + itoa(i%n+1), Count: right[id]}
			p.Shown = ps.Revealed || p.Count >= pr.Need
			if p.Shown {
				cells[i] = g.Solution[i]
			}
			pr.Parts = append(pr.Parts, p)
		}
		g.Puzzle, g.Solution = string(cells), ""
		pr.Sudoku = &g
	case model.Nonogram:
		if sl.Nonogram == nil {
			break
		}
		right := map[string]int{}
		for _, x := range resp {
			for _, id := range x.Answer.Solved {
				right[id]++
			}
		}
		g := *sl.Nonogram
		g.Stuck = nil
		mask := []byte(strings.Repeat("0", len(sl.NonoCells)))
		for i := range sl.NonoCells {
			if sl.NonoCells[i] != '1' {
				continue
			}
			id := itoa(i)
			p := PuzzlePart{ID: id, Label: itoa(i/g.Cols+1) + "," + itoa(i%g.Cols+1), Count: right[id]}
			p.Shown = ps.Revealed || p.Count >= pr.Need
			if p.Shown {
				mask[i] = '1'
			}
			pr.Parts = append(pr.Parts, p)
		}
		g.Cells, g.Colors = string(mask), nil
		if ps.Revealed {
			g.Colors = sl.NonoColors
		}
		pr.Nonogram = &g
	case model.Bingo:
		marks := map[string]int{}
		for _, x := range resp {
			for _, id := range x.Answer.Marks {
				marks[id]++
			}
		}
		called := map[string]bool{}
		for _, id := range ps.Called {
			called[id] = true
		}
		for _, o := range sl.Options {
			pr.Parts = append(pr.Parts, PuzzlePart{ID: o.ID, Label: o.Label, Count: marks[o.ID], Called: called[o.ID]})
		}
		pr.CardSize, pr.Free, pr.Mode, pr.Win = sl.CardSize, sl.FreeCenter, sl.BingoMode, sl.BingoWin
		pr.Called = append([]string{}, ps.Called...)
	}
	r.Puzzle = pr
}

// publicPuzzle fills in what phones need to play a puzzle slide: the
// terms as played (an answer pool) and the called bingo terms. Caller
// holds s.mu.
func (s *Session) publicPuzzle(sl *model.Slide, p *PublicSlide) {
	if !sl.Type.IsPuzzle() {
		return
	}
	eff := s.puzzleSlide(sl)
	if eff != sl {
		p.Options = eff.Options
	}
	ps := s.puzzle(sl.ID)
	if sl.Type == model.WordSearch && eff.WordGrid != nil {
		g := *eff.WordGrid
		if !ps.Revealed {
			g.Words = nil
		}
		p.WordGrid = &g
	}
	if sl.Type == model.Bingo {
		p.Called = append([]string{}, ps.Called...)
	}
	if sl.Type == model.Nonogram && sl.Nonogram != nil {
		g := *sl.Nonogram
		g.Stuck, g.Cells, g.Colors = nil, "", nil
		if ps.Revealed {
			g.Cells, g.Colors = sl.NonoCells, sl.NonoColors
		}
		p.Nonogram = &g
		p.NonoCheck = sl.NonoCheck
	}
	if sl.Type == model.Sudoku && sl.Sudoku != nil {
		g := *sl.Sudoku
		if !ps.Revealed {
			g.Solution = ""
		}
		p.Sudoku = &g
	}
	p.Revealed = ps.Revealed
}

// puzzleScore is what an answer to a puzzle with points is worth: nothing
// until the puzzle is finished (a bingo won), then, fixed at that moment,
// the points scaled by speed. With a countdown on the slide that is
// points × (1 − 0.5 × elapsed / countdown); without one, by the order of
// finishing: 5 % less for each player who finished earlier, down to
// half. Caller holds s.mu.
func (s *Session) puzzleScore(sl *model.Slide, pid string, a model.Answer, d *slideData) int {
	if sl.Points <= 0 || a.DoneAt == 0 || (sl.Type == model.Bingo && !a.Bingo) {
		return 0
	}
	if r, ok := d.responses[pid]; ok && r.Answer.DoneAt > 0 && r.Score > 0 {
		return r.Score
	}
	f := 1.0
	if sl.Timer > 0 {
		start := a.StartAt
		if opened := s.puzzle(sl.ID).OpenedAt; opened > 0 && opened < start && s.pres.Settings.Pace != "audience" {
			start = opened
		}
		f = 1 - 0.5*float64(a.DoneAt-start)/float64(sl.Timer*1000)
	} else {
		earlier := 0
		for id, r := range d.responses {
			if id != pid && r.Answer.DoneAt > 0 && (sl.Type != model.Bingo || r.Answer.Bingo) {
				earlier++
			}
		}
		f = 1 - 0.05*float64(earlier)
	}
	f = math.Min(1, math.Max(0.5, f))
	// Each nonogram error check costs a fifth of the points.
	f *= 1 - 0.2*float64(a.Checks)
	return int(math.Round(float64(sl.Points) * f))
}

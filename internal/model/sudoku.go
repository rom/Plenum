package model

// Sudoku slides: a 4×4 (2×2 boxes), 6×6 (2×3 boxes) or 9×9 (3×3 boxes)
// puzzle everyone solves on their phone. The server either generates the
// puzzle from a stored seed, size and difficulty (the same input always
// gives the same puzzle, with exactly one solution) or checks a puzzle
// typed in by the presenter (it must have exactly one solution). The
// solution stays on the server until the presenter reveals it.
//
// Difficulty is defined by the number of givens and by the techniques a
// solver needs, measured with the logic solver below, which always uses
// the simplest technique that makes progress:
//
//	level 1 "naked singles":   a cell with one possible digit
//	level 2 "hidden singles":  a digit with one possible cell in a row,
//	                           column or box
//	level 3 "pairs/pointing":  locked candidates (pointing and claiming)
//	                           and naked pairs
//	level 4 "search":          the logic above gets stuck
//
// Easy needs at most hidden singles with many givens; medium needs hidden
// singles with fewer givens; hard needs pairs or pointing with the fewest
// givens (see sudokuLevels). On small grids a level is not always
// reachable; the generator then keeps the closest puzzle it found.

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Sudoku is the sudoku slide type.
const Sudoku SlideType = "sudoku"

// Difficulty levels of generated sudokus.
const (
	SudokuEasy   = "easy"
	SudokuMedium = "medium"
	SudokuHard   = "hard"
)

// Sudoku limits.
const (
	DefaultSudokuSize = 9
	// SudokuMinMsPerCell is the least time per empty cell a completion
	// must take from the participant's first answer to count.
	SudokuMinMsPerCell = 250
	// sudokuAttempts bounds the grids the generator tries per puzzle.
	sudokuAttempts = 40
)

// Technique levels measured by the logic solver.
const (
	TechNakedSingles  = 1
	TechHiddenSingles = 2
	TechPairs         = 3
	TechSearch        = 4
)

// SudokuTechniques names the technique levels (index = level).
var SudokuTechniques = []string{"", "naked_singles", "hidden_singles", "pairs", "search"}

// SudokuGrid is a sudoku the server generated or checked. Puzzle and
// Solution hold one digit per cell, row by row ("0" for an empty cell).
// Solution never reaches phones before the reveal.
type SudokuGrid struct {
	Size      int    `json:"size"`
	BoxRows   int    `json:"box_rows"`
	BoxCols   int    `json:"box_cols"`
	Puzzle    string `json:"puzzle"`
	Solution  string `json:"solution,omitempty"`
	Givens    int    `json:"givens"`
	Technique string `json:"technique,omitempty"`
}

// sudokuLevel is what a difficulty asks of a generated puzzle: remove
// cells down to Stop givens while the puzzle stays unique and needs at
// most MaxTech, and prefer puzzles that need at least MinTech.
type sudokuLevel struct{ Stop, MinTech, MaxTech int }

var sudokuLevels = map[int]map[string]sudokuLevel{
	4: {SudokuEasy: {10, 1, 2}, SudokuMedium: {7, 2, 2}, SudokuHard: {4, 2, 3}},
	6: {SudokuEasy: {20, 1, 2}, SudokuMedium: {14, 2, 2}, SudokuHard: {10, 3, 3}},
	9: {SudokuEasy: {38, 1, 2}, SudokuMedium: {30, 2, 2}, SudokuHard: {22, 3, 3}},
}

// SudokuBox returns the box rows and columns of a grid size, or false.
func SudokuBox(n int) (rows, cols int, ok bool) {
	switch n {
	case 4:
		return 2, 2, true
	case 6:
		return 2, 3, true
	case 9:
		return 3, 3, true
	}
	return 0, 0, false
}

func normalizeSudoku(s *Slide, f func(string) string) error {
	s.Options, s.PoolFrom = nil, ""
	if s.SudokuSize == 0 {
		s.SudokuSize = DefaultSudokuSize
	}
	if _, _, ok := SudokuBox(s.SudokuSize); !ok {
		return verr(f("sudoku_size"), "choose 4, 6 or 9")
	}
	s.SudokuGivens = strings.TrimSpace(s.SudokuGivens)
	if s.SudokuGivens != "" {
		s.Difficulty, s.SudokuSeed = "", 0
		g, err := CheckSudoku(s.SudokuSize, s.SudokuGivens)
		if err != nil {
			return verr(f("sudoku_givens"), "%s", err.Error())
		}
		s.SudokuGivens = g.Puzzle
		s.Sudoku = g
		return nil
	}
	if s.Difficulty == "" {
		s.Difficulty = SudokuMedium
	}
	if s.Difficulty != SudokuEasy && s.Difficulty != SudokuMedium && s.Difficulty != SudokuHard {
		return verr(f("difficulty"), "choose easy, medium or hard")
	}
	if s.SudokuSeed == 0 {
		h := fnv.New32a()
		h.Write([]byte(s.ID))
		s.SudokuSeed = h.Sum32() | 1
	}
	s.Sudoku = GenerateSudoku(s.SudokuSize, s.Difficulty, s.SudokuSeed)
	return nil
}

// ---------- the board ----------

type sudokuBoard struct {
	n, br, bc int
	units     [][]int // rows, columns, boxes
	peers     [][]int
	all       uint16
}

var boards sync.Map // size → *sudokuBoard

func boardOf(n int) *sudokuBoard {
	if b, ok := boards.Load(n); ok {
		return b.(*sudokuBoard)
	}
	br, bc, _ := SudokuBox(n)
	b := &sudokuBoard{n: n, br: br, bc: bc, all: uint16(1<<n-1) << 1}
	for r := 0; r < n; r++ {
		u := make([]int, n)
		for c := range u {
			u[c] = r*n + c
		}
		b.units = append(b.units, u)
	}
	for c := 0; c < n; c++ {
		u := make([]int, n)
		for r := range u {
			u[r] = r*n + c
		}
		b.units = append(b.units, u)
	}
	for r0 := 0; r0 < n; r0 += br {
		for c0 := 0; c0 < n; c0 += bc {
			var u []int
			for r := r0; r < r0+br; r++ {
				for c := c0; c < c0+bc; c++ {
					u = append(u, r*n+c)
				}
			}
			b.units = append(b.units, u)
		}
	}
	b.peers = make([][]int, n*n)
	for i := range b.peers {
		seen := map[int]bool{i: true}
		for _, u := range b.units {
			if !slices.Contains(u, i) {
				continue
			}
			for _, j := range u {
				if !seen[j] {
					seen[j] = true
					b.peers[i] = append(b.peers[i], j)
				}
			}
		}
	}
	boards.Store(n, b)
	return b
}

func (b *sudokuBoard) box(i int) int {
	r, c := i/b.n, i%b.n
	return (r/b.br)*(b.n/b.bc) + c/b.bc
}

func bits(m uint16) int {
	k := 0
	for ; m != 0; m &= m - 1 {
		k++
	}
	return k
}

func lowDigit(m uint16) int {
	for d := 1; d < 16; d++ {
		if m&(1<<d) != 0 {
			return d
		}
	}
	return 0
}

// countSolutions counts the solutions of g (0 = empty), stopping at limit.
func (b *sudokuBoard) countSolutions(g []int8, limit int) int {
	n := b.n
	rows, cols, boxes := make([]uint16, n), make([]uint16, n), make([]uint16, n)
	for i, v := range g {
		if v == 0 {
			continue
		}
		m := uint16(1) << v
		r, c, x := i/n, i%n, b.box(i)
		if rows[r]&m != 0 || cols[c]&m != 0 || boxes[x]&m != 0 {
			return 0
		}
		rows[r] |= m
		cols[c] |= m
		boxes[x] |= m
	}
	work := append([]int8(nil), g...)
	count := 0
	var solve func() bool
	solve = func() bool {
		best, bestMask, bestN := -1, uint16(0), 99
		for i, v := range work {
			if v != 0 {
				continue
			}
			m := b.all &^ (rows[i/n] | cols[i%n] | boxes[b.box(i)])
			k := bits(m)
			if k == 0 {
				return false
			}
			if k < bestN {
				best, bestMask, bestN = i, m, k
				if k == 1 {
					break
				}
			}
		}
		if best < 0 {
			count++
			return count >= limit
		}
		r, c, x := best/n, best%n, b.box(best)
		for d := 1; d <= n; d++ {
			m := uint16(1) << d
			if bestMask&m == 0 {
				continue
			}
			work[best] = int8(d)
			rows[r] |= m
			cols[c] |= m
			boxes[x] |= m
			stop := solve()
			rows[r] &^= m
			cols[c] &^= m
			boxes[x] &^= m
			work[best] = 0
			if stop {
				return true
			}
		}
		return false
	}
	solve()
	return count
}

// solution returns the solution of a puzzle with exactly one.
func (b *sudokuBoard) solution(g []int8) []int8 {
	work := append([]int8(nil), g...)
	cand := b.candidates(work)
	var solve func() bool
	solve = func() bool {
		best := -1
		for i, v := range work {
			if v == 0 && (best < 0 || bits(cand[i]) < bits(cand[best])) {
				best = i
			}
		}
		if best < 0 {
			return true
		}
		for d := 1; d <= b.n; d++ {
			if cand[best]&(1<<d) == 0 {
				continue
			}
			saved := append([]uint16(nil), cand...)
			if b.place(work, cand, best, d) && solve() {
				return true
			}
			copy(cand, saved)
			work[best] = 0
		}
		return false
	}
	solve()
	return work
}

func (b *sudokuBoard) candidates(g []int8) []uint16 {
	cand := make([]uint16, len(g))
	for i := range cand {
		if g[i] == 0 {
			cand[i] = b.all
		}
	}
	for i, v := range g {
		if v != 0 {
			for _, p := range b.peers[i] {
				cand[p] &^= 1 << v
			}
		}
	}
	return cand
}

// place sets digit d at i and removes it from the peers' candidates; false
// when a peer is left without any.
func (b *sudokuBoard) place(g []int8, cand []uint16, i, d int) bool {
	g[i] = int8(d)
	cand[i] = 0
	for _, p := range b.peers[i] {
		if g[p] == 0 {
			cand[p] &^= 1 << d
			if cand[p] == 0 {
				return false
			}
		}
	}
	return true
}

// technique returns the hardest technique level the logic solver needs to
// solve g, always trying the simplest technique first; TechSearch when it
// gets stuck.
func (b *sudokuBoard) technique(g []int8) int {
	work := append([]int8(nil), g...)
	cand := b.candidates(work)
	level := TechNakedSingles
	for {
		left := 0
		for _, v := range work {
			if v == 0 {
				left++
			}
		}
		if left == 0 {
			return level
		}
		if b.nakedSingle(work, cand) {
			continue
		}
		if b.hiddenSingle(work, cand) {
			level = max(level, TechHiddenSingles)
			continue
		}
		if b.lockedCandidates(work, cand) || b.nakedPairs(work, cand) {
			level = max(level, TechPairs)
			continue
		}
		return TechSearch
	}
}

func (b *sudokuBoard) nakedSingle(g []int8, cand []uint16) bool {
	for i, v := range g {
		if v == 0 && bits(cand[i]) == 1 {
			b.place(g, cand, i, lowDigit(cand[i]))
			return true
		}
	}
	return false
}

func (b *sudokuBoard) hiddenSingle(g []int8, cand []uint16) bool {
	for _, u := range b.units {
		for d := 1; d <= b.n; d++ {
			at, k := -1, 0
			for _, i := range u {
				if g[i] == int8(d) {
					k = -1
					break
				}
				if cand[i]&(1<<d) != 0 {
					at = i
					k++
				}
			}
			if k == 1 {
				b.place(g, cand, at, d)
				return true
			}
		}
	}
	return false
}

// lockedCandidates applies pointing (a digit's cells in a box all in one
// row or column) and claiming (a digit's cells in a row or column all in
// one box): the digit leaves the rest of the other unit.
func (b *sudokuBoard) lockedCandidates(g []int8, cand []uint16) bool {
	changed := false
	for ui, u := range b.units {
		for d := 1; d <= b.n; d++ {
			m := uint16(1) << d
			var cells []int
			for _, i := range u {
				if g[i] == 0 && cand[i]&m != 0 {
					cells = append(cells, i)
				}
			}
			if len(cells) < 2 {
				continue
			}
			for vi, v := range b.units {
				if vi == ui {
					continue
				}
				inside := true
				for _, i := range cells {
					inside = inside && slices.Contains(v, i)
				}
				if !inside {
					continue
				}
				for _, j := range v {
					if g[j] == 0 && cand[j]&m != 0 && !slices.Contains(u, j) {
						cand[j] &^= m
						changed = true
					}
				}
			}
		}
	}
	return changed
}

func (b *sudokuBoard) nakedPairs(g []int8, cand []uint16) bool {
	changed := false
	for _, u := range b.units {
		for x := 0; x < len(u); x++ {
			i := u[x]
			if g[i] != 0 || bits(cand[i]) != 2 {
				continue
			}
			for y := x + 1; y < len(u); y++ {
				j := u[y]
				if g[j] != 0 || cand[j] != cand[i] {
					continue
				}
				for _, k := range u {
					if k != i && k != j && g[k] == 0 && cand[k]&cand[i] != 0 {
						cand[k] &^= cand[i]
						changed = true
					}
				}
			}
		}
	}
	return changed
}

// ---------- generator ----------

var sudokuCache = struct {
	sync.Mutex
	m map[string]SudokuGrid
}{m: map[string]SudokuGrid{}}

// GenerateSudoku returns the puzzle for a size, difficulty and seed: the
// same input always gives the same puzzle, which has exactly one solution.
func GenerateSudoku(n int, level string, seed uint32) *SudokuGrid {
	key := fmt.Sprintf("%d\x00%s\x00%d", n, level, seed)
	sudokuCache.Lock()
	if g, ok := sudokuCache.m[key]; ok {
		sudokuCache.Unlock()
		return &g
	}
	sudokuCache.Unlock()
	g := generateSudoku(n, level, seed)
	sudokuCache.Lock()
	if len(sudokuCache.m) >= 256 {
		sudokuCache.m = map[string]SudokuGrid{}
	}
	sudokuCache.m[key] = *g
	sudokuCache.Unlock()
	return g
}

func generateSudoku(n int, level string, seed uint32) *SudokuGrid {
	b := boardOf(n)
	spec := sudokuLevels[n][level]
	var best *SudokuGrid
	bestScore := -1
	for attempt := 0; attempt < sudokuAttempts; attempt++ {
		r := newRNG(fmt.Sprintf("sudoku\x00%d\x00%s\x00%d\x00%d", n, level, seed, attempt))
		sol := b.fill(r)
		puz := append([]int8(nil), sol...)
		order := make([]int, n*n)
		for i := range order {
			order[i] = i
		}
		for i := len(order) - 1; i > 0; i-- {
			j := int(r.next() % uint32(i+1))
			order[i], order[j] = order[j], order[i]
		}
		givens := n * n
		for _, i := range order {
			if givens <= spec.Stop {
				break
			}
			v := puz[i]
			puz[i] = 0
			if b.countSolutions(puz, 2) != 1 || b.technique(puz) > spec.MaxTech {
				puz[i] = v
				continue
			}
			givens--
		}
		tech := b.technique(puz)
		g := &SudokuGrid{Size: n, BoxRows: b.br, BoxCols: b.bc, Puzzle: digits(puz), Solution: digits(sol), Givens: givens, Technique: SudokuTechniques[tech]}
		// The best is a puzzle at the level's technique with the fewest
		// givens; failing that, the hardest technique found.
		score := 1000*min(tech, spec.MinTech) - givens
		if tech >= spec.MinTech && givens <= spec.Stop+n/2 {
			return g
		}
		if score > bestScore {
			best, bestScore = g, score
		}
	}
	return best
}

// fill draws a complete grid with randomised backtracking.
func (b *sudokuBoard) fill(r *rng) []int8 {
	g := make([]int8, b.n*b.n)
	cand := b.candidates(g)
	var solve func(i int) bool
	solve = func(i int) bool {
		if i == len(g) {
			return true
		}
		ds := make([]int, 0, b.n)
		for d := 1; d <= b.n; d++ {
			if cand[i]&(1<<d) != 0 {
				ds = append(ds, d)
			}
		}
		for k := len(ds) - 1; k > 0; k-- {
			j := int(r.next() % uint32(k+1))
			ds[k], ds[j] = ds[j], ds[k]
		}
		for _, d := range ds {
			saved := append([]uint16(nil), cand...)
			if b.place(g, cand, i, d) && solve(i+1) {
				return true
			}
			copy(cand, saved)
			g[i] = 0
		}
		return false
	}
	solve(0)
	return g
}

func digits(g []int8) string {
	var sb strings.Builder
	for _, v := range g {
		sb.WriteByte(byte('0' + v))
	}
	return sb.String()
}

// ---------- typed puzzles ----------

// CheckSudoku reads a puzzle typed by the presenter: n² cells row by row,
// a digit 1–n for a given and 0, "." or "_" for an empty cell; spaces,
// line breaks and the separators | - + are ignored. It must have exactly
// one solution.
func CheckSudoku(n int, text string) (*SudokuGrid, error) {
	b := boardOf(n)
	var g []int8
	for _, ch := range text {
		switch {
		case ch == '.' || ch == '_' || ch == '0':
			g = append(g, 0)
		case ch >= '1' && ch <= rune('0'+n):
			g = append(g, int8(ch-'0'))
		case ch == '|' || ch == '-' || ch == '+' || ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == ',':
		default:
			return nil, fmt.Errorf("use the digits 1 to %d and . or 0 for an empty cell (found %q)", n, ch)
		}
	}
	if len(g) != n*n {
		return nil, fmt.Errorf("a %d×%d sudoku has %d cells, found %d", n, n, n*n, len(g))
	}
	names := []string{"row", "column", "box"}
	for ui, u := range b.units {
		seen := map[int8]bool{}
		for _, i := range u {
			if v := g[i]; v != 0 {
				if seen[v] {
					return nil, fmt.Errorf("%s %d has %d twice", names[ui/n], ui%n+1, v)
				}
				seen[v] = true
			}
		}
	}
	switch b.countSolutions(g, 2) {
	case 0:
		return nil, fmt.Errorf("the puzzle has no solution")
	case 2:
		return nil, fmt.Errorf("the puzzle has more than one solution: add givens")
	}
	givens := 0
	for _, v := range g {
		if v != 0 {
			givens++
		}
	}
	return &SudokuGrid{Size: n, BoxRows: b.br, BoxCols: b.bc, Puzzle: digits(g), Solution: digits(b.solution(g)), Givens: givens,
		Technique: SudokuTechniques[b.technique(g)]}, nil
}

// ---------- answers ----------

// SudokuCorrect returns the empty cells (as strings) whose digit in the
// answer is right, and the number of empty cells.
func SudokuCorrect(g *SudokuGrid, cells []int) (right []string, blanks int) {
	if g == nil {
		return nil, 0
	}
	for i := 0; i < len(g.Puzzle); i++ {
		if g.Puzzle[i] != '0' {
			continue
		}
		blanks++
		if i < len(cells) && cells[i] == int(g.Solution[i]-'0') {
			right = append(right, strconv.Itoa(i))
		}
	}
	return right, blanks
}

func normalizeSudokuAnswer(s *Slide, a Answer) (Answer, error) {
	g := s.Sudoku
	if g == nil {
		return Answer{}, verr("slide", "the puzzle is not ready")
	}
	if len(a.Cells) != g.Size*g.Size {
		return Answer{}, verr("cells", "send all %d cells", g.Size*g.Size)
	}
	for i, v := range a.Cells {
		if v < 0 || v > g.Size {
			return Answer{}, verr("cells", "digits are 0 to %d", g.Size)
		}
		if given := int(g.Puzzle[i] - '0'); given != 0 && v != given {
			return Answer{}, verr("cells", "a given cannot change")
		}
	}
	return Answer{Cells: a.Cells}, nil
}

package model

// Nonogram slides: a picture of filled cells that players rebuild from
// the clues, the lengths of the runs of filled cells in every row and
// column. The picture is painted in the editor, picked from the built-in
// pictures (NonogramPictures) or converted from an uploaded image in the
// editor; the server computes the clues and checks the picture with a line
// solver: whether it can be solved by line logic alone (one row or column
// at a time) and, when not, whether it has one solution. A picture that
// needs more than line logic is accepted with a warning and the cells the
// line solver cannot decide (Stuck), which the editor highlights.

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Nonogram is the nonogram slide type.
const Nonogram SlideType = "nonogram"

// Nonogram limits.
const (
	MinNonogramSide     = 5
	MaxNonogramSide     = 15
	DefaultNonogramSide = 10
	// NonogramMinMsPerCell is the least time per filled cell a completion
	// must take from the participant's first answer to count.
	NonogramMinMsPerCell = 150
	// MaxNonogramChecks is how many error checks a player may ask for
	// when the presenter allows them.
	MaxNonogramChecks = 3
)

// nonogramSearchBudget bounds the uniqueness search (line-solver rounds)
// for pictures that need more than line logic.
var nonogramSearchBudget = 4000

// Cell states of a nonogram answer.
const (
	NonoUnknown = 0
	NonoFilled  = 1
	NonoMarked  = 2 // marked empty (X)
)

// NonogramClues is what the server computes from a picture. Cells (the
// picture, "1" filled and "0" empty, row by row) and Colors (a CSS
// colour per cell, from a converted image) are left out for phones and
// the big screen until the reveal; on the shared board Cells holds the
// cells shown so far. Solutions is 1 when the picture has exactly one
// solution, 2 when it has more and 0 when the search ran out of budget;
// Stuck lists the cells line logic cannot decide (presenter only).
type NonogramClues struct {
	Rows         int      `json:"rows"`
	Cols         int      `json:"cols"`
	RowClues     [][]int  `json:"row_clues"`
	ColClues     [][]int  `json:"col_clues"`
	Cells        string   `json:"cells,omitempty"`
	Colors       []string `json:"colors,omitempty"`
	LineSolvable bool     `json:"line_solvable,omitempty"`
	Solutions    int      `json:"solutions,omitempty"`
	Stuck        []int    `json:"stuck,omitempty"`
}

var cssColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func normalizeNonogram(s *Slide, f func(string) string) error {
	s.Options, s.PoolFrom = nil, ""
	if s.NonoPicture != "" {
		p, ok := NonogramPictures[s.NonoPicture]
		if !ok {
			return verr(f("nono_picture"), "unknown picture")
		}
		if s.NonoCells == "" {
			s.NonoRows, s.NonoCols, s.NonoCells = p.Rows, p.Cols, p.Cells
		}
	}
	if s.NonoRows == 0 {
		s.NonoRows = DefaultNonogramSide
	}
	if s.NonoCols == 0 {
		s.NonoCols = DefaultNonogramSide
	}
	if s.NonoRows < MinNonogramSide || s.NonoRows > MaxNonogramSide || s.NonoCols < MinNonogramSide || s.NonoCols > MaxNonogramSide {
		return verr(f("nono_rows"), "rows and columns are %d to %d", MinNonogramSide, MaxNonogramSide)
	}
	cells, err := ParseNonogramCells(s.NonoCells, s.NonoRows, s.NonoCols)
	if err != nil {
		return verr(f("nono_cells"), "%s", err.Error())
	}
	s.NonoCells = cells
	if p, ok := NonogramPictures[s.NonoPicture]; ok && p.Cells != cells {
		s.NonoPicture = "" // painted over: no longer the built-in picture
	}
	if !strings.Contains(cells, "1") {
		return verr(f("nono_cells"), "fill at least one cell")
	}
	if len(s.NonoColors) > 0 {
		if len(s.NonoColors) != len(cells) {
			return verr(f("nono_colors"), "one colour per cell")
		}
		for i, c := range s.NonoColors {
			if cells[i] == '0' {
				s.NonoColors[i] = ""
			} else if !cssColor.MatchString(c) {
				return verr(f("nono_colors"), "colours are #rrggbb")
			}
		}
	}
	if !ValidMediaRef(s.NonoImage) {
		return verr(f("nono_image"), "invalid image reference")
	}
	s.Nonogram = SolveNonogramPicture(s.NonoRows, s.NonoCols, cells)
	return nil
}

// ParseNonogramCells reads a picture: rows×cols cells row by row, "1" or
// "#" for filled and "0" or "." for empty; spaces, line breaks and "|"
// are ignored. It returns the picture as "1" and "0".
func ParseNonogramCells(text string, rows, cols int) (string, error) {
	var b strings.Builder
	for _, ch := range text {
		switch ch {
		case '1', '#', 'X', 'x':
			b.WriteByte('1')
		case '0', '.', '_':
			b.WriteByte('0')
		case ' ', '\n', '\r', '\t', '|', ',':
		default:
			return "", verr("cells", "use # or 1 for a filled cell and . or 0 for an empty one")
		}
	}
	if b.Len() != rows*cols {
		return "", verr("cells", "a %d×%d picture has %d cells, found %d", rows, cols, rows*cols, b.Len())
	}
	return b.String(), nil
}

// lineClue returns the runs of filled cells in a line.
func lineClue(line []int8) []int {
	out := []int{}
	run := 0
	for _, v := range line {
		if v == 1 {
			run++
		} else if run > 0 {
			out = append(out, run)
			run = 0
		}
	}
	if run > 0 {
		out = append(out, run)
	}
	return out
}

// NonogramCluesOf returns the row and column clues of a picture given as
// cells (1 filled, anything else empty).
func NonogramCluesOf(rows, cols int, cell func(r, c int) bool) (rowClues, colClues [][]int) {
	line := make([]int8, max(rows, cols))
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			line[c] = 0
			if cell(r, c) {
				line[c] = 1
			}
		}
		rowClues = append(rowClues, lineClue(line[:cols]))
	}
	for c := 0; c < cols; c++ {
		for r := 0; r < rows; r++ {
			line[r] = 0
			if cell(r, c) {
				line[r] = 1
			}
		}
		colClues = append(colClues, lineClue(line[:rows]))
	}
	return rowClues, colClues
}

// SolveNonogramPicture computes the clues of a picture ("1"/"0" cells) and
// checks it with the line solver and, if needed, a bounded search.
func SolveNonogramPicture(rows, cols int, cells string) *NonogramClues {
	rc, cc := NonogramCluesOf(rows, cols, func(r, c int) bool { return cells[r*cols+c] == '1' })
	out := &NonogramClues{Rows: rows, Cols: cols, RowClues: rc, ColClues: cc}
	g, ok := lineSolve(rc, cc, newGrid(rows*cols))
	if ok && !hasUnknown(g) {
		out.LineSolvable, out.Solutions = true, 1
		return out
	}
	for i, v := range g {
		if v < 0 {
			out.Stuck = append(out.Stuck, i)
		}
	}
	budget := nonogramSearchBudget
	switch n := countNonograms(rc, cc, g, 2, &budget); {
	case budget <= 0:
		out.Solutions = 0
	default:
		out.Solutions = n
	}
	return out
}

func newGrid(n int) []int8 {
	g := make([]int8, n)
	for i := range g {
		g[i] = -1
	}
	return g
}

func hasUnknown(g []int8) bool {
	for _, v := range g {
		if v < 0 {
			return true
		}
	}
	return false
}

// solveLine returns what line logic decides for one line: every cell
// that is filled (1) or empty (0) in all placements of the clue that fit
// the known cells (-1 unknown); false when none fits.
func solveLine(clue []int, line []int8) ([]int8, bool) {
	n, k := len(line), len(clue)
	// fits[i][j]: clues j… can be placed in cells i… (i may be n+1).
	fits := make([][]bool, n+2)
	for i := range fits {
		fits[i] = make([]bool, k+1)
	}
	for i := n + 1; i >= 0; i-- {
		for j := k; j >= 0; j-- {
			switch {
			case i >= n:
				fits[i][j] = j == k
			case j == k:
				fits[i][j] = line[i] != 1 && fits[i+1][j]
			default:
				ok := line[i] != 1 && fits[i+1][j]
				if !ok && canBlock(line, i, clue[j]) {
					ok = fits[min(i+clue[j]+1, n+1)][j+1] || (i+clue[j] == n && j+1 == k)
				}
				fits[i][j] = ok
			}
		}
	}
	if !fits[0][0] {
		return nil, false
	}
	canFill, canEmpty := make([]bool, n), make([]bool, n)
	reach := make([][]bool, n+2)
	for i := range reach {
		reach[i] = make([]bool, k+1)
	}
	reach[0][0] = true
	for i := 0; i <= n; i++ {
		for j := 0; j <= k; j++ {
			if !reach[i][j] || !fits[i][j] || i >= n {
				continue
			}
			if line[i] != 1 && fits[i+1][j] {
				canEmpty[i] = true
				reach[i+1][j] = true
			}
			if j < k && canBlock(line, i, clue[j]) {
				next := min(i+clue[j]+1, n+1)
				if fits[next][j+1] || (i+clue[j] == n && j+1 == k) {
					for x := i; x < i+clue[j]; x++ {
						canFill[x] = true
					}
					if i+clue[j] < n {
						canEmpty[i+clue[j]] = true
					}
					reach[next][j+1] = true
				}
			}
		}
	}
	out := make([]int8, n)
	for i := range out {
		switch {
		case canFill[i] && !canEmpty[i]:
			out[i] = 1
		case canEmpty[i] && !canFill[i]:
			out[i] = 0
		case canFill[i]:
			out[i] = -1
		default:
			return nil, false
		}
	}
	return out, true
}

// canBlock reports whether a block of length l can start at i: no known
// empty cell inside and no filled cell right after it.
func canBlock(line []int8, i, l int) bool {
	if i+l > len(line) {
		return false
	}
	for x := i; x < i+l; x++ {
		if line[x] == 0 {
			return false
		}
	}
	return i+l == len(line) || line[i+l] != 1
}

// lineSolve applies solveLine to every row and column until nothing
// changes; false on a contradiction.
func lineSolve(rowClues, colClues [][]int, g []int8) ([]int8, bool) {
	rows, cols := len(rowClues), len(colClues)
	g = append([]int8(nil), g...)
	line := make([]int8, max(rows, cols))
	for changed := true; changed; {
		changed = false
		for r := 0; r < rows; r++ {
			copy(line, g[r*cols:r*cols+cols])
			out, ok := solveLine(rowClues[r], line[:cols])
			if !ok {
				return g, false
			}
			for c, v := range out {
				if v >= 0 && g[r*cols+c] < 0 {
					g[r*cols+c] = v
					changed = true
				}
			}
		}
		for c := 0; c < cols; c++ {
			for r := 0; r < rows; r++ {
				line[r] = g[r*cols+c]
			}
			out, ok := solveLine(colClues[c], line[:rows])
			if !ok {
				return g, false
			}
			for r, v := range out {
				if v >= 0 && g[r*cols+c] < 0 {
					g[r*cols+c] = v
					changed = true
				}
			}
		}
	}
	return g, true
}

// countNonograms counts the solutions from a line-solved grid by trying
// both values of an unknown cell, stopping at limit or when the budget
// of line-solver runs is spent.
func countNonograms(rowClues, colClues [][]int, g []int8, limit int, budget *int) int {
	at := -1
	for i, v := range g {
		if v < 0 {
			at = i
			break
		}
	}
	if at < 0 {
		return 1
	}
	count := 0
	for _, v := range []int8{1, 0} {
		if *budget <= 0 || count >= limit {
			break
		}
		*budget--
		try := append([]int8(nil), g...)
		try[at] = v
		next, ok := lineSolve(rowClues, colClues, try)
		if ok {
			count += countNonograms(rowClues, colClues, next, limit-count, budget)
		}
	}
	return count
}

// NonogramMatches reports whether the filled cells of an answer give the
// clues (any picture with the same clues counts as solved).
func NonogramMatches(n *NonogramClues, cells []int) bool {
	if n == nil || len(cells) != n.Rows*n.Cols {
		return false
	}
	rc, cc := NonogramCluesOf(n.Rows, n.Cols, func(r, c int) bool { return cells[r*n.Cols+c] == NonoFilled })
	return sameClues(rc, n.RowClues) && sameClues(cc, n.ColClues)
}

func sameClues(a, b [][]int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

// NonogramRight returns the picture's filled cells (as strings) that the
// answer fills, the number of filled cells, and the wrong cells: filled
// where the picture is empty or marked empty where it is filled. Only the
// rows and columns of wrong cells reach the phone (NonogramWrongLines).
func NonogramRight(s *Slide, cells []int) (right []string, filled int, wrong []int) {
	for i := 0; i < len(s.NonoCells) && i < len(cells); i++ {
		on := s.NonoCells[i] == '1'
		if on {
			filled++
			if cells[i] == NonoFilled {
				right = append(right, strconv.Itoa(i))
			}
		}
		if (on && cells[i] == NonoMarked) || (!on && cells[i] == NonoFilled) {
			wrong = append(wrong, i)
		}
	}
	return right, filled, wrong
}

// NonogramWrongLines returns the rows and columns that hold a wrong cell:
// what an error check tells the player (never the cells themselves, which
// would give the picture away to a player who fills every cell).
func NonogramWrongLines(cols int, wrong []int) (rows, columns []int) {
	seenR, seenC := map[int]bool{}, map[int]bool{}
	for _, i := range wrong {
		if r := i / cols; !seenR[r] {
			seenR[r] = true
			rows = append(rows, r)
		}
		if c := i % cols; !seenC[c] {
			seenC[c] = true
			columns = append(columns, c)
		}
	}
	sort.Ints(rows)
	sort.Ints(columns)
	return rows, columns
}

func normalizeNonogramAnswer(s *Slide, a Answer) (Answer, error) {
	if s.Nonogram == nil {
		return Answer{}, verr("slide", "the puzzle is not ready")
	}
	if len(a.Cells) != s.NonoRows*s.NonoCols {
		return Answer{}, verr("cells", "send all %d cells", s.NonoRows*s.NonoCols)
	}
	for _, v := range a.Cells {
		if v < NonoUnknown || v > NonoMarked {
			return Answer{}, verr("cells", "cells are 0 (unknown), 1 (filled) or 2 (marked empty)")
		}
	}
	if a.Check && !s.NonoCheck {
		return Answer{}, verr("check", "this nonogram has no error check")
	}
	return Answer{Cells: a.Cells, Check: a.Check}, nil
}

package model

import (
	"strings"
	"testing"
	"time"
)

// validSolution reports whether a solution string is a filled, valid grid
// that keeps the puzzle's givens.
func validSolution(t *testing.T, g *SudokuGrid) {
	t.Helper()
	b := boardOf(g.Size)
	if len(g.Solution) != g.Size*g.Size || len(g.Puzzle) != len(g.Solution) {
		t.Fatalf("lengths %d %d", len(g.Puzzle), len(g.Solution))
	}
	for i := range g.Puzzle {
		if g.Puzzle[i] != '0' && g.Puzzle[i] != g.Solution[i] {
			t.Fatalf("given %d changed", i)
		}
	}
	for _, u := range b.units {
		seen := map[byte]bool{}
		for _, i := range u {
			c := g.Solution[i]
			if c < '1' || c > byte('0'+g.Size) || seen[c] {
				t.Fatalf("unit %v invalid in %s", u, g.Solution)
			}
			seen[c] = true
		}
	}
}

func grid(s string) []int8 {
	g := make([]int8, len(s))
	for i := range s {
		g[i] = int8(s[i] - '0')
	}
	return g
}

func TestGenerateSudoku_UniqueAndDeterministic(t *testing.T) {
	for _, n := range []int{4, 6, 9} {
		for _, level := range []string{SudokuEasy, SudokuMedium, SudokuHard} {
			for seed := uint32(1); seed <= 4; seed++ {
				g := generateSudoku(n, level, seed)
				validSolution(t, g)
				if got := boardOf(n).countSolutions(grid(g.Puzzle), 2); got != 1 {
					t.Fatalf("%d %s %d: %d solutions", n, level, seed, got)
				}
				if again := generateSudoku(n, level, seed); *again != *g {
					t.Fatalf("%d %s %d not deterministic", n, level, seed)
				}
				if g.Givens != n*n-strings.Count(g.Puzzle, "0") {
					t.Fatalf("givens %d", g.Givens)
				}
				if c := GenerateSudoku(n, level, seed); *c != *g {
					t.Fatal("cache differs")
				}
			}
		}
	}
	if *generateSudoku(9, SudokuEasy, 1) == *generateSudoku(9, SudokuEasy, 2) {
		t.Fatal("seeds give the same puzzle")
	}
}

func TestGenerateSudoku_Difficulty(t *testing.T) {
	// The levels differ in givens and in the techniques they need (see
	// the table in sudoku.go and docs/USAGE.md).
	tech := map[string]int{}
	for i, name := range SudokuTechniques {
		tech[name] = i
	}
	for _, n := range []int{4, 6, 9} {
		var easy, medium, hard int
		for seed := uint32(1); seed <= 6; seed++ {
			e, m, h := generateSudoku(n, SudokuEasy, seed), generateSudoku(n, SudokuMedium, seed), generateSudoku(n, SudokuHard, seed)
			if tech[e.Technique] > TechHiddenSingles || tech[m.Technique] > TechHiddenSingles || tech[h.Technique] > TechPairs {
				t.Fatalf("%d: techniques %s %s %s", n, e.Technique, m.Technique, h.Technique)
			}
			if !(e.Givens > m.Givens && m.Givens > h.Givens) {
				t.Fatalf("%d seed %d: givens %d %d %d", n, seed, e.Givens, m.Givens, h.Givens)
			}
			easy += e.Givens
			medium += m.Givens
			hard += h.Givens
			if n == 9 && (tech[m.Technique] != TechHiddenSingles || tech[h.Technique] != TechPairs) {
				t.Fatalf("9×9 seed %d: medium %s, hard %s", seed, m.Technique, h.Technique)
			}
			if n == 9 && (e.Givens < 36 || m.Givens > 35 || h.Givens > 30) {
				t.Fatalf("9×9 givens %d %d %d", e.Givens, m.Givens, h.Givens)
			}
		}
		t.Logf("%d×%d average givens: easy %.1f, medium %.1f, hard %.1f", n, n, float64(easy)/6, float64(medium)/6, float64(hard)/6)
	}
}

func TestGenerateSudoku_Fast(t *testing.T) {
	start := time.Now()
	for seed := uint32(100); seed < 105; seed++ {
		generateSudoku(9, SudokuHard, seed)
	}
	if d := time.Since(start) / 5; d > 2*time.Second {
		t.Fatalf("a hard 9×9 takes %v", d)
	}
}

func TestSudokuTechnique(t *testing.T) {
	b := boardOf(9)
	// One missing digit per row: naked singles only.
	sol := generateSudoku(9, SudokuEasy, 7).Solution
	g := grid(sol)
	for r := 0; r < 9; r++ {
		g[r*9+r] = 0
	}
	if got := b.technique(g); got != TechNakedSingles {
		t.Fatalf("naked singles: %d", got)
	}
	// An empty grid cannot be solved by logic.
	if got := b.technique(make([]int8, 81)); got != TechSearch {
		t.Fatalf("empty grid: %d", got)
	}
	if b.countSolutions(make([]int8, 16), 2) != 2 || boardOf(4).countSolutions(grid("1100000000000000"), 2) != 0 {
		t.Fatal("count")
	}
}

func TestCheckSudoku(t *testing.T) {
	// A known puzzle with one solution.
	p := `53..7....
6..195...
.98....6.
8...6...3
4..8.3..1
7...2...6
.6....28.
...419..5
....8..79`
	g, err := CheckSudoku(9, p)
	if err != nil {
		t.Fatal(err)
	}
	validSolution(t, g)
	if !strings.HasPrefix(g.Solution, "534678912") || g.Givens != 30 || g.Technique == "" {
		t.Fatalf("%+v", g)
	}
	if _, err := CheckSudoku(4, "1 2 | 3 4\n3 4 | 1 2\n-----+----\n2 1 | 4 3\n4 3 | 2 _"); err != nil {
		t.Fatalf("separators: %v", err)
	}
	for text, want := range map[string]string{
		"12":                    "has 16 cells, found 2",
		"1234341221434x21":      "found 'x'",
		"000000000000000" + "5": "found '5'",
		"1100000000000000":      "row 1 has 1 twice",
		"1000100000000000":      "column 1 has 1 twice",
		"1000010000000000":      "box 1 has 1 twice",
		"1234341221434312":      "column 3 has 1 twice",
		"0000000000000000":      "more than one solution",
		"1234 34__ 2___ 4___":   "more than one solution",
		".23. .... ...1 ...4":   "no solution",
	} {
		if _, err := CheckSudoku(4, text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
	for _, text := range []string{"1234341221434321", "1234 3412 2143 432_", "12+34|34-12\n21|43\r\n43\t21", "1,2,3,4,3,4,1,2,2,1,4,3,4,3,2,1"} {
		if _, err := CheckSudoku(4, text); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestNormalizeSudoku(t *testing.T) {
	s := Slide{ID: "sdk", Type: Sudoku, Title: "S", Options: []Option{{ID: "x", Label: "x"}}, PoolFrom: "w"}
	if err := normalizeSudoku(&s, func(f string) string { return f }); err != nil {
		t.Fatal(err)
	}
	if s.SudokuSize != 9 || s.Difficulty != SudokuMedium || s.SudokuSeed == 0 || s.Sudoku == nil || s.Options != nil || s.PoolFrom != "" {
		t.Fatalf("%+v", s)
	}
	seed := s.SudokuSeed
	if err := normalizeSudoku(&s, func(f string) string { return f }); err != nil || s.SudokuSeed != seed {
		t.Fatal("seed must stay")
	}
	for _, bad := range []Slide{{Type: Sudoku, SudokuSize: 5}, {Type: Sudoku, Difficulty: "insane"}, {Type: Sudoku, SudokuSize: 4, SudokuGivens: "1111"}} {
		if err := normalizeSudoku(&bad, func(f string) string { return f }); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	own := Slide{Type: Sudoku, SudokuSize: 4, SudokuGivens: "1234341221434...", Difficulty: SudokuHard, SudokuSeed: 9}
	if err := normalizeSudoku(&own, func(f string) string { return f }); err != nil || own.Difficulty != "" || own.SudokuSeed != 0 || own.SudokuGivens != "1234341221434000" || own.Sudoku.Givens != 13 {
		t.Fatalf("own puzzle: %v %+v", err, own)
	}
	// Other types drop the sudoku fields.
	mc := Slide{Type: MultipleChoice, SudokuSize: 9, Difficulty: "easy", SudokuSeed: 3, SudokuGivens: "1", Sudoku: &SudokuGrid{}}
	clearPuzzle(&mc)
	if mc.SudokuSize != 0 || mc.Difficulty != "" || mc.SudokuSeed != 0 || mc.SudokuGivens != "" || mc.Sudoku != nil {
		t.Fatalf("%+v", mc)
	}
}

func TestSudokuAnswer(t *testing.T) {
	s := Slide{Type: Sudoku, SudokuSize: 4, SudokuGivens: "1234341221430000"}
	if err := normalizeSudoku(&s, func(f string) string { return f }); err != nil {
		t.Fatal(err)
	}
	ok := []int{1, 2, 3, 4, 3, 4, 1, 2, 2, 1, 4, 3, 4, 3, 0, 1}
	a, err := NormalizeAnswer(&s, Answer{Cells: ok, Choices: []string{"x"}})
	if err != nil || len(a.Cells) != 16 || a.Choices != nil {
		t.Fatalf("%v %+v", err, a)
	}
	right, blanks := SudokuCorrect(s.Sudoku, ok)
	if blanks != 4 || strings.Join(right, ",") != "12,13,15" {
		t.Fatalf("%v %d", right, blanks)
	}
	if r, b := SudokuCorrect(nil, ok); r != nil || b != 0 {
		t.Fatal("nil grid")
	}
	bad := [][]int{ok[:15], append([]int{2}, ok[1:]...), append(append([]int{}, ok[:15]...), 5), append(append([]int{}, ok[:15]...), -1)}
	for _, c := range bad {
		if _, err := NormalizeAnswer(&s, Answer{Cells: c}); err == nil {
			t.Errorf("%v accepted", c)
		}
	}
	if _, err := NormalizeAnswer(&Slide{Type: Sudoku}, Answer{Cells: ok}); err == nil {
		t.Fatal("no grid")
	}
	if r, c, ok := SudokuBox(7); ok || r != 0 || c != 0 {
		t.Fatal("box 7")
	}
}

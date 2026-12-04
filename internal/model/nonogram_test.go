package model

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestNonogramClues(t *testing.T) {
	p := picture("##.#.", ".....", "#####", "#...#", ".#.#.")
	rc, cc := NonogramCluesOf(p.Rows, p.Cols, func(r, c int) bool { return p.Cells[r*p.Cols+c] == '1' })
	wantR := [][]int{{2, 1}, {}, {5}, {1, 1}, {1, 1}}
	wantC := [][]int{{1, 2}, {1, 1, 1}, {1}, {1, 1, 1}, {2}}
	if !sameClues(rc, wantR) || !sameClues(cc, wantC) {
		t.Fatalf("clues %v %v", rc, cc)
	}
	if sameClues(rc, wantC) || sameClues([][]int{{1}}, [][]int{{2}}) || sameClues([][]int{{1}}, [][]int{{1, 1}}) {
		t.Fatal("sameClues")
	}
}

func TestSolveLine(t *testing.T) {
	u := int8(-1)
	for _, c := range []struct {
		clue []int
		in   []int8
		want []int8
		ok   bool
	}{
		// Overlap: a 4 in 5 cells fills the middle three.
		{[]int{4}, []int8{u, u, u, u, u}, []int8{u, 1, 1, 1, u}, true},
		// A full line.
		{[]int{2, 2}, []int8{u, u, u, u, u}, []int8{1, 1, 0, 1, 1}, true},
		// No clue: all empty.
		{[]int{}, []int8{u, u, u}, []int8{0, 0, 0}, true},
		// A known empty cell splits the line.
		{[]int{2}, []int8{u, 0, u, u}, []int8{0, 0, 1, 1}, true},
		// A filled cell pins the block.
		{[]int{1}, []int8{u, 1, u}, []int8{0, 1, 0}, true},
		// Contradictions.
		{[]int{3}, []int8{u, 0, u}, nil, false},
		{[]int{}, []int8{u, 1}, nil, false},
		{[]int{1}, []int8{1, 1}, nil, false},
		// Nothing to decide.
		{[]int{1}, []int8{u, u}, []int8{u, u}, true},
	} {
		got, ok := solveLine(c.clue, c.in)
		if ok != c.ok || (ok && string(bytesOf(got)) != string(bytesOf(c.want))) {
			t.Errorf("%v %v: %v %v, want %v", c.clue, c.in, got, ok, c.want)
		}
	}
}

func bytesOf(g []int8) []byte {
	b := make([]byte, len(g))
	for i, v := range g {
		b[i] = byte(v + 1)
	}
	return b
}

func TestSolveNonogramPicture(t *testing.T) {
	// Line-solvable: a plus.
	plus := picture("..#..", "..#..", "#####", "..#..", "..#..")
	n := SolveNonogramPicture(5, 5, plus.Cells)
	if !n.LineSolvable || n.Solutions != 1 || n.Stuck != nil {
		t.Fatalf("plus %+v", n)
	}
	// Two diagonal dots have two solutions.
	diag := picture("#....", ".#...", ".....", ".....", ".....")
	n = SolveNonogramPicture(5, 5, diag.Cells)
	if n.LineSolvable || n.Solutions != 2 || len(n.Stuck) != 4 {
		t.Fatalf("diag %+v", n)
	}
	// A search that runs out of budget does not know.
	old := nonogramSearchBudget
	nonogramSearchBudget = 1
	if n := SolveNonogramPicture(5, 5, diag.Cells); n.Solutions != 0 {
		t.Fatalf("budget %+v", n)
	}
	nonogramSearchBudget = old
	budget := 0
	if countNonograms(n.RowClues, n.ColClues, newGrid(25), 2, &budget) != 0 {
		t.Fatal("no budget must find nothing")
	}
	big := strings.Repeat("10", 112) + "1"
	n = SolveNonogramPicture(15, 15, big)
	if n.Rows != 15 || len(n.RowClues) != 15 {
		t.Fatalf("15×15 %+v", n)
	}
	t.Logf("checkerboard 15×15: line %v, solutions %d", n.LineSolvable, n.Solutions)
}

func TestNonogramPictures(t *testing.T) {
	// The web app holds the same pictures.
	ts, err := os.ReadFile("../../web/src/lib/nonogram.ts")
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`(?m)^  (\w+): \[([^\]]*)\],$`)
	found := 0
	for _, m := range line.FindAllStringSubmatch(string(ts), -1) {
		rows := regexp.MustCompile(`'([#.]+)'`).FindAllStringSubmatch(m[2], -1)
		var rs []string
		for _, r := range rows {
			rs = append(rs, r[1])
		}
		if p, ok := NonogramPictures[m[1]]; !ok || picture(rs...) != p {
			t.Errorf("%s differs between Go and TypeScript", m[1])
		}
		found++
	}
	if found != len(NonogramPictures) || found != 8 {
		t.Fatalf("%d pictures in TypeScript, %d in Go", found, len(NonogramPictures))
	}
	for name, p := range NonogramPictures {
		n := SolveNonogramPicture(p.Rows, p.Cols, p.Cells)
		if !n.LineSolvable || n.Solutions != 1 {
			t.Errorf("%s: line solvable %v, solutions %d", name, n.LineSolvable, n.Solutions)
		}
	}
}

func TestNormalizeNonogram(t *testing.T) {
	f := func(s string) string { return s }
	s := Slide{Type: Nonogram, NonoPicture: "heart", Options: []Option{{ID: "x"}}}
	if err := normalizeNonogram(&s, f); err != nil {
		t.Fatal(err)
	}
	if s.NonoRows != 10 || s.NonoCols != 10 || s.NonoCells != NonogramPictures["heart"].Cells || s.Nonogram == nil || !s.Nonogram.LineSolvable || s.Options != nil {
		t.Fatalf("%+v", s)
	}
	// Painting over a built-in picture forgets its name.
	s.NonoCells = "1" + s.NonoCells[1:]
	if err := normalizeNonogram(&s, f); err != nil || s.NonoPicture != "" {
		t.Fatalf("painted: %v %q", err, s.NonoPicture)
	}
	cells := strings.Repeat("#....", 5)
	colors := make([]string, 25)
	for i := range colors {
		colors[i] = "#ff0000"
	}
	c := Slide{Type: Nonogram, NonoRows: 5, NonoCols: 5, NonoCells: cells, NonoColors: colors, NonoImage: "/media/aaaaaaaaaaaaaaaa"}
	if err := normalizeNonogram(&c, f); err != nil {
		t.Fatal(err)
	}
	if c.NonoCells != strings.Repeat("10000", 5) || c.NonoColors[0] != "#ff0000" || c.NonoColors[1] != "" {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []Slide{
		{NonoPicture: "dragon"},
		{NonoRows: 4, NonoCols: 5, NonoCells: strings.Repeat("1", 20)},
		{NonoRows: 5, NonoCols: 16},
		{NonoRows: 5, NonoCols: 5, NonoCells: strings.Repeat("1", 24)},
		{NonoRows: 5, NonoCols: 5, NonoCells: strings.Repeat("0", 25)},
		{NonoRows: 5, NonoCols: 5, NonoCells: strings.Repeat("a", 25)},
		{NonoRows: 5, NonoCols: 5, NonoCells: strings.Repeat("1", 25), NonoColors: []string{"#fff"}},
		{NonoRows: 5, NonoCols: 5, NonoCells: strings.Repeat("1", 25), NonoColors: append([]string{"red"}, colors[1:]...)},
		{NonoRows: 5, NonoCols: 5, NonoCells: strings.Repeat("1", 25), NonoImage: "javascript:x"},
	} {
		bad.Type = Nonogram
		if err := normalizeNonogram(&bad, f); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	// Default size, with separators.
	d := Slide{Type: Nonogram, NonoCells: strings.Repeat("#.........|\n", 10)}
	if err := normalizeNonogram(&d, f); err != nil || d.NonoRows != 10 {
		t.Fatalf("default %v", err)
	}
	mc := Slide{Type: MultipleChoice, NonoRows: 5, NonoCells: "1", NonoCheck: true, Nonogram: &NonogramClues{}}
	clearPuzzle(&mc)
	if mc.NonoRows != 0 || mc.NonoCells != "" || mc.NonoCheck || mc.Nonogram != nil {
		t.Fatalf("%+v", mc)
	}
}

func TestNonogramAnswer(t *testing.T) {
	s := Slide{Type: Nonogram, NonoRows: 5, NonoCols: 5, NonoCells: strings.Repeat("11000", 5)}
	if err := normalizeNonogram(&s, func(f string) string { return f }); err != nil {
		t.Fatal(err)
	}
	ans := make([]int, 25)
	for r := 0; r < 5; r++ {
		ans[r*5], ans[r*5+1], ans[r*5+2] = 1, 1, 2
	}
	a, err := NormalizeAnswer(&s, Answer{Cells: ans, Check: true, WrongRows: []int{1}, Checks: 9})
	if err == nil {
		t.Fatal("a check without the option")
	}
	s.NonoCheck = true
	a, err = NormalizeAnswer(&s, Answer{Cells: ans, Check: true, WrongRows: []int{1}, WrongCols: []int{1}, Checks: 9})
	if err != nil || !a.Check || a.WrongRows != nil || a.WrongCols != nil || a.Checks != 0 {
		t.Fatalf("%v %+v", err, a)
	}
	if !NonogramMatches(s.Nonogram, ans) || NonogramMatches(s.Nonogram, ans[:24]) || NonogramMatches(nil, ans) {
		t.Fatal("matches")
	}
	right, filled, wrong := NonogramRight(&s, ans)
	if len(right) != 10 || filled != 10 || wrong != nil {
		t.Fatalf("%v %d %v", right, filled, wrong)
	}
	ans[0], ans[2], ans[1] = 2, 1, 0
	right, _, wrong = NonogramRight(&s, ans)
	if len(right) != 8 || len(wrong) != 2 || wrong[0] != 0 || wrong[1] != 2 || NonogramMatches(s.Nonogram, ans) {
		t.Fatalf("%v %v", right, wrong)
	}
	for _, bad := range [][]int{ans[:3], append(append([]int{}, ans[:24]...), 3)} {
		if _, err := NormalizeAnswer(&s, Answer{Cells: bad}); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, err := NormalizeAnswer(&Slide{Type: Nonogram}, Answer{Cells: ans}); err == nil {
		t.Fatal("no clues")
	}
	rows, cols := NonogramWrongLines(5, []int{12, 2, 13, 7})
	if len(rows) != 3 || rows[0] != 0 || rows[2] != 2 || len(cols) != 2 || cols[0] != 2 || cols[1] != 3 {
		t.Fatalf("wrong lines %v %v", rows, cols)
	}
	if _, err := ParseNonogramCells("##", 1, 3); err == nil {
		t.Fatal("short")
	}
}

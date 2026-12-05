package model

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func clue(id, label, answer string) Option { return Option{ID: id, Label: label, Match: answer} }

// gridOf renders a crossword into rows of letters ('.' for blocks) and
// fails on conflicting letters.
func gridOf(t *testing.T, g *CrosswordGrid) []string {
	t.Helper()
	cells := make([][]rune, g.Height)
	for r := range cells {
		cells[r] = []rune(strings.Repeat(".", g.Width))
	}
	for _, e := range g.Entries {
		w := []rune(e.Answer)
		if len(w) != e.Length {
			t.Fatalf("entry %s: length %d, answer %q", e.ID, e.Length, e.Answer)
		}
		for k, ch := range w {
			r, c := e.Row, e.Col+k
			if e.Down {
				r, c = e.Row+k, e.Col
			}
			if r < 0 || c < 0 || r >= g.Height || c >= g.Width {
				t.Fatalf("entry %s leaves the grid", e.ID)
			}
			if cells[r][c] != '.' && cells[r][c] != ch {
				t.Fatalf("conflict at %d,%d: %c vs %c", r, c, cells[r][c], ch)
			}
			cells[r][c] = ch
		}
	}
	out := make([]string, len(cells))
	for i, r := range cells {
		out[i] = string(r)
	}
	return out
}

// runs lists every horizontal and vertical run of two or more letters:
// a valid crossword has exactly one entry per run.
func runs(rows []string) int {
	n := 0
	grid := make([][]rune, len(rows))
	for i, r := range rows {
		grid[i] = []rune(r)
	}
	count := func(get func(i, j int) rune, a, b int) {
		for i := 0; i < a; i++ {
			l := 0
			for j := 0; j <= b; j++ {
				if j < b && get(i, j) != '.' {
					l++
					continue
				}
				if l >= 2 {
					n++
				}
				l = 0
			}
		}
	}
	h := len(grid)
	if h == 0 {
		return 0
	}
	w := len(grid[0])
	count(func(i, j int) rune { return grid[i][j] }, h, w)
	count(func(i, j int) rune { return grid[j][i] }, w, h)
	return n
}

func layout(t *testing.T, answers ...string) *CrosswordGrid {
	t.Helper()
	ids := make([]string, len(answers))
	words := make([][]rune, len(answers))
	for i, a := range answers {
		w, ok := PuzzleLetters(a)
		if !ok {
			t.Fatalf("%q not letters", a)
		}
		ids[i], words[i] = string(rune('a'+i)), w
	}
	return LayoutCrossword(ids, words)
}

func TestLayoutCrosswordInterlocks(t *testing.T) {
	g := layout(t, "planet", "earth", "mars", "venus", "saturn")
	rows := gridOf(t, g)
	if len(g.Entries) != 5 || runs(rows) != 5 {
		t.Fatalf("want 5 entries and 5 runs, got %d / %d\n%s", len(g.Entries), runs(rows), strings.Join(rows, "\n"))
	}
	across, down := 0, 0
	for _, e := range g.Entries {
		if e.Down {
			down++
		} else {
			across++
		}
	}
	if across == 0 || down == 0 {
		t.Fatalf("expected both directions: %+v", g.Entries)
	}
	// Numbers rise row by row; numbers start at 1 and are shared only by
	// entries with the same start cell.
	starts := map[int][2]int{}
	for _, e := range g.Entries {
		if p, ok := starts[e.Number]; ok && p != [2]int{e.Row, e.Col} {
			t.Fatalf("number %d used for two cells", e.Number)
		}
		starts[e.Number] = [2]int{e.Row, e.Col}
	}
	for n := 1; n <= len(starts); n++ {
		if _, ok := starts[n]; !ok {
			t.Fatalf("numbers not consecutive: %v", starts)
		}
		if n > 1 {
			a, b := starts[n-1], starts[n]
			if a[0] > b[0] || (a[0] == b[0] && a[1] >= b[1]) {
				t.Fatalf("numbering not row-major: %v", starts)
			}
		}
	}
}

func TestLayoutCrosswordStable(t *testing.T) {
	a := layout(t, "oslo", "stockholm", "helsinki", "copenhagen", "reykjavik")
	for i := 0; i < 5; i++ {
		if b := layout(t, "oslo", "stockholm", "helsinki", "copenhagen", "reykjavik"); !reflect.DeepEqual(a, b) {
			t.Fatal("layout differs between runs")
		}
	}
}

func TestLayoutCrosswordIsland(t *testing.T) {
	// "xyz" shares no letter with the others: it is placed on its own.
	g := layout(t, "abcd", "dcba", "xyz")
	rows := gridOf(t, g)
	if len(g.Entries) != 3 || runs(rows) != 3 {
		t.Fatalf("got\n%s", strings.Join(rows, "\n"))
	}
	var island CrossEntry
	for _, e := range g.Entries {
		if e.Answer == "XYZ" {
			island = e
		}
	}
	if island.Row < 2 {
		t.Fatalf("island should sit below the grid: %+v", island)
	}
}

func TestLayoutCrosswordUnicode(t *testing.T) {
	g := layout(t, "Smörgås-bord", "Ålesund", "Ærø")
	rows := gridOf(t, g)
	joined := strings.Join(rows, "")
	for _, ch := range []string{"Ö", "Å", "Æ", "Ø"} {
		if !strings.Contains(joined, ch) {
			t.Fatalf("missing %s in\n%s", ch, strings.Join(rows, "\n"))
		}
	}
	for _, e := range g.Entries {
		if strings.ContainsAny(e.Answer, " -") {
			t.Fatalf("separators kept: %q", e.Answer)
		}
	}
}

func TestLayoutCrosswordEdge(t *testing.T) {
	if g := LayoutCrossword(nil, nil); len(g.Entries) != 0 {
		t.Fatal("empty layout")
	}
	g := layout(t, "aa", "aa", "aa")
	if len(g.Entries) != 3 || runs(gridOf(t, g)) != 3 {
		t.Fatalf("identical answers: %+v", g)
	}
	// Many words stay valid crosswords.
	words := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliett",
		"kilo", "lima", "mike", "november", "oscar", "papa", "quebec", "romeo", "sierra", "tango"}
	g = layout(t, words...)
	if rows := gridOf(t, g); runs(rows) != len(words) {
		t.Fatalf("runs %d, want %d\n%s", runs(rows), len(words), strings.Join(rows, "\n"))
	}
}

// The limit (30 answers of up to 20 letters) lays out quickly and validly.
func TestLayoutCrosswordLimit(t *testing.T) {
	words := make([]string, MaxCrosswordWords)
	for i := range words {
		var b strings.Builder
		for k := 0; k < MaxCrosswordLetters; k++ {
			b.WriteByte(byte('a' + (i*7+k*k)%26))
		}
		words[i] = b.String()
	}
	start := time.Now()
	g := layout(t, words...)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("layout took %v", d)
	}
	if rows := gridOf(t, g); runs(rows) != len(words) {
		t.Fatalf("runs %d, want %d", runs(rows), len(words))
	}
}

func TestPuzzleLetters(t *testing.T) {
	w, ok := PuzzleLetters(" new-york  city ")
	if !ok || string(w) != "NEWYORKCITY" {
		t.Fatalf("%q %v", string(w), ok)
	}
	// Decomposed å (a + ring) is composed.
	if w, ok := PuzzleLetters("ångström"); !ok || string(w) != "ÅNGSTRÖM" {
		t.Fatalf("%q", string(w))
	}
	if _, ok := PuzzleLetters("r2d2"); ok {
		t.Fatal("digits accepted")
	}
}

func TestCrosswordMatches(t *testing.T) {
	cases := []struct {
		answer, typed string
		fuzzy, want   bool
	}{
		{"New York", "newyork", false, true},
		{"New York", "NEW-YORK", false, true},
		{"Malmö", "malmo", false, false},
		{"Malmö", "malmo", true, true},
		{"Copenhagen", "copenhagn", true, true},
		{"Copenhagen", "copenhagn", false, false},
		{"Oslo", "", true, false},
		{"Oslo", "olso", false, false},
	}
	for _, c := range cases {
		if got := CrosswordMatches(c.answer, c.typed, c.fuzzy); got != c.want {
			t.Errorf("%q vs %q fuzzy=%v: %v", c.answer, c.typed, c.fuzzy, got)
		}
	}
}

func TestNormalizeCrossword(t *testing.T) {
	s := Slide{Type: Crossword, Title: "Capitals", Fuzzy: true, SolveShare: 25,
		Options: []Option{clue("c1", "Norway", "Oslo"), clue("c2", "Sweden", "Stockholm")}}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	if s.Crossword == nil || len(s.Crossword.Entries) != 2 || !s.Fuzzy || s.Options[0].Match != "Oslo" || s.SolveShare != 25 {
		t.Fatalf("%+v", s)
	}
	bad := []Slide{
		{Type: Crossword, Title: "x", Options: []Option{clue("c1", "a", "Oslo")}},
		{Type: Crossword, Title: "x", Options: []Option{clue("c1", "a", "Oslo"), clue("c2", "b", "r2d2")}},
		{Type: Crossword, Title: "x", Options: []Option{clue("c1", "a", "Oslo"), clue("c2", "b", "x")}},
		{Type: Crossword, Title: "x", Options: []Option{clue("c1", "a", "Oslo"), clue("c2", "b", strings.Repeat("a", 21))}},
		{Type: Crossword, Title: "x", Options: []Option{clue("c1", "", "Oslo"), {ID: "c2", Image: "/media/abc", Match: "bergen"}}},
		{Type: Crossword, Title: "x", SolveShare: 101, Options: []Option{clue("c1", "a", "Oslo"), clue("c2", "b", "Bergen")}},
	}
	for i, b := range bad {
		if err := NormalizeSlide(&b, 0); !IsValidation(err) {
			t.Errorf("case %d: %v", i, err)
		}
	}
	// Other types drop the crossword settings.
	mc := Slide{Type: MultipleChoice, Title: "x", Options: []Option{clue("a", "A", "z")}, SolveShare: 3, CardSize: 4, Crossword: s.Crossword}
	if err := NormalizeSlide(&mc, 0); err != nil || mc.Crossword != nil || mc.SolveShare != 0 || mc.CardSize != 0 || mc.Options[0].Match != "" {
		t.Fatalf("%v %+v", err, mc)
	}
}

func terms(n int) []Option {
	out := make([]Option, n)
	for i := range out {
		out[i] = Option{ID: "t" + string(rune('a'+i)), Label: "Term " + string(rune('A'+i))}
	}
	return out
}

func TestNormalizeBingo(t *testing.T) {
	s := Slide{Type: Bingo, Title: "Bingo", Options: terms(16)}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	if s.CardSize != 4 || s.BingoMode != BingoClassic || s.BingoWin != BingoLine || s.FreeCenter {
		t.Fatalf("%+v", s)
	}
	free := Slide{Type: Bingo, Title: "B", CardSize: 3, FreeCenter: true, BingoMode: BingoBuzzword, BingoWin: BingoFull, Options: terms(8)}
	if err := NormalizeSlide(&free, 0); err != nil || free.BingoCells() != 8 {
		t.Fatal(err)
	}
	even := Slide{Type: Bingo, Title: "B", CardSize: 4, FreeCenter: true, Options: terms(16)}
	if err := NormalizeSlide(&even, 0); err != nil || even.FreeCenter {
		t.Fatal("4×4 has no centre", err)
	}
	dup := terms(9)
	dup[3].Label = "term a"
	bad := []Slide{
		{Type: Bingo, Title: "B", CardSize: 3, Options: terms(8)},
		{Type: Bingo, Title: "B", CardSize: 6, Options: terms(26)},
		{Type: Bingo, Title: "B", CardSize: 3, BingoMode: "lotto", Options: terms(9)},
		{Type: Bingo, Title: "B", CardSize: 3, BingoWin: "corners", Options: terms(9)},
		{Type: Bingo, Title: "B", CardSize: 3, Options: dup},
		{Type: Bingo, Title: "B", CardSize: 3, Options: append(terms(9), Option{ID: "img", Image: "/media/abc"})},
		{Type: Bingo, Title: "B", CardSize: 3, Options: make([]Option, MaxBingoTerms+1)},
		{Type: Bingo, Title: "B", CardSize: 3, PoolFrom: "bad id!"},
	}
	for i, b := range bad {
		if err := NormalizeSlide(&b, 0); !IsValidation(err) {
			t.Errorf("case %d: %v", i, err)
		}
	}
}

func TestNormalizePools(t *testing.T) {
	p := Presentation{Title: "P", Slides: []Slide{
		{ID: "wc", Type: WordCloud, Title: "Words"},
		{ID: "b", Type: Bingo, Title: "Bingo", CardSize: 3, PoolFrom: "wc"},
	}}
	if err := Normalize(&p); err != nil {
		t.Fatal(err)
	}
	bad := []Presentation{
		{Title: "P", Slides: []Slide{{ID: "b", Type: Bingo, Title: "Bingo", CardSize: 3, PoolFrom: "wc"}, {ID: "wc", Type: WordCloud, Title: "W"}}},
		{Title: "P", Slides: []Slide{{ID: "mc", Type: MultipleChoice, Title: "M", Options: terms(2)}, {ID: "b", Type: Bingo, Title: "B", CardSize: 3, PoolFrom: "mc"}}},
		{Title: "P", Slides: []Slide{{ID: "b", Type: Bingo, Title: "B", CardSize: 3, PoolFrom: "nope"}}},
	}
	for i, b := range bad {
		if err := Normalize(&b); !IsValidation(err) {
			t.Errorf("case %d: %v", i, err)
		}
	}
}

func TestBingoCard(t *testing.T) {
	s := Slide{ID: "s1", Type: Bingo, Title: "B", CardSize: 3, FreeCenter: true, Options: terms(12)}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	a := BingoCard(&s, "p1")
	if len(a) != 9 || a[4] != "" {
		t.Fatalf("%v", a)
	}
	if !reflect.DeepEqual(a, BingoCard(&s, "p1")) {
		t.Fatal("card not stable")
	}
	if reflect.DeepEqual(a, BingoCard(&s, "p2")) {
		t.Fatal("two players share a card")
	}
	seen := map[string]bool{}
	for _, id := range a {
		if id != "" && seen[id] {
			t.Fatal("duplicate term on card")
		}
		seen[id] = true
	}
	// A fixed card keeps the web app's mirror honest (web/tests/puzzles.test.ts).
	want := BingoCard(&Slide{ID: "fixed", Type: Bingo, CardSize: 3, Options: terms(9)}, "pid")
	if strings.Join(want, ",") != "tg,tc,tf,th,ti,te,ta,td,tb" {
		t.Fatalf("fixed card changed: %v", want)
	}
	// Too few terms (an answer pool): the rest are free squares.
	short := Slide{ID: "s2", Type: Bingo, CardSize: 3, Options: terms(4)}
	c := BingoCard(&short, "p")
	free := 0
	for _, id := range c {
		if id == "" {
			free++
		}
	}
	if len(c) != 9 || free != 5 {
		t.Fatalf("%v", c)
	}
	if BingoCard(&Slide{Type: Crossword}, "p") != nil {
		t.Fatal("not a bingo")
	}
}

func TestBingoWon(t *testing.T) {
	s := &Slide{Type: Bingo, CardSize: 3, BingoMode: BingoClassic, BingoWin: BingoLine}
	card := []string{"a", "b", "c", "d", "", "f", "g", "h", "i"}
	set := func(ids ...string) map[string]bool {
		m := map[string]bool{}
		for _, id := range ids {
			m[id] = true
		}
		return m
	}
	if BingoWon(s, card, set("a", "b"), set("a", "b", "c")) {
		t.Fatal("incomplete line")
	}
	if !BingoWon(s, card, set("a", "b", "c"), set("a", "b", "c")) {
		t.Fatal("row")
	}
	if BingoWon(s, card, set("a", "b", "c"), set("a", "b")) {
		t.Fatal("classic needs called squares")
	}
	if !BingoWon(s, card, set("a", "i"), set("a", "i")) {
		t.Fatal("diagonal through the free centre")
	}
	buzz := &Slide{Type: Bingo, CardSize: 3, BingoMode: BingoBuzzword, BingoWin: BingoLine}
	if !BingoWon(buzz, card, set("c", "f", "i"), nil) {
		t.Fatal("buzzword column")
	}
	full := &Slide{Type: Bingo, CardSize: 3, BingoMode: BingoBuzzword, BingoWin: BingoFull}
	if BingoWon(full, card, set("a", "b", "c"), nil) || !BingoWon(full, card, set("a", "b", "c", "d", "f", "g", "h", "i"), nil) {
		t.Fatal("full card")
	}
	if BingoWon(full, nil, nil, nil) {
		t.Fatal("empty card")
	}
	if len(BingoLines(5)) != 12 {
		t.Fatal("5×5 has 12 lines")
	}
}

func TestNormalizePuzzleAnswer(t *testing.T) {
	cw := Slide{Type: Crossword, Title: "C", Options: []Option{clue("c1", "a", "Oslo"), clue("c2", "b", "Bergen")}}
	if err := NormalizeSlide(&cw, 0); err != nil {
		t.Fatal(err)
	}
	a, err := NormalizeAnswer(&cw, Answer{Clues: map[string]string{"c1": "  oslo "}, Solved: []string{"c2"}, DoneAt: 5})
	if err != nil || a.Clues["c1"] != "oslo" || a.Solved != nil || a.DoneAt != 0 {
		t.Fatalf("%v %+v", err, a)
	}
	for _, bad := range []Answer{{}, {Clues: map[string]string{"zz": "x"}}, {Clues: map[string]string{"c1": strings.Repeat("a", 100)}}} {
		if _, err := NormalizeAnswer(&cw, bad); !IsValidation(err) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	b := Slide{Type: Bingo, Title: "B", CardSize: 3, Options: terms(9)}
	if err := NormalizeSlide(&b, 0); err != nil {
		t.Fatal(err)
	}
	a, err = NormalizeAnswer(&b, Answer{Marks: []string{"ta", "tb"}, Bingo: true, DoneAt: 9})
	if err != nil || len(a.Marks) != 2 || !a.Bingo || a.DoneAt != 0 {
		t.Fatalf("%v %+v", err, a)
	}
	for _, bad := range []Answer{{Marks: []string{"zz"}}, {Marks: []string{"ta", "ta"}}} {
		if _, err := NormalizeAnswer(&b, bad); !IsValidation(err) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

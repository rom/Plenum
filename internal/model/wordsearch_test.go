package model

import (
	"strings"
	"testing"
)

func word(id, w string) Option { return Option{ID: id, Label: w} }

func searchSlide(size int, back bool, words ...string) Slide {
	s := Slide{Type: WordSearch, Title: "Find", GridSize: size, Backwards: back}
	for i, w := range words {
		s.Options = append(s.Options, word("w"+itoaT(i), w))
	}
	return s
}

func itoaT(i int) string { return string(rune('a' + i)) }

// checkGrid verifies every word reads along its placement and in a
// straight line, and that the grid is size×size.
func checkGrid(t *testing.T, s *Slide) {
	t.Helper()
	g := s.WordGrid
	if g == nil || g.Size != s.GridSize || len(g.Rows) != s.GridSize {
		t.Fatalf("grid %+v", g)
	}
	for _, r := range g.Rows {
		if len([]rune(r)) != s.GridSize {
			t.Fatalf("row %q", r)
		}
	}
	words := SearchWords(s)
	for _, p := range g.Words {
		got := lineLetters(g, p.Row, p.Col, p.Row2, p.Col2)
		if string(got) != string(words[p.ID]) {
			t.Fatalf("%s reads %q, want %q", p.ID, string(got), string(words[p.ID]))
		}
	}
}

func TestWordSearchGenerate(t *testing.T) {
	s := searchSlide(10, false, "apple", "banana", "cherry", "date", "elder", "fig")
	if err := NormalizeSlideIn(&s, 0, "en"); err != nil {
		t.Fatal(err)
	}
	checkGrid(t, &s)
	// Deterministic: the same input gives the same grid.
	s2 := searchSlide(10, false, "apple", "banana", "cherry", "date", "elder", "fig")
	_ = NormalizeSlideIn(&s2, 0, "en")
	if strings.Join(s.WordGrid.Rows, "") != strings.Join(s2.WordGrid.Rows, "") {
		t.Fatal("not deterministic")
	}
	// Forward directions only: right, down, down-right, up-right.
	for _, p := range s.WordGrid.Words {
		if p.Col2 < p.Col || (p.Col2 == p.Col && p.Row2 < p.Row) {
			t.Fatalf("backwards placement without backwards: %+v", p)
		}
	}
	// Each word can be read exactly once.
	grid := make([][]rune, len(s.WordGrid.Rows))
	for i, r := range s.WordGrid.Rows {
		grid[i] = []rune(r)
	}
	for _, w := range SearchWords(&s) {
		if n := countInGrid(grid, w); n != 1 {
			t.Fatalf("%q found %d times", string(w), n)
		}
	}
	// Filler letters come from the language's alphabet.
	for _, r := range strings.Join(s.WordGrid.Rows, "") {
		if !strings.ContainsRune(wordAlphabets["en"], r) {
			t.Fatalf("filler %q", r)
		}
	}
}

func TestWordSearchBackwardsAndUnicode(t *testing.T) {
	s := searchSlide(8, true, "smörgås", "älg", "fjäll", "ö-land", "kaffe", "bröd", "sjö", "hav")
	if err := NormalizeSlideIn(&s, 0, "sv"); err != nil {
		t.Fatal(err)
	}
	checkGrid(t, &s)
	if string(SearchWords(&s)["wd"]) != "ÖLAND" {
		t.Fatalf("words %v", SearchWords(&s))
	}
	back := false
	for seed := 0; seed < 10 && !back; seed++ {
		s := searchSlide(8, true, "abcde", "fghij", "klmno", "pqrst", "uvwxy", "zabcd"+itoaT(seed))
		if err := NormalizeSlideIn(&s, 0, "fi"); err != nil {
			t.Fatal(err)
		}
		for _, p := range s.WordGrid.Words {
			back = back || p.Col2 < p.Col || (p.Col2 == p.Col && p.Row2 < p.Row)
		}
	}
	if !back {
		t.Fatal("backwards never used")
	}
	if a := WordAlphabet("da"); !strings.ContainsRune(string(a), 'Ø') || WordAlphabet("xx")[0] != 'A' {
		t.Fatal("alphabets")
	}
}

func TestWordSearchNormalize(t *testing.T) {
	s := searchSlide(0, false, "kort", "ord")
	if err := NormalizeSlide(&s, 0); err != nil || s.GridSize != DefaultWordGrid {
		t.Fatalf("default size: %v %d", err, s.GridSize)
	}
	s = searchSlide(0, false, "abcdefghijkl")
	if err := NormalizeSlide(&s, 0); err != nil || s.GridSize != 12 {
		t.Fatalf("size grows with the longest word: %v %d", err, s.GridSize)
	}
	// A pool slide may have no words of its own: no grid yet.
	s = Slide{Type: WordSearch, Title: "x", PoolFrom: "abcdefgh"}
	if err := NormalizeSlide(&s, 0); err != nil || s.WordGrid != nil {
		t.Fatalf("pool: %v %+v", err, s.WordGrid)
	}
	// Other types drop the word search fields.
	o := Slide{Type: OpenText, Title: "x", GridSize: 8, Backwards: true, WordGrid: &WordGrid{}}
	if err := NormalizeSlide(&o, 0); err != nil || o.GridSize != 0 || o.Backwards || o.WordGrid != nil {
		t.Fatalf("cleared: %v %+v", err, o)
	}
	bad := map[string]Slide{
		"no words":   {Type: WordSearch, Title: "x"},
		"not letter": searchSlide(8, false, "r2d2"),
		"one letter": searchSlide(8, false, "a"),
		"twice":      searchSlide(8, false, "Ord", "o-r-d"),
		"too small":  searchSlide(5, false, "ord"),
		"too large":  searchSlide(17, false, "ord"),
		"too long":   searchSlide(6, false, "abcdefg"),
		"no fit":     searchSlide(6, false, "abcdef", "ghijkl", "mnopqr", "stuvwx", "yzabcd", "efghij", "klmnop", "qrstuv"),
		"too many":   searchSlide(16, false, strings.Split(strings.Repeat("ab ", 21), " ")[:21]...),
	}
	for name, s := range bad {
		if err := NormalizeSlide(&s, 0); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFindWord(t *testing.T) {
	g := &WordGrid{Size: 4, Rows: []string{"CATX", "XOXX", "XXWX", "DOGX"}, Words: []WordPlace{{ID: "a", Row: 0, Col: 0, Row2: 0, Col2: 2}}}
	words := map[string][]rune{"a": []rune("CAT"), "b": []rune("COW"), "c": []rune("DOG")}
	cases := []struct {
		f    GridFind
		want string
	}{
		{GridFind{Row: 0, Col: 0, Row2: 0, Col2: 2}, "a"},
		{GridFind{Row: 0, Col: 2, Row2: 0, Col2: 0}, "a"}, // the other way round
		{GridFind{Row: 0, Col: 0, Row2: 2, Col2: 2}, "b"}, // diagonal
		{GridFind{Row: 3, Col: 2, Row2: 3, Col2: 0}, "c"},
		{GridFind{Row: 0, Col: 0, Row2: 0, Col2: 3}, ""}, // too long
		{GridFind{Row: 0, Col: 0, Row2: 1, Col2: 2}, ""}, // not a line
		{GridFind{Row: 0, Col: 0, Row2: 0, Col2: 0}, ""},
		{GridFind{Row: 0, Col: 0, Row2: 0, Col2: 9}, ""},
		{GridFind{Row: 9, Col: 0, Row2: 7, Col2: 0}, ""},
		{GridFind{Word: "c", Row: 3, Col: 2}, "c"}, // typed: from its last letter
		{GridFind{Word: "b", Row: 0, Col: 0}, "b"},
		{GridFind{Word: "b", Row: 1, Col: 1}, ""},
		{GridFind{Word: "zz", Row: 0, Col: 0}, ""},
	}
	for _, c := range cases {
		p, ok := FindWord(g, words, c.f)
		if (c.want == "") == ok || (ok && p.ID != c.want) {
			t.Errorf("%+v: %+v %v, want %q", c.f, p, ok, c.want)
		}
	}
	if p, _ := FindWord(g, words, GridFind{Word: "c", Row: 3, Col: 2}); p.Row2 != 3 || p.Col2 != 0 {
		t.Fatalf("typed find ends %+v", p)
	}
	if _, ok := FindWord(nil, words, GridFind{}); ok {
		t.Fatal("nil grid")
	}
}

func TestWordSearchAnswer(t *testing.T) {
	s := searchSlide(8, false, "kort", "ord")
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	a, err := NormalizeAnswer(&s, Answer{Finds: []GridFind{{Row: 1, Col: 1, Row2: 1, Col2: 3}, {Word: "wa", Row: 2, Col: 2, Row2: 5, Col2: 5}}, Solved: []string{"wa"}, DoneAt: 5})
	if err != nil || len(a.Finds) != 2 || a.Finds[1].Row2 != 2 || a.Solved != nil || a.DoneAt != 0 {
		t.Fatalf("%+v %v", a, err)
	}
	bad := []Answer{
		{},
		{Finds: make([]GridFind, MaxFindsPerAnswer+1)},
		{Finds: []GridFind{{Row: -1}}},
		{Finds: []GridFind{{Row: 0, Col: 0, Row2: 8, Col2: 0}}},
		{Finds: []GridFind{{Word: "BAD ID", Row: 0, Col: 0}}},
	}
	for _, b := range bad {
		if _, err := NormalizeAnswer(&s, b); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
}

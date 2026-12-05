package model

// Validation and generation of word search slides. The words are options
// (Label is the word); the server places them in a letter grid
// (GenerateWordSearch) whenever the slide is saved: horizontally,
// vertically and diagonally, optionally also backwards, with the rest
// filled with letters of the presentation's alphabet. The grid is
// deterministic (seeded by the input) and every word is placed so it can
// be read only once where possible. Like bingo, a word search can take its
// words from the answers to an earlier word cloud or open text slide
// (PoolFrom); the live session then builds the grid when the slide is
// first shown.

import (
	"fmt"
	"sort"
)

// WordSearch is the word search slide type.
const WordSearch SlideType = "word_search"

// Limits of word search slides.
const (
	MinWordGrid     = 6
	MaxWordGrid     = 16
	DefaultWordGrid = 10
	MaxSearchWords  = 20
	// MaxPoolSearchWords bounds the words taken from an answer pool.
	MaxPoolSearchWords = 12
	// MaxFindsPerAnswer bounds the words one answer can mark.
	MaxFindsPerAnswer = 5
)

// WordGrid is the letter grid of a word search: Size rows of Size letters
// and where each word lies (Words is never sent to participants before
// the reveal).
type WordGrid struct {
	Size  int         `json:"size"`
	Rows  []string    `json:"rows"`
	Words []WordPlace `json:"words,omitempty"`
}

// WordPlace is where a word lies in a word search grid: from its first
// letter (Row, Col) to its last (Row2, Col2), inclusive.
type WordPlace struct {
	ID   string `json:"id"`
	Row  int    `json:"row"`
	Col  int    `json:"col"`
	Row2 int    `json:"row2"`
	Col2 int    `json:"col2"`
}

// GridFind is a word a participant marks in a word search: the cells at
// both ends, or (Word set) a word id and the cell where it starts or ends
// (the typed alternative to marking it in the grid).
type GridFind struct {
	Row  int    `json:"r"`
	Col  int    `json:"c"`
	Row2 int    `json:"r2"`
	Col2 int    `json:"c2"`
	Word string `json:"word,omitempty"`
}

func normalizeWordSearch(s *Slide, f func(string) string, lang string) error {
	least := 1
	if s.PoolFrom != "" {
		least = 0
	}
	var err error
	if s.Options, err = normalizeOptions(f("options"), s.Options, least, MaxSearchWords); err != nil {
		return err
	}
	ids := make([]string, len(s.Options))
	words := make([][]rune, len(s.Options))
	longest := 0
	seen := map[string]bool{}
	for i := range s.Options {
		o := &s.Options[i]
		o.Image, o.Alt, o.Match, o.MatchImage, o.MatchAlt = "", "", "", "", ""
		w, ok := PuzzleLetters(o.Label)
		if !ok || len(w) == 0 {
			return verr(fmt.Sprintf("%s[%d].label", f("options"), i), "use letters only (spaces and hyphens are left out)")
		}
		if len(w) < MinPuzzleLetters {
			return verr(fmt.Sprintf("%s[%d].label", f("options"), i), "words have at least %d letters", MinPuzzleLetters)
		}
		if seen[string(w)] {
			return verr(fmt.Sprintf("%s[%d].label", f("options"), i), "the word %q is there twice", o.Label)
		}
		seen[string(w)] = true
		ids[i], words[i] = o.ID, w
		longest = max(longest, len(w))
	}
	if s.GridSize == 0 {
		s.GridSize = min(MaxWordGrid, max(DefaultWordGrid, longest))
	}
	if s.GridSize < MinWordGrid || s.GridSize > MaxWordGrid {
		return verr(f("grid_size"), "the grid is %d to %d letters wide", MinWordGrid, MaxWordGrid)
	}
	for i, w := range words {
		if len(w) > s.GridSize {
			return verr(fmt.Sprintf("%s[%d].label", f("options"), i), "%q is longer than the grid (%d letters)", s.Options[i].Label, s.GridSize)
		}
	}
	s.WordGrid = nil
	if len(words) == 0 {
		return nil // the words come from the answer pool when the slide opens
	}
	g, failed := GenerateWordSearch(ids, words, s.GridSize, s.Backwards, lang)
	if g == nil {
		return verr(fmt.Sprintf("%s[%d].label", f("options"), failed), "the words do not fit in a %d×%d grid: make the grid larger or use fewer words", s.GridSize, s.GridSize)
	}
	s.WordGrid = g
	return nil
}

// wordAlphabets are the filler letters of a word search by language.
var wordAlphabets = map[string]string{
	"en": "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
	"sv": "ABCDEFGHIJKLMNOPQRSTUVWXYZÅÄÖ",
	"fi": "ABCDEFGHIJKLMNOPQRSTUVWXYZÅÄÖ",
	"nb": "ABCDEFGHIJKLMNOPQRSTUVWXYZÆØÅ",
	"da": "ABCDEFGHIJKLMNOPQRSTUVWXYZÆØÅ",
}

// WordAlphabet returns the filler letters of a word search in lang.
func WordAlphabet(lang string) []rune { return []rune(labelsFor(wordAlphabets, lang)) }

// searchDirs are the forward directions (right, down, down-right,
// up-right); backwards adds their reverses.
var searchDirs = [][2]int{{0, 1}, {1, 0}, {1, 1}, {-1, 1}}

const wordSearchAttempts = 40

// GenerateWordSearch places words in a size×size grid, horizontally,
// vertically and diagonally (and backwards when allowed), and fills the
// rest with letters of the language's alphabet. Longer words go first,
// each at a seeded random spot among all that fit; an attempt where a
// word does not fit, or where a word could be read twice, starts over
// with the next numbers of the generator. The seed is the input itself,
// so the same words always give the same grid. It returns nil and the
// index of a word that did not fit when no attempt succeeds.
func GenerateWordSearch(ids []string, words [][]rune, size int, backwards bool, lang string) (*WordGrid, int) {
	order := make([]int, len(words))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return len(words[order[a]]) > len(words[order[b]]) })
	dirs := append([][2]int(nil), searchDirs...)
	if backwards {
		for _, d := range searchDirs {
			dirs = append(dirs, [2]int{-d[0], -d[1]})
		}
	}
	key := fmt.Sprintf("ws\x00%s\x00%d\x00%v", lang, size, backwards)
	for _, w := range words {
		key += "\x00" + string(w)
	}
	g := newRNG(key)
	alpha := WordAlphabet(lang)
	failed := -1
	var fallback *WordGrid
	for attempt := 0; attempt < wordSearchAttempts; attempt++ {
		grid := make([][]rune, size)
		for r := range grid {
			grid[r] = make([]rune, size)
		}
		places := make([]WordPlace, len(words))
		ok := true
		for _, i := range order {
			w := words[i]
			var spots [][3]int
			for di, d := range dirs {
				for r := 0; r < size; r++ {
					for c := 0; c < size; c++ {
						er, ec := r+(len(w)-1)*d[0], c+(len(w)-1)*d[1]
						if er < 0 || er >= size || ec < 0 || ec >= size {
							continue
						}
						fits := true
						for k, ch := range w {
							if x := grid[r+k*d[0]][c+k*d[1]]; x != 0 && x != ch {
								fits = false
								break
							}
						}
						if fits {
							spots = append(spots, [3]int{r, c, di})
						}
					}
				}
			}
			if len(spots) == 0 {
				ok, failed = false, i
				break
			}
			sp := spots[g.next()%uint32(len(spots))]
			d := dirs[sp[2]]
			for k, ch := range w {
				grid[sp[0]+k*d[0]][sp[1]+k*d[1]] = ch
			}
			places[i] = WordPlace{ID: ids[i], Row: sp[0], Col: sp[1], Row2: sp[0] + (len(w)-1)*d[0], Col2: sp[1] + (len(w)-1)*d[1]}
		}
		if !ok {
			continue
		}
		for r := range grid {
			for c := range grid[r] {
				if grid[r][c] == 0 {
					grid[r][c] = alpha[g.next()%uint32(len(alpha))]
				}
			}
		}
		out := &WordGrid{Size: size, Rows: make([]string, size), Words: places}
		for r := range grid {
			out.Rows[r] = string(grid[r])
		}
		unique := true
		for _, w := range words {
			if countInGrid(grid, w) != 1 {
				unique = false
				break
			}
		}
		if unique {
			return out, -1
		}
		if fallback == nil {
			fallback = out
		}
	}
	if fallback != nil {
		return fallback, -1
	}
	return nil, failed
}

// countInGrid counts the straight lines of the grid that spell w (read
// either way; a palindrome counts once per line).
func countInGrid(grid [][]rune, w []rune) int {
	rev := make([]rune, len(w))
	for i, ch := range w {
		rev[len(w)-1-i] = ch
	}
	pal := string(rev) == string(w)
	n := 0
	size := len(grid)
	for _, d := range searchDirs {
		for r := 0; r < size; r++ {
			for c := 0; c < size; c++ {
				er, ec := r+(len(w)-1)*d[0], c+(len(w)-1)*d[1]
				if er < 0 || er >= size || ec < 0 || ec >= size {
					continue
				}
				fw, bw := true, !pal
				for k := range w {
					x := grid[r+k*d[0]][c+k*d[1]]
					fw = fw && x == w[k]
					bw = bw && x == rev[k]
				}
				if fw {
					n++
				}
				if bw {
					n++
				}
			}
		}
	}
	return n
}

// lineLetters returns the letters on the straight line from (r, c) to
// (r2, c2), or nil when the cells are not on a row, column or diagonal of
// the grid.
func lineLetters(g *WordGrid, r, c, r2, c2 int) []rune {
	dr, dc := sign(r2-r), sign(c2-c)
	n := max(abs(r2-r), abs(c2-c))
	if (r != r2 && c != c2 && abs(r2-r) != abs(c2-c)) || n == 0 {
		return nil
	}
	out := make([]rune, 0, n+1)
	for k := 0; k <= n; k++ {
		rr, cc := r+k*dr, c+k*dc
		if rr < 0 || cc < 0 || rr >= len(g.Rows) {
			return nil
		}
		row := []rune(g.Rows[rr])
		if cc >= len(row) {
			return nil
		}
		out = append(out, row[cc])
	}
	return out
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// FindWord checks a find against the grid and returns the placement of
// the word it marks, or false. A find marks a word when the line between
// its two cells spells the word either way round (any occurrence counts,
// not only the generated one); a typed find (Word set) when a line of
// the word's length from its cell spells it in one of the eight
// directions.
func FindWord(g *WordGrid, words map[string][]rune, f GridFind) (WordPlace, bool) {
	if g == nil {
		return WordPlace{}, false
	}
	spells := func(got, w []rune) bool {
		if len(got) != len(w) {
			return false
		}
		fw, bw := true, true
		for k := range w {
			fw = fw && got[k] == w[k]
			bw = bw && got[k] == w[len(w)-1-k]
		}
		return fw || bw
	}
	if f.Word != "" {
		w := words[f.Word]
		if len(w) < 2 {
			return WordPlace{}, false
		}
		for _, d := range [][2]int{{0, 1}, {1, 0}, {1, 1}, {-1, 1}, {0, -1}, {-1, 0}, {-1, -1}, {1, -1}} {
			r2, c2 := f.Row+(len(w)-1)*d[0], f.Col+(len(w)-1)*d[1]
			if spells(lineLetters(g, f.Row, f.Col, r2, c2), w) {
				return WordPlace{ID: f.Word, Row: f.Row, Col: f.Col, Row2: r2, Col2: c2}, true
			}
		}
		return WordPlace{}, false
	}
	got := lineLetters(g, f.Row, f.Col, f.Row2, f.Col2)
	ids := make([]string, 0, len(words))
	for id := range words {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if spells(got, words[id]) {
			return WordPlace{ID: id, Row: f.Row, Col: f.Col, Row2: f.Row2, Col2: f.Col2}, true
		}
	}
	return WordPlace{}, false
}

// SearchWords returns the grid letters of each word of a word search by
// option id.
func SearchWords(s *Slide) map[string][]rune {
	out := make(map[string][]rune, len(s.Options))
	for _, o := range s.Options {
		if w, ok := PuzzleLetters(o.Label); ok {
			out[o.ID] = w
		}
	}
	return out
}

// normalizeWordSearchAnswer validates the shape of word search finds; the
// live session checks them against the grid.
func normalizeWordSearchAnswer(s *Slide, a Answer) (Answer, error) {
	if len(a.Finds) == 0 {
		return Answer{}, verr("finds", "mark a word")
	}
	if len(a.Finds) > MaxFindsPerAnswer {
		return Answer{}, verr("finds", "at most %d words at once", MaxFindsPerAnswer)
	}
	n := s.GridSize
	in := func(r, c int) bool { return r >= 0 && c >= 0 && r < n && c < n }
	out := make([]GridFind, 0, len(a.Finds))
	for _, g := range a.Finds {
		if !in(g.Row, g.Col) {
			return Answer{}, verr("finds", "outside the grid")
		}
		if g.Word != "" {
			if !ValidID(g.Word) {
				return Answer{}, verr("finds", "unknown word")
			}
			g.Row2, g.Col2 = g.Row, g.Col
		} else if !in(g.Row2, g.Col2) {
			return Answer{}, verr("finds", "outside the grid")
		}
		out = append(out, g)
	}
	return Answer{Finds: out}, nil
}

// FillerRows returns a size×size grid of filler letters only (a word
// search whose answer pool had no usable words).
func FillerRows(size int, lang string) []string {
	g := newRNG(fmt.Sprintf("ws-fill\x00%s\x00%d", lang, size))
	alpha := WordAlphabet(lang)
	rows := make([]string, size)
	for r := range rows {
		row := make([]rune, size)
		for c := range row {
			row[c] = alpha[g.next()%uint32(len(alpha))]
		}
		rows[r] = string(row)
	}
	return rows
}

package export

// Export of the puzzle types (crossword, bingo, word search, jigsaw,
// sudoku, nonogram) in sheets and reports.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func init() {
	for _, t := range []model.SlideType{model.Crossword, model.Bingo, model.WordSearch, model.Jigsaw, model.Sudoku, model.Nonogram} {
		RegisterBlocks(t, puzzleBlocks)
	}
}

// puzzleLabel holds report texts for the puzzle types in a language.
type puzzleLabel struct {
	Players, Completed, Clue, Answer, Solved, Term, Marked, Called, Winners, Finished, Time, Grid, Bingos string
	Word, Found, Letters, Picture, Placed, Puzzle, Solution, CellsRight, RowClues, ColClues, FilledBy     string
}

var puzzleLabels = map[string]puzzleLabel{
	"en": {"Players", "Completed", "Clue", "Answer", "Solved by", "Term", "Marked by", "Called", "Bingo winners", "Finished first", "Time", "Crossword", "Bingos", "Word", "Found by", "Letter grid", "Picture", "Pieces placed correctly (players per slot)", "Puzzle", "Solution", "Right digits (players per cell)", "Row clues", "Column clues", "Filled by (players per cell)"},
	"sv": {"Spelare", "Klara", "Ledtråd", "Svar", "Löst av", "Ord", "Markerat av", "Utropat", "Bingovinnare", "Först klara", "Tid", "Korsord", "Bingor", "Ord", "Hittat av", "Bokstavsrutnät", "Bild", "Rätt lagda bitar (spelare per plats)", "Pussel", "Lösning", "Rätta siffror (spelare per ruta)", "Radledtrådar", "Kolumnledtrådar", "Ifylld av (spelare per ruta)"},
	"nb": {"Spillere", "Ferdige", "Hint", "Svar", "Løst av", "Ord", "Markert av", "Ropt opp", "Bingovinnere", "Først ferdige", "Tid", "Kryssord", "Bingoer", "Ord", "Funnet av", "Bokstavrutenett", "Bilde", "Riktig lagte brikker (spillere per plass)", "Oppgave", "Løsning", "Riktige sifre (spillere per rute)", "Radhint", "Kolonnehint", "Fylt ut av (spillere per rute)"},
	"da": {"Spillere", "Færdige", "Ledetråd", "Svar", "Løst af", "Ord", "Markeret af", "Råbt op", "Bingovindere", "Først færdige", "Tid", "Krydsord", "Bingoer", "Ord", "Fundet af", "Bogstavgitter", "Billede", "Korrekt lagte brikker (spillere pr. plads)", "Opgave", "Løsning", "Rigtige cifre (spillere pr. felt)", "Rækkeledetråde", "Kolonneledetråde", "Udfyldt af (spillere pr. felt)"},
	"fi": {"Pelaajat", "Valmiit", "Vihje", "Vastaus", "Ratkaisseet", "Sana", "Merkinneet", "Huudettu", "Bingon voittajat", "Ensimmäisenä valmiit", "Aika", "Ristikko", "Bingot", "Sana", "Löytäneet", "Kirjainruudukko", "Kuva", "Oikein asetetut palat (pelaajia per paikka)", "Tehtävä", "Ratkaisu", "Oikeat numerot (pelaajia per ruutu)", "Rivivihjeet", "Sarakevihjeet", "Täyttäneet (pelaajia per ruutu)"},
}

func puzzleLabelsFor(lang string) puzzleLabel {
	if l, ok := puzzleLabels[lang]; ok {
		return l
	}
	return puzzleLabels["en"]
}

// gridHead numbers the columns of a grid table (lead heads a first column
// of row labels). A table needs a head row: the Markdown writer draws its
// columns from it.
func gridHead(n int, lead ...string) []string {
	h := append([]string(nil), lead...)
	for c := 1; c <= n; c++ {
		h = append(h, strconv.Itoa(c))
	}
	return h
}

// durationText renders milliseconds as m:ss.
func durationText(ms int64) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// crosswordRows draws a crossword grid as rows of letters ("·" for blocks).
func crosswordRows(g *model.CrosswordGrid) [][]string {
	if g == nil || g.Width == 0 || g.Height == 0 {
		return nil
	}
	rows := make([][]string, g.Height)
	for r := range rows {
		rows[r] = make([]string, g.Width)
		for c := range rows[r] {
			rows[r][c] = "·"
		}
	}
	for _, e := range g.Entries {
		for k, ch := range []rune(e.Answer) {
			r, c := e.Row, e.Col+k
			if e.Down {
				r, c = e.Row+k, e.Col
			}
			if r < g.Height && c < g.Width {
				rows[r][c] = string(ch)
			}
		}
	}
	return rows
}

// puzzleBlocks renders a puzzle's shared board: stats, the parts (clues
// with their answers and how many solved them, or bingo terms with how
// many marked them and whether they were called) and the finishers.
func puzzleBlocks(sl *model.Slide, r *live.Results, rl Labels, lang string) []Block {
	pr := r.Puzzle
	if pr == nil {
		return nil
	}
	l := puzzleLabelsFor(lang)
	done := l.Completed
	if sl.Type == model.Bingo {
		done = l.Bingos
	}
	out := []Block{{Kind: KindStats, Rows: [][]string{{l.Players, strconv.Itoa(pr.Players)}, {done, strconv.Itoa(pr.Completed)}}}}
	switch sl.Type {
	case model.Crossword:
		if rows := crosswordRows(sl.Crossword); len(rows) > 0 && len(rows[0]) <= 30 {
			out = append(out, Block{Kind: KindTable, Title: l.Grid, Head: gridHead(len(rows[0])), Rows: rows})
		}
		num := map[string]string{}
		if sl.Crossword != nil {
			for _, e := range sl.Crossword.Entries {
				d := "→"
				if e.Down {
					d = "↓"
				}
				num[e.ID] = strconv.Itoa(e.Number) + d
			}
		}
		t := Block{Kind: KindTable, Head: []string{"#", l.Clue, l.Answer, l.Solved}}
		for i, p := range pr.Parts {
			ans := ""
			if i < len(sl.Options) {
				ans = sl.Options[i].Match
			}
			t.Rows = append(t.Rows, []string{num[p.ID], clip(p.Label, 80), clip(ans, 40), fmt.Sprintf("%d (%s)", p.Count, pct(percentOf(p.Count, pr.Players)))})
		}
		out = append(out, t)
	case model.WordSearch:
		if g := sl.WordGrid; g != nil {
			rows := make([][]string, len(g.Rows))
			for i, r := range g.Rows {
				for _, ch := range r {
					rows[i] = append(rows[i], string(ch))
				}
			}
			out = append(out, Block{Kind: KindTable, Title: l.Letters, Head: gridHead(g.Size), Rows: rows})
		}
		t := Block{Kind: KindTable, Head: []string{l.Word, l.Found}}
		for _, p := range pr.Parts {
			t.Rows = append(t.Rows, []string{clip(p.Label, 40), fmt.Sprintf("%d (%s)", p.Count, pct(percentOf(p.Count, pr.Players)))})
		}
		out = append(out, t)
	case model.Jigsaw:
		out[0].Rows = append(out[0].Rows, []string{l.Picture, clip(sl.ImageAlt, 120)})
		if n := pr.Size; n > 0 && len(pr.Parts) == n*n {
			rows := make([][]string, n)
			for i, p := range pr.Parts {
				rows[i/n] = append(rows[i/n], fmt.Sprintf("%d (%s)", p.Count, pct(percentOf(p.Count, pr.Players))))
			}
			out = append(out, Block{Kind: KindTable, Title: l.Placed, Head: gridHead(n), Rows: rows})
		}
	case model.Sudoku:
		if g := sl.Sudoku; g != nil {
			rows := func(digits string) [][]string {
				out := make([][]string, g.Size)
				for i := 0; i < len(digits); i++ {
					d := string(digits[i])
					if d == "0" {
						d = "·"
					}
					out[i/g.Size] = append(out[i/g.Size], d)
				}
				return out
			}
			out = append(out, Block{Kind: KindTable, Title: l.Puzzle, Head: gridHead(g.Size), Rows: rows(g.Puzzle)},
				Block{Kind: KindTable, Title: l.Solution, Head: gridHead(g.Size), Rows: rows(g.Solution)})
			if len(pr.Parts) > 0 {
				counts := []byte(g.Puzzle)
				t := rows(string(counts))
				for i := range t {
					for j := range t[i] {
						t[i][j] = ""
					}
				}
				for _, p := range pr.Parts {
					k, _ := strconv.Atoi(p.ID)
					if k < g.Size*g.Size {
						t[k/g.Size][k%g.Size] = strconv.Itoa(p.Count)
					}
				}
				out = append(out, Block{Kind: KindTable, Title: l.CellsRight, Head: gridHead(g.Size), Rows: t})
			}
		}
	case model.Nonogram:
		if g := sl.Nonogram; g != nil {
			clue := func(c []int) string {
				if len(c) == 0 {
					return "0"
				}
				parts := make([]string, len(c))
				for i, v := range c {
					parts[i] = strconv.Itoa(v)
				}
				return strings.Join(parts, " ")
			}
			rows := make([][]string, g.Rows)
			counts := map[int]int{}
			for _, p := range pr.Parts {
				k, _ := strconv.Atoi(p.ID)
				counts[k] = p.Count
			}
			tally := make([][]string, g.Rows)
			for r := 0; r < g.Rows; r++ {
				rows[r] = append(rows[r], clue(g.RowClues[r]))
				for c := 0; c < g.Cols; c++ {
					k := r*g.Cols + c
					cell, n := "·", ""
					if k < len(sl.NonoCells) && sl.NonoCells[k] == '1' {
						cell, n = "■", strconv.Itoa(counts[k])
					}
					rows[r] = append(rows[r], cell)
					tally[r] = append(tally[r], n)
				}
			}
			cols := make([]string, g.Cols)
			for c := range cols {
				cols[c] = clue(g.ColClues[c])
			}
			out = append(out, Block{Kind: KindTable, Title: l.Picture, Head: gridHead(g.Cols, l.RowClues), Rows: rows},
				Block{Kind: KindTable, Title: l.ColClues, Head: gridHead(g.Cols), Rows: [][]string{cols}},
				Block{Kind: KindTable, Title: l.FilledBy, Head: gridHead(g.Cols), Rows: tally})
		}
	case model.Bingo:
		parts := append([]live.PuzzlePart(nil), pr.Parts...)
		sort.SliceStable(parts, func(i, j int) bool { return parts[i].Count > parts[j].Count })
		bars := make([]Bar, len(parts))
		for i, p := range parts {
			label := clip(p.Label, model.MaxBingoRunes)
			if p.Called {
				label += " ✓"
			}
			bars[i] = Bar{Label: label, Value: float64(p.Count), Display: strconv.Itoa(p.Count), Highlight: p.Called}
		}
		out = append(out, barsBlock(l.Marked, bars, 0))
	}
	if len(pr.Finishers) > 0 {
		title := l.Finished
		if sl.Type == model.Bingo {
			title = l.Winners
		}
		t := Block{Kind: KindTable, Title: title, Head: []string{"#", rl.Participants, l.Time}}
		for i, f := range pr.Finishers {
			if i >= MaxReportTexts {
				t.More = len(pr.Finishers) - i
				break
			}
			t.Rows = append(t.Rows, []string{strconv.Itoa(i + 1), clip(f.Name, model.MaxNicknameRune), durationText(f.Ms)})
		}
		out = append(out, t)
	}
	return out
}

// describePuzzle renders an answer to a puzzle type, or false.
func describePuzzle(sl *model.Slide, a model.Answer) (string, bool) {
	var out []string
	switch sl.Type {
	case model.Crossword:
		solved := map[string]bool{}
		for _, id := range a.Solved {
			solved[id] = true
		}
		for _, o := range sl.Options {
			v, ok := a.Clues[o.ID]
			if !ok {
				continue
			}
			mark := "✗"
			if solved[o.ID] {
				mark = "✓"
			}
			out = append(out, fmt.Sprintf("%s: %s %s", o.Label, v, mark))
		}
	case model.Bingo:
		lb := labels(sl.Options)
		for _, id := range a.Marks {
			if t, ok := lb[id]; ok {
				out = append(out, t)
			} else {
				out = append(out, id) // a term from an answer pool
			}
		}
		if a.Bingo {
			out = append(out, "BINGO")
		}
	case model.WordSearch:
		lb := labels(sl.Options)
		for _, id := range a.Solved {
			if t, ok := lb[id]; ok {
				out = append(out, t)
			} else {
				out = append(out, id) // a word from an answer pool
			}
		}
	case model.Nonogram:
		filled := 0
		for _, v := range a.Cells {
			if v == model.NonoFilled {
				filled++
			}
		}
		state := "✗"
		if a.DoneAt > 0 {
			state = "✓ " + durationText(a.DoneAt-a.StartAt)
		}
		out = append(out, fmt.Sprintf("%d ■ %s", filled, state))
		if a.Checks > 0 {
			out = append(out, fmt.Sprintf("checks: %d", a.Checks))
		}
	case model.Sudoku:
		filled := 0
		for _, v := range a.Cells {
			if v != 0 {
				filled++
			}
		}
		state := "✗"
		if a.DoneAt > 0 {
			state = "✓ " + durationText(a.DoneAt-a.StartAt)
		}
		out = append(out, fmt.Sprintf("%d/%d %s", filled, len(a.Cells), state))
	case model.Jigsaw:
		n := sl.JigsawSize * sl.JigsawSize
		state := "✗"
		if a.DoneAt > 0 {
			state = "✓ " + durationText(a.DoneAt-a.StartAt)
		}
		out = append(out, fmt.Sprintf("%d/%d %s", len(a.Solved), n, state))
	default:
		return "", false
	}
	return strings.Join(out, "; "), true
}

// summaryPuzzle returns Summary rows for the puzzle types, or false.
func summaryPuzzle(n string, sl *model.Slide, r *live.Results) ([][]string, bool) {
	pr := r.Puzzle
	if pr == nil {
		return nil, false
	}
	t := string(sl.Type)
	row := func(item, count, avg, pct string) []string { return []string{n, t, sl.Title, item, count, avg, pct} }
	rows := [][]string{row("Players", strconv.Itoa(pr.Players), "", ""), row("Completed", strconv.Itoa(pr.Completed), "", f1(percentOf(pr.Completed, pr.Players)))}
	for _, p := range pr.Parts {
		item := p.Label
		if sl.Type == model.Sudoku || sl.Type == model.Nonogram {
			item = "cell " + p.Label
		}
		if sl.Type == model.Jigsaw && pr.Size > 0 {
			k, _ := strconv.Atoi(p.ID)
			item = fmt.Sprintf("piece %d,%d", k/pr.Size+1, k%pr.Size+1)
		}
		if p.Called {
			item += " (called)"
		}
		rows = append(rows, row(item, strconv.Itoa(p.Count), "", f1(percentOf(p.Count, pr.Players))))
	}
	return rows, true
}

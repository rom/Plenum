package convert

// CSV import of the puzzle types (see docs/USAGE.md, "Importing
// questions"): a crossword's options are "clue = answer", a bingo's are
// its terms and a word search's its words; a jigsaw takes its picture from
// the image column.

import (
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// puzzleAliases maps CSV type names of the puzzle types.
var puzzleAliases = map[string]model.SlideType{
	"crossword": model.Crossword, "crossword_puzzle": model.Crossword, "korsord": model.Crossword, "kryssord": model.Crossword,
	"krydsord": model.Crossword, "ristikko": model.Crossword,
	"bingo": model.Bingo, "buzzword_bingo": model.Bingo, "bullshit_bingo": model.Bingo,
	"word_search": model.WordSearch, "wordsearch": model.WordSearch, "word_find": model.WordSearch, "ordjakt": model.WordSearch,
	"ordsök": model.WordSearch, "ordleting": model.WordSearch, "ordjagt": model.WordSearch, "sanahaku": model.WordSearch,
	"jigsaw": model.Jigsaw, "jigsaw_puzzle": model.Jigsaw, "pussel": model.Jigsaw, "puslespill": model.Jigsaw,
	"puslespil": model.Jigsaw, "palapeli": model.Jigsaw,
	"sudoku":   model.Sudoku,
	"nonogram": model.Nonogram, "picross": model.Nonogram, "griddler": model.Nonogram, "paint_by_numbers": model.Nonogram,
	"bildkryss": model.Nonogram, "kuvaristikko": model.Nonogram,
}

// csvPuzzle fills the settings of a puzzle type from a CSV row. It reports
// false (after recording an error) when the row is unusable.
func csvPuzzle(s *model.Slide, opts []string, get func(string) string, issue func(col, format string, a ...any)) bool {
	switch s.Type {
	case model.Crossword:
		for i, o := range opts {
			l, r, ok := splitPair(o)
			if !ok || r == "" {
				issue("options", "write each clue as \"clue = answer\" (%q)", textutil.Line(o, 40))
				return false
			}
			s.Options[i].Label, s.Options[i].Match = l, r
		}
		s.Fuzzy = parseBool(get("fuzzy"))
	case model.Bingo:
		if v := get("card_size"); v != "" {
			// "4", "4x4" and "4×4" all mean four squares per side.
			side, _, _ := strings.Cut(strings.NewReplacer("×", "x", "X", "x").Replace(v), "x")
			n, ok := parseInt(side)
			if !ok {
				issue("card_size", "give 3, 4 or 5")
				return false
			}
			s.CardSize = n
		}
		s.FreeCenter = parseBool(get("free_center"))
		s.BingoMode = strings.ToLower(strings.TrimSpace(get("bingo_mode")))
		if strings.Contains(strings.ToLower(get("type")), "buzz") || strings.Contains(strings.ToLower(get("type")), "bullshit") {
			s.BingoMode = model.BingoBuzzword
		}
		s.BingoWin = strings.ToLower(strings.TrimSpace(get("bingo_win")))
	case model.WordSearch:
		if v := get("grid_size"); v != "" {
			side, _, _ := strings.Cut(strings.NewReplacer("×", "x", "X", "x").Replace(v), "x")
			n, ok := parseInt(side)
			if !ok {
				issue("grid_size", "give a number from %d to %d", model.MinWordGrid, model.MaxWordGrid)
				return false
			}
			s.GridSize = n
		}
		s.Backwards = parseBool(get("backwards"))
	case model.Jigsaw:
		if v := get("jigsaw_size"); v != "" {
			side, _, _ := strings.Cut(strings.NewReplacer("×", "x", "X", "x").Replace(v), "x")
			n, ok := parseInt(side)
			if !ok {
				issue("jigsaw_size", "give a number from %d to %d", model.MinJigsawSize, model.MaxJigsawSize)
				return false
			}
			s.JigsawSize = n
		}
		s.Rotation = parseBool(get("rotation"))
		s.ImageAlt = get("image_alt")
		s.Options = nil
	case model.Sudoku:
		if v := get("sudoku_size"); v != "" {
			side, _, _ := strings.Cut(strings.NewReplacer("×", "x", "X", "x").Replace(v), "x")
			n, ok := parseInt(side)
			if !ok {
				issue("sudoku_size", "give 4, 6 or 9")
				return false
			}
			s.SudokuSize = n
		}
		// The catalogue's difficulty column (1–5 or easy, medium, hard
		// in five languages) also sets the sudoku's level.
		if n, ok := parseDifficulty(get("difficulty")); ok {
			s.Difficulty = []string{model.SudokuEasy, model.SudokuEasy, model.SudokuMedium, model.SudokuHard, model.SudokuHard}[n-1]
		}
		s.SudokuGivens = get("sudoku_givens")
		s.Options = nil
	case model.Nonogram:
		// A built-in picture by name, or the cells ("#" and ".", rows
		// separated by "|") with the size taken from them.
		s.NonoPicture = strings.ToLower(strings.TrimSpace(get("nono_picture")))
		if cells := strings.TrimSpace(get("nono_cells")); cells != "" {
			rows := strings.Split(cells, "|")
			s.NonoRows, s.NonoCols = len(rows), len([]rune(strings.TrimSpace(rows[0])))
			s.NonoCells = strings.Join(rows, "")
		}
		s.NonoCheck = parseBool(get("nono_check"))
		s.Options = nil
	}
	if v := get("solve_share"); v != "" {
		n, ok := parseInt(strings.TrimSuffix(strings.TrimSpace(v), "%"))
		if !ok {
			issue("solve_share", "%q is not a whole number", textutil.Line(v, 40))
			return false
		}
		s.SolveShare = n
	}
	return true
}

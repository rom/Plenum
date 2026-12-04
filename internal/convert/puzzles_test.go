package convert

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestImportQuestions_PuzzlesCSV(t *testing.T) {
	csv := strings.Join([]string{
		"type,title,options,card_size,free_center,bingo_win,fuzzy,solve_share",
		"crossword,Huvudstäder,Norge = Oslo | Danmark → Köpenhamn,,,,yes,25%",
		"buzzword bingo,Möte,A | B | C | D | E | F | G | H,3x3,yes,full,,",
		"bingo,Klassisk,A | B | C | D | E | F | G | H | I,3,,,,",
	}, "\n") + "\n"
	res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("errors %+v", res.Errors)
	}
	s := res.Presentation.Slides
	if len(s) != 3 || s[0].Type != model.Crossword || s[0].Options[1].Match != "Köpenhamn" || !s[0].Fuzzy || s[0].SolveShare != 25 || s[0].Crossword == nil {
		t.Fatalf("crossword %+v", s[0])
	}
	if s[1].BingoMode != model.BingoBuzzword || s[1].CardSize != 3 || !s[1].FreeCenter || s[1].BingoWin != model.BingoFull {
		t.Fatalf("buzzword %+v", s[1])
	}
	if s[2].BingoMode != model.BingoClassic || s[2].CardSize != 3 {
		t.Fatalf("classic %+v", s[2])
	}
	for _, r := range []string{
		"crossword,Fel,Norge | Danmark = Köpenhamn,,,,,",
		"bingo,Fel,A | B,x,,,,",
		"bingo,Fel,A | B,3,,,,",
		"crossword,Fel,A = Oslo | B = Bergen,,,,,mycket",
	} {
		csv := "type,title,options,card_size,free_center,bingo_win,fuzzy,solve_share\n" + r + "\n"
		res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "en")
		if err == nil && len(res.Errors) == 0 {
			t.Errorf("%s: no error", r)
		}
	}

	ws := "type,title,options,grid_size,backwards\nordjakt,Hitta,fika | bulle | kanelbulle,12x12,ja\nword search,Bad,fika,99,\nword_search,Bad,fika,big,\n"
	res, err = ImportQuestions(FormatCSV, []byte(ws), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Presentation.Slides) != 1 || len(res.Errors) != 2 {
		t.Fatalf("word search import %+v %+v", res.Presentation.Slides, res.Errors)
	}
	if w := res.Presentation.Slides[0]; w.Type != model.WordSearch || w.GridSize != 12 || !w.Backwards || w.WordGrid == nil || len(w.Options) != 3 {
		t.Fatalf("word search %+v", w)
	}

	jg := "type,title,image,image_alt,jigsaw_size,rotation,points\npussel,Båten,/media/aaaaaaaaaaaaaaaa,En röd båt,5x5,ja,800\njigsaw,Bad,/media/aaaaaaaaaaaaaaaa,Alt,many,,\n"
	res, err = ImportQuestions(FormatCSV, []byte(jg), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Presentation.Slides) != 1 || len(res.Errors) != 1 {
		t.Fatalf("jigsaw import %+v %+v", res.Presentation.Slides, res.Errors)
	}
	if j := res.Presentation.Slides[0]; j.Type != model.Jigsaw || j.JigsawSize != 5 || !j.Rotation || j.ImageAlt != "En röd båt" || j.Points != 800 || len(j.Options) != 0 {
		t.Fatalf("jigsaw %+v", j)
	}
	sd := "type,title,sudoku_size,difficulty,sudoku_givens\nsudoku,Lätt,6x6,lätt,\nsudoku,Egen,4,,1234 3412 2143 4...\nsudoku,Bad,big,,\nsudoku,Twice,4,,1100\n"
	res, err = ImportQuestions(FormatCSV, []byte(sd), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Presentation.Slides) != 2 || len(res.Errors) != 2 {
		t.Fatalf("sudoku import %+v %+v", res.Presentation.Slides, res.Errors)
	}
	if s := res.Presentation.Slides[0]; s.Type != model.Sudoku || s.SudokuSize != 6 || s.Difficulty != model.SudokuEasy || s.Sudoku == nil {
		t.Fatalf("sudoku %+v", s)
	}
	if s := res.Presentation.Slides[1]; s.SudokuGivens != "1234341221434000" || s.Difficulty != "" {
		t.Fatalf("own sudoku %+v", s)
	}
	ng := "type,title,nono_picture,nono_cells,nono_check\npicross,Hjärta,heart,,ja\nnonogram,Eget,,#####|#...#|#.#.#|#...#|#####,\nkuvaristikko,Bad,dragon,,\n"
	res, err = ImportQuestions(FormatCSV, []byte(ng), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Presentation.Slides) != 2 || len(res.Errors) != 1 {
		t.Fatalf("nonogram import %+v %+v", res.Presentation.Slides, res.Errors)
	}
	if s := res.Presentation.Slides[0]; s.Type != model.Nonogram || s.NonoPicture != "heart" || !s.NonoCheck || s.Nonogram == nil {
		t.Fatalf("nonogram %+v", s)
	}
	if s := res.Presentation.Slides[1]; s.NonoRows != 5 || s.NonoCols != 5 || s.NonoCells != "1111110001101011000111111" {
		t.Fatalf("own nonogram %+v", s)
	}
}

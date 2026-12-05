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
}

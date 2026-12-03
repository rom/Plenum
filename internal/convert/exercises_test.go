package convert

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestImportQuestions_ExercisesCSV(t *testing.T) {
	csv := strings.Join([]string{
		"type,title,options,correct,categories,preset,format,rounds,set_size,steps,x_label,y_label,min,max,unit,confidence,explanation",
		"swot,Läget,,,,swot,,,,,,,,,,,",
		"quadrant_notes,Retro,,,Bra | Dåligt | Ändra | Behåll,,,,,,,,,,,,",
		"prediction,Vem vinner?,A | B | C,B,,,,,,,,,,,,,B var bäst",
		"prediction,Hur många?,,420,,,,,,,,,0,1000,st,,",
		"before_after,Säkerhet,,,,,confidence,,,,,,,,,,",
		"pre_post,Vilket?,Ja | Nej,Nej,,,,,,,,,,,,,",
		"maxdiff,Viktigast,Pris | Kvalitet | Service | Läge | Miljö,,,,,4,3,,,,,,,,",
		"this or that,Föredrar,Te | Kaffe | Saft,,,,,2,,,,,,,,,",
		"positioning,Placera,Idé 1 | Idé 2,,Planera | Gör | Skippa | Delegera,urgency_importance,,,,5,,,,,,,",
		"matrix,Egen,Idé,,,,,,,,Kostnad,Nytta,,,,,",
		"multiple_choice,Säker?,Ja | Nej,,,,,,,,,,,,,yes,",
	}, "\n") + "\n"
	res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 0 || len(res.Warnings) != 0 {
		t.Fatalf("errors %+v warnings %+v", res.Errors, res.Warnings)
	}
	s := res.Presentation.Slides
	if len(s) != 11 {
		t.Fatalf("%d slides", len(s))
	}
	check := func(i int, ok bool) {
		t.Helper()
		if !ok {
			b, _ := json.Marshal(s[i])
			t.Errorf("slide %d: %s", i, b)
		}
	}
	check(0, s[0].Type == model.QuadrantNotes && len(s[0].Categories) == 4 && s[0].Categories[0].Label == "Styrkor")
	check(1, s[1].Type == model.QuadrantNotes && s[1].Categories[3].Label == "Behåll")
	check(2, s[2].Type == model.Prediction && s[2].Format == model.FormatChoice && len(s[2].Correct) == 1 && s[2].Correct[0] == s[2].Options[1].ID && s[2].Explanation == "B var bäst")
	check(3, s[3].Type == model.Prediction && s[3].Format == model.FormatNumber && *s[3].CorrectValue == 420 && s[3].MaxValue == 1000 && s[3].Unit == "st")
	check(4, s[4].Type == model.BeforeAfter && s[4].Format == model.FormatConfidence && s[4].ScaleMax == 5)
	check(5, s[5].Type == model.BeforeAfter && s[5].Format == model.FormatChoice && s[5].Correct[0] == s[5].Options[1].ID)
	check(6, s[6].Type == model.BestWorst && s[6].Rounds == 4 && s[6].SetSize == 3)
	check(7, s[7].Type == model.Pairwise && s[7].Rounds == 2)
	check(8, s[8].Type == model.Matrix && s[8].Steps == 5 && s[8].XLabel != "" && s[8].Quadrants[1] == "Gör")
	check(9, s[9].Type == model.Matrix && s[9].XLabel == "Kostnad" && s[9].YLabel == "Nytta")
	check(10, s[10].Confidence)
}

func TestImportQuestions_ExercisesCSVErrors(t *testing.T) {
	rows := []string{
		"quadrant_notes,Tre,,,A | B | C,,,",
		"prediction,Fel,A | B,Z,,,,",
		"pre_post,Fel,A | B,Z,,,,",
		"pairwise,Fel,A | B,,,x,,",
		"positioning,Fel,A,,A | B,,,",
		"swot,Okänd,,,,,nope,",
	}
	for _, r := range rows {
		csv := "type,title,options,correct,categories,rounds,preset,format\n" + r + "\n"
		res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "en")
		if err == nil && len(res.Errors) == 0 {
			t.Errorf("%s: no error", r)
		}
	}
}

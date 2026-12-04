package convert

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestImportQuestions_NewTypesCSV(t *testing.T) {
	csv := strings.Join([]string{
		"type,title,options,correct,categories,body,explanation,partial_credit,fuzzy,dont_know,min,max,unit",
		"yes_no,Kaffe?,,,,,,,,yes,,,",
		"nps,Rekommendera?,,,,,,,,,,,",
		"fill in the blanks,Fyll i,,,,Jag gillar ___ och ___.,,,,,,,",
		"cloze,Den bästa ___ är kaffe,,,,,,,,,,,",
		"categorize,Sortera,Tomat | Morot,,Frukt | Grönsak,,,,,,,,",
		"true_false,Vatten är vått,,sant,,,Det är det.,,,,,,",
		"true_false,Is ice hot,,false,,,,,,,,,",
		"type_answer,Huvudstad?,,Stockholm | Sthlm,,,,,yes,,,,",
		"put in order,Ordning,Ett | Två | Tre,,,,,yes,,,,,",
		"closest_wins,Gissa,,40,,,,,,,0,100,kg",
		"matching_pairs,Para ihop,Sverige = Stockholm | Norge -> Oslo,,,,,,,,,,",
		"categorize_quiz,Djur,Katt = Däggdjur | Uggla = fågel,,Däggdjur | Fågel,,,,,,,,",
		"graded,Förklara fotosyntes,,ljus till socker,,,,,,,,,",
	}, "\n") + "\n"
	res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("errors %+v", res.Errors)
	}
	s := res.Presentation.Slides
	if len(s) != 13 {
		t.Fatalf("%d slides", len(s))
	}
	check := func(i int, ok bool) {
		t.Helper()
		if !ok {
			b, _ := json.Marshal(s[i])
			t.Errorf("slide %d: %s", i, b)
		}
	}
	check(0, s[0].Type == model.YesNo && s[0].DontKnow && len(s[0].Options) == 3 && s[0].Options[0].Label == "Ja")
	check(1, s[1].Type == model.NPS && s[1].MinLabel != "")
	check(2, s[2].Type == model.FillBlanks && model.CountBlanks(s[2].Cloze) == 2 && s[2].Body == "")
	check(3, s[3].Type == model.FillBlanks && s[3].Cloze == "Den bästa ___ är kaffe")
	check(4, s[4].Type == model.Categorize && len(s[4].Categories) == 2 && len(s[4].Options) == 2)
	check(5, s[5].QuizKind == model.QuizTrueFalse && s[5].Correct[0] == model.TrueID && s[5].Explanation == "Det är det." && s[5].Options[0].Label == "Sant")
	check(6, s[6].QuizKind == model.QuizTrueFalse && s[6].Correct[0] == model.FalseID)
	check(7, s[7].QuizKind == model.QuizTypeAnswer && len(s[7].Accepted) == 2 && s[7].Fuzzy)
	check(8, s[8].QuizKind == model.QuizOrder && s[8].PartialCredit && s[8].Options[2].Label == "Tre")
	check(9, s[9].QuizKind == model.QuizNumber && *s[9].CorrectValue == 40 && s[9].Unit == "kg")
	check(10, s[10].QuizKind == model.QuizMatch && s[10].Options[1].Match == "Oslo")
	check(11, s[11].QuizKind == model.QuizCategorize && s[11].Options[1].Match == s[11].Categories[1].ID)
	check(12, s[12].QuizKind == model.QuizGraded && s[12].Accepted[0] == "ljus till socker")
}

func TestImportQuestions_NewTypesCSVErrors(t *testing.T) {
	csv := strings.Join([]string{
		"type,title,options,correct,categories,body",
		"fill_blanks,No blanks here,,,,Nothing to fill",
		"true_false,Two answers,,true | false,,",
		"match,Bad pairs,Sweden Stockholm | Norway = Oslo,,,",
		"categorize_quiz,Bad category,Cat = Fish,,Mammal | Bird,",
		"categorize_quiz,No separator,Cat,,Mammal | Bird,",
		"type_answer,Nothing accepted,,,,",
		"nps,Fine,,,,",
	}, "\n") + "\n"
	res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 6 || len(res.Presentation.Slides) != 1 {
		t.Fatalf("want 6 errors, got %+v", res.Errors)
	}
}

func TestMarkdown_NewTypesRoundTrip(t *testing.T) {
	p := &model.Presentation{Title: "Round trip", Slides: []model.Slide{
		{Type: model.YesNo, Title: "Coffee?", DontKnow: true},
		{Type: model.NPS, Title: "Recommend?"},
		{Type: model.FillBlanks, Title: "Complete", Cloze: "I like ___.", CloudLayout: "vertical"},
		{Type: model.Categorize, Title: "Sort", Categories: []model.Option{{Label: "A"}, {Label: "B"}}, Options: []model.Option{{Label: "x"}, {Label: "y"}}},
		{Type: model.WordCloud, Title: "Words", CloudLayout: "horizontal"},
		{Type: model.Quiz, QuizKind: model.QuizTrueFalse, Title: "True?", Correct: []string{model.FalseID}, Explanation: "No."},
		{Type: model.Quiz, QuizKind: model.QuizTypeAnswer, Title: "Capital?", Accepted: []string{"Oslo"}, Fuzzy: true},
		{Type: model.Quiz, QuizKind: model.QuizOrder, Title: "Order", PartialCredit: true, Options: []model.Option{{Label: "1"}, {Label: "2"}}},
		{Type: model.Quiz, QuizKind: model.QuizNumber, Title: "Guess", MaxValue: 10, Step: 1, CorrectValue: func() *float64 { v := 3.0; return &v }()},
		{Type: model.Quiz, QuizKind: model.QuizMatch, Title: "Match", Options: []model.Option{{Label: "Sweden", Match: "Stockholm"}, {Label: "Norway", Match: "Oslo"}}},
		{Type: model.Quiz, QuizKind: model.QuizCategorize, Title: "Animals", Categories: []model.Option{{ID: "m", Label: "Mammal"}, {ID: "b", Label: "Bird"}},
			Options: []model.Option{{Label: "Cat", Match: "m"}, {Label: "Owl", Match: "b"}}},
		{Type: model.Quiz, QuizKind: model.QuizGraded, Title: "Explain", Shuffle: false},
		{Type: model.MultipleChoice, Title: "Shuffled?", Shuffle: true, Options: []model.Option{{Label: "a"}, {Label: "b"}}},
		{Type: model.Quiz, QuizKind: model.QuizPin, Title: "Where?", Image: "/media/abcdefgh", ImageAlt: "A map", PartialCredit: true,
			Areas: []model.Area{{Shape: model.AreaCircle, X: 0.5, Y: 0.5, W: 0.2, H: 0.3}, {Shape: model.AreaRect, X: 0.1, Y: 0.1, W: 0.1, H: 0.1}}},
	}}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	md := MarshalMarkdown(p)
	q, err := ParseMarkdown(string(md))
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Normalize(q); err != nil {
		t.Fatalf("%v\n%s", err, md)
	}
	a, _ := json.Marshal(p.Slides)
	b, _ := json.Marshal(q.Slides)
	if string(a) != string(b) {
		t.Fatalf("round trip differs\n%s\n%s\n%s", a, b, md)
	}
}

func TestImportQuestions_PinQuizCSV(t *testing.T) {
	csv := strings.Join([]string{
		"type;title;image;alt;areas;correct;partial_credit",
		"pin_quiz;Var ligger Visby?;/media/abcdefgh;En karta över Gotland;circle 0,5 0,4 0,1 | rect 0.2 0.2 0.1 0.2;;ja",
		"hotspot;Var?;/media/abcdefgh;Karta;;circle 0.5 0.5 0.2;",
		"pin_quiz;Fel form;/media/abcdefgh;Karta;star 0.5 0.5 0.1;;",
		"pin_quiz;Fel tal;/media/abcdefgh;Karta;circle x 0.5 0.1;;",
		"pin_quiz;För få tal;/media/abcdefgh;Karta;rect 0.5 0.5 0.1;;",
		"pin_quiz;Tomt;/media/abcdefgh;Karta;;;",
		"pin_quiz;Ingen alt;/media/abcdefgh;;circle 0.5 0.5 0.1;;",
	}, "\n") + "\n"
	res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	s := res.Presentation.Slides
	if len(s) != 2 || len(res.Errors) != 5 {
		t.Fatalf("slides %+v errors %+v", s, res.Errors)
	}
	a := s[0]
	if a.QuizKind != model.QuizPin || a.ImageAlt != "En karta över Gotland" || !a.PartialCredit || len(a.Areas) != 2 ||
		a.Areas[0] != (model.Area{Shape: model.AreaCircle, X: 0.5, Y: 0.4, W: 0.1, H: 0.1}) || a.Areas[1].Shape != model.AreaRect || a.Areas[1].H != 0.2 {
		t.Fatalf("pin quiz %+v", a)
	}
	if len(s[1].Areas) != 1 || s[1].Areas[0].W != 0.2 {
		t.Fatalf("areas from the correct column %+v", s[1])
	}
	if _, err := parseArea(""); err == nil {
		t.Fatal("empty area")
	}
	if a, err := parseArea("Rectangle 0.5 0.5 0.2 0.1"); err != nil || a.Shape != model.AreaRect {
		t.Fatalf("rectangle alias %+v %v", a, err)
	}
}

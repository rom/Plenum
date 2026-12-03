package convert

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func corpus(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "import", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func types(p *model.Presentation) string {
	var out []string
	for _, s := range p.Slides {
		out = append(out, string(s.Type))
	}
	return strings.Join(out, ",")
}

func labels(s model.Slide) string {
	var out []string
	for _, o := range s.Options {
		out = append(out, o.Label)
	}
	return strings.Join(out, "|")
}

func correctLabels(s model.Slide) string {
	var out []string
	for _, c := range s.Correct {
		for _, o := range s.Options {
			if o.ID == c {
				out = append(out, o.Label)
			}
		}
	}
	return strings.Join(out, "|")
}

func TestImportCSV_Corpus(t *testing.T) {
	res, err := ImportQuestions(FormatCSV, corpus(t, "questions.csv"), "", "sv")
	if err != nil {
		t.Fatal(err)
	}
	p := res.Presentation
	if len(res.Errors) != 0 || len(res.Warnings) != 0 || res.Encoding != "UTF-8" {
		t.Fatalf("%+v %+v", res.Errors, res.Warnings)
	}
	if p.Title != "Importerade frågor" || p.Settings.Language != "sv" {
		t.Fatal(p.Title)
	}
	if got := types(p); got != "multiple_choice,quiz,quiz,word_cloud,open_text,scale,ranking,qa,content,points,number" {
		t.Fatal(got)
	}
	s := p.Slides
	if labels(s[0]) != "Äpple|Päron|Blåbär" || !s[0].MultiSelect {
		t.Fatalf("%+v", s[0])
	}
	if s[1].Title != "Huvudstad i Norge, vilken?" || correctLabels(s[1]) != "Oslo" || s[1].TimeLimit != 30 || s[1].Points != 500 || s[1].Notes != "Tips: tänk på Holmenkollen" {
		t.Fatalf("%+v", s[1])
	}
	if correctLabels(s[2]) != "2|5" {
		t.Fatal("correct by number:", correctLabels(s[2]))
	}
	if s[4].Title != `What should we "really" change?` {
		t.Fatal(s[4].Title)
	}
	if s[5].MinLabel != "Inte alls" || labels(s[5]) != "Kaffe|Lokaler" {
		t.Fatalf("%+v", s[5])
	}
	if labels(s[6]) != "Ö-land|Æble|Ørn|Åker" {
		t.Fatal(labels(s[6]))
	}
	if s[8].Body != "Rad ett\nRad två" {
		t.Fatalf("%q", s[8].Body)
	}
	if s[9].Budget != 100 || s[10].CorrectValue == nil || *s[10].CorrectValue != 350 {
		t.Fatalf("%+v %+v", s[9], s[10])
	}
}

func TestImportCSV_EncodingsAndDelimiters(t *testing.T) {
	for file, want := range map[string]struct{ enc, title, opts string }{
		"questions_semicolon_bom.csv": {"UTF-8", "Hvad er 2 + 2?", "3|4|5"},
		"questions_tab.csv":           {"UTF-8", "Tab separated?", "Yes|No"},
		"questions_cp1252.csv":        {"Windows-1252", "Vad tycker du om fika – ja?", "Kanelbulle|Kärleksmums|Smörgås"},
		"questions_utf16.csv":         {"UTF-16", "Hvor bor du?", "Tromsø|Bodø"},
		"questions.xlsx":              {"", "Största sjön i Sverige?", "Vänern|Vättern|Mälaren"},
	} {
		t.Run(file, func(t *testing.T) {
			res, err := ImportQuestions(FormatCSV, corpus(t, file), "Min titel", "en")
			if err != nil {
				t.Fatal(err)
			}
			s := res.Presentation.Slides[0]
			if res.Encoding != want.enc || s.Title != want.title || labels(s) != want.opts || res.Presentation.Title != "Min titel" {
				t.Fatalf("%q %q %q", res.Encoding, s.Title, labels(s))
			}
		})
	}
	res, _ := ImportQuestions(FormatCSV, corpus(t, "questions_semicolon_bom.csv"), "", "da")
	if got := types(res.Presentation); got != "quiz,multiple_choice,open_text,quiz" {
		t.Fatal("inferred types:", got)
	}
	if s := res.Presentation.Slides[3]; s.Title != "Vilket; semikolon?" || correctLabels(s) != "B" {
		t.Fatalf("%+v", s)
	}
	if res.Presentation.Title != "Importerede spørgsmål" {
		t.Fatal(res.Presentation.Title)
	}
}

func TestImportCSV_RowErrors(t *testing.T) {
	res, err := ImportQuestions(FormatCSV, corpus(t, "questions_errors.csv"), "", "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Presentation.Slides) != 1 || res.Presentation.Slides[0].Title != "Fine row" {
		t.Fatalf("%+v", res.Presentation.Slides)
	}
	want := map[int]string{
		2: "correct answer", 3: `"C" is not one of the options`, 4: `"soon" is not a whole number`,
		5: "unknown question type", 6: "at least 2", 7: "a question is required",
	}
	if len(res.Errors) != len(want) {
		t.Fatalf("%+v", res.Errors)
	}
	for _, e := range res.Errors {
		if !strings.Contains(e.Message, want[e.Row]) {
			t.Errorf("row %d: %q (want %q)", e.Row, e.Message, want[e.Row])
		}
	}
	if len(res.Warnings) != 2 || res.Warnings[0].Column != "colour" || res.Warnings[1].Row != 8 {
		t.Fatalf("%+v", res.Warnings)
	}
}

func TestImportCSV_Malformed(t *testing.T) {
	for file, want := range map[string]string{
		"questions_noheader.csv": `"title" column`,
		"questions_badquote.csv": "row 2",
		"questions_empty.csv":    "empty",
		"malformed.xlsx":         "corrupt",
	} {
		t.Run(file, func(t *testing.T) {
			_, err := ImportQuestions(FormatCSV, corpus(t, file), "", "en")
			if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), want) {
				t.Fatal(err)
			}
		})
	}
	if _, err := ImportQuestions("pdf", []byte("x"), "", "en"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	// Only a header: nothing to import.
	if _, err := ImportQuestions(FormatCSV, []byte("type,title\n"), "", "en"); err == nil || !strings.Contains(err.Error(), "no questions found") {
		t.Fatal(err)
	}
	// Every row broken: the first error is named.
	if _, err := ImportQuestions(FormatCSV, []byte("type,title\nbogus,x\n"), "", "en"); err == nil || !strings.Contains(err.Error(), "row 2") {
		t.Fatal(err)
	}
}

func TestImportCSV_Limits(t *testing.T) {
	var b strings.Builder
	b.WriteString("title\n")
	for i := 0; i < model.MaxSlides+20; i++ {
		fmt.Fprintf(&b, "Question %d?\n", i)
	}
	res, err := ImportQuestions(FormatCSV, []byte(b.String()), "", "fi")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Presentation.Slides) != model.MaxSlides || len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, "too many") {
		t.Fatalf("%d %+v", len(res.Presentation.Slides), res.Errors)
	}
	// Too many rows.
	b.Reset()
	b.WriteString("title\n")
	for i := 0; i < MaxTableRows; i++ {
		b.WriteString("q\n")
	}
	if _, err := ImportQuestions(FormatCSV, []byte(b.String()), "", "en"); err == nil || !strings.Contains(err.Error(), "too many rows") {
		t.Fatal(err)
	}
	// Too large.
	if _, err := ImportQuestions(FormatCSV, make([]byte, MaxCSVBytes+1), "", "en"); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatal(err)
	}
	// Huge cells are truncated, many columns cut, issues capped.
	b.Reset()
	b.WriteString("title" + strings.Repeat(",x", MaxTableCols+10) + "\n")
	b.WriteString("," + strings.Repeat("ö", 5000) + "?\n")
	for i := 0; i < MaxImportIssues+20; i++ {
		b.WriteString("bogus,\n")
	}
	res, err = ImportQuestions(FormatCSV, []byte("type,"+b.String()), "", "en")
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(res.Presentation.Slides[0].Title)) != model.MaxTitleRunes {
		t.Fatal(len(res.Presentation.Slides[0].Title))
	}
	if len(res.Errors) != MaxImportIssues {
		t.Fatal(len(res.Errors))
	}
}

func TestImportCSV_Helpers(t *testing.T) {
	if got := splitList(` a | b\|c ||  `); strings.Join(got, ",") != "a,b|c" {
		t.Fatal(got)
	}
	for in, want := range map[string]float64{"12": 12, "12,5": 12.5, "1 000": 1000, "-3.25": -3.25} {
		if got, ok := parseNumber(in); !ok || got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
	for _, bad := range []string{"", "abc", "1,2,3"} {
		if _, ok := parseNumber(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, ok := parseInt("2.5"); ok {
		t.Fatal("2.5 is not whole")
	}
	if !parseBool("Ja") || !parseBool("x") || parseBool("no") {
		t.Fatal("bool")
	}
	if headerKey("\uFEFFCorrect answer(s) - choose") != "correct_answer" || headerKey(" Time-Limit ") != "time_limit" {
		t.Fatal(headerKey("Correct answer(s) - choose"))
	}
	if sniffDelimiter(`"a;b",c,d`) != ',' || sniffDelimiter("a;b;c") != ';' || sniffDelimiter("a\tb") != '\t' || sniffDelimiter("") != ',' {
		t.Fatal("delimiter")
	}
	if s, _ := decodeText([]byte{0xFE, 0xFF, 0, 'h', 0, 'i'}); s != "hi" {
		t.Fatal("utf-16be", s)
	}
	if s, enc := decodeText([]byte{0x80, 0x81, 'a'}); s != "€�a" || enc != "Windows-1252" {
		t.Fatal(s)
	}
	r := TableRow{Cells: []string{" a "}}
	if r.Cell(-1) != "" || r.Cell(5) != "" || r.Cell(0) != "a" || r.Empty() {
		t.Fatal("row")
	}
}

func TestImportKahoot(t *testing.T) {
	for _, file := range []string{"kahoot.xlsx", "kahoot.csv"} {
		t.Run(file, func(t *testing.T) {
			res, err := ImportQuestions(FormatKahoot, corpus(t, file), "", "sv")
			if err != nil {
				t.Fatal(err)
			}
			p := res.Presentation
			if p.Title != "Kahoot-quiz" || p.Slides[0].Title != "Vilket år grundades Stockholm?" || labels(p.Slides[0]) != "1252|1523|1658" || correctLabels(p.Slides[0]) != "1252" || p.Slides[0].TimeLimit != 30 {
				t.Fatalf("%+v", p.Slides[0])
			}
			if correctLabels(p.Slides[1]) != "Danmark|Finland|Island" || p.Slides[1].Type != model.Quiz {
				t.Fatalf("%+v", p.Slides[1])
			}
			if len(res.Errors) == 0 {
				t.Fatal("rows without/with wrong correct answers must be reported")
			}
			for _, e := range res.Errors {
				if e.Row == 0 || e.Message == "" {
					t.Fatalf("%+v", e)
				}
			}
		})
	}
	res, _ := ImportQuestions(FormatKahoot, corpus(t, "kahoot.xlsx"), "", "en")
	s := res.Presentation.Slides
	// Answer 3 keeps number 3 although Answer 2 is empty; 240 s is clamped.
	if correctLabels(s[2]) != "Helsingfors" || s[2].TimeLimit != 240 {
		t.Fatalf("%+v", s[2])
	}
	if s[3].Title != "Formel: blir aldrig körd?" || correctLabels(s[3]) != "Nej" || s[3].TimeLimit != 20 {
		t.Fatalf("%+v", s[3])
	}
	if len(s) != 4 || len(res.Errors) != 2 {
		t.Fatalf("%d slides %+v", len(s), res.Errors)
	}
	// Not a Kahoot file.
	if _, err := ImportQuestions(FormatKahoot, corpus(t, "questions.csv"), "", "en"); err == nil || !strings.Contains(err.Error(), "Kahoot") {
		t.Fatal(err)
	}
	// Time limit warnings and image links.
	csv := "Question,Answer 1,Answer 2,Time limit,Correct answer(s),Image link\nQ1?,A,B,soon,2,javascript:alert(1)\nQ2?,A,B,900,1,https://img.example/a.png\n"
	res, err := ImportQuestions(FormatKahoot, []byte(csv), "", "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 3 || res.Presentation.Slides[0].Image != "" || res.Presentation.Slides[1].Image != "https://img.example/a.png" || res.Presentation.Slides[1].TimeLimit != 300 {
		t.Fatalf("%+v %+v", res.Warnings, res.Presentation.Slides)
	}
}

func TestImportMentimeter(t *testing.T) {
	res, err := ImportQuestions(FormatMentimeter, corpus(t, "mentimeter.xlsx"), "Workshop", "nb")
	if err != nil {
		t.Fatal(err)
	}
	p := res.Presentation
	if p.Title != "Workshop" {
		t.Fatal(p.Title)
	}
	if got := types(p); got != "multiple_choice,word_cloud,scale,ranking,open_text,qa,multiple_choice,points,content" {
		t.Fatal(got)
	}
	if labels(p.Slides[0]) != "Måndag|Fredag|Onsdag|Torsdag" {
		t.Fatal("options from columns, rows and later sessions:", labels(p.Slides[0]))
	}
	if labels(p.Slides[1]) != "" || labels(p.Slides[2]) != "Lokalen|Maten" || labels(p.Slides[6]) != "Köpenhamn|Århus" {
		t.Fatalf("%q %q", labels(p.Slides[2]), labels(p.Slides[6]))
	}
	var warn []string
	for _, w := range res.Warnings {
		warn = append(warn, w.Message)
	}
	if !strings.Contains(strings.Join(warn, ";"), "Pin on Image") || !strings.Contains(strings.Join(warn, ";"), "without correct answers") {
		t.Fatal(warn)
	}
	if len(res.Errors) != 1 || res.Errors[0].Sheet != "By Question" || res.Errors[0].Row != 14 {
		t.Fatalf("%+v", res.Errors)
	}
	// Participants tab only: titles, never answers.
	res, err = ImportQuestions(FormatMentimeter, corpus(t, "mentimeter_participants.xlsx"), "", "en")
	if err != nil {
		t.Fatal(err)
	}
	if types(res.Presentation) != "open_text,open_text" || res.Presentation.Slides[0].Title != "Vilken dag passar bäst?" || len(res.Warnings) != 1 {
		t.Fatalf("%+v", res.Presentation.Slides)
	}
	for _, s := range res.Presentation.Slides {
		if strings.Contains(s.Title+s.Body, "Måndag") || strings.Contains(s.Title, "regn") {
			t.Fatal("participant answers leaked")
		}
	}
	// CSV with the By Question layout.
	res, err = ImportQuestions(FormatMentimeter, []byte("Question type;Question title;Response;%\nWord cloud;Ett ord;x;1\nMultiple choice;Vilken?;A;50 %\n;;B;50 %\n"), "", "en")
	if err != nil || types(res.Presentation) != "word_cloud,multiple_choice" || labels(res.Presentation.Slides[1]) != "A|B" {
		t.Fatalf("%v %+v", err, res)
	}
	for _, bad := range [][]byte{[]byte("nothing,here\n1,2\n"), corpus(t, "malformed.xlsx"), []byte("")} {
		if _, err := ImportQuestions(FormatMentimeter, bad, "", "en"); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
}

func TestMentiType(t *testing.T) {
	for label, want := range map[string]model.SlideType{
		"Multiple Choice": model.MultipleChoice, "Word Cloud": model.WordCloud, "Open Ended": model.OpenText, "Scales": model.Scale,
		"Ranking": model.Ranking, "Q&A": model.QA, "100 points": model.Points, "2 x 2 Grid": model.Matrix, "Guess the number": model.Number,
		"Quiz leaderboard": model.Leaderboard, "Type answer": model.OpenText, "Heading": model.Content, "Big number": model.Content,
		"Poll": model.MultipleChoice,
	} {
		if got, _, ok := mentiType(label, false); !ok || got != want {
			t.Errorf("%s: %s", label, got)
		}
	}
	if _, _, ok := mentiType("Pin on Image", false); ok {
		t.Fatal("pin needs an image")
	}
	if got, _, _ := mentiType("", true); got != model.MultipleChoice {
		t.Fatal(got)
	}
	if got, _, _ := mentiType("", false); got != model.OpenText {
		t.Fatal(got)
	}
}

package convert

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func fptr(f float64) *float64 { return &f }

// everyType returns a normalised presentation with every slide type and
// most fields set, including text that looks like Markdown syntax.
func everyType(t *testing.T) *model.Presentation {
	t.Helper()
	p := &model.Presentation{Title: "Allt # på en gång – åäö", Settings: model.Settings{Theme: "ocean", Font: "atkinson", Language: "sv", QAEnabled: true, Reactions: true, PrimaryColor: "#112233"}}
	p.Slides = []model.Slide{
		{Type: model.MultipleChoice, Title: "Vilken dag?", Options: []model.Option{{Label: "Måndag"}, {Label: "[x] not a box"}, {Label: "Bild", Image: "/media/abc123"}, {Label: "- dash"}}, MultiSelect: true, MaxChoices: 2, Chart: "donut", Image: "https://img.example/a.png", Notes: "Notes: first\n\n> quoted\nlast"},
		{Type: model.Quiz, Title: "2 + 2?", Options: []model.Option{{ID: "o3", Label: "3"}, {ID: "o4", Label: "4"}, {ID: "o5", Label: "![odd](x) label]"}}, Correct: []string{"o4", "o5"}, TimeLimit: 15, Points: 500},
		{Type: model.WordCloud, Title: "Ett ord", MaxEntries: 2, MaxLength: 20},
		{Type: model.OpenText, Title: "Tankar?", MaxEntries: 1, MaxLength: 500, Layout: "split"},
		{Type: model.Scale, Title: "Hur nöjd?", Options: []model.Option{{Label: "Mat"}, {Label: "Lokal"}}, ScaleMin: 0, ScaleMax: 10, MinLabel: "Inte", MaxLabel: "Mycket"},
		{Type: model.Ranking, Title: "Rangordna", Options: []model.Option{{Label: "A"}, {Label: "B"}}},
		{Type: model.Points, Title: "Fördela", Options: []model.Option{{Label: "Skola"}, {Label: "Vård"}}, Budget: 50},
		{Type: model.Number, Title: "Gissa", MinValue: -5, MaxValue: 500, Step: 0.5, CorrectValue: fptr(42.5), Unit: "kg"},
		{Type: model.Matrix, Title: "Matris", Options: []model.Option{{Label: "Idé 1"}}, XLabel: "Effekt", YLabel: "Kostnad", Quadrants: []string{"a", "b", "c", "d"}},
		{Type: model.Pin, Title: "Var?", Image: "/media/map1", MaxPins: 3},
		{Type: model.ImageChoice, Title: "Vilken logga?", MultiSelect: true, Chart: "columns", Options: []model.Option{
			{Label: "Röd", Image: "/media/red1", Alt: "En röd [cirkel] --> x"}, {Image: "/media/blue1", Alt: "Blå \"fyrkant\""}}},
		{Type: model.Slider, Title: "Hur varmt?", MinValue: -10, MaxValue: 40, Step: 0.5, Unit: "°C", MinLabel: "Kallt", MaxLabel: "Varmt",
			CorrectValue: fptr(21.5), Tolerance: fptr(2), Video: &model.Video{Kind: "file", Src: "/media/vid1", Captions: "/media/vtt1", CaptionsLang: "sv", Title: "Klipp", OnPhones: true}},
		{Type: model.Content, Title: "Film", Video: &model.Video{Kind: "peertube", Host: "tube.example.org", Src: "kkGMgK9ZtnKfYAgnEtQxbv"}},
		{Type: model.Form, Title: "Anmälan", Fields: []model.FormField{
			{Label: "Namn", Kind: model.ShortText, Required: true, Help: "För- och efternamn"},
			{Label: "Val", Kind: model.SingleChoice, Options: []model.Option{{Label: "Ja"}, {Label: "Nej"}}},
			{Label: "Ålder", Kind: model.NumberField, Min: fptr(0), Max: fptr(120)},
		}},
		{Type: model.Matrix, Title: "Prioritera", Preset: "effort_impact", Steps: 5, Options: []model.Option{{Label: "Idé"}, {Image: "/media/idea1", Alt: "Glödlampa"}}},
		{Type: model.QuadrantNotes, Title: "SWOT", Preset: "swot", MaxEntries: 3},
		{Type: model.Prediction, Title: "Vem vinner?", Options: []model.Option{{ID: "pa", Label: "A"}, {ID: "pb", Label: "B"}}, Correct: []string{"pb"}, Explanation: "B vann."},
		{Type: model.Prediction, Title: "Hur många?", Format: model.FormatNumber, MaxValue: 1000, CorrectValue: fptr(420), Unit: "st"},
		{Type: model.BeforeAfter, Title: "Säkerhet", Format: model.FormatConfidence},
		{Type: model.BeforeAfter, Title: "Rätt svar?", Options: []model.Option{{ID: "x1", Label: "Ja"}, {ID: "x2", Label: "Nej"}}, Correct: []string{"x2"}},
		{Type: model.BestWorst, Title: "Viktigast", Options: []model.Option{{Label: "Pris"}, {Label: "Kvalitet"}, {Label: "Service"}, {Label: "Läge"}}, SetSize: 3},
		{Type: model.Pairwise, Title: "Föredrar du", Options: []model.Option{{Label: "Te"}, {Label: "Kaffe"}, {Label: "Saft"}}, Rounds: 2},
		{Type: model.Quiz, QuizKind: model.QuizMatch, Title: "Para ihop", Options: []model.Option{{Label: "Sverige", Match: "Stockholm", MatchImage: "/media/sthlm1", MatchAlt: "Stadshuset"}, {Label: "Norge", Match: "Oslo"}}},
		{Type: model.MultipleChoice, Title: "Säker?", Options: []model.Option{{Label: "Ja"}, {Label: "Nej"}}, Confidence: true},
		{Type: model.Crossword, Title: "Huvudstäder", Fuzzy: true, SolveShare: 20, Options: []model.Option{{Label: "Norge", Match: "Oslo"}, {Label: "Danmark", Match: "Köpen-hamn"}}},
		{Type: model.Bingo, Title: "Bingo", CardSize: 3, FreeCenter: true, BingoMode: model.BingoBuzzword, BingoWin: model.BingoFull,
			Options: []model.Option{{Label: "Synergi"}, {Label: "Agil"}, {Label: "Pivot"}, {Label: "Skala"}, {Label: "Moln"}, {Label: "Lean"}, {Label: "Disrupt"}, {Label: "Tillväxt"}}},
		{Type: model.WordSearch, Title: "Ordjakt", GridSize: 9, Backwards: true, SolveShare: 30, Options: []model.Option{{Label: "fika"}, {Label: "smörgås"}}},
		{Type: model.Nonogram, Title: "Bild", NonoPicture: "cat", NonoCheck: true},
		{Type: model.Nonogram, Title: "Målad", NonoRows: 5, NonoCols: 6, NonoCells: "110011" + "110011" + "000000" + "100001" + "011110", NonoColors: strings.Split(strings.NewReplacer("1", "#ff0000,", "0", ",").Replace("110011"+"110011"+"000000"+"100001"+"011110"), ",")[:30], NonoImage: "/media/abc123def4567890"},
		{Type: model.Sudoku, Title: "Sudoku", SudokuSize: 6, Difficulty: model.SudokuHard, SudokuSeed: 42, Points: 300},
		{Type: model.Sudoku, Title: "Eget", SudokuSize: 4, SudokuGivens: "1234341221434000"},
		{Type: model.Jigsaw, Title: "Pussel", Image: "/media/abc123def4567890", ImageAlt: "En båt", JigsawSize: 5, Rotation: true, Points: 600, SolveShare: 40},
		{Type: model.Leaderboard, Title: ""},
		{Type: model.QA, Title: "Frågor"},
		{Type: model.Content, Title: "", Body: "# not a heading\n- not an item\n\n  indented\n> not notes\n| not table |\n![not](image)\n<!-- not a comment -->\n\\backslash\n1. not a list\n```\ncode\n```\nplain • text --> x", DataChart: &model.DataChart{
			Type: "grouped_column", Title: "Försäljning", Unit: "kr", Labels: []string{"Q1", "Q|2"}, Series: []model.ChartSeries{{Name: "2025", Values: []float64{1.5, -2}}, {Name: "2026 \\ x", Values: []float64{1e12, 0}}},
			YMin: fptr(-10), HideLegend: true,
		}},
	}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMarkdown_RoundTripEveryType(t *testing.T) {
	p := everyType(t)
	md := MarshalMarkdown(p)
	got, err := ParseMarkdown(string(md))
	if err != nil {
		t.Fatalf("%v\n%s", err, md)
	}
	if err := model.Normalize(got); err != nil {
		t.Fatalf("%v\n%s", err, md)
	}
	a, _ := json.MarshalIndent(p, "", " ")
	b, _ := json.MarshalIndent(got, "", " ")
	if string(a) != string(b) {
		t.Fatalf("round trip differs\n--- markdown\n%s\n--- want\n%s\n--- got\n%s", md, a, b)
	}
	// Stable: exporting again gives the same text.
	if again := MarshalMarkdown(got); string(again) != string(md) {
		t.Fatalf("not stable:\n%s\n---\n%s", md, again)
	}
	for _, want := range []string{"## Vilken dag?\n<!-- type: multiple_choice -->", "- [x] 4", "- [ ] 3", "> Notes: Notes: first", "| Q1 | 1.5 | 1000000000000 |", "![](https://img.example/a.png)", "- ![Bild](/media/abc123)"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("missing %q in\n%s", want, md)
		}
	}
	if strings.Count(string(md), "-->") != strings.Count(string(md), "<!--")+1 {
		// The body line "plain • text --> x" holds the only extra "-->".
		t.Errorf("config must not contain -->:\n%s", md)
	}
}

func TestMarkdown_HandWritten(t *testing.T) {
	doc := "\uFEFF---\r\ntitle: Front title\r\nsettings:\r\n  theme: forest\r\n  unknown_key: ignored\r\n---\r\n# Ignored because front matter has a title\r\n\r\nIntro text before slides is ignored.\r\n\r\n## Vilken frukt?\r\n* Äpple\r\n+ Päron\r\n1. Blåbär\r\n\r\n## Huvudstad?\r\n- [ ] Bergen\r\n- [X] Oslo\r\n\r\n## Berätta mer?\r\n\r\n## Info\r\nText rad 1\r\n\r\nText rad 2\r\n- punkt\r\n\r\n> Notes: säg hej\r\n\r\n> andra stycket\r\n\r\n## Siffror\r\n| | Antal |\r\n|:--|--:|\r\n| A | 1,5 |\r\n| B | |\r\n\r\n## Ordmoln\r\n<!-- type: Word Cloud -->\r\n<!-- a multi-line\r\ncomment -->\r\n- ignored? no: body\r\n\r\n## Poll\r\n<!-- type: poll -->\r\n<!-- config: {\"chart\":\"pie\",\"future_field\":{\"x\":1}} -->\r\n- Ja\r\n- Nej\r\n"
	p, err := ParseMarkdown(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	if p.Title != "Front title" || p.Settings.Theme != "forest" {
		t.Fatal(p.Title, p.Settings.Theme)
	}
	if got := types(p); got != "multiple_choice,quiz,open_text,content,content,word_cloud,multiple_choice" {
		t.Fatal(got)
	}
	s := p.Slides
	if labels(s[0]) != "Äpple|Päron|Blåbär" || correctLabels(s[1]) != "Oslo" {
		t.Fatal(labels(s[0]), correctLabels(s[1]))
	}
	if s[3].Body != "Text rad 1\n\nText rad 2\n• punkt" || s[3].Notes != "säg hej\n\nandra stycket" {
		t.Fatalf("%q %q", s[3].Body, s[3].Notes)
	}
	if c := s[4].DataChart; c == nil || c.Type != "bar" || strings.Join(c.Labels, ",") != "A,B" || c.Series[0].Name != "Antal" || c.Series[0].Values[0] != 1.5 || c.Series[0].Values[1] != 0 {
		t.Fatalf("%+v", s[4].DataChart)
	}
	if s[5].Body != "• ignored? no: body" || s[6].Chart != "pie" {
		t.Fatalf("%+v", s[5:])
	}
}

func TestMarkdown_Outline(t *testing.T) {
	p, err := ParseMarkdown(string(mustRead(t, "testdata/outline.md")))
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	if len(p.Slides) == 0 || p.Title == "" {
		t.Fatal(p)
	}
	p, err = ParseMarkdown("# Lunch?\n- Pizza\n- Sushi\n\n# Why?\n\n# Agenda\n- One\n")
	if err != nil {
		t.Fatal(err)
	}
	if types(p) != "multiple_choice,open_text,content" || p.Title != "Lunch?" || p.Slides[2].Body != "• One" {
		t.Fatalf("%s %+v", types(p), p.Slides)
	}
	// Leading "---" that is not front matter is an outline separator.
	if p, err = ParseMarkdown("---\nFirst slide\n---\nSecond?\n"); err != nil || len(p.Slides) != 2 {
		t.Fatalf("%v %+v", err, p)
	}
}

func mustRead(t *testing.T, name string) []byte {
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMarkdown_Malformed(t *testing.T) {
	many := strings.Repeat("## q?\n", model.MaxSlides+1)
	for name, doc := range map[string]string{
		"empty":        "",
		"blank":        "  \n\n",
		"bad front":    "---\nsettings: [\n---\n## x\n",
		"bad config":   "## Q\n<!-- config: {\"time_limit\": \"x\"} -->\n",
		"broken json":  "## Q\n<!-- config: {nope} -->\n",
		"bad type":     "## Q\n<!-- type: hologram -->\n",
		"bad number":   "## Chart\n| | a |\n|---|---|\n| x | lots |\n",
		"too large":    strings.Repeat("x", MaxMarkdownBytes+1),
		"too many":     many,
		"yaml aliases": "---\nsettings: &a [*a, *a]\n---\n## x\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseMarkdown(doc); !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v", err)
			}
		})
	}
	// Validation happens in model.Normalize: an unknown theme or a quiz
	// without a checked answer is rejected there.
	for _, doc := range []string{"---\nsettings:\n  theme: nope\n---\n## x\n", "## Q?\n<!-- type: quiz -->\n- a\n- b\n", "## x\n![](javascript:alert)\n"} {
		p, err := ParseMarkdown(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := model.Normalize(p); err == nil {
			t.Fatalf("%q accepted", doc)
		}
	}
}

func TestImportQuestions_Markdown(t *testing.T) {
	res, err := ImportQuestions(FormatMarkdown, append([]byte("\xef\xbb\xbf"), MarshalMarkdown(everyType(t))...), "x", "en")
	if err != nil || len(res.Presentation.Slides) != 35 {
		t.Fatal(err)
	}
	if _, err := ImportQuestions(FormatMarkdown, []byte("## Q\n<!-- type: quiz -->\n- a\n- b\n"), "", "en"); !model.IsValidation(err) {
		t.Fatal(err)
	}
	if _, err := ImportQuestions(FormatMarkdown, make([]byte, MaxMarkdownBytes+1), "", "en"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := ImportQuestions(FormatMarkdown, []byte("## x\n<!-- type: nope -->"), "", "en"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	res, err = ImportQuestions(FormatMarkdown, []byte("## Fråga?\n"), "Fil", "en")
	if err != nil || res.Presentation.Title != "Fråga?" {
		t.Fatal(err)
	}
}

func FuzzParseMarkdown(f *testing.F) {
	f.Add("## Q?\n- a\n- [x] b\n> n\n| | s |\n|-|-|\n| a | 1 |\n")
	f.Add("---\nsettings:\n  theme: dark\n---\n# T\n## x\n<!-- config: {\"id\":\"a\"} -->\n")
	f.Fuzz(func(t *testing.T, s string) {
		p, err := ParseMarkdown(s)
		if err != nil || model.Normalize(p) != nil {
			return
		}
		// A valid document survives a round trip.
		q, err := ParseMarkdown(string(MarshalMarkdown(p)))
		if err != nil {
			t.Fatalf("re-parse: %v", err)
		}
		if err := model.Normalize(q); err != nil {
			t.Fatalf("re-normalize: %v\n%s", err, MarshalMarkdown(p))
		}
		if len(q.Slides) != len(p.Slides) {
			t.Fatalf("slides %d != %d", len(q.Slides), len(p.Slides))
		}
	})
}

// Pictures from the built-in library keep their references and alt text.
func TestMarkdown_LibraryPictures(t *testing.T) {
	p := &model.Presentation{Title: "Library", Settings: model.Settings{Logo: "icon:star?color=muted"}, Slides: []model.Slide{
		{Type: model.Content, Title: "Hello", Image: "icon:rocket?color=accent&size=l", ImageAlt: "Rocket"},
		{Type: model.ImageChoice, Title: "Pick", Options: []model.Option{{Image: "clipart:sun", Alt: "Sun"}, {Image: "icon:moon?color=1f2e3d", Alt: "Moon"}}},
	}}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	md := MarshalMarkdown(p)
	got, err := ParseMarkdown(string(md))
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Normalize(got); err != nil {
		t.Fatalf("%v\n%s", err, md)
	}
	a, _ := json.Marshal(p)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Fatalf("round trip differs\n%s\n%s\n%s", md, a, b)
	}
}

func TestMarkdown_RoundTripNewChartTypes(t *testing.T) {
	p := &model.Presentation{Title: "Charts"}
	for _, typ := range []string{"grouped_bar", "percent_bar", "lollipop", "dumbbell", "bubble", "heatmap", "treemap", "histogram", "box_plot"} {
		p.Slides = append(p.Slides, model.Slide{Type: model.Content, Title: typ, DataChart: &model.DataChart{
			Type: typ, Title: "T " + typ, Unit: "kr", Labels: []string{"A", "B", "C"},
			Series: []model.ChartSeries{{Name: "X", Values: []float64{1, 2.5, 3}}, {Name: "Y", Values: []float64{4, 0, 6}}, {Name: "Size", Values: []float64{1, 2, 3}}},
		}})
	}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	md := MarshalMarkdown(p)
	got, err := ParseMarkdown(string(md))
	if err != nil {
		t.Fatalf("%v\n%s", err, md)
	}
	if err := model.Normalize(got); err != nil {
		t.Fatal(err)
	}
	for i := range p.Slides {
		a, _ := json.Marshal(p.Slides[i].DataChart)
		b, _ := json.Marshal(got.Slides[i].DataChart)
		if string(a) != string(b) {
			t.Fatalf("%s differs:\n%s\n%s", p.Slides[i].Title, a, b)
		}
	}
}

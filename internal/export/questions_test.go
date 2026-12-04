package export

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/pdf"
	"github.com/rom/plenum/internal/store"
)

func ip(v int) *int { return &v }

func questionPres() *model.Presentation {
	p := &model.Presentation{ID: "p", Title: "New types", Settings: model.Settings{Language: "sv"}, Slides: []model.Slide{
		{ID: "yn", Type: model.YesNo, Title: "Coffee?"},
		{ID: "np", Type: model.NPS, Title: "Recommend?"},
		{ID: "fb", Type: model.FillBlanks, Title: "Complete", Cloze: "I like ___ and ___.", CloudLayout: "vertical"},
		{ID: "ca", Type: model.Categorize, Title: "Sort", Categories: []model.Option{{ID: "f", Label: "Fruit"}, {ID: "v", Label: "Veg"}},
			Options: []model.Option{{ID: "t", Label: "Tomato"}, {ID: "c", Label: "Carrot"}}},
		{ID: "ta", Type: model.Quiz, QuizKind: model.QuizTypeAnswer, Title: "Capital?", Accepted: []string{"Stockholm"}, Explanation: "Since 1523."},
		{ID: "or", Type: model.Quiz, QuizKind: model.QuizOrder, Title: "Order", Options: []model.Option{{ID: "a", Label: "One"}, {ID: "b", Label: "Two"}}},
		{ID: "nu", Type: model.Quiz, QuizKind: model.QuizNumber, Title: "Guess", MaxValue: 100, Step: 1, CorrectValue: fptr(40), Unit: "kg"},
		{ID: "ma", Type: model.Quiz, QuizKind: model.QuizMatch, Title: "Match", Options: []model.Option{{ID: "se", Label: "Sweden", Match: "Stockholm"}, {ID: "no", Label: "Norway", Match: "Oslo"}}},
		{ID: "cq", Type: model.Quiz, QuizKind: model.QuizCategorize, Title: "Animals", Categories: []model.Option{{ID: "m", Label: "Mammal"}, {ID: "b", Label: "Bird"}},
			Options: []model.Option{{ID: "cat", Label: "Cat", Match: "m"}, {ID: "owl", Label: "Owl", Match: "b"}}},
		{ID: "gr", Type: model.Quiz, QuizKind: model.QuizGraded, Title: "Explain"},
		{ID: "tf", Type: model.Quiz, QuizKind: model.QuizTrueFalse, Title: "True?", Correct: []string{model.TrueID}, Explanation: "Yes it is."},
		{ID: "pq", Type: model.Quiz, QuizKind: model.QuizPin, Title: "Where?", Image: "/media/abcdefgh", ImageAlt: "A map",
			Areas: []model.Area{{Shape: model.AreaCircle, X: 0.5, Y: 0.5, W: 0.2, H: 0.2}, {Shape: model.AreaRect, X: 0.2, Y: 0.2, W: 0.1, H: 0.1}}},
	}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func questionResults() map[string]*live.Results {
	return map[string]*live.Results{
		"yn": {Respondents: 2, Options: []live.OptionResult{{ID: "yes", Label: "Ja", Count: 2, Percent: 100}, {ID: "no", Label: "Nej"}}},
		"np": {Respondents: 4, NPS: &live.NPSResult{Count: 4, Score: 25, Promoters: 2, Passives: 1, Detractors: 1, Average: 7.3, Histogram: []int{0, 0, 0, 1, 0, 0, 0, 1, 0, 1, 1}}},
		"fb": {Respondents: 2, Blanks: []live.BlankResult{{Index: 0, Count: 2, Words: []live.WordCount{{Text: "coffee", Count: 2}}}, {Index: 1, Count: 0}}},
		"ca": {Respondents: 2, Sorted: []live.SortResult{{ID: "t", Label: "Tomato", Count: 2, Counts: []int{1, 1}}, {ID: "c", Label: "Carrot", Count: 1, Counts: []int{0, 1}}}},
		"ta": {Respondents: 3, Quiz: &live.QuizResult{Kind: model.QuizTypeAnswer, Correct: ip(2), Partial: ip(0), Answers: []live.AnswerGroup{{Text: "Stockholm", Count: 2, Correct: true}, {Text: "Oslo", Count: 1}}}},
		"or": {Respondents: 2, Quiz: &live.QuizResult{Kind: model.QuizOrder, Correct: ip(1), Partial: ip(1), Items: []live.ItemResult{{ID: "a", Label: "One", Right: 1, AvgPosition: 1.5}, {ID: "b", Label: "Two", Right: 1, AvgPosition: 1.5}}}},
		"nu": {Respondents: 1, Quiz: &live.QuizResult{Kind: model.QuizNumber, Correct: ip(1)}, Number: &live.NumberResult{Count: 1, Mean: 40, Median: 40, Min: 40, Max: 40, Correct: fptr(40)}},
		"ma": {Respondents: 1, Quiz: &live.QuizResult{Kind: model.QuizMatch, Correct: ip(1), Items: []live.ItemResult{{ID: "se", Label: "Sweden", Match: "Stockholm", Right: 1}}}},
		"cq": {Respondents: 1, Quiz: &live.QuizResult{Kind: model.QuizCategorize, Correct: ip(0), Partial: ip(1)}, Sorted: []live.SortResult{{ID: "cat", Label: "Cat", Count: 1, Counts: []int{1, 0}, Match: "m", Right: 1}}},
		"gr": {Respondents: 2, Quiz: &live.QuizResult{Kind: model.QuizGraded, Correct: ip(1), Partial: ip(1), Pending: 0, Answers: []live.AnswerGroup{{Text: "Light", Count: 1}}}},
		"tf": {Respondents: 1, Options: []live.OptionResult{{ID: "true", Label: "Sant", Count: 1, Percent: 100, Correct: true}, {ID: "false", Label: "Falskt"}}},
		"pq": {Respondents: 4, Quiz: &live.QuizResult{Kind: model.QuizPin, Correct: ip(3), Partial: ip(0), AreaHits: []int{2, 1},
			Pins: []live.PinMark{{X: 0.5, Y: 0.5, Hit: live.HitCorrect}, {X: 0.55, Y: 0.5, Hit: live.HitCorrect}, {X: 0.2, Y: 0.2, Hit: live.HitCorrect}, {X: 0.9, Y: 0.9, Hit: live.HitWrong}}}},
	}
}

func TestBuild_NewTypes(t *testing.T) {
	p := questionPres()
	res := &store.Results{Responses: []store.Response{
		{SlideID: "yn", ParticipantID: "x", Answer: model.Answer{Choices: []string{"yes"}}},
		{SlideID: "np", ParticipantID: "x", Answer: model.Answer{Number: fptr(9)}},
		{SlideID: "fb", ParticipantID: "x", Answer: model.Answer{Blanks: []string{"coffee", ""}}},
		{SlideID: "ca", ParticipantID: "x", Answer: model.Answer{Buckets: map[string]string{"t": "f"}}},
		{SlideID: "ma", ParticipantID: "x", Answer: model.Answer{Buckets: map[string]string{"se": "no"}}, Score: 0},
		{SlideID: "gr", ParticipantID: "x", Answer: model.Answer{Text: "=Light", Grade: &model.Grade{Status: model.GradePartial, Points: 300, Comment: "close"}}, Score: 300},
		{SlideID: "gr", ParticipantID: "y", Answer: model.Answer{Text: "Sun", Grade: &model.Grade{Status: model.GradeCorrect, Points: 1000, Auto: true}}, Score: 1000},
		{SlideID: "gr", ParticipantID: "z", Answer: model.Answer{Text: "?"}},
		{SlideID: "gr", ParticipantID: "old", Round: 7, Answer: model.Answer{Text: "old round"}},
		{SlideID: "pq", ParticipantID: "x", Answer: model.Answer{Pins: []model.Point{{X: 0.5, Y: 0.55}}}, Score: 900},
	}}
	sheets := Build(p, res, map[string]int{}, questionResults())
	var all strings.Builder
	var names []string
	for _, sh := range sheets {
		names = append(names, sh.Name)
		for _, r := range sh.Rows {
			all.WriteString(strings.Join(r, "|") + "\n")
		}
	}
	text := all.String()
	for _, want := range []string{
		"yes_no|Coffee?|Ja|2", "nps|Recommend?|NPS|4|25", "Promoters (9-10)|2||50", "Blank 1: coffee|2||100",
		"Tomato → Fruit|1||50", "quiz:type_answer|Capital?|Stockholm ✓|2", "Correct answer: Stockholm", "Explanation: Since 1523.",
		"Correct answer: 1. One; 2. Two", "Correct answer: 40 kg", "Correct answer: Sweden → Stockholm; Norway → Oslo",
		"Correct answer: Cat → Mammal; Owl → Bird", "Cat → Mammal ✓|1", "One|1|position 1.5", "Sweden → Stockholm|1",
		"Not graded yet|0", "Partly correct|1", "Explanation: Yes it is.",
		"|9|", "I like [coffee] and [___].", "Sweden → Oslo", "=Light [partial: close]", "Sun [correct, auto]",
		"partial|300|close", "correct (auto)|1000", "|?|pending|0|",
		"quiz:pin|Where?|Area 1: circle at x 50 %, y 50 % (20 × 20 %) ✓|2||50", "Area 2: rect at x 20 %, y 20 % (10 × 10 %) ✓|1||25",
		"Outside every area|1||25", "Correct answer: circle at x 50 %, y 50 % (20 × 20 %); rect at x 20 %, y 20 % (10 × 10 %)",
		"|x 50 %, y 55 %|900|",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(text, "old round") {
		t.Error("answers of an old round exported")
	}
	if !reflect.DeepEqual(names[len(names)-1], "Grading") {
		t.Errorf("sheets %v", names)
	}
	// Formula injection is neutralised in grading answers too.
	var csv bytes.Buffer
	if err := WriteCSV(&csv, sheets); err != nil || !strings.Contains(csv.String(), "'=Light") {
		t.Fatalf("csv: %v", err)
	}
	if gradingSheet(p, nil, nil) != nil || gradingSheet(&model.Presentation{}, &store.Results{}, nil) != nil {
		t.Fatal("empty grading sheet")
	}
}

func TestBuildReport_NewTypes(t *testing.T) {
	p := questionPres()
	in := ReportInput{Presentation: p, Results: questionResults(), Participants: 4, Now: time.Unix(1_700_000_000, 0)}
	rep := BuildReport(in)
	byTitle := map[string]ReportSlide{}
	for _, s := range rep.Slides {
		byTitle[s.Title] = s
	}
	if b := byTitle["Recommend?"].Blocks; len(b) != 2 || b[0].Kind != KindColumns || len(b[0].Bars) != 11 || b[1].Rows[0][1] != "25" {
		t.Fatalf("nps blocks %+v", b)
	}
	if b := byTitle["Complete"].Blocks; len(b) != 1 || b[0].Kind != KindWords || b[0].Layout != "vertical" || b[0].Seed != "fb/0" || b[0].Title != "Lucka 1" {
		t.Fatalf("blank blocks %+v", b)
	}
	if b := byTitle["Sort"].Blocks; b[0].Kind != KindTable || len(b[0].Head) != 3 {
		t.Fatalf("categorize blocks %+v", b)
	}
	ta := byTitle["Capital?"].Blocks
	if ta[0].Kind != KindBars || !ta[0].Bars[0].Highlight || ta[len(ta)-1].Items[0] != "Since 1523." {
		t.Fatalf("type answer blocks %+v", ta)
	}
	if b := byTitle["Guess"].Blocks; len(b) < 2 || b[0].Kind != KindColumns {
		t.Fatalf("number quiz blocks %+v", b)
	}
	if b := byTitle["Explain"].Blocks; b[len(b)-1].Rows[len(b[len(b)-1].Rows)-1][0] != "Ej rättade" {
		t.Fatalf("graded blocks %+v", b)
	}
	if b := byTitle["Order"].Blocks; !strings.HasPrefix(b[0].Bars[0].Label, "1. One") {
		t.Fatalf("order blocks %+v", b)
	}
	if b := byTitle["True?"].Blocks; b[len(b)-1].Kind != KindList {
		t.Fatalf("choice quiz explanation %+v", b)
	}
	pq := byTitle["Where?"].Blocks
	if len(pq) != 3 || pq[0].Kind != KindPlot || len(pq[0].Points) != 4 || pq[0].Points[3].Y > 0.11 || pq[1].Kind != KindTable ||
		pq[1].Head[1] != "Nålar" || pq[1].Rows[0][0] != "Rätt område 1 ✓" || pq[1].Rows[0][1] != "2 (50 %)" || pq[1].Rows[2][0] != "Utanför alla områden" || pq[2].Kind != KindStats {
		t.Fatalf("pin quiz blocks %+v", pq)
	}
	var buf bytes.Buffer
	if err := WritePDF(&buf, rep); err != nil {
		t.Fatal(err)
	}
	checkPDF(t, buf.Bytes())
	buf.Reset()
	if err := WritePPTX(&buf, rep); err != nil {
		t.Fatal(err)
	}
	readPPTX(t, buf.Bytes())
	buf.Reset()
	if err := WriteMarkdown(&buf, rep); err != nil || !strings.Contains(buf.String(), "coffee") || !strings.Contains(buf.String(), "Rätt område 2") {
		t.Fatal(err)
	}
	for name, write := range map[string]func(*bytes.Buffer) error{
		"docx": func(b *bytes.Buffer) error { return WriteDOCX(b, rep) },
		"rtf":  func(b *bytes.Buffer) error { return WriteRTF(b, rep) },
	} {
		buf.Reset()
		if err := write(&buf); err != nil || buf.Len() == 0 {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if l := questionLabels["xx"]; l.NPS != "" {
		t.Fatal("unknown language")
	}
	if b := explanationBlock(&model.Slide{Type: model.Quiz, Explanation: "x"}, "xx"); b[0].Title != "Explanation" {
		t.Fatal("fallback language")
	}
	if percentOf(1, 0) != 0 {
		t.Fatal("percent of nothing")
	}
}

func cloudWords(n int) []live.WordCount {
	out := make([]live.WordCount, n)
	for i := range out {
		out[i] = live.WordCount{Text: fmt.Sprintf("word%d", i), Count: (n - i) * 2}
	}
	return out
}

func measureBold(t string, s float64) float64 { return pdf.TextWidth(pdf.Bold, s, t) }

func TestLayoutCloud(t *testing.T) {
	for _, layout := range []string{model.CloudHorizontal, "", model.CloudVertical} {
		placed, dropped := layoutCloud(cloudWords(40), 700, 220, layout, "slide1", measureBold)
		if len(placed)+len(dropped) != 40 {
			t.Fatalf("%q: %d placed + %d dropped", layout, len(placed), len(dropped))
		}
		if len(placed) < 30 {
			t.Errorf("%q: only %d placed", layout, len(placed))
		}
		vertical := 0
		for i, a := range placed {
			if a.Vertical {
				vertical++
				if a.H < a.W {
					t.Errorf("vertical word %q has a horizontal box", a.Text)
				}
			}
			if a.X-a.W/2 < 0 || a.Y-a.H/2 < 0 || a.X+a.W/2 > 700 || a.Y+a.H/2 > 220 {
				t.Errorf("%q outside the area: %+v", a.Text, a)
			}
			for _, b := range placed[i+1:] {
				if a.X-a.W/2 < b.X+b.W/2 && a.X+a.W/2 > b.X-b.W/2 && a.Y-a.H/2 < b.Y+b.H/2 && a.Y+a.H/2 > b.Y-b.H/2 {
					t.Errorf("%q overlaps %q", a.Text, b.Text)
				}
			}
		}
		switch layout {
		case model.CloudHorizontal:
			if vertical != 0 {
				t.Errorf("horizontal layout has %d vertical words", vertical)
			}
		case "":
			if vertical == 0 || vertical > len(placed)/2 {
				t.Errorf("mixed layout has %d of %d vertical", vertical, len(placed))
			}
		case model.CloudVertical:
			if vertical <= len(placed)/3 {
				t.Errorf("vertical layout has %d of %d vertical", vertical, len(placed))
			}
		}
		if len(placed) > 0 && placed[0].Vertical {
			t.Error("the top word must stay horizontal")
		}
	}
	a, _ := layoutCloud(cloudWords(25), 600, 200, "", "s", measureBold)
	b, _ := layoutCloud(cloudWords(25), 600, 200, "", "s", measureBold)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("layout is not deterministic")
	}
	c, _ := layoutCloud(cloudWords(25), 600, 200, "", "other seed", measureBold)
	if reflect.DeepEqual(a, c) {
		t.Fatal("the seed does not change the orientation")
	}
	if p, d := layoutCloud(nil, 600, 200, "", "s", measureBold); p != nil || d != nil {
		t.Fatal("empty input")
	}
	if p, d := layoutCloud(cloudWords(3), 5, 200, "", "s", measureBold); p != nil || len(d) != 3 {
		t.Fatal("tiny area drops everything")
	}
	_, d := layoutCloud([]live.WordCount{{Text: strings.Repeat("W", 300), Count: 5}, {Text: "a", Count: 1}}, 200, 60, "", "s", measureBold)
	if len(d) == 0 {
		t.Fatal("a word that cannot fit is reported as dropped")
	}
	same := []live.WordCount{{Text: "a", Count: 1}, {Text: "b", Count: 1}}
	if p, _ := layoutCloud(same, 400, 200, "", "s", measureBold); len(p) != 2 || p[0].Size != p[1].Size {
		t.Fatal("equal counts get equal sizes")
	}
	// Orientation matches the web app's hash (FNV-1a over UTF-16 units).
	if fnv1a("") != 0x811c9dc5 || fnv1a("a") != 0xe40c292c || fnv1a("🎉") == fnv1a("x") {
		t.Fatal("hash differs from the web app")
	}
}

// TestIsVerticalMatchesWeb uses the same expectations as the web test
// "picks vertical words like the Go exports" (web/tests/wordcloud.test.ts).
func TestIsVerticalMatchesWeb(t *testing.T) {
	words := []string{"kaffe", "te", "öl", "vatten", "juice", "mjölk", "läsk", "saft", "🎉", "Ärlig"}
	pick := func(layout string) string {
		var out []string
		for _, w := range words {
			if isVertical(w, "s1", layout, false) {
				out = append(out, w)
			}
		}
		return strings.Join(out, ",")
	}
	for layout, want := range map[string]string{"": "juice,🎉", model.CloudVertical: "te,juice,saft,🎉,Ärlig", model.CloudHorizontal: ""} {
		if got := pick(layout); got != want {
			t.Errorf("%q: got %s, want %s", layout, got, want)
		}
	}
	if isVertical("juice", "s1", model.CloudVertical, true) {
		t.Error("the top word stays horizontal")
	}
}

func TestReport_VerticalWordsInPDFAndPPTX(t *testing.T) {
	rep := &Report{Title: "Cloud", Lang: "en", L: reportLabels["en"], Colors: colorsFor(model.Settings{Theme: "light"}),
		Slides: []ReportSlide{{Number: 1, Title: "Words", Blocks: []Block{{Kind: KindWords, Words: cloudWords(30), Layout: model.CloudVertical, Seed: "x", More: 2}}}}}
	var buf bytes.Buffer
	if err := WritePDF(&buf, rep); err != nil {
		t.Fatal(err)
	}
	checkPDF(t, buf.Bytes())
	buf.Reset()
	if err := WritePPTX(&buf, rep); err != nil {
		t.Fatal(err)
	}
	files := readPPTX(t, buf.Bytes())
	found := false
	for name, body := range files {
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.Contains(body, `rot="-5400000"`) {
			found = true
		}
	}
	if !found {
		t.Fatal("no rotated text in the PowerPoint report")
	}
}

func TestPDFTextUp(t *testing.T) {
	d := pdf.New(200, 100)
	pg := d.AddPage()
	pg.TextUp(50, 90, pdf.Bold, 12, pdf.Hex("#000000"), "Up")
	pg.TextUp(50, 90, pdf.Bold, 12, pdf.Hex("#000000"), "")
	var buf bytes.Buffer
	if _, err := d.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
}

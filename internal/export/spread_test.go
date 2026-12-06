package export

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/spread"
)

func spreadFixture(t *testing.T) (ReportInput, *model.Presentation) {
	t.Helper()
	o := func(id, l string) model.Option { return model.Option{ID: id, Label: l} }
	p := &model.Presentation{ID: "pres", Title: "Spread", Settings: model.Settings{Language: "en"}, Slides: []model.Slide{
		{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{o("a", "Alpha"), o("b", "Beta")}},
		{ID: "sc", Type: model.Scale, Title: "Rate", ScaleMin: 1, ScaleMax: 5, Options: []model.Option{o("s1", "Coffee"), o("s2", "Tea")}},
		{ID: "mx", Type: model.Matrix, Title: "Plane", XLabel: "Effort", Options: []model.Option{o("i1", "Idea")}},
		{ID: "rk", Type: model.Ranking, Title: "Rank", Options: []model.Option{o("x", "X"), o("y", "Y")}},
		{ID: "small", Type: model.Number, Title: "Few"},
		{ID: "none", Type: model.Number, Title: "Nobody"},
		{ID: "ot", Type: model.OpenText, Title: "Text"},
	}}
	var mc, sc, mx, rk []model.Answer
	for i := 0; i < 6; i++ {
		mc = append(mc, model.Answer{Choices: []string{[]string{"a", "b"}[i%2]}})
		scores := map[string]int{"s1": 1 + i%5}
		if i == 0 {
			scores["s2"] = 3
		}
		sc = append(sc, model.Answer{Scores: scores})
		mx = append(mx, model.Answer{Positions: map[string]model.Point{"i1": {X: float64(i), Y: 10 - float64(i)}}})
		rk = append(rk, model.Answer{Order: []string{"x", "y"}})
	}
	one := 4.0
	res := map[string]*live.Results{
		"mc":    {Respondents: 6, Options: []live.OptionResult{{Label: "Alpha", Count: 3, Percent: 50}, {Label: "Beta", Count: 3, Percent: 50}}, Spread: spread.Compute(&p.Slides[0], mc, 3)},
		"sc":    {Respondents: 6, Statements: []live.StatementResult{{Label: "Coffee", Count: 6, Average: 2.7}, {Label: "Tea", Count: 1, Average: 3}}, Spread: spread.Compute(&p.Slides[1], sc, 3)},
		"mx":    {Respondents: 6, Matrix: []live.MatrixResult{{Label: "Idea", X: 2.5, Y: 7.5, Count: 6}}, Spread: spread.Compute(&p.Slides[2], mx, 3)},
		"rk":    {Respondents: 6, Ranking: []live.RankResult{{Label: "X", Score: 2}, {Label: "Y", Score: 1}}, Spread: spread.Compute(&p.Slides[3], rk, 3)},
		"small": {Respondents: 1, Number: &live.NumberResult{Count: 1, Mean: 4, Median: 4, Min: 4, Max: 4}, Spread: spread.Compute(&p.Slides[4], []model.Answer{{Number: &one}}, 3)},
		"none":  {Respondents: 0, Spread: spread.Compute(&p.Slides[5], nil, 3)},
		"ot":    {Respondents: 1, Entries: []live.EntryView{{Body: "hi", Status: "visible"}}},
	}
	return ReportInput{Presentation: p, Results: res, Participants: 6, Now: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), Spread: true}, p
}

func blocksOf(rep *Report, n int) []Block {
	for _, s := range rep.Slides {
		if s.Number == n {
			return s.Blocks
		}
	}
	return nil
}

func TestBuildReport_Spread(t *testing.T) {
	in, p := spreadFixture(t)
	rep := BuildReport(in)
	sp := spreadText["en"]
	mc := blocksOf(rep, 1)
	var boxes, table *Block
	for i := range mc {
		switch {
		case mc[i].Kind == KindBoxes:
			boxes = &mc[i]
		case mc[i].Kind == KindTable && len(mc[i].Head) == 4:
			table = &mc[i]
		}
	}
	if boxes == nil || table == nil || len(boxes.Boxes) != 2 || !boxes.Boxes[0].Interval || boxes.Hi != 100 || table.Rows[0][3] == "" {
		t.Fatalf("choice spread blocks: %+v", mc)
	}
	if last := mc[len(mc)-1]; last.Kind != KindStats || last.Rows[0][0] != sp.Agreement {
		t.Fatalf("agreement: %+v", last)
	}
	sc := blocksOf(rep, 2)
	var st *Block
	for i := range sc {
		if sc[i].Kind == KindTable && len(sc[i].Head) == 9 {
			st = &sc[i]
		}
	}
	if st == nil || st.Rows[0][1] != "6" || st.Rows[0][4] != "2.5" || !strings.Contains(st.Rows[1][2], "Fewer than 3") {
		t.Fatalf("scale table %+v", st)
	}
	if sc[len(sc)-1].Head[1] != sp.Consensus {
		t.Fatalf("consensus table missing: %+v", sc[len(sc)-1])
	}
	mx := blocksOf(rep, 3)
	found := false
	for _, b := range mx {
		if b.Kind == KindBoxes && len(b.Boxes) == 2 && b.Boxes[0].Label == "Idea (Effort)" && b.Boxes[1].Label == "Idea (Y)" {
			found = true
		}
	}
	if !found {
		t.Fatalf("matrix boxes %+v", mx)
	}
	if rk := blocksOf(rep, 4); rk[len(rk)-1].Head[0] != sp.Position {
		t.Fatalf("ranking head %+v", rk[len(rk)-1])
	}
	small := blocksOf(rep, 5)
	if l := small[len(small)-1]; l.Kind != KindList || !strings.Contains(l.Items[0], "Fewer than 3") {
		t.Fatalf("suppressed question: %+v", l)
	}
	for _, b := range blocksOf(rep, 7) {
		if b.Title == sp.Spread {
			t.Fatal("open text has no spread")
		}
	}
	// Without the option nothing changes.
	in.Spread = false
	for _, s := range BuildReport(in).Slides {
		for _, b := range s.Blocks {
			if b.Kind == KindBoxes {
				t.Fatal("spread without the option")
			}
		}
	}
	_ = p
}

func TestSpread_AllFormats(t *testing.T) {
	in, _ := spreadFixture(t)
	for _, lang := range []string{"sv", "nb", "da", "fi", "xx"} {
		in.Presentation.Settings.Language = lang
		rep := BuildReport(in)
		for _, f := range DocumentFormats {
			out, err := RenderDocument(rep, f)
			if err != nil || len(out.Data) < 100 {
				t.Fatalf("%s %s: %v", lang, f, err)
			}
		}
	}
	in.Presentation.Settings.Language = "en"
	out, err := RenderDocument(BuildReport(in), "md")
	if err != nil {
		t.Fatal(err)
	}
	md := string(out.Data)
	for _, want := range []string{"Spread of the answers", "| Item | n | Min | Q1 | Median | Q3 | Max | Mean | SD |", "95 % CI", "Agreement (0–1)", "Consensus (0–1)"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown lacks %q:\n%s", want, md)
		}
	}
	docx, err := RenderDocument(BuildReport(in), "docx")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(unzip(t, docx.Data)["word/document.xml"])
	if !strings.Contains(doc, "Median") || !strings.Contains(doc, "95 % CI") {
		t.Fatal("docx lacks the spread table")
	}
}

func TestBoxesLayout(t *testing.T) {
	rep := &Report{L: reportLabels["en"], Colors: colorsFor(model.Settings{})}
	b := Block{Kind: KindBoxes, Lo: 3, Hi: 3, Boxes: []Box{{Label: "Same", Min: 3, Q1: 3, Median: 3, Q3: 3, Max: 3, Display: "3"}, {Label: "Hidden", Hidden: true}}, More: 2}
	data, _, h, err := blockPNG(rep, &b, 400)
	if err != nil || len(data) == 0 || h < barRow*2 {
		t.Fatalf("png %v %v", h, err)
	}
	var cv recCanvas
	lo := &layout{c: &cv, rep: rep, W: 400, H: 300}
	lo.boxes(&Block{Kind: KindBoxes}, 0, 0, 400, 300) // nothing to draw
	lo.boxes(&b, 0, 0, 400, 10)                       // too small
	if cv.n != 0 {
		t.Fatal("drew in a too small box")
	}
	lo.boxes(&b, 0, 0, 400, 300)
	if cv.n == 0 {
		t.Fatal("nothing drawn")
	}
}

type recCanvas struct{ n int }

func (c *recCanvas) newPage(string)                       {}
func (c *recCanvas) rect(_, _, _, _ float64, _ string)    { c.n++ }
func (c *recCanvas) line(_, _, _, _, _ float64, _ string) { c.n++ }
func (c *recCanvas) circle(_, _, _ float64, _ string)     { c.n++ }
func (c *recCanvas) textLines(_, _, _, _ float64, _ bool, _ string, _ []string, _ float64, _ align) {
	c.n++
}
func (c *recCanvas) textUp(_, _, _, _, _ float64, _, _ string)       { c.n++ }
func (c *recCanvas) image(*Logo, float64, float64, float64, float64) {}

func TestSpreadSheet(t *testing.T) {
	in, p := spreadFixture(t)
	sh := SpreadSheet(p, in.Results)
	if sh.Name != "Spread" || len(sh.Rows[0]) != 21 || sh.Rows[0][20] != "Answers per value" {
		t.Fatalf("head %v", sh.Rows[0])
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, []Sheet{sh}); err != nil {
		t.Fatal(err)
	}
	csv := buf.String()
	for _, want := range []string{"Alpha", "Coffee", "suppressed: fewer than 3 answers", "Idea,x", "Idea,y"} {
		if !strings.Contains(csv, want) {
			t.Fatalf("csv lacks %q:\n%s", want, csv)
		}
	}
	if strings.Contains(csv, "Nobody") || strings.Contains(csv, "Text") {
		t.Fatal("questions without answers or spread listed")
	}
	for _, r := range sh.Rows[1:] {
		if len(r) != 21 {
			t.Fatalf("row width %d: %v", len(r), r)
		}
	}
	buf.Reset()
	if err := WriteXLSX(&buf, []Sheet{sh}); err != nil || buf.Len() == 0 {
		t.Fatal("xlsx", err)
	}
}

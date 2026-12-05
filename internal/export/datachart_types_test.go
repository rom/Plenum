package export

import (
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

func newTypeCharts() []*model.DataChart {
	three := []model.ChartSeries{{Name: "X", Values: []float64{1, 2, 3, 4}}, {Name: "Y", Values: []float64{2, 4, 6, 8}}, {Name: "Size", Values: []float64{1, 1, 2, 3}}}
	var out []*model.DataChart
	for _, typ := range []string{"grouped_bar", "percent_bar", "lollipop", "dumbbell", "bubble", "heatmap", "treemap", "histogram", "box_plot"} {
		out = append(out, &model.DataChart{Type: typ, Title: "Chart " + typ, Unit: "kr", Labels: []string{"A", "B", "C", "D"}, Series: append([]model.ChartSeries(nil), three...)})
	}
	return out
}

func TestDataChartBlocks_NewTypes(t *testing.T) {
	for _, c := range newTypeCharts() {
		bs := dataChartBlocks(c, "en")
		if len(bs) == 0 {
			t.Fatalf("%s: no blocks", c.Type)
		}
		switch c.Type {
		case "lollipop", "treemap":
			if bs[0].Kind != KindBars || len(bs[0].Bars) != 4 || bs[0].Bars[3].Display != "4 kr" {
				t.Fatalf("%s: %+v", c.Type, bs[0])
			}
		case "histogram":
			if bs[0].Kind != KindColumns || len(bs[0].Bars) != 4 || bs[0].Bars[0].Display != "1" || bs[0].Max != 1 || bs[0].Head[0] != "X" {
				t.Fatalf("histogram: %+v", bs[0])
			}
		case "box_plot":
			if bs[0].Kind != KindBoxes || len(bs[0].Boxes) != 3 || bs[0].Lo != 1 || bs[0].Hi != 8 || bs[0].Boxes[1].Median != 5 || bs[0].Boxes[1].Display != "5 kr" {
				t.Fatalf("box plot: %+v", bs[0])
			}
			if bs[1].Kind != KindTable || len(bs[1].Rows) != 3 || bs[1].Rows[0][1] != "4" || bs[1].Head[4] != "Median" {
				t.Fatalf("box plot table: %+v", bs[1])
			}
		default:
			if bs[0].Kind != KindTable || len(bs[0].Rows) != 4 || len(bs[0].Head) != 4 {
				t.Fatalf("%s: %+v", c.Type, bs[0])
			}
		}
	}
	// Box plot range follows y_min/y_max; whole-number histograms get a bin per value.
	lo, hi := -10.0, 10.0
	bp := dataChartBlocks(&model.DataChart{Type: "box_plot", Labels: []string{"a"}, Series: []model.ChartSeries{{Name: "A", Values: []float64{1}}}, YMin: &lo, YMax: &hi}, "sv")
	if bp[0].Lo != -10 || bp[0].Hi != 10 || bp[1].Head[4] != "Median" || bp[1].Rows[0][8] != "–" {
		t.Fatalf("%+v", bp)
	}
	h := dataChartBlocks(&model.DataChart{Type: "histogram", Labels: []string{"a", "b", "c"}, Series: []model.ChartSeries{{Name: "v", Values: []float64{0.5, 9.5, 100}}}}, "en")
	if len(h[0].Bars) != 10 || h[0].Bars[0].Label != "0.5–10.45" || h[0].Bars[9].Display != "1" {
		t.Fatalf("%+v", h[0].Bars)
	}
}

func TestDataChartNewTypes_AllFormats(t *testing.T) {
	p := &model.Presentation{Title: "Charts", Settings: model.Settings{Language: "fi"}}
	for _, c := range newTypeCharts() {
		p.Slides = append(p.Slides, model.Slide{Type: model.Content, Title: c.Type, DataChart: c})
	}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	rep := BuildReport(ReportInput{Presentation: p, Now: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)})
	if len(rep.Slides) != 9 {
		t.Fatalf("slides %d", len(rep.Slides))
	}
	for _, f := range DocumentFormats {
		out, err := RenderDocument(rep, f)
		if err != nil || len(out.Data) < 100 {
			t.Fatalf("%s: %v", f, err)
		}
	}
	content := ContentReport(TableMeta{Title: "Deck", Settings: p.Settings}, []*model.Presentation{p}, false)
	out, err := RenderDocument(content, "pdf")
	if err != nil || len(out.Data) < 100 {
		t.Fatal(err)
	}
	md, _ := RenderDocument(rep, "md")
	if !strings.Contains(string(md.Data), "Mediaani") {
		t.Fatal("box plot table missing in Markdown")
	}
	sheets := chartSheets(p)
	if len(sheets) != 9 || sheets[4].Rows[1][3] != "bubble" || len(sheets[4].Rows[3]) != 4 {
		t.Fatalf("chart sheets: %+v", sheets[4])
	}
}

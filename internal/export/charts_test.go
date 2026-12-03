package export

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func chartPres() *model.Presentation {
	ymax := 100.0
	p := &model.Presentation{ID: "p1", Title: "Charts", Slides: []model.Slide{
		{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{{ID: "a", Label: "A"}}},
		{ID: "c1", Type: model.Content, Title: "Sales åäö", DataChart: &model.DataChart{Type: "grouped_column", Title: "=HYPERLINK(\"http://x\")", Unit: "€",
			Labels: []string{"Q1", "@SUM(A1)", "Q3"}, YMax: &ymax,
			Series: []model.ChartSeries{{Name: "2025", Values: []float64{1.5, -2, 1e15}}, {Name: "+cmd", Values: []float64{0, 3, -1e15}}}}},
		{ID: "c2", Type: model.Content, Title: "No chart"},
		{ID: "c3", Type: model.Content, Title: "Gauge", DataChart: &model.DataChart{Type: "gauge", Labels: []string{"KPI"}, Series: []model.ChartSeries{{Name: "Now", Values: []float64{72}}}}},
	}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestChartSheets_LogicOnePerChartSlide(t *testing.T) {
	sheets := chartSheets(chartPres())
	if len(sheets) != 2 || sheets[0].Name != "Chart 2" || sheets[1].Name != "Chart 4" {
		t.Fatalf("sheets = %+v", sheets)
	}
	rows := sheets[0].Rows
	if strings.Join(rows[1], "|") != "2|Sales åäö|=HYPERLINK(\"http://x\")|grouped_column|€" {
		t.Fatalf("meta row = %q", rows[1])
	}
	if strings.Join(rows[3], "|") != "Label|2025|+cmd" {
		t.Fatalf("header = %q", rows[3])
	}
	want := [][]string{{"Q1", "1.5", "0"}, {"@SUM(A1)", "-2", "3"}, {"Q3", "1000000000000000", "-1000000000000000"}}
	for i, w := range want {
		if strings.Join(rows[4+i], "|") != strings.Join(w, "|") {
			t.Fatalf("row %d = %q want %q", i, rows[4+i], w)
		}
	}
	if len(chartSheets(&model.Presentation{})) != 0 {
		t.Fatal("empty presentation produced chart sheets")
	}
}

func TestChartSheets_EdgeShortSeries(t *testing.T) {
	// Normalised charts always have one value per label; a hand-built one
	// with fewer values must not panic and leaves the cell empty.
	p := &model.Presentation{Slides: []model.Slide{{Type: model.Content, Title: "T",
		DataChart: &model.DataChart{Type: "bar", Labels: []string{"a", "b"}, Series: []model.ChartSeries{{Name: "s", Values: []float64{1}}}}}}}
	rows := chartSheets(p)[0].Rows
	if rows[5][1] != "" {
		t.Fatalf("missing value = %q", rows[5][1])
	}
}

func TestBuild_SecurityChartsInCSVAndXLSX(t *testing.T) {
	p := chartPres()
	sheets := Build(p, &store.Results{}, map[string]int{}, nil)
	var names []string
	for _, s := range sheets {
		names = append(names, s.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "Chart 2,Chart 4") {
		t.Fatalf("sheet names = %v", names)
	}

	var buf bytes.Buffer
	if err := WriteCSV(&buf, sheets); err != nil {
		t.Fatal(err)
	}
	r := csv.NewReader(bytes.NewReader(buf.Bytes()[3:]))
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, rec := range recs {
		all += strings.Join(rec, "|") + "\n"
	}
	for _, want := range []string{"# Chart 2", "'=HYPERLINK", "'@SUM(A1)|-2|3", "Label|2025|'+cmd", "Q3|1000000000000000|-1000000000000000"} {
		if !strings.Contains(all, want) {
			t.Fatalf("CSV lacks %q:\n%s", want, all)
		}
	}

	buf.Reset()
	if err := WriteXLSX(&buf, sheets); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		for _, f := range z.File {
			if f.Name == name {
				rc, _ := f.Open()
				b, _ := io.ReadAll(rc)
				rc.Close()
				return string(b)
			}
		}
		t.Fatalf("missing %s", name)
		return ""
	}
	wb := read("xl/workbook.xml")
	if !strings.Contains(wb, `name="Chart 2"`) || !strings.Contains(wb, `name="Chart 4"`) {
		t.Fatalf("workbook = %s", wb)
	}
	idx := len(sheets) - 1 // Chart 2 is the second-last sheet
	sheet := read("xl/worksheets/sheet" + strconv.Itoa(idx) + ".xml")
	for _, want := range []string{"&#39;=HYPERLINK", "&#39;@SUM(A1)", "<v>1.5</v>", "<v>-2</v>", "&#39;+cmd", "Sales åäö"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("chart sheet lacks %q: %s", want, sheet)
		}
	}
}

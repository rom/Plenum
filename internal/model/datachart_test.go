package model

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

func fp(v float64) *float64 { return &v }

func sampleChart(typ string) *DataChart {
	return &DataChart{
		Type:   typ,
		Labels: []string{"Q1", "Q2", "Q3"},
		Series: []ChartSeries{{Name: "Sales", Values: []float64{10, 20, 30}}, {Name: "Costs", Values: []float64{5, 8, 9}}},
	}
}

func chartSlide(c *DataChart) *Presentation {
	return &Presentation{Title: "Deck", Slides: []Slide{{Type: Content, Title: "Numbers", DataChart: c}}}
}

func TestDataChart_AllTypesValid(t *testing.T) {
	if len(DataChartTypes) < 12 {
		t.Fatalf("only %d chart types", len(DataChartTypes))
	}
	for _, typ := range DataChartTypes {
		c := sampleChart(typ)
		if typ == "bubble" { // needs a size series
			c.Series = append(c.Series, ChartSeries{Name: "Size", Values: []float64{1, 2, 3}})
		}
		p := chartSlide(c)
		if err := Normalize(p); err != nil {
			t.Errorf("%s: %v", typ, err)
		}
	}
}

func TestDataChart_Normalises(t *testing.T) {
	c := &DataChart{
		Type:   "column",
		Title:  "  Revenue\u200b \n per quarter ",
		Unit:   " kr ",
		Labels: []string{" Q1\t", "<b>Q2</b>", "Kvartal åäö \U0001F600"},
		Series: []ChartSeries{{Name: " 2026 ", Values: []float64{math.Copysign(0, -1), -1.5, 1e15}}},
	}
	if err := Normalize(chartSlide(c)); err != nil {
		t.Fatal(err)
	}
	if c.Title != "Revenue per quarter" || c.Unit != "kr" || c.Series[0].Name != "2026" {
		t.Fatalf("not cleaned: %q %q %q", c.Title, c.Unit, c.Series[0].Name)
	}
	if c.Labels[0] != "Q1" || c.Labels[1] != "<b>Q2</b>" || c.Labels[2] != "Kvartal åäö 😀" {
		t.Fatalf("labels: %q", c.Labels)
	}
	if math.Signbit(c.Series[0].Values[0]) {
		t.Fatal("negative zero kept")
	}
	long := strings.Repeat("é", 500)
	c2 := sampleChart("bar")
	c2.Labels[0], c2.Series[0].Name, c2.Title, c2.Unit = long, long, long, long
	if err := NormalizeDataChart(c2, "c"); err != nil {
		t.Fatal(err)
	}
	if utf8.RuneCountInString(c2.Labels[0]) != MaxChartLabelRunes || utf8.RuneCountInString(c2.Series[0].Name) != MaxChartLabelRunes ||
		utf8.RuneCountInString(c2.Title) != MaxChartTitleRunes || utf8.RuneCountInString(c2.Unit) != MaxChartUnitRunes {
		t.Fatal("rune limits not applied")
	}
}

func TestDataChart_DroppedOnOtherTypes(t *testing.T) {
	p := &Presentation{Title: "D", Slides: []Slide{{Type: MultipleChoice, Title: "Q", Options: opts("A"), DataChart: &DataChart{Type: "nope"}}}}
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	if p.Slides[0].DataChart != nil {
		t.Fatal("chart kept on a question slide")
	}
}

func TestDataChart_Boundaries(t *testing.T) {
	mk := func(labels, series int) *DataChart {
		c := &DataChart{Type: "line"}
		for i := 0; i < labels; i++ {
			c.Labels = append(c.Labels, "L")
		}
		for i := 0; i < series; i++ {
			c.Series = append(c.Series, ChartSeries{Name: "S", Values: make([]float64, labels)})
		}
		return c
	}
	for _, tc := range []struct {
		labels, series int
		ok             bool
	}{{1, 1, true}, {MaxChartLabels, MaxChartSeries, true}, {0, 1, false}, {MaxChartLabels + 1, 1, false}, {1, 0, false}, {1, MaxChartSeries + 1, false}} {
		err := NormalizeDataChart(mk(tc.labels, tc.series), "c")
		if (err == nil) != tc.ok {
			t.Errorf("labels=%d series=%d: err=%v", tc.labels, tc.series, err)
		}
	}
	c := sampleChart("bar")
	c.Series[0].Values = []float64{MaxChartValue, -MaxChartValue, 0}
	if err := NormalizeDataChart(c, "c"); err != nil {
		t.Fatal(err)
	}
	c.Series[0].Values[0] = math.Nextafter(MaxChartValue, math.Inf(1))
	if err := NormalizeDataChart(c, "c"); err == nil {
		t.Fatal("value above the limit accepted")
	}
}

func TestDataChart_Invalid(t *testing.T) {
	cases := map[string]func(c *DataChart){
		"unknown type":    func(c *DataChart) { c.Type = "pyramid" },
		"empty type":      func(c *DataChart) { c.Type = "" },
		"type case":       func(c *DataChart) { c.Type = "Bar" },
		"empty label":     func(c *DataChart) { c.Labels[1] = " \u200b " },
		"empty name":      func(c *DataChart) { c.Series[1].Name = "" },
		"short values":    func(c *DataChart) { c.Series[0].Values = c.Series[0].Values[:2] },
		"long values":     func(c *DataChart) { c.Series[1].Values = append(c.Series[1].Values, 1) },
		"nil values":      func(c *DataChart) { c.Series[0].Values = nil },
		"NaN":             func(c *DataChart) { c.Series[0].Values[1] = math.NaN() },
		"+Inf":            func(c *DataChart) { c.Series[1].Values[2] = math.Inf(1) },
		"-Inf":            func(c *DataChart) { c.Series[1].Values[0] = math.Inf(-1) },
		"huge":            func(c *DataChart) { c.Series[0].Values[0] = 1e300 },
		"huge negative":   func(c *DataChart) { c.Series[0].Values[0] = -math.MaxFloat64 },
		"y_min NaN":       func(c *DataChart) { c.YMin = fp(math.NaN()) },
		"y_max Inf":       func(c *DataChart) { c.YMax = fp(math.Inf(1)) },
		"y_min >= y_max":  func(c *DataChart) { c.YMin, c.YMax = fp(10), fp(10) },
		"pie negative":    func(c *DataChart) { c.Type = "pie"; c.Series[0].Values[1] = -1 },
		"donut all zero":  func(c *DataChart) { c.Type = "donut"; c.Series[0].Values = []float64{0, 0, 0} },
		"funnel negative": func(c *DataChart) { c.Type = "funnel"; c.Series[0].Values[0] = -5 },
		"radar two labels": func(c *DataChart) {
			c.Type = "radar"
			c.Labels = c.Labels[:2]
			c.Series = c.Series[:1]
			c.Series[0].Values = c.Series[0].Values[:2]
		},
		"scatter one serie": func(c *DataChart) { c.Type = "scatter"; c.Series = c.Series[:1] },
	}
	for name, mutate := range cases {
		c := sampleChart("column")
		mutate(c)
		err := Normalize(chartSlide(c))
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if !IsValidation(err) || !strings.HasPrefix(err.(*ValidationError).Field, "slides[0].data_chart") {
			t.Errorf("%s: unexpected error %v", name, err)
		}
	}
}

func TestDataChart_SecondSeriesNegativeOKForPie(t *testing.T) {
	c := sampleChart("pie")
	c.Series[1].Values[0] = -3 // not drawn by pie charts
	if err := NormalizeDataChart(c, "c"); err != nil {
		t.Fatal(err)
	}
}

func TestDataChart_YAMLRoundTrip(t *testing.T) {
	c := sampleChart("stacked_area")
	c.Title, c.Unit, c.YMin, c.YMax, c.HideLegend = "Visitors: \"peak\" – åäö", "%", fp(-2.5), fp(100), true
	c.Labels[0] = "- not a list: #comment"
	p := chartSlide(c)
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	b, err := yaml.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back Presentation
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&back); err != nil {
		t.Fatal(err)
	}
	if err := Normalize(&back); err != nil {
		t.Fatal(err)
	}
	j1, _ := json.Marshal(p)
	j2, _ := json.Marshal(&back)
	if string(j1) != string(j2) {
		t.Fatalf("round trip differs:\n%s\n%s", j1, j2)
	}
	// Defaults are omitted from the document.
	plain := sampleChart("bar")
	b, _ = yaml.Marshal(plain)
	for _, k := range []string{"y_min", "y_max", "hide_values", "hide_legend", "title", "unit"} {
		if strings.Contains(string(b), k+":") {
			t.Errorf("%s written for default chart", k)
		}
	}
}

func TestDataChart_YAMLMalformed(t *testing.T) {
	head := "title: D\nslides:\n  - type: content\n    title: T\n    data_chart:\n"
	cases := map[string]string{
		"nan":          "      type: bar\n      labels: [a]\n      series: [{name: s, values: [.nan]}]\n",
		"inf":          "      type: bar\n      labels: [a]\n      series: [{name: s, values: [.inf]}]\n",
		"overflow":     "      type: bar\n      labels: [a]\n      series: [{name: s, values: [1e400]}]\n",
		"string value": "      type: bar\n      labels: [a]\n      series: [{name: s, values: [ten]}]\n",
		"unknown key":  "      type: bar\n      colour: red\n      labels: [a]\n      series: [{name: s, values: [1]}]\n",
		"labels map":   "      type: bar\n      labels: {a: 1}\n      series: [{name: s, values: [1]}]\n",
		"missing data": "      type: bar\n",
	}
	for name, body := range cases {
		var p Presentation
		dec := yaml.NewDecoder(strings.NewReader(head + body))
		dec.KnownFields(true)
		if err := dec.Decode(&p); err == nil {
			if err := Normalize(&p); err == nil {
				t.Errorf("%s: accepted", name)
			}
		}
	}
	// JSON cannot carry NaN/Inf and rejects out-of-range numbers outright.
	var c DataChart
	if err := json.Unmarshal([]byte(`{"type":"bar","labels":["a"],"series":[{"name":"s","values":[1e400]}]}`), &c); err == nil {
		t.Fatal("JSON overflow accepted")
	}
	if err := json.Unmarshal([]byte(`{"type":"bar","labels":["a"],"series":[{"name":"s","values":[NaN]}]}`), &c); err == nil {
		t.Fatal("JSON NaN accepted")
	}
}

func FuzzNormalizeDataChart(f *testing.F) {
	f.Add("bar", "Q1", "S", 1.5, 2.0)
	f.Add("pie", "", "x", -1.0, math.Inf(1))
	f.Fuzz(func(t *testing.T, typ, label, name string, a, b float64) {
		c := &DataChart{Type: typ, Labels: []string{label, label + "2"}, Series: []ChartSeries{{Name: name, Values: []float64{a, b}}, {Name: name, Values: []float64{b, a}}}}
		if NormalizeDataChart(c, "c") != nil {
			return
		}
		for _, s := range c.Series {
			for _, v := range s.Values {
				if !finiteChartValue(v) {
					t.Fatalf("accepted %v", v)
				}
			}
		}
		for _, l := range c.Labels {
			if l == "" || !utf8.ValidString(l) {
				t.Fatalf("bad label %q", l)
			}
		}
	})
}

func TestDataChart_NewTypesValidation(t *testing.T) {
	for _, typ := range []string{"grouped_bar", "percent_bar", "lollipop", "dumbbell", "bubble", "heatmap", "treemap", "histogram", "box_plot"} {
		found := false
		for _, k := range DataChartTypes {
			found = found || k == typ
		}
		if !found {
			t.Errorf("%s missing", typ)
		}
	}
	bad := []struct {
		name  string
		chart *DataChart
		want  string
	}{
		{"dumbbell one series", &DataChart{Type: "dumbbell", Labels: []string{"a"}, Series: []ChartSeries{{Name: "x", Values: []float64{1}}}}, "two series"},
		{"bubble two series", &DataChart{Type: "bubble", Labels: []string{"a"}, Series: []ChartSeries{{Name: "x", Values: []float64{1}}, {Name: "y", Values: []float64{1}}}}, "size series"},
		{"bubble negative size", &DataChart{Type: "bubble", Labels: []string{"a"}, Series: []ChartSeries{{Name: "x", Values: []float64{1}}, {Name: "y", Values: []float64{1}}, {Name: "s", Values: []float64{-1}}}}, "series[2].values[0]"},
		{"percent negative", &DataChart{Type: "percent_bar", Labels: []string{"a", "b"}, Series: []ChartSeries{{Name: "x", Values: []float64{1, 2}}, {Name: "y", Values: []float64{1, -2}}}}, "series[1].values[1]"},
		{"treemap negative", &DataChart{Type: "treemap", Labels: []string{"a", "b"}, Series: []ChartSeries{{Name: "x", Values: []float64{3, -1}}}}, "negative"},
		{"treemap all zero", &DataChart{Type: "treemap", Labels: []string{"a"}, Series: []ChartSeries{{Name: "x", Values: []float64{0}}}}, "above zero"},
	}
	for _, b := range bad {
		err := Normalize(chartSlide(b.chart))
		if err == nil || !strings.Contains(err.Error(), b.want) {
			t.Errorf("%s: %v", b.name, err)
		}
	}
	ok := []*DataChart{
		{Type: "histogram", Labels: []string{"1", "2", "3"}, Series: []ChartSeries{{Name: "Age", Values: []float64{-3, 2.5, 40}}}},
		{Type: "box_plot", Labels: []string{"1"}, Series: []ChartSeries{{Name: "A", Values: []float64{1}}, {Name: "B", Values: []float64{-2}}}},
		{Type: "percent_bar", Labels: []string{"Q1"}, Series: []ChartSeries{{Name: "Agree", Values: []float64{0}}, {Name: "Disagree", Values: []float64{0}}}},
		{Type: "heatmap", Labels: []string{"Mon"}, Series: []ChartSeries{{Name: "9", Values: []float64{-4}}}},
		{Type: "bubble", Labels: []string{"a"}, Series: []ChartSeries{{Name: "x", Values: []float64{-1}}, {Name: "y", Values: []float64{-1}}, {Name: "s", Values: []float64{0}}}},
	}
	for _, c := range ok {
		if err := Normalize(chartSlide(c)); err != nil {
			t.Errorf("%s: %v", c.Type, err)
		}
	}
}

func TestDataChart_NewTypesYAMLAndJSONRoundTrip(t *testing.T) {
	for _, typ := range []string{"grouped_bar", "percent_bar", "lollipop", "dumbbell", "bubble", "heatmap", "treemap", "histogram", "box_plot"} {
		c := sampleChart(typ)
		c.Series = append(c.Series, ChartSeries{Name: "Size", Values: []float64{1, 2.5, 3}})
		p := chartSlide(c)
		if err := Normalize(p); err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		y, err := yaml.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var back Presentation
		if err := yaml.Unmarshal(y, &back); err != nil {
			t.Fatal(err)
		}
		if err := Normalize(&back); err != nil {
			t.Fatalf("%s yaml: %v", typ, err)
		}
		j1, _ := json.Marshal(p.Slides[0].DataChart)
		j2, _ := json.Marshal(back.Slides[0].DataChart)
		if string(j1) != string(j2) {
			t.Fatalf("%s: %s != %s", typ, j1, j2)
		}
	}
}

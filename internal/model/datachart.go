package model

import (
	"fmt"
	"math"

	"github.com/rom/plenum/internal/textutil"
)

// DataChart is a presenter-authored chart shown on a content slide. The data
// is a small table: Labels are the rows (categories, x-axis entries, pie
// slices or funnel stages) and each Series is a named column of numbers with
// exactly one value per label.
//
// How the table maps onto each chart type:
//
//   - bar, column, pie, donut, funnel, waterfall: the first series only
//     (one value per label). Extra series are kept but not drawn.
//   - grouped_column, stacked_column, stacked_bar, line, area, stacked_area,
//     radar, table: every series.
//   - scatter: each label is a point; the first series holds the x values and
//     every further series a set of y values (at least two series).
//   - waterfall: values are changes; the first value is the starting amount
//     and a total bar is appended.
//   - gauge: the first value of the first series is the KPI; YMax, when set,
//     is the target (full ring) and YMin the ring's start (default 0).
type DataChart struct {
	Type       string        `json:"type" yaml:"type"`
	Title      string        `json:"title,omitempty" yaml:"title,omitempty"`
	Unit       string        `json:"unit,omitempty" yaml:"unit,omitempty"`
	Labels     []string      `json:"labels" yaml:"labels"`
	Series     []ChartSeries `json:"series" yaml:"series"`
	YMin       *float64      `json:"y_min,omitempty" yaml:"y_min,omitempty"`
	YMax       *float64      `json:"y_max,omitempty" yaml:"y_max,omitempty"`
	HideValues bool          `json:"hide_values,omitempty" yaml:"hide_values,omitempty"`
	HideLegend bool          `json:"hide_legend,omitempty" yaml:"hide_legend,omitempty"`
}

// ChartSeries is one named column of values in a DataChart.
type ChartSeries struct {
	Name   string    `json:"name" yaml:"name"`
	Values []float64 `json:"values" yaml:"values"`
}

// DataChartTypes lists the chart types a content slide can show.
var DataChartTypes = []string{
	"bar", "column", "grouped_column", "stacked_column", "stacked_bar",
	"line", "area", "stacked_area", "pie", "donut", "scatter", "radar",
	"funnel", "gauge", "waterfall", "table",
}

// Limits on data charts.
const (
	MaxChartLabels     = 50
	MaxChartSeries     = 8
	MaxChartLabelRunes = 80
	MaxChartTitleRunes = 200
	MaxChartUnitRunes  = 16
	// MaxChartValue bounds the magnitude of every value (and of y_min/y_max)
	// so sums, stacks and cumulative waterfall totals stay exact enough to
	// format and can never overflow.
	MaxChartValue = 1e15
)

func finiteChartValue(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) <= MaxChartValue
}

// NormalizeDataChart validates and cleans a chart in place. Field is the
// path prefix used in error messages (e.g. "slides[2].data_chart").
func NormalizeDataChart(c *DataChart, field string) error {
	f := func(name string) string { return field + "." + name }
	if !oneOf(c.Type, DataChartTypes) {
		return verr(f("type"), "unknown chart type %q", c.Type)
	}
	c.Title = textutil.Line(c.Title, MaxChartTitleRunes)
	c.Unit = textutil.Line(c.Unit, MaxChartUnitRunes)
	if len(c.Labels) == 0 {
		return verr(f("labels"), "at least 1 label required")
	}
	if len(c.Labels) > MaxChartLabels {
		return verr(f("labels"), "at most %d labels", MaxChartLabels)
	}
	for i := range c.Labels {
		c.Labels[i] = textutil.Line(c.Labels[i], MaxChartLabelRunes)
		if c.Labels[i] == "" {
			return verr(fmt.Sprintf("%s[%d]", f("labels"), i), "label is required")
		}
	}
	if len(c.Series) == 0 {
		return verr(f("series"), "at least 1 series required")
	}
	if len(c.Series) > MaxChartSeries {
		return verr(f("series"), "at most %d series", MaxChartSeries)
	}
	for i := range c.Series {
		s := &c.Series[i]
		sf := fmt.Sprintf("%s[%d]", f("series"), i)
		s.Name = textutil.Line(s.Name, MaxChartLabelRunes)
		if s.Name == "" {
			return verr(sf+".name", "name is required")
		}
		if len(s.Values) != len(c.Labels) {
			return verr(sf+".values", "need exactly %d values (one per label), got %d", len(c.Labels), len(s.Values))
		}
		for j, v := range s.Values {
			if !finiteChartValue(v) {
				return verr(fmt.Sprintf("%s.values[%d]", sf, j), "must be a finite number between -1e15 and 1e15")
			}
			if v == 0 {
				s.Values[j] = 0 // drop negative zero
			}
		}
	}
	for _, b := range []struct {
		name string
		v    *float64
	}{{"y_min", c.YMin}, {"y_max", c.YMax}} {
		if b.v != nil && !finiteChartValue(*b.v) {
			return verr(f(b.name), "must be a finite number between -1e15 and 1e15")
		}
	}
	if c.YMin != nil && c.YMax != nil && *c.YMin >= *c.YMax {
		return verr(f("y_max"), "must be greater than y_min")
	}
	first := c.Series[0].Values
	switch c.Type {
	case "pie", "donut", "funnel":
		total := 0.0
		for j, v := range first {
			if v < 0 {
				return verr(fmt.Sprintf("%s[0].values[%d]", f("series"), j), "%s charts cannot show negative values", c.Type)
			}
			total += v
		}
		if total <= 0 {
			return verr(f("series")+"[0].values", "%s charts need at least one value above zero", c.Type)
		}
	case "radar":
		if len(c.Labels) < 3 {
			return verr(f("labels"), "radar charts need at least 3 labels")
		}
	case "scatter":
		if len(c.Series) < 2 {
			return verr(f("series"), "scatter charts need an x series and at least one y series")
		}
	}
	return nil
}

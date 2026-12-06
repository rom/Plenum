package export

// The optional "spread" section of results reports and exports: per
// question and item, how the answers are spread out (see internal/spread).
// Reports draw a box plot (numeric answers) or the confidence intervals
// of the shares (choice answers) and always add the figures as a table;
// sheet exports get a "Spread" sheet. Small groups stay suppressed: the
// figures come already suppressed from internal/live.

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/spread"
)

// Box is one row of a boxes block: a box plot from Min to Max with the
// box from Q1 to Q3 and a line at Median, or (Interval) a confidence
// interval from Min to Max around a point at Median.
type Box struct {
	Label                    string
	Min, Q1, Median, Q3, Max float64
	Mean                     *float64
	Interval                 bool
	Display                  string
	Hidden                   bool // suppressed: label only
}

type spreadLabels struct {
	Spread, Interval, Hidden, Items, N, Min, Q1, Median, Q3, Max, Mean, SD,
	Count, Share, CI, Agreement, Consensus, Position, X, Y, PerValue string
}

var spreadText = map[string]spreadLabels{
	"en": {"Spread of the answers", "Shares with 95 % confidence intervals", "Fewer than %d answers: the spread is not shown.", "Item",
		"n", "Min", "Q1", "Median", "Q3", "Max", "Mean", "SD", "Count", "%", "95 % CI", "Agreement (0–1)", "Consensus (0–1)", "Item (position 1 = top)", "X", "Y", "Answers per value"},
	"sv": {"Svarens spridning", "Andelar med 95 % konfidensintervall", "Färre än %d svar: spridningen visas inte.", "Del",
		"n", "Min", "Q1", "Median", "Q3", "Max", "Medel", "SA", "Antal", "%", "95 % KI", "Enighet (0–1)", "Samstämmighet (0–1)", "Del (placering 1 = högst)", "X", "Y", "Svar per värde"},
	"nb": {"Spredning i svarene", "Andeler med 95 % konfidensintervall", "Færre enn %d svar: spredningen vises ikke.", "Del",
		"n", "Min", "Q1", "Median", "Q3", "Maks", "Snitt", "SA", "Antall", "%", "95 % KI", "Enighet (0–1)", "Samstemthet (0–1)", "Del (plassering 1 = øverst)", "X", "Y", "Svar per verdi"},
	"da": {"Spredning i svarene", "Andele med 95 % konfidensinterval", "Færre end %d svar: spredningen vises ikke.", "Del",
		"n", "Min", "Q1", "Median", "Q3", "Maks", "Gns.", "SA", "Antal", "%", "95 % KI", "Enighed (0–1)", "Samstemmighed (0–1)", "Del (placering 1 = øverst)", "X", "Y", "Svar pr. værdi"},
	"fi": {"Vastausten hajonta", "Osuudet 95 %:n luottamusväleineen", "Alle %d vastausta: hajontaa ei näytetä.", "Kohta",
		"n", "Min", "Q1", "Mediaani", "Q3", "Maks", "Ka", "Kh", "Määrä", "%", "95 %:n lv", "Yksimielisyys (0–1)", "Konsensus (0–1)", "Kohta (sijoitus 1 = paras)", "X", "Y", "Vastauksia arvoittain"},
}

func spreadLabelsFor(lang string) spreadLabels {
	if l, ok := spreadText[lang]; ok {
		return l
	}
	return spreadText["en"]
}

// spreadItemLabel names an item: matrix items get their axis.
func spreadItemLabel(sl *model.Slide, it spread.Item, sp spreadLabels) string {
	lb := clip(it.Label, model.MaxLabelRunes)
	if lb == "" {
		lb = clip(sl.Title, model.MaxLabelRunes)
	}
	switch it.Axis {
	case spread.AxisX:
		return lb + " (" + cmpOr(clip(sl.XLabel, 40), sp.X) + ")"
	case spread.AxisY:
		return lb + " (" + cmpOr(clip(sl.YLabel, 40), sp.Y) + ")"
	}
	return lb
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// BinsText lists how many gave each value or range of an item's
// distribution: "1: 3 · 2: 5 · 4: 1". Values nobody gave are left out.
func BinsText(bins []spread.Bin) string {
	var b strings.Builder
	for _, x := range bins {
		if x.Count == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(" · ")
		}
		b.WriteString(binLabel(x))
		b.WriteString(": ")
		b.WriteString(strconv.Itoa(x.Count))
	}
	return b.String()
}

func binLabel(x spread.Bin) string {
	if x.To == x.From {
		return numText(x.From)
	}
	return numText(x.From) + "–" + numText(x.To)
}

func optNum(v *float64) string {
	if v == nil {
		return "–"
	}
	return numText(*v)
}

// spreadBlocks returns the spread section of one slide: a chart and a
// table, or a note when the group is too small. Nothing without answers.
func spreadBlocks(sl *model.Slide, r *spread.Result, lang string) []Block {
	if r == nil || r.N == 0 {
		return nil
	}
	sp := spreadLabelsFor(lang)
	if r.Suppressed {
		return []Block{{Kind: KindList, Title: sp.Spread, Items: []string{fmt.Sprintf(sp.Hidden, r.MinGroup)}}}
	}
	if r.Kind == spread.KindChoice {
		return choiceSpreadBlocks(sl, r, sp)
	}
	chart := Block{Kind: KindBoxes, Title: sp.Spread, Lo: r.Lo, Hi: r.Hi}
	head := []string{sp.Items, sp.N, sp.Min, sp.Q1, sp.Median, sp.Q3, sp.Max, sp.Mean, sp.SD}
	if sl.Type == model.Ranking {
		head[0] = sp.Position
	}
	table := Block{Kind: KindTable, Head: head}
	perValue := Block{Kind: KindTable, Head: []string{head[0], sp.PerValue}}
	var cons [][]string
	for _, it := range r.Items {
		lb := spreadItemLabel(sl, it, sp)
		if len(chart.Boxes) == MaxReportBars {
			chart.More++
		} else {
			b := Box{Label: lb, Hidden: it.Stats == nil}
			if s := it.Stats; s != nil {
				b.Min, b.Q1, b.Median, b.Q3, b.Max, b.Mean = s.Min, s.Q1, s.Median, s.Q3, s.Max, &s.Mean
				b.Display = numText(s.Median)
			}
			chart.Boxes = append(chart.Boxes, b)
		}
		row := []string{lb, "0", "–", "–", "–", "–", "–", "–", "–"}
		switch s := it.Stats; {
		case it.Suppressed:
			row[1] = "–"
			row[2] = fmt.Sprintf(sp.Hidden, r.MinGroup)
		case s != nil:
			row = []string{lb, strconv.Itoa(s.N), numText(s.Min), numText(s.Q1), numText(s.Median), numText(s.Q3), numText(s.Max), numText(s.Mean), optNum(s.SD)}
		}
		if len(table.Rows) == MaxReportRows {
			table.More++
		} else {
			table.Rows = append(table.Rows, row)
		}
		if it.Consensus != nil {
			cons = append(cons, []string{lb, numText(*it.Consensus)})
		}
		if t := BinsText(it.Bins); t != "" && it.Stats != nil {
			if len(perValue.Rows) == MaxReportRows {
				perValue.More++
			} else {
				perValue.Rows = append(perValue.Rows, []string{lb, t})
			}
		}
	}
	out := []Block{chart, table}
	if len(perValue.Rows) > 0 {
		out = append(out, perValue)
	}
	if len(cons) > MaxReportRows {
		cons = cons[:MaxReportRows]
	}
	if len(cons) > 0 {
		out = append(out, Block{Kind: KindTable, Head: []string{sp.Items, sp.Consensus}, Rows: cons})
	}
	return out
}

func choiceSpreadBlocks(sl *model.Slide, r *spread.Result, sp spreadLabels) []Block {
	chart := Block{Kind: KindBoxes, Title: sp.Interval, Lo: 0, Hi: 100}
	table := Block{Kind: KindTable, Head: []string{sp.Items, sp.Count, sp.Share, sp.CI}}
	for _, it := range r.Items {
		if it.Share == nil {
			continue
		}
		lb := spreadItemLabel(sl, it, sp)
		if len(chart.Boxes) == MaxReportBars {
			chart.More++
			table.More++
			continue
		}
		chart.Boxes = append(chart.Boxes, Box{Label: lb, Interval: true, Min: *it.Low, Q1: *it.Share, Median: *it.Share, Q3: *it.Share, Max: *it.High,
			Display: strconv.Itoa(it.Count) + " · " + pct(*it.Share)})
		table.Rows = append(table.Rows, []string{lb, strconv.Itoa(it.Count), pct(*it.Share), pct(*it.Low) + " – " + pct(*it.High)})
	}
	out := []Block{chart, table}
	if r.Agreement != nil {
		out = append(out, Block{Kind: KindStats, Rows: [][]string{{sp.Agreement, numText(*r.Agreement)}}})
	}
	return out
}

// SpreadSheet lists the spread of every question with answers (the
// "Spread" sheet of CSV and XLSX exports). Suppressed questions and items
// have a note instead of figures.
func SpreadSheet(p *model.Presentation, current map[string]*live.Results) Sheet {
	sh := Sheet{Name: "Spread", Rows: [][]string{{"#", "Type", "Question", "Item", "Axis", "n", "Min", "Q1", "Median", "Q3", "Max", "Mean", "SD",
		"Consensus", "Count", "Percent", "CI low", "CI high", "Agreement", "Note", "Answers per value"}}}
	for i := range p.Slides {
		sl := &p.Slides[i]
		r := current[sl.ID]
		if r == nil || r.Spread == nil || r.Spread.N == 0 {
			continue
		}
		sp := r.Spread
		base := []string{strconv.Itoa(i + 1), string(sl.Type), sl.Title}
		if sp.Suppressed {
			row := append(append([]string(nil), base...), make([]string, 18)...)
			row[19] = fmt.Sprintf("suppressed: fewer than %d answers", sp.MinGroup)
			sh.Rows = append(sh.Rows, row)
			continue
		}
		for _, it := range sp.Items {
			row := append(append([]string(nil), base...), it.Label, it.Axis)
			row = append(row, make([]string, 16)...)
			if s := it.Stats; s != nil {
				copy(row[5:], []string{strconv.Itoa(s.N), f1(s.Min), f1(s.Q1), f1(s.Median), f1(s.Q3), f1(s.Max), f1(s.Mean), sheetNum(s.SD), sheetNum(it.Consensus)})
			}
			if it.Share != nil {
				copy(row[14:], []string{strconv.Itoa(it.Count), f1(*it.Share), sheetNum(it.Low), sheetNum(it.High), sheetNum(sp.Agreement)})
			}
			if it.Suppressed {
				row[19] = fmt.Sprintf("suppressed: fewer than %d answers", sp.MinGroup)
			} else if it.Stats != nil {
				row[20] = BinsText(it.Bins)
			}
			sh.Rows = append(sh.Rows, row)
		}
	}
	return sh
}

func sheetNum(v *float64) string {
	if v == nil {
		return ""
	}
	return f1(*v)
}

// boxes draws a boxes block: one row per item over the range Lo–Hi,
// with an axis below.
func (lo *layout) boxes(b *Block, x, y, w, h float64) {
	col := lo.rep.Colors
	n := len(b.Boxes)
	if n == 0 || h < barRow+20 {
		return
	}
	shown := min(n, int((h-20)/barRow))
	labelW, valueW := w*0.34, 70.0
	bx := x + labelW + 10
	bw := w - labelW - 10 - valueW - 8
	span := b.Hi - b.Lo
	if span <= 0 || math.IsNaN(span) || math.IsInf(span, 0) {
		span = 1
	}
	px := func(v float64) float64 { return bx + bw*math.Max(0, math.Min(1, (v-b.Lo)/span)) }
	size := 11.0
	for i := 0; i < shown; i++ {
		bo := b.Boxes[i]
		ry := y + float64(i)*barRow
		cy := ry + barRow/2
		lo.text(x, ry+(barRow-size*1.25)/2, labelW, size, false, col.Text, bo.Label, left)
		lo.c.line(bx, cy, bx+bw, cy, 0.5, col.Border)
		if bo.Hidden {
			lo.text(bx+bw+8, ry+(barRow-size*1.25)/2, valueW, size, false, col.Muted, "–", left)
			continue
		}
		color := lo.chartColor(i)
		lo.c.line(px(bo.Min), cy, px(bo.Max), cy, 1.5, col.Text)
		lo.c.line(px(bo.Min), cy-5, px(bo.Min), cy+5, 1.5, col.Text)
		lo.c.line(px(bo.Max), cy-5, px(bo.Max), cy+5, 1.5, col.Text)
		if bo.Interval {
			lo.c.circle(px(bo.Median), cy, 5, col.Text)
			lo.c.circle(px(bo.Median), cy, 3.5, color)
		} else {
			bh := barRow * 0.56
			x1, x2 := px(bo.Q1), px(bo.Q3)
			lo.c.rect(x1, cy-bh/2, math.Max(x2-x1, 1), bh, color)
			lo.c.line(px(bo.Median), cy-bh/2-2, px(bo.Median), cy+bh/2+2, 2.5, col.Text)
			if bo.Mean != nil {
				lo.c.circle(px(*bo.Mean), cy, 2.6, col.Text)
			}
		}
		lo.text(bx+bw+8, ry+(barRow-size*1.25)/2, valueW, size, true, col.Text, bo.Display, left)
	}
	ay := y + float64(shown)*barRow + 2
	lo.c.line(bx, ay, bx+bw, ay, 1, col.Border)
	for _, v := range []float64{b.Lo, (b.Lo + b.Hi) / 2, b.Hi} {
		t := numText(math.Round(v*100) / 100)
		lo.c.line(px(v), ay, px(v), ay+3, 1, col.Border)
		lo.text(px(v)-30, ay+4, 60, 9, false, col.Muted, t, center)
	}
	lo.more(b, x, ay+16, w, b.More+n-shown)
}

// histogramBlocks counts the observations of a histogram chart's first
// series in bins (the same bins as the spread of numeric answers).
func histogramBlocks(c *model.DataChart, title, lang string) []Block {
	vals := c.Series[0].Values
	if len(vals) > len(c.Labels) {
		vals = vals[:len(c.Labels)]
	}
	lo, hi := spread.Range(vals)
	b := Block{Kind: KindColumns, Title: title, Head: []string{clip(c.Series[0].Name, model.MaxChartLabelRunes), spreadLabelsFor(lang).Count}}
	for _, bin := range spread.Distribution(vals, lo, hi) {
		label := numText(bin.From)
		if bin.To != bin.From {
			label += "–" + numText(bin.To)
		}
		b.Bars = append(b.Bars, Bar{Label: label, Value: float64(bin.Count), Display: strconv.Itoa(bin.Count)})
		b.Max = math.Max(b.Max, float64(bin.Count))
	}
	return []Block{b}
}

// boxPlotBlocks draws one box plot per series of a box plot chart, with a
// table of the figures.
func boxPlotBlocks(c *model.DataChart, title, unit, lang string) []Block {
	sp := spreadLabelsFor(lang)
	chart := Block{Kind: KindBoxes, Title: title}
	table := Block{Kind: KindTable, Head: []string{"", sp.N, sp.Min, sp.Q1, sp.Median, sp.Q3, sp.Max, sp.Mean, sp.SD}}
	var all []float64
	for _, s := range c.Series {
		vals := s.Values
		if len(vals) > len(c.Labels) {
			vals = vals[:len(c.Labels)]
		}
		all = append(all, vals...)
		name := clip(s.Name, model.MaxChartLabelRunes)
		st := spread.Summarize(vals)
		if st == nil {
			continue
		}
		u := func(v float64) string {
			if unit == "" {
				return numText(v)
			}
			return numText(v) + " " + unit
		}
		chart.Boxes = append(chart.Boxes, Box{Label: name, Min: st.Min, Q1: st.Q1, Median: st.Median, Q3: st.Q3, Max: st.Max, Mean: &st.Mean, Display: u(st.Median)})
		table.Rows = append(table.Rows, []string{name, strconv.Itoa(st.N), numText(st.Min), numText(st.Q1), numText(st.Median), numText(st.Q3), numText(st.Max), numText(st.Mean), optNum(st.SD)})
	}
	chart.Lo, chart.Hi = spread.Range(all)
	if c.YMin != nil {
		chart.Lo = *c.YMin
	}
	if c.YMax != nil {
		chart.Hi = *c.YMax
	}
	return []Block{chart, table}
}

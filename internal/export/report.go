package export

// Results reports (PDF, PowerPoint, Markdown). BuildReport turns live
// results into a format-neutral, bounded and pseudonymous Report; the
// writers in report_pdf.go, report_pptx.go and report_md.go render it.
//
// Reports never contain participant ids, tokens, e-mail addresses or Q&A
// author names. Free text comes from what the presenter sees in the
// results page: only visible (not hidden or pending) answers.

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
	"github.com/rom/plenum/internal/theme"
)

// Limits on what a report renders (DoS safety and legibility).
const (
	MaxReportSlides    = model.MaxSlides
	MaxReportBars      = 30
	MaxReportWords     = 60
	MaxReportTexts     = 15
	MaxReportTextRunes = 280
	MaxReportQuestions = 20
	MaxReportPoints    = 500
	MaxReportRows      = 30
	MaxReportCols      = 9
	MaxReportBlocks    = 20 // per slide (form fields)
	MaxLogoBytes       = 2 << 20
)

// BlockKind selects how a block is drawn.
type BlockKind string

// Block kinds.
const (
	KindBars    BlockKind = "bars"    // horizontal bars
	KindColumns BlockKind = "columns" // vertical columns (histogram)
	KindWords   BlockKind = "words"   // word cloud
	KindList    BlockKind = "list"    // bullet list of texts
	KindPlot    BlockKind = "plot"    // scatter of points (matrix, pins)
	KindTable   BlockKind = "table"   // grid with a header row
	KindStats   BlockKind = "stats"   // label/value pairs
	KindBoxes   BlockKind = "boxes"   // box plots or intervals (spread)
)

// Bar is one bar of a bars or columns block.
type Bar struct {
	Label     string
	Value     float64 // bar length relative to Block.Max
	Display   string  // value text drawn next to the bar
	Highlight bool    // correct answer
}

// PlotPoint is a point of a plot block, with X and Y from 0 to 1 and Y
// growing upwards.
type PlotPoint struct {
	X, Y  float64
	Label string
}

// Block is one visual of a slide.
type Block struct {
	Kind  BlockKind
	Title string
	Bars  []Bar
	Max   float64
	Words []live.WordCount
	Items []string
	// Points and axis labels of a plot; Quadrants (top left, top right,
	// bottom left, bottom right) are optional.
	Points         []PlotPoint
	XLabel, YLabel string
	Quadrants      []string
	Head           []string
	Rows           [][]string
	More           int // items left out
	// Layout is the orientation of a word cloud ("horizontal", "" for
	// mixed, "vertical") and Seed varies it per slide (see cloud.go).
	Layout, Seed string
	// Boxes of a boxes block, drawn over the range Lo–Hi (see spread.go).
	Boxes  []Box
	Lo, Hi float64
}

// ReportSlide is one slide of a report.
type ReportSlide struct {
	Number      int
	Type        model.SlideType
	Title       string
	Respondents int
	ShowCount   bool
	Blocks      []Block
}

// Colors are the theme colours of a report.
type Colors struct {
	BG, Surface, Text, Muted, Primary, OnPrimary, Accent, Border, Success string
	Chart                                                                 []string
}

// Logo is an embedded image (PNG or JPEG).
type Logo struct {
	Data []byte
	MIME string
}

// Report is a format-neutral results report.
type Report struct {
	Title        string
	Date         string
	Created      time.Time
	Participants int
	// Subtitle replaces "Results" under the title (table and content
	// exports); HideParticipants leaves out the participant count.
	Subtitle         string
	HideParticipants bool
	Lang             string
	Colors           Colors
	Logo             *Logo
	Slides           []ReportSlide
	Questions        []Block
	// Followup is the post-event follow-up list (owner, status, answer).
	Followup []Block
	L        Labels
	// Trend is an optional section comparing sessions (Markdown only).
	Trend *TrendSection
}

// Labels are the fixed texts of a report in its language.
type Labels struct {
	Results, Participants, Responses, None, Mean, Median, Min, Max, Correct,
	More, QA, Votes, Themes, Average, Option, Count, Percent, Word, Score,
	Value, Hidden, Answers, Generated string
	// Follow-up list.
	Followup, Owner, Status, Answer, Open, InProgress, AnsweredStatus, WontAnswer string
}

var reportLabels = map[string]Labels{
	"en": {"Results", "Participants", "Responses", "No responses", "Mean", "Median", "Minimum", "Maximum", "Correct answer",
		"%d more", "Q&A", "Votes", "Themes", "Average", "Option", "Count", "%", "Word", "Score", "Value", "Hidden", "Answers", "Created with Plenum",
		"Follow-up", "Owner", "Status", "Answer", "Open", "In progress", "Answered", "Won't answer"},
	"sv": {"Resultat", "Deltagare", "Svar", "Inga svar", "Medelvärde", "Median", "Minimum", "Maximum", "Rätt svar",
		"%d till", "Frågor", "Röster", "Teman", "Medel", "Alternativ", "Antal", "%", "Ord", "Poäng", "Värde", "Dolt", "Svar", "Skapad med Plenum",
		"Uppföljning", "Ansvarig", "Status", "Svar", "Öppen", "Pågår", "Besvarad", "Besvaras inte"},
	"nb": {"Resultater", "Deltakere", "Svar", "Ingen svar", "Gjennomsnitt", "Median", "Minimum", "Maksimum", "Riktig svar",
		"%d til", "Spørsmål", "Stemmer", "Temaer", "Snitt", "Alternativ", "Antall", "%", "Ord", "Poeng", "Verdi", "Skjult", "Svar", "Laget med Plenum",
		"Oppfølging", "Ansvarlig", "Status", "Svar", "Åpen", "Pågår", "Besvart", "Besvares ikke"},
	"da": {"Resultater", "Deltagere", "Svar", "Ingen svar", "Gennemsnit", "Median", "Minimum", "Maksimum", "Rigtigt svar",
		"%d mere", "Spørgsmål", "Stemmer", "Temaer", "Gennemsnit", "Valgmulighed", "Antal", "%", "Ord", "Point", "Værdi", "Skjult", "Svar", "Lavet med Plenum",
		"Opfølgning", "Ansvarlig", "Status", "Svar", "Åben", "I gang", "Besvaret", "Besvares ikke"},
	"fi": {"Tulokset", "Osallistujat", "Vastaukset", "Ei vastauksia", "Keskiarvo", "Mediaani", "Minimi", "Maksimi", "Oikea vastaus",
		"%d lisää", "Kysymykset", "Äänet", "Teemat", "Keskiarvo", "Vaihtoehto", "Määrä", "%", "Sana", "Pisteet", "Arvo", "Piilotettu", "Vastaukset", "Tehty Plenumilla",
		"Jatkotoimet", "Vastuuhenkilö", "Tila", "Vastaus", "Avoin", "Työn alla", "Vastattu", "Ei vastata"},
}

// ReportInput is what BuildReport needs.
type ReportInput struct {
	Presentation *model.Presentation
	Results      map[string]*live.Results // presenter view, by slide id
	Questions    []live.QuestionView
	// Followup is the follow-up list (optional, see followup.go).
	Followup     []FollowupRow
	Participants int
	Now          time.Time
	// Spread adds the spread of the answers to every question (see
	// spread.go).
	Spread bool
}

// clip cleans and bounds a text for a report.
func clip(s string, n int) string { return textutil.Line(s, n) }

func numText(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// pct formats a percentage with one decimal at most.
func pct(v float64) string { return numText(math.Round(v*10)/10) + " %" }

func colorsFor(set model.Settings) Colors {
	th, ok := theme.Get(set.Theme)
	if !ok {
		th, _ = theme.Get("light")
	}
	c := Colors{BG: th.BG, Surface: th.Surface, Text: th.Text, Muted: th.Muted, Primary: th.Primary, OnPrimary: th.OnPrimary,
		Accent: th.Accent, Border: th.Border, Success: th.Success, Chart: append([]string(nil), th.Chart...)}
	if isHex(set.PrimaryColor) {
		c.Primary = set.PrimaryColor
	}
	if isHex(set.AccentColor) {
		c.Accent = set.AccentColor
	}
	if len(c.Chart) == 0 {
		c.Chart = []string{c.Primary}
	}
	return c
}

func isHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

// BuildReport assembles a report from live results.
func BuildReport(in ReportInput) *Report {
	p := in.Presentation
	lang := p.Settings.Language
	l, ok := reportLabels[lang]
	if !ok {
		lang, l = "en", reportLabels["en"]
	}
	rep := &Report{Title: clip(p.Title, model.MaxPresTitle), Date: in.Now.UTC().Format("2006-01-02"), Created: in.Now, Participants: in.Participants,
		Lang: lang, Colors: colorsFor(p.Settings), L: l}
	for i := range p.Slides {
		if len(rep.Slides) >= MaxReportSlides {
			break
		}
		sl := &p.Slides[i]
		rs := ReportSlide{Number: i + 1, Type: sl.Type, Title: clip(sl.Title, model.MaxTitleRunes)}
		r := in.Results[sl.ID]
		switch {
		case sl.Type == model.Content:
			if sl.DataChart == nil {
				continue
			}
			rs.Blocks = dataChartBlocks(sl.DataChart, lang)
		case sl.Type == model.Leaderboard:
			if r == nil || len(r.Leaderboard) == 0 {
				continue
			}
			rs.Blocks = leaderboardBlocks(r)
		case sl.Type.Interactive():
			rs.ShowCount = true
			if r != nil {
				rs.Respondents = r.Respondents
				if r.Respondents > 0 {
					if f, ok := registeredBlocks(sl.Type); ok {
						rs.Blocks = f(sl, r, l, lang)
					} else if eb, ok := exerciseBlocks(sl, r, l, lang); ok {
						rs.Blocks = eb
					} else if qb, ok := newTypeBlocks(sl, r, l, lang); ok {
						rs.Blocks = qb
					} else {
						rs.Blocks = append(resultBlocks(sl, r, l), sliderBlocks(sl, r, lang)...)
					}
					rs.Blocks = append(rs.Blocks, positioningBlocks(sl, r, l, lang)...)
					rs.Blocks = append(rs.Blocks, confidenceBlocks(r, lang)...)
					if len(rs.Blocks) == 0 {
						rs.Blocks = genericBlocks(r)
					}
					rs.Blocks = append(rs.Blocks, explanationBlock(sl, lang)...)
					if in.Spread {
						rs.Blocks = append(rs.Blocks, spreadBlocks(sl, r.Spread, lang)...)
					}
				}
			}
		default:
			continue
		}
		if len(rs.Blocks) > MaxReportBlocks {
			rs.Blocks = rs.Blocks[:MaxReportBlocks]
		}
		rep.Slides = append(rep.Slides, rs)
	}
	rep.Questions = questionBlocks(in.Questions, l)
	rep.Followup = followupBlocks(in.Followup, l)
	return rep
}

func barsBlock(title string, bars []Bar, max float64) Block {
	b := Block{Kind: KindBars, Title: title, Bars: bars, Max: max}
	if len(b.Bars) > MaxReportBars {
		b.More = len(b.Bars) - MaxReportBars
		b.Bars = b.Bars[:MaxReportBars]
	}
	if b.Max <= 0 {
		for _, x := range b.Bars {
			b.Max = math.Max(b.Max, x.Value)
		}
	}
	return b
}

func resultBlocks(sl *model.Slide, r *live.Results, l Labels) []Block {
	switch {
	case len(r.Options) > 0:
		bars := make([]Bar, len(r.Options))
		for i, o := range r.Options {
			bars[i] = Bar{Label: clip(o.Label, model.MaxLabelRunes), Value: o.Percent, Display: fmt.Sprintf("%d (%s)", o.Count, pct(o.Percent)), Highlight: o.Correct}
		}
		return []Block{barsBlock("", bars, 100)}
	case len(r.Statements) > 0:
		bars := make([]Bar, len(r.Statements))
		for i, st := range r.Statements {
			bars[i] = Bar{Label: clip(st.Label, model.MaxLabelRunes), Value: st.Average - float64(sl.ScaleMin) + 1, Display: numText(st.Average)}
		}
		return []Block{barsBlock(fmt.Sprintf("%s (%d–%d)", l.Average, sl.ScaleMin, sl.ScaleMax), bars, float64(sl.ScaleMax-sl.ScaleMin+1))}
	case len(r.Ranking) > 0:
		bars := make([]Bar, len(r.Ranking))
		for i, rk := range r.Ranking {
			bars[i] = Bar{Label: fmt.Sprintf("%d. %s", i+1, clip(rk.Label, model.MaxLabelRunes)), Value: rk.Score, Display: numText(rk.Score)}
		}
		return []Block{barsBlock(l.Score, bars, float64(len(sl.Options)))}
	case len(r.Points) > 0:
		bars := make([]Bar, len(r.Points))
		for i, pt := range r.Points {
			bars[i] = Bar{Label: clip(pt.Label, model.MaxLabelRunes), Value: pt.Average, Display: numText(pt.Average)}
		}
		return []Block{barsBlock(l.Average, bars, 0)}
	case r.Number != nil:
		return numberBlocks(sl, r.Number, l)
	case len(r.Matrix) > 0:
		b := Block{Kind: KindPlot, XLabel: clip(sl.XLabel, 60), YLabel: clip(sl.YLabel, 60)}
		for _, q := range sl.Quadrants {
			b.Quadrants = append(b.Quadrants, clip(q, 60))
		}
		for _, m := range r.Matrix {
			if m.Count > 0 {
				b.Points = append(b.Points, PlotPoint{X: m.X / model.MatrixMax, Y: m.Y / model.MatrixMax, Label: clip(m.Label, 60)})
			}
		}
		return []Block{b}
	case len(r.Pins) > 0:
		b := Block{Kind: KindPlot}
		for _, pt := range r.Pins {
			if len(b.Points) == MaxReportPoints {
				b.More = len(r.Pins) - MaxReportPoints
				break
			}
			b.Points = append(b.Points, PlotPoint{X: pt.X, Y: 1 - pt.Y})
		}
		return []Block{b}
	case len(r.Fields) > 0:
		return fieldBlocks(r, l)
	case sl.Type == model.WordCloud:
		b := Block{Kind: KindWords, Words: r.Words, Layout: sl.CloudLayout, Seed: sl.ID}
		if len(b.Words) > MaxReportWords {
			b.More = len(b.Words) - MaxReportWords
			b.Words = b.Words[:MaxReportWords]
		}
		for i := range b.Words {
			b.Words[i] = live.WordCount{Text: clip(b.Words[i].Text, 60), Count: b.Words[i].Count}
		}
		return []Block{b}
	case sl.Type == model.OpenText:
		var out []Block
		if len(r.Themes) > 0 {
			t := Block{Kind: KindBars, Title: l.Themes}
			for _, th := range r.Themes {
				label := th.Label
				if len(th.Keywords) > 0 {
					label += " · " + strings.Join(th.Keywords, ", ")
				}
				t.Bars = append(t.Bars, Bar{Label: clip(label, 80), Value: float64(th.Count), Display: strconv.Itoa(th.Count)})
			}
			out = append(out, barsBlock(l.Themes, t.Bars, 0))
		}
		list := Block{Kind: KindList, Title: l.Answers}
		n := 0
		for _, e := range r.Entries {
			if e.Status != "" && e.Status != store.StatusVisible {
				continue
			}
			n++
			if len(list.Items) < MaxReportTexts {
				list.Items = append(list.Items, ReplyText(e.Body, e.Count))
			}
		}
		list.More = n - len(list.Items)
		if n > 0 {
			out = append(out, list)
		}
		return out
	}
	return nil
}

// ReplyText is a grouped reply in a report list: the text (clipped) and,
// when several participants gave it, the count ("Yes ×3").
func ReplyText(body string, count int) string {
	t := clip(body, MaxReportTextRunes)
	if count > 1 {
		t += " ×" + strconv.Itoa(count)
	}
	return t
}

func numberBlocks(sl *model.Slide, nr *live.NumberResult, l Labels) []Block {
	unit := clip(sl.Unit, model.MaxUnitRunes)
	u := func(v float64) string {
		if unit == "" {
			return numText(v)
		}
		return numText(v) + " " + unit
	}
	stats := Block{Kind: KindStats, Rows: [][]string{{l.Mean, u(nr.Mean)}, {l.Median, u(nr.Median)}, {l.Min, u(nr.Min)}, {l.Max, u(nr.Max)}}}
	if nr.Correct != nil && sl.Type != model.Slider {
		stats.Rows = append(stats.Rows, []string{l.Correct, u(*nr.Correct)})
	}
	cols := Block{Kind: KindColumns, Head: []string{l.Value, l.Count}}
	for _, b := range nr.Bins {
		label := numText(b.From)
		if b.To != b.From {
			label += "–" + numText(b.To)
		}
		cols.Bars = append(cols.Bars, Bar{Label: label, Value: float64(b.Count), Display: strconv.Itoa(b.Count),
			Highlight: nr.Correct != nil && *nr.Correct >= b.From && (*nr.Correct < b.To || *nr.Correct == b.To)})
	}
	if len(cols.Bars) > MaxReportBars {
		cols.Bars = cols.Bars[:MaxReportBars]
	}
	for _, b := range cols.Bars {
		cols.Max = math.Max(cols.Max, b.Value)
	}
	return []Block{cols, stats}
}

func fieldBlocks(r *live.Results, l Labels) []Block {
	var out []Block
	for _, fr := range r.Fields {
		title := clip(fr.Label, model.MaxLabelRunes)
		switch {
		case fr.Hidden:
			out = append(out, Block{Kind: KindStats, Title: title, Rows: [][]string{{l.Responses, strconv.Itoa(fr.Count) + " (" + l.Hidden + ")"}}})
		case len(fr.Options) > 0:
			bars := make([]Bar, len(fr.Options))
			for i, o := range fr.Options {
				bars[i] = Bar{Label: clip(o.Label, model.MaxLabelRunes), Value: o.Percent, Display: fmt.Sprintf("%d (%s)", o.Count, pct(o.Percent))}
			}
			b := barsBlock(title, bars, 100)
			out = append(out, b)
			if fr.Stats != nil {
				out = append(out, Block{Kind: KindStats, Rows: [][]string{{l.Average, numText(fr.Stats.Average)}}})
			}
		case fr.Stats != nil:
			out = append(out, Block{Kind: KindStats, Title: title, Rows: [][]string{{l.Responses, strconv.Itoa(fr.Count)},
				{l.Mean, numText(fr.Stats.Average)}, {l.Min, numText(fr.Stats.Min)}, {l.Max, numText(fr.Stats.Max)}}})
		case len(fr.Texts) > 0:
			b := Block{Kind: KindList, Title: title}
			for _, t := range fr.Texts {
				if len(b.Items) == MaxReportTexts {
					break
				}
				b.Items = append(b.Items, clip(t, MaxReportTextRunes))
			}
			b.More = fr.Count - len(b.Items)
			if b.More < 0 {
				b.More = 0
			}
			out = append(out, b)
		default:
			out = append(out, Block{Kind: KindStats, Title: title, Rows: [][]string{{l.Responses, strconv.Itoa(fr.Count)}}})
		}
	}
	return out
}

func leaderboardBlocks(r *live.Results) []Block {
	bars := make([]Bar, 0, len(r.Leaderboard))
	for _, e := range r.Leaderboard {
		bars = append(bars, Bar{Label: fmt.Sprintf("%d. %s", e.Rank, clip(e.Nickname, model.MaxNicknameRune)), Value: float64(e.Score), Display: strconv.Itoa(e.Score)})
	}
	return []Block{barsBlock("", bars, 0)}
}

// singleSeries lists the data chart types drawn from the first series.
var singleSeries = map[string]bool{"bar": true, "column": true, "pie": true, "donut": true, "funnel": true, "gauge": true, "waterfall": true,
	"lollipop": true, "treemap": true}

// dataChartBlocks draws a content slide's chart: single-series charts as
// bars or columns, histograms as columns of their bins, box plots as box
// plots with a table of their figures, and everything else as a table.
func dataChartBlocks(c *model.DataChart, lang string) []Block {
	title := clip(c.Title, model.MaxChartTitleRunes)
	unit := clip(c.Unit, model.MaxChartUnitRunes)
	switch {
	case c.Type == "histogram" && len(c.Series) > 0:
		return histogramBlocks(c, title, lang)
	case c.Type == "box_plot" && len(c.Series) > 0:
		return boxPlotBlocks(c, title, unit, lang)
	}
	if singleSeries[c.Type] && len(c.Series) > 0 {
		var bars []Bar
		maxV := 0.0
		for i, lb := range c.Labels {
			if i >= len(c.Series[0].Values) {
				break
			}
			v := c.Series[0].Values[i]
			d := numText(v)
			if unit != "" {
				d += " " + unit
			}
			bars = append(bars, Bar{Label: clip(lb, model.MaxChartLabelRunes), Value: math.Abs(v), Display: d})
			maxV = math.Max(maxV, math.Abs(v))
		}
		kind := KindBars
		if c.Type == "column" || c.Type == "waterfall" {
			kind = KindColumns
		}
		b := barsBlock(title, bars, maxV)
		b.Kind = kind
		return []Block{b}
	}
	t := Block{Kind: KindTable, Title: title, Head: []string{""}}
	for i, s := range c.Series {
		if i+1 >= MaxReportCols {
			break
		}
		t.Head = append(t.Head, clip(s.Name, model.MaxChartLabelRunes))
	}
	for i, lb := range c.Labels {
		if len(t.Rows) == MaxReportRows {
			t.More = len(c.Labels) - MaxReportRows
			break
		}
		row := []string{clip(lb, model.MaxChartLabelRunes)}
		for j := 1; j < len(t.Head); j++ {
			v := ""
			if i < len(c.Series[j-1].Values) {
				v = numText(c.Series[j-1].Values[i])
			}
			row = append(row, v)
		}
		t.Rows = append(t.Rows, row)
	}
	return []Block{t}
}

// questionBlocks lists the top Q&A questions by votes (visible and
// answered only, without author names).
func questionBlocks(qs []live.QuestionView, l Labels) []Block {
	var list []live.QuestionView
	for _, q := range qs {
		if q.Status == store.StatusVisible || q.Status == store.StatusAnswered {
			list = append(list, q)
		}
	}
	if len(list) == 0 {
		return nil
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Votes > list[j].Votes })
	b := Block{Kind: KindTable, Head: []string{l.QA, l.Votes}}
	for _, q := range list {
		if len(b.Rows) == MaxReportQuestions {
			b.More = len(list) - MaxReportQuestions
			break
		}
		b.Rows = append(b.Rows, []string{clip(q.Body, MaxReportTextRunes), strconv.Itoa(q.Votes)})
	}
	return []Block{b}
}

// AddDataTables puts a data table after every chart (bars or columns) of
// the report's pages, so that every figure is also available as text
// (screen readers, copying the numbers). Pages keep at most twice
// MaxReportBlocks blocks.
func AddDataTables(rep *Report) {
	for i := range rep.Slides {
		rs := &rep.Slides[i]
		out := make([]Block, 0, 2*len(rs.Blocks))
		for _, b := range rs.Blocks {
			out = append(out, b)
			if (b.Kind != KindBars && b.Kind != KindColumns) || len(b.Bars) == 0 {
				continue
			}
			t := Block{Kind: KindTable, Head: []string{rep.L.Option, rep.L.Value}, More: b.More}
			for _, x := range b.Bars {
				t.Rows = append(t.Rows, []string{x.Label, x.Display})
			}
			if len(t.Rows) > MaxReportRows {
				t.More += len(t.Rows) - MaxReportRows
				t.Rows = t.Rows[:MaxReportRows]
			}
			out = append(out, t)
		}
		if len(out) > 2*MaxReportBlocks {
			out = out[:2*MaxReportBlocks]
		}
		rs.Blocks = out
	}
}

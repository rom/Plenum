package export

// Export of the exercise types (quadrant brainstorming, prediction,
// before/after, best–worst, pairwise), the confidence rating and the
// extras of two-axis positioning, in sheets and reports.

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// positionScale converts stored matrix positions (0..10) to the 0–100
// scale the app shows.
const positionScale = 10

func posText(v float64) string { return f1(math.Round(v*positionScale*10) / 10) }

// describeExercise renders an answer to an exercise type, or false.
func describeExercise(sl *model.Slide, a model.Answer) (string, bool) {
	lb := labels(sl.Options)
	var out []string
	switch sl.Type {
	case model.Prediction:
		if a.Number != nil {
			return withUnit(*a.Number, sl.Unit), true
		}
		for _, c := range a.Choices {
			out = append(out, lb[c])
		}
	case model.BeforeAfter:
		val := func(v *model.BeforeAfterValue) string {
			switch {
			case v == nil:
				return "–"
			case v.Number != nil:
				return f1(*v.Number)
			}
			return lb[v.Choice]
		}
		return "before: " + val(a.Before) + "; after: " + val(a.After), true
	case model.BestWorst:
		for i, p := range a.Picks {
			out = append(out, fmt.Sprintf("%d. best %s, worst %s", i+1, lb[p.Best], lb[p.Worst]))
		}
	case model.Pairwise:
		for _, p := range a.Pairs {
			out = append(out, fmt.Sprintf("%s vs %s → %s", lb[p.A], lb[p.B], lb[p.Winner]))
		}
	default:
		return "", false
	}
	return strings.Join(out, "; "), true
}

// confidenceSuffix adds the confidence rating to a described answer.
func confidenceSuffix(sl *model.Slide, a model.Answer) string {
	if !sl.Confidence || a.Confidence == 0 {
		return ""
	}
	return fmt.Sprintf(" (confidence %d/%d)", a.Confidence, model.ConfidenceMax)
}

// entryText renders a text entry for the Text answers sheet: quadrant
// notes carry their area.
func entryText(sl *model.Slide, e store.Entry) string {
	if sl.Type == model.QuadrantNotes {
		for _, c := range sl.Categories {
			if c.ID == e.Tag {
				return "[" + c.Label + "] " + e.Body
			}
		}
	}
	return e.Body
}

// summaryExercise returns Summary rows for the exercise types, or false.
func summaryExercise(n string, sl *model.Slide, r *live.Results) ([][]string, bool) {
	t := string(sl.Type)
	row := func(item, count, avg, pct string) []string { return []string{n, t, sl.Title, item, count, avg, pct} }
	var rows [][]string
	switch {
	case len(r.Areas) > 0:
		for _, a := range r.Areas {
			rows = append(rows, row(a.Label, strconv.Itoa(a.Count), "", ""))
		}
	case r.Prediction != nil:
		p := r.Prediction
		for _, o := range p.Options {
			item := o.Label
			if o.Correct {
				item += " ✓"
			}
			rows = append(rows, row(item, strconv.Itoa(o.Count), "", f1(o.Percent)))
		}
		if nr := p.Number; nr != nil {
			c := strconv.Itoa(nr.Count)
			rows = append(rows, row("Mean", c, withUnit(nr.Mean, sl.Unit), ""), row("Median", c, withUnit(nr.Median, sl.Unit), ""))
			if nr.Correct != nil {
				rows = append(rows, row("Actual value", "", withUnit(*nr.Correct, sl.Unit), ""))
			}
		}
		if p.Right != nil {
			rows = append(rows, row("Predicted correctly", strconv.Itoa(*p.Right), "", f1(percentOf(*p.Right, p.Count))))
		}
		rows = append(rows, row("Reflections", strconv.Itoa(p.Reflections), "", ""))
	case r.Shift != nil:
		sh := r.Shift
		for _, ph := range []struct {
			name string
			d    live.PhaseDist
		}{{"Before", sh.Before}, {"After", sh.After}} {
			for i, c := range ph.d.Counts {
				rows = append(rows, row(ph.name+": "+bucketLabel(sl, i), strconv.Itoa(c), "", f1(percentOf(c, ph.d.Count))))
			}
			if ph.d.Mean != nil {
				rows = append(rows, row(ph.name+": mean", strconv.Itoa(ph.d.Count), f1(*ph.d.Mean), ""))
			}
			if ph.d.Correct != nil {
				rows = append(rows, row(ph.name+": correct ✓", strconv.Itoa(*ph.d.Correct), "", f1(percentOf(*ph.d.Correct, ph.d.Count))))
			}
		}
		rows = append(rows, row("Answered both", strconv.Itoa(sh.Paired), "", ""))
		if sh.Suppressed || sh.Paired < sh.MinGroup {
			rows = append(rows, row(fmt.Sprintf("Changes hidden (fewer than %d)", sh.MinGroup), "", "", ""))
		}
		for _, x := range []struct {
			name string
			v    *int
		}{{"Changed", sh.Changed}, {"Up", sh.Up}, {"Same", sh.Same}, {"Down", sh.Down}} {
			if x.v != nil {
				rows = append(rows, row(x.name, strconv.Itoa(*x.v), "", f1(percentOf(*x.v, sh.Paired))))
			}
		}
		if sh.MeanShift != nil {
			rows = append(rows, row("Mean change", strconv.Itoa(sh.Paired), f1(*sh.MeanShift), ""))
		}
	case len(r.BestWorst) > 0:
		for _, b := range r.BestWorst {
			rows = append(rows, row(fmt.Sprintf("%s (best %d, worst %d)", b.Label, b.Best, b.Worst), strconv.Itoa(b.Shown), f1(b.Score), ""))
		}
	case len(r.Pairwise) > 0:
		for _, p := range r.Pairwise {
			rows = append(rows, row(fmt.Sprintf("%s (%d of %d)", p.Label, p.Wins, p.Comparisons), strconv.Itoa(p.Comparisons), f1(p.Strength), f1(p.WinRate)))
		}
	default:
		return nil, false
	}
	return rows, true
}

// bucketLabel names a before/after bucket: a scale value or an option.
func bucketLabel(sl *model.Slide, i int) string {
	if sl.Format == model.FormatChoice {
		if i < len(sl.Options) {
			return sl.Options[i].Text()
		}
		return ""
	}
	return strconv.Itoa(sl.ScaleMin + i)
}

// confidenceRows adds the confidence summary to the Summary sheet.
func confidenceRows(n string, sl *model.Slide, r *live.Results) [][]string {
	c := r.Confidence
	if c == nil {
		return nil
	}
	t := string(sl.Type)
	row := func(item, count, avg string) []string { return []string{n, t, sl.Title, item, count, avg, ""} }
	var rows [][]string
	for i, v := range c.Levels {
		rows = append(rows, row(fmt.Sprintf("Confidence %d/%d", i+1, model.ConfidenceMax), strconv.Itoa(v), ""))
	}
	lb := labels(sl.Options)
	for _, o := range c.Options {
		if o.Count > 0 {
			rows = append(rows, row("Confidence: "+lb[o.ID], strconv.Itoa(o.Count), f1(o.Mean)))
		}
	}
	if g := c.Grid; g != nil {
		rows = append(rows, row("Confident and correct", strconv.Itoa(g.ConfidentRight), ""), row("Confident but wrong", strconv.Itoa(g.ConfidentWrong), ""),
			row("Unsure but correct", strconv.Itoa(g.UnsureRight), ""), row("Unsure and wrong", strconv.Itoa(g.UnsureWrong), ""))
	}
	return rows
}

// exerciseLabel holds report texts for the exercise types in a language.
type exerciseLabel struct {
	Before, After, Paired, Hidden, Up, Same, Down, Changed, MeanShift, Predicted, Reflections, Actual,
	BestWorst, Best, Worst, WinRate, Strength, Notes, Confidence, ConfRight, ConfWrong, UnsureRight, UnsureWrong,
	Spread, Quadrants string
}

var exerciseLabels = map[string]exerciseLabel{
	"en": {"Before", "After", "Answered both", "Changes are hidden for fewer than %d participants", "Up", "Unchanged", "Down", "Changed",
		"Mean change", "Predicted correctly", "Reflections", "Actual answer", "Best − worst", "Best", "Worst", "Win rate", "Strength",
		"Notes", "Confidence", "Confident and correct", "Confident but wrong", "Unsure but correct", "Unsure and wrong",
		"Middle half (x, y)", "Placements per quadrant"},
	"sv": {"Före", "Efter", "Svarade båda gångerna", "Förändringar döljs för färre än %d deltagare", "Upp", "Oförändrat", "Ner", "Ändrade",
		"Genomsnittlig förändring", "Förutsade rätt", "Reflektioner", "Verkligt svar", "Bäst − sämst", "Bäst", "Sämst", "Vinstandel", "Styrka",
		"Lappar", "Säkerhet", "Säker och rätt", "Säker men fel", "Osäker men rätt", "Osäker och fel",
		"Mittersta hälften (x, y)", "Placeringar per kvadrant"},
	"nb": {"Før", "Etter", "Svarte begge gangene", "Endringer skjules for færre enn %d deltakere", "Opp", "Uendret", "Ned", "Endret",
		"Gjennomsnittlig endring", "Forutså riktig", "Refleksjoner", "Faktisk svar", "Best − dårligst", "Best", "Dårligst", "Vinnerandel", "Styrke",
		"Lapper", "Sikkerhet", "Sikker og riktig", "Sikker men feil", "Usikker men riktig", "Usikker og feil",
		"Midterste halvdel (x, y)", "Plasseringer per kvadrant"},
	"da": {"Før", "Efter", "Svarede begge gange", "Ændringer skjules for færre end %d deltagere", "Op", "Uændret", "Ned", "Ændret",
		"Gennemsnitlig ændring", "Forudsagde rigtigt", "Refleksioner", "Faktisk svar", "Bedst − dårligst", "Bedst", "Dårligst", "Vinderandel", "Styrke",
		"Sedler", "Sikkerhed", "Sikker og rigtig", "Sikker men forkert", "Usikker men rigtig", "Usikker og forkert",
		"Midterste halvdel (x, y)", "Placeringer pr. kvadrant"},
	"fi": {"Ennen", "Jälkeen", "Vastasi molemmilla kerroilla", "Muutokset piilotetaan, jos osallistujia on alle %d", "Ylös", "Ennallaan", "Alas", "Muuttui",
		"Keskimääräinen muutos", "Ennusti oikein", "Pohdinnat", "Todellinen vastaus", "Paras − huonoin", "Paras", "Huonoin", "Voittoprosentti", "Vahvuus",
		"Laput", "Varmuus", "Varma ja oikein", "Varma mutta väärin", "Epävarma mutta oikein", "Epävarma ja väärin",
		"Keskimmäinen puolikas (x, y)", "Sijoitukset neljänneksittäin"},
}

func exerciseLabelsFor(lang string) exerciseLabel {
	if l, ok := exerciseLabels[lang]; ok {
		return l
	}
	return exerciseLabels["en"]
}

// exerciseBlocks returns report blocks for the exercise types, or false.
func exerciseBlocks(sl *model.Slide, r *live.Results, rl Labels, lang string) ([]Block, bool) {
	l := exerciseLabelsFor(lang)
	switch {
	case len(r.Areas) > 0:
		t := Block{Kind: KindTable, Head: []string{l.Notes, rl.Count}}
		var out []Block
		for _, a := range r.Areas {
			t.Rows = append(t.Rows, []string{clip(a.Label, 60), strconv.Itoa(a.Count)})
			list := Block{Kind: KindList, Title: clip(a.Label, 60)}
			n := 0
			for _, e := range r.Entries {
				if e.Area != a.ID || (e.Status != "" && e.Status != store.StatusVisible) {
					continue
				}
				n++
				if len(list.Items) < MaxReportTexts {
					list.Items = append(list.Items, clip(e.Body, MaxReportTextRunes))
				}
			}
			list.More = n - len(list.Items)
			if n > 0 {
				out = append(out, list)
			}
		}
		return append([]Block{t}, out...), true
	case r.Prediction != nil:
		p := r.Prediction
		var out []Block
		if len(p.Options) > 0 {
			bars := make([]Bar, len(p.Options))
			for i, o := range p.Options {
				bars[i] = Bar{Label: clip(o.Label, model.MaxLabelRunes), Value: o.Percent, Display: fmt.Sprintf("%d (%s)", o.Count, pct(o.Percent)), Highlight: o.Correct}
			}
			out = append(out, barsBlock("", bars, 100))
		}
		if p.Number != nil {
			out = append(out, numberBlocks(sl, p.Number, rl)...)
		}
		st := Block{Kind: KindStats}
		if p.Right != nil {
			st.Rows = append(st.Rows, []string{l.Predicted, fmt.Sprintf("%d (%s)", *p.Right, pct(percentOf(*p.Right, p.Count)))})
		}
		st.Rows = append(st.Rows, []string{l.Reflections, strconv.Itoa(p.Reflections)})
		out = append(out, st)
		if sl.Explanation != "" {
			out = append(out, Block{Kind: KindList, Title: l.Actual, Items: []string{clip(sl.Explanation, MaxReportTextRunes*2)}})
		}
		list := Block{Kind: KindList, Title: l.Reflections}
		n := 0
		for _, e := range r.Entries {
			if e.Status != "" && e.Status != store.StatusVisible {
				continue
			}
			n++
			if len(list.Items) < MaxReportTexts {
				list.Items = append(list.Items, clip(e.Body, MaxReportTextRunes))
			}
		}
		list.More = n - len(list.Items)
		if n > 0 {
			out = append(out, list)
		}
		return out, true
	case r.Shift != nil:
		sh := r.Shift
		t := Block{Kind: KindTable, Head: []string{"", l.Before, l.After}}
		for i := range sh.Before.Counts {
			t.Rows = append(t.Rows, []string{clip(bucketLabel(sl, i), 60), strconv.Itoa(sh.Before.Counts[i]), strconv.Itoa(sh.After.Counts[i])})
		}
		if sh.Before.Mean != nil && sh.After.Mean != nil {
			t.Rows = append(t.Rows, []string{rl.Mean, numText(*sh.Before.Mean), numText(*sh.After.Mean)})
		}
		if sh.Before.Correct != nil && sh.After.Correct != nil {
			t.Rows = append(t.Rows, []string{rl.Correct, strconv.Itoa(*sh.Before.Correct), strconv.Itoa(*sh.After.Correct)})
		}
		st := Block{Kind: KindStats, Rows: [][]string{{l.Paired, strconv.Itoa(sh.Paired)}}}
		if sh.Changed == nil {
			st.Rows = append(st.Rows, []string{l.Changed, fmt.Sprintf(l.Hidden, sh.MinGroup)})
		}
		for _, x := range []struct {
			name string
			v    *int
		}{{l.Changed, sh.Changed}, {l.Up, sh.Up}, {l.Same, sh.Same}, {l.Down, sh.Down}} {
			if x.v != nil {
				st.Rows = append(st.Rows, []string{x.name, fmt.Sprintf("%d (%s)", *x.v, pct(percentOf(*x.v, sh.Paired)))})
			}
		}
		if sh.MeanShift != nil {
			st.Rows = append(st.Rows, []string{l.MeanShift, numText(*sh.MeanShift)})
		}
		return []Block{t, st}, true
	case len(r.BestWorst) > 0:
		bars := make([]Bar, 0, len(r.BestWorst))
		t := Block{Kind: KindTable, Head: []string{rl.Option, l.Best, l.Worst, l.BestWorst}}
		for _, b := range r.BestWorst {
			bars = append(bars, Bar{Label: clip(b.Label, 80), Value: b.Score + 1, Display: numText(b.Score)})
			if len(t.Rows) < MaxReportRows {
				t.Rows = append(t.Rows, []string{clip(b.Label, 60), strconv.Itoa(b.Best), strconv.Itoa(b.Worst), numText(b.Score)})
			}
		}
		return []Block{barsBlock(l.BestWorst+" (−1…1)", bars, 2), t}, true
	case len(r.Pairwise) > 0:
		bars := make([]Bar, 0, len(r.Pairwise))
		for i, p := range r.Pairwise {
			bars = append(bars, Bar{Label: fmt.Sprintf("%d. %s", i+1, clip(p.Label, 80)), Value: p.Strength,
				Display: fmt.Sprintf("%s · %s %s", pct(p.Strength), l.WinRate, pct(p.WinRate))})
		}
		return []Block{barsBlock(l.Strength, bars, 0)}, true
	}
	return nil, false
}

// confidenceBlocks adds the confidence rating to a report slide.
func confidenceBlocks(r *live.Results, lang string) []Block {
	c := r.Confidence
	if c == nil || c.Rated == 0 {
		return nil
	}
	l := exerciseLabelsFor(lang)
	cols := Block{Kind: KindColumns, Title: l.Confidence}
	for i, v := range c.Levels {
		cols.Bars = append(cols.Bars, Bar{Label: strconv.Itoa(i + 1), Value: float64(v), Display: strconv.Itoa(v)})
		cols.Max = max(cols.Max, float64(v))
	}
	out := []Block{cols}
	if g := c.Grid; g != nil {
		out = append(out, Block{Kind: KindStats, Rows: [][]string{
			{l.ConfRight, strconv.Itoa(g.ConfidentRight)}, {l.ConfWrong, strconv.Itoa(g.ConfidentWrong)},
			{l.UnsureRight, strconv.Itoa(g.UnsureRight)}, {l.UnsureWrong, strconv.Itoa(g.UnsureWrong)}}})
	}
	return out
}

// positioningBlocks adds the spread and quadrant counts of a two-axis
// positioning slide to its report.
func positioningBlocks(sl *model.Slide, r *live.Results, rl Labels, lang string) []Block {
	if sl.Type != model.Matrix || len(r.Matrix) == 0 {
		return nil
	}
	l := exerciseLabelsFor(lang)
	t := Block{Kind: KindTable, Head: []string{rl.Option, clip(sl.XLabel, 30), clip(sl.YLabel, 30), l.Spread, rl.Count}}
	for _, m := range r.Matrix {
		if len(t.Rows) == MaxReportRows {
			t.More = len(r.Matrix) - MaxReportRows
			break
		}
		if m.Count == 0 {
			continue
		}
		t.Rows = append(t.Rows, []string{clip(m.Label, 60), posText(m.X), posText(m.Y),
			fmt.Sprintf("%s–%s, %s–%s", posText(m.XQ1), posText(m.XQ3), posText(m.YQ1), posText(m.YQ3)), strconv.Itoa(m.Count)})
	}
	out := []Block{t}
	if r.Plane != nil && len(sl.Quadrants) == 4 {
		st := Block{Kind: KindStats, Title: l.Quadrants}
		for i, q := range sl.Quadrants {
			if i < len(r.Plane.Quadrants) {
				st.Rows = append(st.Rows, []string{clip(q, 60), strconv.Itoa(r.Plane.Quadrants[i])})
			}
		}
		out = append(out, st)
	}
	return out
}

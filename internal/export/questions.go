package export

// Export of the yes/no, NPS, fill-in-the-blanks and categorise polls and
// of the quiz variants (typed answers, order, number guess, matching
// pairs, categorisation, graded free text, pin on image), in sheets and
// reports.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// describeQuestion renders an answer to one of the new types, or false.
func describeQuestion(sl *model.Slide, a model.Answer) (string, bool) {
	switch {
	case sl.Type == model.NPS:
		if a.Number != nil {
			return f1(*a.Number), true
		}
		return "", true
	case sl.Type == model.FillBlanks:
		return model.ClozeText(sl.Cloze, a.Blanks), true
	case sl.Type == model.Categorize:
		return model.QuizAnswerText(&model.Slide{Type: model.Quiz, QuizKind: model.QuizCategorize, Options: sl.Options, Categories: sl.Categories}, a), true
	case sl.Type == model.Quiz && sl.QuizKind != model.QuizChoice:
		out := model.QuizAnswerText(sl, a)
		if g := a.Grade; g != nil {
			out += " [" + gradeText(g) + "]"
		}
		return out, true
	}
	return "", false
}

func gradeText(g *model.Grade) string {
	s := g.Status
	if g.Auto {
		s += ", auto"
	}
	if g.Comment != "" {
		s += ": " + g.Comment
	}
	return s
}

// summaryQuestion returns Summary rows for the new types, or false.
func summaryQuestion(n string, sl *model.Slide, r *live.Results) ([][]string, bool) {
	t := string(sl.Type)
	if sl.Type == model.Quiz && sl.QuizKind != model.QuizChoice {
		t += ":" + sl.QuizKind
	}
	row := func(item, count, avg, pct string) []string { return []string{n, t, sl.Title, item, count, avg, pct} }
	var rows [][]string
	switch {
	case r.NPS != nil:
		x := r.NPS
		c := strconv.Itoa(x.Count)
		rows = append(rows, row("NPS", c, strconv.Itoa(x.Score), ""), row("Average", c, f1(x.Average), ""))
		for _, g := range []struct {
			name string
			v    int
		}{{"Promoters (9-10)", x.Promoters}, {"Passives (7-8)", x.Passives}, {"Detractors (0-6)", x.Detractors}} {
			rows = append(rows, row(g.name, strconv.Itoa(g.v), "", f1(percentOf(g.v, x.Count))))
		}
	case len(r.Blanks) > 0:
		for _, b := range r.Blanks {
			for _, w := range b.Words {
				rows = append(rows, row(fmt.Sprintf("Blank %d: %s", b.Index+1, w.Text), strconv.Itoa(w.Count), "", f1(percentOf(w.Count, b.Count))))
			}
		}
	case len(r.Sorted) > 0:
		for _, it := range r.Sorted {
			for j, c := range sl.Categories {
				if j >= len(it.Counts) {
					break
				}
				item := it.Label + " → " + c.Label
				if it.Match == c.ID {
					item += " ✓"
				}
				rows = append(rows, row(item, strconv.Itoa(it.Counts[j]), "", f1(percentOf(it.Counts[j], it.Count))))
			}
		}
	case r.Quiz != nil:
		q := r.Quiz
		for _, a := range q.Answers {
			item := a.Text
			if a.Correct {
				item += " ✓"
			}
			rows = append(rows, row(item, strconv.Itoa(a.Count), "", ""))
		}
		for _, it := range q.Items {
			item := it.Label
			if it.Match != "" {
				item += " → " + it.Match
			}
			avg := ""
			if it.AvgPosition > 0 {
				avg = "position " + f1(it.AvgPosition)
			}
			rows = append(rows, row(item, strconv.Itoa(it.Right), avg, ""))
		}
		if q.Correct != nil {
			rows = append(rows, row("Correct ✓", strconv.Itoa(*q.Correct), "", f1(percentOf(*q.Correct, r.Respondents))))
		}
		if q.Partial != nil && *q.Partial > 0 {
			rows = append(rows, row("Partly correct", strconv.Itoa(*q.Partial), "", f1(percentOf(*q.Partial, r.Respondents))))
		}
		if sl.QuizKind == model.QuizGraded {
			rows = append(rows, row("Not graded yet", strconv.Itoa(q.Pending), "", ""))
		}
		if sl.QuizKind == model.QuizPin {
			for i, n := range q.AreaHits {
				if i < len(sl.Areas) {
					rows = append(rows, row(fmt.Sprintf("Area %d: %s ✓", i+1, model.AreaText(sl.Areas[i])), strconv.Itoa(n), "", f1(percentOf(n, r.Respondents))))
				}
			}
			if q.Correct != nil {
				out := r.Respondents - *q.Correct
				rows = append(rows, row("Outside every area", strconv.Itoa(out), "", f1(percentOf(out, r.Respondents))))
			}
		}
		if len(rows) == 0 {
			rows = append(rows, row("", strconv.Itoa(r.Respondents), "", ""))
		}
	default:
		return nil, false
	}
	return rows, true
}

func percentOf(v, total int) float64 {
	if total <= 0 {
		return 0
	}
	return float64(int(1000*float64(v)/float64(total)+0.5)) / 10
}

// correctText describes the correct answer of a quiz question for the
// Summary sheet and reports.
func correctText(sl *model.Slide) string {
	switch sl.QuizKind {
	case model.QuizChoice, model.QuizTrueFalse:
		lb := labels(sl.Options)
		var out []string
		for _, c := range sl.Correct {
			out = append(out, lb[c])
		}
		return strings.Join(out, "; ")
	case model.QuizTypeAnswer, model.QuizGraded:
		return strings.Join(sl.Accepted, "; ")
	case model.QuizOrder:
		ids := make([]string, len(sl.Options))
		for i, o := range sl.Options {
			ids[i] = o.ID
		}
		return model.QuizAnswerText(sl, model.Answer{Order: ids})
	case model.QuizNumber:
		if sl.CorrectValue != nil {
			return withUnit(*sl.CorrectValue, sl.Unit)
		}
	case model.QuizMatch, model.QuizCategorize:
		b := map[string]string{}
		for _, o := range sl.Options {
			b[o.ID] = o.Match
			if sl.QuizKind == model.QuizMatch {
				b[o.ID] = o.ID
			}
		}
		return model.QuizAnswerText(sl, model.Answer{Buckets: b})
	case model.QuizPin:
		out := make([]string, len(sl.Areas))
		for i, a := range sl.Areas {
			out[i] = model.AreaText(a)
		}
		return strings.Join(out, "; ")
	}
	return ""
}

// quizInfoRows adds the correct answer and explanation of a quiz question
// to the Summary sheet.
func quizInfoRows(n string, sl *model.Slide) [][]string {
	if sl.Type != model.Quiz {
		return nil
	}
	t := string(sl.Type)
	var rows [][]string
	if sl.QuizKind != model.QuizChoice {
		if c := correctText(sl); c != "" {
			rows = append(rows, []string{n, t, sl.Title, "Correct answer: " + c, "", "", ""})
		}
	}
	if sl.Explanation != "" {
		rows = append(rows, []string{n, t, sl.Title, "Explanation: " + sl.Explanation, "", "", ""})
	}
	return rows
}

// gradingSheet lists graded free-text answers with their grades.
func gradingSheet(p *model.Presentation, res *store.Results, rounds map[string]int) []Sheet {
	sh := Sheet{Name: "Grading", Rows: [][]string{{"#", "Question", "Participant", "Answer", "Grade", "Points", "Comment", "Time (UTC)"}}}
	if res == nil {
		return nil
	}
	idx := map[string]int{}
	for i, sl := range p.Slides {
		idx[sl.ID] = i
	}
	rs := append([]store.Response(nil), res.Responses...)
	sort.SliceStable(rs, func(i, j int) bool { return idx[rs[i].SlideID] < idx[rs[j].SlideID] })
	for _, r := range rs {
		sl, i := p.SlideByID(r.SlideID)
		if sl == nil || !sl.IsQuiz(model.QuizGraded) || r.Round != rounds[r.SlideID] {
			continue
		}
		status, comment := "pending", ""
		if g := r.Answer.Grade; g != nil {
			status, comment = g.Status, g.Comment
			if g.Auto {
				status += " (auto)"
			}
		}
		sh.Rows = append(sh.Rows, []string{strconv.Itoa(i + 1), sl.Title, pseudonym(p.ID, r.ParticipantID), r.Answer.Text,
			status, strconv.Itoa(r.Score), comment, ts(r.CreatedAt)})
	}
	if len(sh.Rows) == 1 {
		return nil
	}
	return []Sheet{sh}
}

// questionLabel holds report texts for the new types in a language.
type questionLabel struct {
	NPS, Promoters, Passives, Detractors, Blank, Correct, Partial, Pending, Explanation, Position string
	// Pin quiz: a correct area, the column of pins in it, and pins
	// outside every area.
	Area, Pins, Outside string
}

var questionLabels = map[string]questionLabel{
	"en": {"Net Promoter Score", "Promoters", "Passives", "Detractors", "Blank %d", "Correct", "Partly correct", "Not graded yet", "Explanation", "Average position",
		"Correct area %d", "Pins", "Outside every area"},
	"sv": {"Net Promoter Score", "Ambassadörer", "Passiva", "Kritiker", "Lucka %d", "Rätt", "Delvis rätt", "Ej rättade", "Förklaring", "Medelplacering",
		"Rätt område %d", "Nålar", "Utanför alla områden"},
	"nb": {"Net Promoter Score", "Ambassadører", "Passive", "Kritikere", "Luke %d", "Riktig", "Delvis riktig", "Ikke vurdert", "Forklaring", "Gjennomsnittlig plassering",
		"Riktig område %d", "Nåler", "Utenfor alle områder"},
	"da": {"Net Promoter Score", "Ambassadører", "Passive", "Kritikere", "Hul %d", "Rigtigt", "Delvist rigtigt", "Ikke bedømt", "Forklaring", "Gennemsnitlig placering",
		"Rigtigt område %d", "Nåle", "Uden for alle områder"},
	"fi": {"Net Promoter Score", "Suosittelijat", "Passiiviset", "Arvostelijat", "Aukko %d", "Oikein", "Osittain oikein", "Arvioimatta", "Selitys", "Keskimääräinen sijoitus",
		"Oikea alue %d", "Merkit", "Kaikkien alueiden ulkopuolella"},
}

// newTypeBlocks returns report blocks for the new types, or false.
func newTypeBlocks(sl *model.Slide, r *live.Results, rl Labels, lang string) ([]Block, bool) {
	l, ok := questionLabels[lang]
	if !ok {
		l = questionLabels["en"]
	}
	switch {
	case r.NPS != nil:
		x := r.NPS
		cols := Block{Kind: KindColumns}
		for v, c := range x.Histogram {
			cols.Bars = append(cols.Bars, Bar{Label: strconv.Itoa(v), Value: float64(c), Display: strconv.Itoa(c), Highlight: v >= 9})
			cols.Max = max(cols.Max, float64(c))
		}
		stats := Block{Kind: KindStats, Rows: [][]string{{l.NPS, strconv.Itoa(x.Score)}, {rl.Average, numText(x.Average)},
			{l.Promoters, fmt.Sprintf("%d (%s)", x.Promoters, pct(percentOf(x.Promoters, x.Count)))},
			{l.Passives, fmt.Sprintf("%d (%s)", x.Passives, pct(percentOf(x.Passives, x.Count)))},
			{l.Detractors, fmt.Sprintf("%d (%s)", x.Detractors, pct(percentOf(x.Detractors, x.Count)))}}}
		return []Block{cols, stats}, true
	case len(r.Blanks) > 0:
		var out []Block
		for _, b := range r.Blanks {
			wb := Block{Kind: KindWords, Title: fmt.Sprintf(l.Blank, b.Index+1), Words: b.Words, Layout: sl.CloudLayout, Seed: fmt.Sprintf("%s/%d", sl.ID, b.Index)}
			if len(wb.Words) > MaxReportWords/2 {
				wb.More = len(wb.Words) - MaxReportWords/2
				wb.Words = wb.Words[:MaxReportWords/2]
			}
			if len(wb.Words) > 0 {
				out = append(out, wb)
			}
		}
		return out, true
	case len(r.Sorted) > 0:
		t := Block{Kind: KindTable, Head: []string{""}}
		for _, c := range sl.Categories {
			t.Head = append(t.Head, clip(c.Label, 40))
		}
		for _, it := range r.Sorted {
			if len(t.Rows) == MaxReportRows {
				t.More = len(r.Sorted) - MaxReportRows
				break
			}
			row := []string{clip(it.Label, 60)}
			for j, c := range sl.Categories {
				cell := ""
				if j < len(it.Counts) {
					cell = strconv.Itoa(it.Counts[j])
				}
				if it.Match == c.ID {
					cell += " ✓"
				}
				row = append(row, cell)
			}
			t.Rows = append(t.Rows, row)
		}
		return append([]Block{t}, quizStats(sl, r, l)...), true
	case r.Quiz != nil:
		var out []Block
		q := r.Quiz
		if len(q.Answers) > 0 {
			bars := make([]Bar, 0, len(q.Answers))
			for _, a := range q.Answers {
				bars = append(bars, Bar{Label: clip(a.Text, 80), Value: float64(a.Count), Display: strconv.Itoa(a.Count), Highlight: a.Correct})
			}
			out = append(out, barsBlock(rl.Answers, bars, 0))
		}
		if len(q.Items) > 0 {
			bars := make([]Bar, 0, len(q.Items))
			for i, it := range q.Items {
				label := it.Label
				if sl.QuizKind == model.QuizOrder {
					label = fmt.Sprintf("%d. %s", i+1, it.Label)
				}
				if it.Match != "" {
					label += " → " + it.Match
				}
				bars = append(bars, Bar{Label: clip(label, 80), Value: percentOf(it.Right, r.Respondents), Display: fmt.Sprintf("%d (%s)", it.Right, pct(percentOf(it.Right, r.Respondents)))})
			}
			out = append(out, barsBlock(l.Correct, bars, 100))
		}
		if r.Number != nil {
			out = append(out, numberBlocks(sl, r.Number, rl)...)
		}
		if sl.QuizKind == model.QuizPin {
			out = append(out, pinQuizBlocks(sl, r, l)...)
		}
		return append(out, quizStats(sl, r, l)...), true
	}
	return nil, false
}

// pinQuizBlocks shows the pins of a pin quiz as a plot and how many
// landed in each correct area.
func pinQuizBlocks(sl *model.Slide, r *live.Results, l questionLabel) []Block {
	q := r.Quiz
	var out []Block
	if len(q.Pins) > 0 {
		b := Block{Kind: KindPlot}
		for _, pt := range q.Pins {
			if len(b.Points) == MaxReportPoints {
				b.More = len(q.Pins) - MaxReportPoints
				break
			}
			b.Points = append(b.Points, PlotPoint{X: pt.X, Y: 1 - pt.Y})
		}
		out = append(out, b)
	}
	if len(q.AreaHits) > 0 {
		t := Block{Kind: KindTable, Head: []string{"", l.Pins}}
		for i, n := range q.AreaHits {
			if i < len(sl.Areas) {
				t.Rows = append(t.Rows, []string{fmt.Sprintf(l.Area, i+1) + " ✓", fmt.Sprintf("%d (%s)", n, pct(percentOf(n, r.Respondents)))})
			}
		}
		if q.Correct != nil {
			n := r.Respondents - *q.Correct
			t.Rows = append(t.Rows, []string{l.Outside, fmt.Sprintf("%d (%s)", n, pct(percentOf(n, r.Respondents)))})
		}
		out = append(out, t)
	}
	return out
}

// quizStats lists how many answered correctly and the explanation.
func quizStats(sl *model.Slide, r *live.Results, l questionLabel) []Block {
	if sl.Type != model.Quiz || r.Quiz == nil {
		return nil
	}
	st := Block{Kind: KindStats}
	if q := r.Quiz; q.Correct != nil {
		st.Rows = append(st.Rows, []string{l.Correct, fmt.Sprintf("%d (%s)", *q.Correct, pct(percentOf(*q.Correct, r.Respondents)))})
		if q.Partial != nil && *q.Partial > 0 {
			st.Rows = append(st.Rows, []string{l.Partial, strconv.Itoa(*q.Partial)})
		}
	}
	if sl.QuizKind == model.QuizGraded {
		st.Rows = append(st.Rows, []string{l.Pending, strconv.Itoa(r.Quiz.Pending)})
	}
	var out []Block
	if len(st.Rows) > 0 {
		out = append(out, st)
	}
	return out
}

// explanationBlock shows a quiz question's explanation in reports.
func explanationBlock(sl *model.Slide, lang string) []Block {
	if sl.Type != model.Quiz || sl.Explanation == "" {
		return nil
	}
	l, ok := questionLabels[lang]
	if !ok {
		l = questionLabels["en"]
	}
	return []Block{{Kind: KindList, Title: l.Explanation, Items: []string{clip(sl.Explanation, MaxReportTextRunes*2)}}}
}

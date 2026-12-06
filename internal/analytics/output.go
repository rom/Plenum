package analytics

// Spreadsheet sheets and report pages of breakdowns and insights. They are
// built from the already suppressed Breakdown and Insights values, so
// every output shows exactly what the JSON API shows.

import (
	"fmt"
	"strconv"

	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
	"github.com/rom/plenum/internal/wordgroup"
)

// Labels are the fixed texts of breakdown and insight outputs.
type Labels struct {
	Breakdown, By, Group, N, Count, RowPct, ColPct, Mean, Median, NPS, NoAnswer, Other, Total, Merged,
	SourceOnly, TargetOnly, Suppressed, MinGroup, Session, Question, Respondents, ResponseRate, Retention,
	DropOff, Seconds, Difficulty, Discrimination, Quality, Timeline, Time, Joins, Answers, QA, Questions,
	Answered, AnsweredRate, Pending, Hidden, Upvotes, MeanUpvotes, Votes, Participants, SmallGroup, Summary, Sessions, Themes, AIInsights string
}

var outText = map[string]Labels{
	"en": {"Breakdown", "by", "Group", "Participants", "Count", "Row %", "Column %", "Mean", "Median", "NPS", "No answer", "Other (small groups)", "Total", "Merged groups",
		"Answered only the grouping question", "Answered only the question", "Hidden: fewer than %d participants in total", "Minimum group size", "Session", "Question", "Respondents", "Response rate %", "Of first question %",
		"Drop-off (points)", "Time to answer (median s)", "Correct %", "Discrimination", "Question quality", "Participation over time", "Time (UTC)", "Joins", "Answers", "Q&A", "Questions",
		"Answered", "Answered %", "Pending", "Hidden", "Upvotes", "Upvotes per question", "Votes", "Participants", "Hidden: fewer than %d participants", "Summary", "Sessions", "Themes", "AI insights"},
	"sv": {"Nedbrytning", "per", "Grupp", "Deltagare", "Antal", "Rad %", "Kolumn %", "Medelvärde", "Median", "NPS", "Inget svar", "Övriga (små grupper)", "Totalt", "Sammanslagna grupper",
		"Svarade bara på grupperingsfrågan", "Svarade bara på frågan", "Dolt: färre än %d deltagare totalt", "Minsta gruppstorlek", "Tillfälle", "Fråga", "Svarande", "Svarsfrekvens %", "Av första frågan %",
		"Bortfall (procentenheter)", "Svarstid (median s)", "Rätt %", "Diskrimination", "Frågekvalitet", "Deltagande över tid", "Tid (UTC)", "Anslutningar", "Svar", "Frågor", "Frågor",
		"Besvarade", "Besvarade %", "Väntande", "Dolda", "Röster", "Röster per fråga", "Röster", "Deltagare", "Dolt: färre än %d deltagare", "Sammanfattning", "Tillfällen", "Teman", "AI-insikter"},
	"nb": {"Nedbrytning", "etter", "Gruppe", "Deltakere", "Antall", "Rad %", "Kolonne %", "Gjennomsnitt", "Median", "NPS", "Ikke svart", "Andre (små grupper)", "Totalt", "Sammenslåtte grupper",
		"Svarte bare på grupperingsspørsmålet", "Svarte bare på spørsmålet", "Skjult: færre enn %d deltakere totalt", "Minste gruppestørrelse", "Økt", "Spørsmål", "Svarende", "Svarprosent %", "Av første spørsmål %",
		"Frafall (prosentpoeng)", "Svartid (median s)", "Riktig %", "Diskriminering", "Spørsmålskvalitet", "Deltakelse over tid", "Tid (UTC)", "Tilkoblinger", "Svar", "Spørsmål", "Spørsmål",
		"Besvart", "Besvart %", "Venter", "Skjult", "Stemmer", "Stemmer per spørsmål", "Stemmer", "Deltakere", "Skjult: færre enn %d deltakere", "Sammendrag", "Økter", "Temaer", "KI-innsikt"},
	"da": {"Opdeling", "efter", "Gruppe", "Deltagere", "Antal", "Række %", "Kolonne %", "Gennemsnit", "Median", "NPS", "Intet svar", "Andre (små grupper)", "I alt", "Sammenlagte grupper",
		"Svarede kun på grupperingsspørgsmålet", "Svarede kun på spørgsmålet", "Skjult: færre end %d deltagere i alt", "Mindste gruppestørrelse", "Session", "Spørgsmål", "Svarende", "Svarprocent %", "Af første spørgsmål %",
		"Frafald (procentpoint)", "Svartid (median s)", "Rigtige %", "Diskrimination", "Spørgsmålskvalitet", "Deltagelse over tid", "Tid (UTC)", "Tilslutninger", "Svar", "Spørgsmål", "Spørgsmål",
		"Besvaret", "Besvaret %", "Afventer", "Skjult", "Stemmer", "Stemmer pr. spørgsmål", "Stemmer", "Deltagere", "Skjult: færre end %d deltagere", "Sammenfatning", "Sessioner", "Temaer", "AI-indsigter"},
	"fi": {"Erittely", "ryhmittäin:", "Ryhmä", "Osallistujat", "Määrä", "Rivi %", "Sarake %", "Keskiarvo", "Mediaani", "NPS", "Ei vastausta", "Muut (pienet ryhmät)", "Yhteensä", "Yhdistetyt ryhmät",
		"Vastasi vain ryhmittelykysymykseen", "Vastasi vain kysymykseen", "Piilotettu: alle %d osallistujaa yhteensä", "Pienin ryhmäkoko", "Kerta", "Kysymys", "Vastaajat", "Vastausprosentti %", "Ensimmäisestä kysymyksestä %",
		"Pudotus (prosenttiyksikköä)", "Vastausaika (mediaani s)", "Oikein %", "Erottelukyky", "Kysymysten laatu", "Osallistuminen ajan mittaan", "Aika (UTC)", "Liittymiset", "Vastaukset", "Kysymykset", "Kysymykset",
		"Vastattu", "Vastattu %", "Odottaa", "Piilotettu", "Äänet", "Ääniä kysymystä kohden", "Äänet", "Osallistujat", "Piilotettu: alle %d osallistujaa", "Yhteenveto", "Kerrat", "Teemat", "Tekoälyn havainnot"},
}

// OutLabels returns the texts of breakdown, insight and report-builder
// outputs in lang (English when unsupported).
func OutLabels(lang string) Labels { return labelsFor(lang) }

func labelsFor(lang string) Labels {
	if l, ok := outText[lang]; ok {
		return l
	}
	return outText["en"]
}

func f1(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// rowLabel is the display label of a breakdown row.
func (r *BreakdownRow) rowLabel(l Labels) string {
	switch r.Kind {
	case RowNoAnswer:
		return l.NoAnswer
	case RowOther:
		return l.Other
	case RowTotal:
		return l.Total
	}
	return r.Label
}

// mergedText lists the groups merged into Other.
func (r *BreakdownRow) mergedText(l Labels) string {
	s := ""
	for i, m := range r.Merged {
		if m == "" {
			m = l.NoAnswer
		}
		if i > 0 {
			s += ", "
		}
		s += m
	}
	return s
}

// Title is the heading of a breakdown ("Preferred option by Department").
func (b *Breakdown) Title(lang string) string {
	l := labelsFor(lang)
	t := b.Target.Title
	if b.StatementLabel != "" {
		t += ": " + b.StatementLabel
	}
	return t + " " + l.By + " " + b.Source.Title
}

// Sheet is the breakdown as a spreadsheet table: one row per group with
// the participants, then count, row % and column % for every column, and
// mean, median (and NPS) for scale targets.
func (b *Breakdown) Sheet(lang string) export.Sheet {
	l := labelsFor(lang)
	name := textutil.Line(l.Breakdown+" "+strconv.Itoa(b.Target.Number)+"×"+strconv.Itoa(b.Source.Number), 31)
	sh := export.Sheet{Name: name}
	sh.Rows = append(sh.Rows, []string{b.Title(lang)}, []string{l.Session, b.SessionLabel}, []string{l.MinGroup, strconv.Itoa(b.MinGroup)})
	head := []string{l.Group, l.N}
	for _, c := range b.Columns {
		head = append(head, c.Label+" · "+l.Count, c.Label+" · "+l.RowPct, c.Label+" · "+l.ColPct)
	}
	scale := b.Kind == BreakdownScale
	if scale {
		head = append(head, l.Mean, l.Median)
		if b.Target.Type == "nps" {
			head = append(head, l.NPS)
		}
	}
	head = append(head, l.Merged)
	sh.Rows = append(sh.Rows, []string{}, head)
	if b.Suppressed {
		sh.Rows = append(sh.Rows, []string{l.Total, strconv.Itoa(b.Total.N)}, []string{fmt.Sprintf(l.Suppressed, b.MinGroup)})
	} else {
		rows := append(append([]BreakdownRow{}, b.Rows...), b.Total)
		for i := range rows {
			r := &rows[i]
			out := []string{r.rowLabel(l), strconv.Itoa(r.N)}
			for j := range b.Columns {
				out = append(out, strconv.Itoa(r.Counts[j]), f1(r.RowPct[j]), f1(r.ColPct[j]))
			}
			if scale {
				out = append(out, num(r.Mean), num(r.Median))
				if b.Target.Type == "nps" {
					out = append(out, num(r.NPS))
				}
			}
			out = append(out, r.mergedText(l))
			sh.Rows = append(sh.Rows, out)
		}
	}
	sh.Rows = append(sh.Rows, []string{}, []string{l.SourceOnly, strconv.Itoa(b.SourceOnly)}, []string{l.TargetOnly, strconv.Itoa(b.TargetOnly)})
	return sh
}

// ReportSlide is the breakdown as a report page: a data table (counts with
// row percentages) and a bar chart of the row percentages per group.
func (b *Breakdown) ReportSlide(lang string, number int) export.ReportSlide {
	l := labelsFor(lang)
	rs := export.ReportSlide{Number: number, Type: b.Target.Type, Title: textutil.Line(b.Title(lang), 300), Respondents: b.Total.N, ShowCount: true}
	if b.Suppressed {
		rs.Blocks = []export.Block{{Kind: export.KindList, Items: []string{fmt.Sprintf(l.Suppressed, b.MinGroup)}}}
		return rs
	}
	maxCols := export.MaxReportCols - 2
	if b.Kind == BreakdownScale {
		maxCols = export.MaxReportCols - 4
	}
	cols := b.Columns
	more := 0
	if len(cols) > maxCols {
		more = len(cols) - maxCols
		cols = cols[:maxCols]
	}
	tb := export.Block{Kind: export.KindTable, Head: []string{l.Group, l.N}}
	for _, c := range cols {
		tb.Head = append(tb.Head, c.Label)
	}
	if b.Kind == BreakdownScale {
		tb.Head = append(tb.Head, l.Mean, l.Median)
	}
	rows := append(append([]BreakdownRow{}, b.Rows...), b.Total)
	for i := range rows {
		r := &rows[i]
		out := []string{r.rowLabel(l), strconv.Itoa(r.N)}
		for j := range cols {
			out = append(out, strconv.Itoa(r.Counts[j])+" ("+f1(r.RowPct[j])+" %)")
		}
		if b.Kind == BreakdownScale {
			out = append(out, num(r.Mean), num(r.Median))
		}
		tb.Rows = append(tb.Rows, out)
	}
	if len(tb.Rows) > export.MaxReportRows {
		tb.More = len(tb.Rows) - export.MaxReportRows
		tb.Rows = tb.Rows[:export.MaxReportRows]
	}
	tb.More += more
	blocks := []export.Block{tb}
	for i := range b.Rows {
		if len(blocks) >= export.MaxReportBlocks-1 {
			break
		}
		r := &b.Rows[i]
		bk := export.Block{Kind: export.KindBars, Title: r.rowLabel(l) + " (" + l.RowPct + ")", Max: 100}
		for j, c := range b.Columns {
			bk.Bars = append(bk.Bars, export.Bar{Label: c.Label, Value: r.RowPct[j], Display: f1(r.RowPct[j]) + " %", Highlight: c.Correct})
		}
		if len(bk.Bars) > export.MaxReportBars {
			bk.More = len(bk.Bars) - export.MaxReportBars
			bk.Bars = bk.Bars[:export.MaxReportBars]
		}
		blocks = append(blocks, bk)
	}
	var notes []string
	for i := range b.Rows {
		if b.Rows[i].Kind == RowOther {
			notes = append(notes, l.Other+": "+b.Rows[i].mergedText(l))
		}
	}
	notes = append(notes, l.SourceOnly+": "+strconv.Itoa(b.SourceOnly), l.TargetOnly+": "+strconv.Itoa(b.TargetOnly), l.MinGroup+": "+strconv.Itoa(b.MinGroup))
	rs.Blocks = append(blocks, export.Block{Kind: export.KindList, Items: notes})
	return rs
}

// Sheets are the insights as spreadsheet tables: question quality, the
// participation timeline and the Q&A figures.
func (in *Insights) Sheets(lang string) []export.Sheet {
	l := labelsFor(lang)
	q := export.Sheet{Name: l.Quality, Rows: [][]string{{"#", l.Question, "Type", l.Respondents, l.ResponseRate, l.Retention, l.DropOff, l.Seconds, l.Difficulty, l.Discrimination}}}
	for _, x := range in.Questions {
		q.Rows = append(q.Rows, []string{strconv.Itoa(x.Number), x.Title, string(x.Type), strconv.Itoa(x.Respondents), f1(x.ResponseRate),
			f1(x.Retention), f1(x.DropOff), num(x.MedianSeconds), num(x.Difficulty), num(x.Discrimination)})
	}
	q.Rows = append(q.Rows, []string{}, []string{l.Session, in.SessionLabel}, []string{l.Participants, strconv.Itoa(in.Participants)}, []string{l.MinGroup, strconv.Itoa(in.MinGroup)})
	tl := export.Sheet{Name: l.Timeline, Rows: [][]string{{l.Time, l.Joins, l.Answers, l.Questions}}}
	for j, p := range in.Timeline {
		qn := ""
		if j < len(in.QA.PerBucket) {
			qn = strconv.Itoa(in.QA.PerBucket[j].Questions)
		}
		tl.Rows = append(tl.Rows, []string{when(p.At), strconv.Itoa(p.Joins), strconv.Itoa(p.Answers), qn})
	}
	a := in.QA
	qa := export.Sheet{Name: l.QA, Rows: [][]string{
		{l.Questions, strconv.Itoa(a.Questions)}, {l.Answered, strconv.Itoa(a.Answered)}, {l.AnsweredRate, f1(a.AnsweredRate)},
		{l.Pending, strconv.Itoa(a.Pending)}, {l.Hidden, strconv.Itoa(a.Hidden)}, {l.Upvotes, strconv.Itoa(a.Upvotes)},
		{l.MeanUpvotes, f1(a.MeanUpvotes)}, {}, {l.Question, l.Votes}}}
	for _, t := range a.Top {
		qa.Rows = append(qa.Rows, []string{t.Body, strconv.Itoa(t.Votes)})
	}
	return []export.Sheet{q, tl, qa}
}

// ReportSlides are the insights as report pages: question quality (table
// and response-rate bars), participation over time (columns and table)
// and Q&A figures.
func (in *Insights) ReportSlides(lang string, qa bool) []export.ReportSlide {
	l := labelsFor(lang)
	qt := export.Block{Kind: export.KindTable, Head: []string{l.Question, l.Respondents, l.ResponseRate, l.DropOff, l.Seconds, l.Difficulty, l.Discrimination}}
	rate := export.Block{Kind: export.KindBars, Title: l.ResponseRate, Max: 100}
	for _, x := range in.Questions {
		title := strconv.Itoa(x.Number) + ". " + x.Title
		qt.Rows = append(qt.Rows, []string{title, strconv.Itoa(x.Respondents), f1(x.ResponseRate), f1(x.DropOff), num(x.MedianSeconds), num(x.Difficulty), num(x.Discrimination)})
		rate.Bars = append(rate.Bars, export.Bar{Label: title, Value: x.ResponseRate, Display: f1(x.ResponseRate) + " %"})
	}
	if len(qt.Rows) > export.MaxReportRows {
		qt.More = len(qt.Rows) - export.MaxReportRows
		qt.Rows = qt.Rows[:export.MaxReportRows]
	}
	if len(rate.Bars) > export.MaxReportBars {
		rate.More = len(rate.Bars) - export.MaxReportBars
		rate.Bars = rate.Bars[:export.MaxReportBars]
	}
	out := []export.ReportSlide{{Title: l.Quality + " · " + in.SessionLabel, Respondents: in.Participants, ShowCount: true, Blocks: []export.Block{rate, qt}}}
	if len(in.Timeline) > 0 {
		cols := export.Block{Kind: export.KindColumns, Title: l.Answers}
		tb := export.Block{Kind: export.KindTable, Head: []string{l.Time, l.Joins, l.Answers}}
		for _, p := range in.Timeline {
			label := when(p.At)
			if len(label) >= 16 {
				label = label[11:16]
			}
			cols.Bars = append(cols.Bars, export.Bar{Label: label, Value: float64(p.Answers), Display: strconv.Itoa(p.Answers)})
			if p.Joins > 0 || p.Answers > 0 {
				tb.Rows = append(tb.Rows, []string{when(p.At), strconv.Itoa(p.Joins), strconv.Itoa(p.Answers)})
			}
		}
		if len(cols.Bars) > export.MaxReportBars {
			cols.More = len(cols.Bars) - export.MaxReportBars
			cols.Bars = cols.Bars[:export.MaxReportBars]
		}
		for _, x := range cols.Bars {
			cols.Max = max(cols.Max, x.Value)
		}
		if len(tb.Rows) > export.MaxReportRows {
			tb.More = len(tb.Rows) - export.MaxReportRows
			tb.Rows = tb.Rows[:export.MaxReportRows]
		}
		out = append(out, export.ReportSlide{Title: l.Timeline, Blocks: []export.Block{cols, tb}})
	}
	if qa && in.QA.Questions > 0 {
		a := in.QA
		st := export.Block{Kind: export.KindStats, Rows: [][]string{
			{l.Questions, strconv.Itoa(a.Questions)}, {l.AnsweredRate, f1(a.AnsweredRate) + " %"},
			{l.Upvotes, strconv.Itoa(a.Upvotes)}, {l.MeanUpvotes, f1(a.MeanUpvotes)}, {l.Pending, strconv.Itoa(a.Pending)}}}
		out = append(out, export.ReportSlide{Title: l.QA, Blocks: []export.Block{st}})
	}
	return out
}

// Texts returns the visible text answers (open text) to slide in session
// i, latest round, for keyword themes.
func (ix *Index) Texts(i int, slide string) []string {
	rs := ix.rounds(i, slide)
	if len(rs) == 0 {
		return nil
	}
	var out []string
	for _, e := range ix.ent[i][slide][rs[len(rs)-1]] {
		if e.Status == store.StatusVisible {
			out = append(out, e.Body)
		}
	}
	return out
}

// Replies lists the visible open text replies of session i to a slide
// (latest round) with their authors, for grouping identical replies.
func (ix *Index) Replies(i int, slide string) []wordgroup.Reply {
	rs := ix.rounds(i, slide)
	if len(rs) == 0 {
		return nil
	}
	var out []wordgroup.Reply
	for _, e := range ix.ent[i][slide][rs[len(rs)-1]] {
		if e.Status == store.StatusVisible {
			out = append(out, wordgroup.Reply{Text: e.Body, Author: e.ParticipantID})
		}
	}
	return out
}

// barsOf turns items into a bars block: shares (unit " %", fixed max 100),
// mean values (unit "") or counts (counts true).
func barsOf(items []Item, unit string, counts bool, maxV float64) export.Block {
	b := export.Block{Kind: export.KindBars, Max: maxV}
	for _, it := range items {
		v, d := it.Value, f1(it.Value)+unit
		if counts {
			v, d = float64(it.Count), strconv.Itoa(it.Count)
		}
		b.Bars = append(b.Bars, export.Bar{Label: it.Label, Value: v, Display: d, Highlight: it.Correct})
	}
	if len(b.Bars) > export.MaxReportBars {
		b.More = len(b.Bars) - export.MaxReportBars
		b.Bars = b.Bars[:export.MaxReportBars]
	}
	if b.Max == 0 {
		for _, x := range b.Bars {
			b.Max = max(b.Max, x.Value)
		}
	}
	return b
}

// QuestionSlides renders the aggregates of group g as report pages: shares
// as bars, scale, number and NPS figures as statistics. quiz selects quiz
// questions (true) or every other question (false). Suppressed questions
// show only their number of respondents.
func (ix *Index) QuestionSlides(g *Group, lang string, quiz bool) []export.ReportSlide {
	l := labelsFor(lang)
	var out []export.ReportSlide
	for _, q := range ix.Aggregate(g) {
		if (q.Type == model.Quiz) != quiz {
			continue
		}
		rs := export.ReportSlide{Number: q.Number, Type: q.Type, Title: textutil.Line(q.Title, 300), Respondents: q.Respondents, ShowCount: true}
		if q.Suppressed {
			rs.Blocks = []export.Block{{Kind: export.KindList, Items: []string{fmt.Sprintf(l.SmallGroup, ix.MinGroup)}}}
			out = append(out, rs)
			continue
		}
		for _, set := range []struct {
			items  []Item
			unit   string
			counts bool
			max    float64
		}{{q.Options, " %", false, 100}, {q.Ranking, "", false, 0}, {q.Points, "", false, 0}, {q.Words, "", true, 0}, {q.Sorted, "", true, 0}, {q.Blanks, "", true, 0}} {
			if len(set.items) > 0 {
				rs.Blocks = append(rs.Blocks, barsOf(set.items, set.unit, set.counts, set.max))
			}
		}
		var st [][]string
		for _, s := range q.Statements {
			st = append(st, []string{s.Label + " · " + l.Mean, f1(s.Mean)})
		}
		if q.Num != nil {
			st = append(st, []string{l.Mean, f1(q.Num.Mean)})
		}
		if q.NPS != nil {
			st = append(st, []string{l.NPS, f1(q.NPS.Score)}, []string{l.Mean, f1(q.NPS.Mean)})
		}
		if q.Quiz != nil {
			st = append(st, []string{l.Difficulty, f1(q.Quiz.CorrectShare) + " %"})
		}
		if sl, _ := ix.Pres.SlideByID(q.SlideID); sl != nil {
			st = append(st, exerciseRows(sl, &q, lang)...)
		}
		if len(st) > 0 {
			rs.Blocks = append(rs.Blocks, export.Block{Kind: export.KindStats, Rows: st})
		}
		out = append(out, rs)
	}
	return out
}

// ValueSheet lists the figures of every question of group g (the same
// figures as the comparison) as a spreadsheet table.
func (ix *Index) ValueSheet(g *Group, lang string) export.Sheet {
	l := labelsFor(lang)
	sh := export.Sheet{Name: textutil.Line(l.Session+" "+g.Label, 31), Rows: [][]string{{"#", l.Question, "Item", "Metric", "Value"}}}
	for _, q := range ix.Aggregate(g) {
		sl, _ := ix.Pres.SlideByID(q.SlideID)
		for _, v := range Values(sl, &q) {
			sh.Rows = append(sh.Rows, []string{strconv.Itoa(q.Number), q.Title, v.Item, v.Metric, num(v.Value)})
		}
	}
	return sh
}

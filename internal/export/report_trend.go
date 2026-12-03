package export

// The trend section of the Markdown report: figures of each question
// across the most recent sessions of a presentation (analytics over time).

import (
	"fmt"
	"strings"
)

// TrendTable lists the figures of one question; each row is
// {item, metric, value per session…}. Metric is one of the analytics
// metric names and is translated when rendered.
type TrendTable struct {
	Title string
	Rows  [][]string
}

// TrendSection compares sessions. Sessions holds {label, started (date),
// participants} per session, in the column order of the tables.
type TrendSection struct {
	Sessions [][]string
	Tables   []TrendTable
	// MinGroup is the small-group threshold; hidden figures show as "–".
	MinGroup int
}

type trendLabels struct {
	Title, Session, Started, Participants, Figure, Hidden string
	Metrics                                               map[string]string
}

var trendText = map[string]trendLabels{
	"en": {"Trend across sessions", "Session", "Started", "Participants", "Figure", "– = no data, or hidden because fewer than %d participants",
		map[string]string{"respondents": "Respondents", "participation": "Participation %", "share": "Share %", "mean": "Mean", "score": "Score", "correct": "Correct %"}},
	"sv": {"Utveckling över tillfällen", "Tillfälle", "Startat", "Deltagare", "Mått", "– = inga data, eller dolt eftersom färre än %d deltagare",
		map[string]string{"respondents": "Svarande", "participation": "Deltagande %", "share": "Andel %", "mean": "Medelvärde", "score": "Poäng", "correct": "Rätt %"}},
	"nb": {"Utvikling over økter", "Økt", "Startet", "Deltakere", "Mål", "– = ingen data, eller skjult fordi færre enn %d deltakere",
		map[string]string{"respondents": "Svarende", "participation": "Deltakelse %", "share": "Andel %", "mean": "Gjennomsnitt", "score": "Poeng", "correct": "Riktig %"}},
	"da": {"Udvikling over sessioner", "Session", "Startet", "Deltagere", "Mål", "– = ingen data, eller skjult fordi færre end %d deltagere",
		map[string]string{"respondents": "Svarende", "participation": "Deltagelse %", "share": "Andel %", "mean": "Gennemsnit", "score": "Point", "correct": "Rigtige %"}},
	"fi": {"Kehitys kertojen välillä", "Kerta", "Aloitettu", "Osallistujat", "Mittari", "– = ei tietoja, tai piilotettu, koska alle %d osallistujaa",
		map[string]string{"respondents": "Vastaajat", "participation": "Osallistuminen %", "share": "Osuus %", "mean": "Keskiarvo", "score": "Pisteet", "correct": "Oikein %"}},
}

func mdTrend(w *strings.Builder, rep *Report) {
	t, ok := trendText[rep.Lang]
	if !ok {
		t = trendText["en"]
	}
	tr := rep.Trend
	fmt.Fprintf(w, "## %s\n\n", mdText(t.Title))
	mdTable(w, []string{t.Session, t.Started, t.Participants}, tr.Sessions, 2)
	w.WriteString("\n")
	head := []string{t.Figure}
	for _, s := range tr.Sessions {
		head = append(head, s[0])
	}
	for _, tb := range tr.Tables {
		fmt.Fprintf(w, "### %s\n\n", mdText(tb.Title))
		rows := make([][]string, 0, len(tb.Rows))
		for _, r := range tb.Rows {
			if len(r) < 2 {
				continue
			}
			name := t.Metrics[r[1]]
			if name == "" {
				name = r[1]
			}
			if r[0] != "" {
				name = r[0] + ": " + name
			}
			rows = append(rows, append([]string{name}, r[2:]...))
		}
		mdTable(w, head, rows, 1)
		w.WriteString("\n")
	}
	fmt.Fprintf(w, "_%s_\n\n", mdText(fmt.Sprintf(t.Hidden, tr.MinGroup)))
}

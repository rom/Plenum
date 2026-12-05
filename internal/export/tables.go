package export

// Reports made of tables and of slide content, so that table exports
// (CSV/XLSX sheets) and content exports (decks, catalogue items) can also
// be written as PDF, Word, RTF, SVG or JPEG through RenderDocument.

import (
	"strings"
	"time"

	"github.com/rom/plenum/internal/model"
)

// Limits of table reports: rows per sheet and columns per table. Larger
// tables are cut, with a "N more" note; the CSV and XLSX exports keep
// everything.
const (
	MaxDocRows = 2000
	MaxDocCols = 12
)

// TableMeta describes a table or content report.
type TableMeta struct {
	Title    string
	Subtitle string
	Settings model.Settings // language and colours
	Now      time.Time
}

func newMetaReport(m TableMeta) *Report {
	lang := m.Settings.Language
	l, ok := reportLabels[lang]
	if !ok {
		lang, l = "en", reportLabels["en"]
	}
	return &Report{Title: clip(m.Title, model.MaxPresTitle), Subtitle: clip(m.Subtitle, 120), HideParticipants: true,
		Date: m.Now.UTC().Format("2006-01-02"), Created: m.Now, Lang: lang, Colors: colorsFor(m.Settings), L: l}
}

// TableReport turns sheets into a report with one table section per
// sheet; the first row of a sheet is its header.
func TableReport(m TableMeta, sheets []Sheet) *Report {
	rep := newMetaReport(m)
	for _, sh := range sheets {
		rs := ReportSlide{Title: clip(sh.Name, model.MaxTitleRunes)}
		if len(sh.Rows) > 0 {
			rs.Blocks = []Block{sheetBlock(sh)}
		}
		rep.Slides = append(rep.Slides, rs)
	}
	return rep
}

func sheetBlock(sh Sheet) Block {
	head := sh.Rows[0]
	cols := 0
	for _, r := range sh.Rows {
		cols = max(cols, len(r))
	}
	cols = min(max(cols, 1), MaxDocCols)
	cut := func(r []string) []string {
		out := make([]string, cols)
		for i := 0; i < cols && i < len(r); i++ {
			out[i] = clip(r[i], MaxReportTextRunes)
		}
		return out
	}
	b := Block{Kind: KindTable, Head: cut(head)}
	for _, r := range sh.Rows[1:] {
		if len(b.Rows) == MaxDocRows {
			b.More = len(sh.Rows) - 1 - MaxDocRows
			break
		}
		b.Rows = append(b.Rows, cut(r))
	}
	return b
}

// tableTitles are the subtitles of table exports by kind and language.
var tableTitles = map[string]map[string]string{
	"en": {"breakdown": "Breakdown", "insights": "Session insights", "comparison": "Comparison of sessions", "followup": "Q&A follow-up", "usage": "Usage", "answers": "My answers", "content": "Slides", "catalogue": "Content catalogue"},
	"sv": {"breakdown": "Uppdelning", "insights": "Insikter om tillfället", "comparison": "Jämförelse av tillfällen", "followup": "Uppföljning av frågor", "usage": "Användning", "answers": "Mina svar", "content": "Bilder", "catalogue": "Innehållskatalog"},
	"nb": {"breakdown": "Fordeling", "insights": "Innsikt i økten", "comparison": "Sammenligning av økter", "followup": "Oppfølging av spørsmål", "usage": "Bruk", "answers": "Mine svar", "content": "Lysbilder", "catalogue": "Innholdskatalog"},
	"da": {"breakdown": "Opdeling", "insights": "Indsigt i sessionen", "comparison": "Sammenligning af sessioner", "followup": "Opfølgning på spørgsmål", "usage": "Brug", "answers": "Mine svar", "content": "Dias", "catalogue": "Indholdskatalog"},
	"fi": {"breakdown": "Erittely", "insights": "Kerran havainnot", "comparison": "Kertojen vertailu", "followup": "Kysymysten jatkotoimet", "usage": "Käyttö", "answers": "Omat vastaukseni", "content": "Diat", "catalogue": "Sisältöluettelo"},
}

// TableSubtitle returns the subtitle of a table export kind in a
// language (English if unknown).
func TableSubtitle(lang, kind string) string {
	t, ok := tableTitles[lang]
	if !ok {
		t = tableTitles["en"]
	}
	if s, ok := t[kind]; ok {
		return s
	}
	return tableTitles["en"][kind]
}

type contentLabels struct{ Type, Options, Correct, Notes, Text, Fields string }

var contentText = map[string]contentLabels{
	"en": {"Type", "Options", "Correct answer", "Speaker notes", "Text", "Fields"},
	"sv": {"Typ", "Alternativ", "Rätt svar", "Talaranteckningar", "Text", "Fält"},
	"nb": {"Type", "Alternativer", "Riktig svar", "Notater", "Tekst", "Felt"},
	"da": {"Type", "Valgmuligheder", "Rigtigt svar", "Noter", "Tekst", "Felter"},
	"fi": {"Tyyppi", "Vaihtoehdot", "Oikea vastaus", "Puhujan muistiinpanot", "Teksti", "Kentät"},
}

// ContentReport lists the slides of presentations (titles, text, options
// with the correct answers, data charts and speaker notes), for content
// exports of a deck or catalogue items. Each presentation's slides are
// numbered from 1; with several presentations the slide titles are
// prefixed by the presentation title.
func ContentReport(m TableMeta, decks []*model.Presentation, notes bool) *Report {
	rep := newMetaReport(m)
	cl, ok := contentText[rep.Lang]
	if !ok {
		cl = contentText["en"]
	}
	for _, p := range decks {
		for i := range p.Slides {
			if len(rep.Slides) >= MaxReportSlides {
				return rep
			}
			sl := &p.Slides[i]
			title := clip(sl.Title, model.MaxTitleRunes)
			if len(decks) > 1 {
				title = clip(p.Title, 80) + " · " + title
			}
			rs := ReportSlide{Number: i + 1, Type: sl.Type, Title: title}
			rs.Blocks = append(rs.Blocks, Block{Kind: KindStats, Rows: [][]string{{cl.Type, string(sl.Type)}}})
			if body := lines(sl.Body); len(body) > 0 {
				rs.Blocks = append(rs.Blocks, Block{Kind: KindList, Title: cl.Text, Items: body})
			}
			if len(sl.Options) > 0 {
				correct := map[string]bool{}
				for _, c := range sl.Correct {
					correct[c] = true
				}
				b := Block{Kind: KindList, Title: cl.Options}
				for _, o := range sl.Options {
					item := clip(o.Label, model.MaxLabelRunes)
					if correct[o.ID] {
						item += " ✓ (" + cl.Correct + ")"
					}
					b.Items = append(b.Items, item)
				}
				rs.Blocks = append(rs.Blocks, b)
			}
			if len(sl.Fields) > 0 {
				b := Block{Kind: KindList, Title: cl.Fields}
				for _, f := range sl.Fields {
					b.Items = append(b.Items, clip(f.Label, model.MaxLabelRunes))
				}
				rs.Blocks = append(rs.Blocks, b)
			}
			if len(sl.Accepted) > 0 {
				rs.Blocks = append(rs.Blocks, Block{Kind: KindList, Title: cl.Correct, Items: clipAll(sl.Accepted)})
			}
			if sl.DataChart != nil {
				rs.Blocks = append(rs.Blocks, dataChartBlocks(sl.DataChart, rep.Lang)...)
			}
			if n := lines(sl.Notes); notes && len(n) > 0 {
				rs.Blocks = append(rs.Blocks, Block{Kind: KindList, Title: cl.Notes, Items: n})
			}
			if len(rs.Blocks) > MaxReportBlocks {
				rs.Blocks = rs.Blocks[:MaxReportBlocks]
			}
			rep.Slides = append(rep.Slides, rs)
		}
	}
	return rep
}

func clipAll(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if len(out) == MaxReportTexts {
			break
		}
		out = append(out, clip(s, MaxReportTextRunes))
	}
	return out
}

// lines splits a text into its non-empty lines.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && len(out) < MaxReportTexts*2 {
			out = append(out, clip(l, MaxReportTextRunes))
		}
	}
	return out
}

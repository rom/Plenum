// Package export writes session results as CSV or Excel (.xlsx).
//
// Cells that start with = + - @ or control characters are prefixed with an
// apostrophe to neutralise spreadsheet formula injection (CWE-1236).
// Participants are exported as short pseudonyms, never tokens or IPs.
package export

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

// Data is everything needed to export one session.
type Data struct {
	Session   *store.LiveSession
	Title     string
	Slides    []*store.Slide
	Configs   map[string]*slides.Config
	Responses []*store.Response
	Questions []*store.Question
	Nicknames map[string]string
}

// SafeCell neutralises spreadsheet formula injection and strips characters
// that are invalid in XML 1.0.
func SafeCell(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return r
		}
		if r < 0x20 || r == 0xFFFE || r == 0xFFFF || !utf8.ValidRune(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// Pseudonym derives a stable, non-reversible participant label.
func Pseudonym(sessionID, participantID string) string {
	h := sha256.Sum256([]byte(sessionID + ":" + participantID))
	return "P-" + strings.ToUpper(hex.EncodeToString(h[:3]))
}

// AnswerText renders a payload as human-readable text.
func AnswerText(typ string, c *slides.Config, p *slides.Payload) string {
	label := func(opts []slides.Option, id string) string {
		for _, o := range opts {
			if o.ID == id {
				return o.Label
			}
		}
		return id
	}
	switch typ {
	case slides.TypeMultipleChoice, slides.TypeQuiz:
		var parts []string
		for _, ch := range p.Choices {
			parts = append(parts, label(c.Options, ch))
		}
		s := strings.Join(parts, "; ")
		if typ == slides.TypeQuiz {
			s += fmt.Sprintf(" (correct=%t, points=%d)", p.Correct, p.Points)
		}
		return s
	case slides.TypeWordCloud:
		return strings.Join(p.Words, "; ")
	case slides.TypeOpenEnded:
		return p.Text
	case slides.TypeScales:
		var parts []string
		for _, st := range c.Statements {
			if v, ok := p.Ratings[st.ID]; ok {
				parts = append(parts, fmt.Sprintf("%s=%d", st.Label, v))
			}
		}
		return strings.Join(parts, "; ")
	case slides.TypeRanking:
		var parts []string
		for i, id := range p.Order {
			parts = append(parts, fmt.Sprintf("%d. %s", i+1, label(c.Items, id)))
		}
		return strings.Join(parts, "; ")
	case slides.TypeForm:
		var parts []string
		for _, f := range c.Fields {
			if v, ok := p.Fields[f.ID]; ok {
				parts = append(parts, f.Label+": "+v)
			}
		}
		return strings.Join(parts, "; ")
	}
	return ""
}

type rawRow struct {
	slideIndex int
	slideTitle string
	slideType  string
	who        string
	at         time.Time
	answer     string
}

func (d *Data) rows() [][]string {
	index := map[string]int{}
	for i, s := range d.Slides {
		index[s.ID] = i
	}
	var rs []rawRow
	for _, r := range d.Responses {
		i, ok := index[r.SlideID]
		if !ok {
			continue
		}
		s := d.Slides[i]
		var p slides.Payload
		if json.Unmarshal(r.Payload, &p) != nil {
			continue
		}
		rs = append(rs, rawRow{i + 1, d.Configs[s.ID].Title, s.Type, Pseudonym(d.Session.ID, r.ParticipantID),
			time.UnixMilli(r.CreatedAt).UTC(), AnswerText(s.Type, d.Configs[s.ID], &p)})
	}
	for _, q := range d.Questions {
		i, ok := index[q.SlideID]
		if !ok {
			continue
		}
		rs = append(rs, rawRow{i + 1, d.Configs[q.SlideID].Title, slides.TypeQA, Pseudonym(d.Session.ID, q.ParticipantID),
			time.UnixMilli(q.CreatedAt).UTC(), fmt.Sprintf("%s (status=%s, upvotes=%d)", q.Text, q.Status, q.Upvotes)})
	}
	sort.SliceStable(rs, func(a, b int) bool {
		if rs[a].slideIndex != rs[b].slideIndex {
			return rs[a].slideIndex < rs[b].slideIndex
		}
		return rs[a].at.Before(rs[b].at)
	})
	out := [][]string{{"slide", "slide_title", "slide_type", "participant", "submitted_at_utc", "answer"}}
	for _, r := range rs {
		out = append(out, []string{strconv.Itoa(r.slideIndex), r.slideTitle, r.slideType, r.who, r.at.Format(time.RFC3339), r.answer})
	}
	return out
}

// summary returns per-slide aggregated rows.
func (d *Data) summary() [][]string {
	out := [][]string{{"slide", "slide_title", "slide_type", "item", "value", "detail"}}
	bySlide := map[string][]slides.Entry{}
	for _, r := range d.Responses {
		var p slides.Payload
		if json.Unmarshal(r.Payload, &p) == nil {
			bySlide[r.SlideID] = append(bySlide[r.SlideID], slides.Entry{ParticipantID: r.ParticipantID, Nickname: d.Nicknames[r.ParticipantID], Payload: &p, CreatedAt: r.CreatedAt})
		}
	}
	var quiz []slides.Entry
	for _, s := range d.Slides {
		if s.Type == slides.TypeQuiz {
			quiz = append(quiz, bySlide[s.ID]...)
		}
	}
	for i, s := range d.Slides {
		c := d.Configs[s.ID]
		n, t, ty := strconv.Itoa(i+1), c.Title, s.Type
		add := func(item, value, detail string) { out = append(out, []string{n, t, ty, item, value, detail}) }
		res := slides.Aggregate(s.ID, s.Type, c, bySlide[s.ID], true)
		switch s.Type {
		case slides.TypeMultipleChoice, slides.TypeQuiz:
			for _, o := range res.Options {
				det := ""
				if s.Type == slides.TypeQuiz && o.Correct {
					det = "correct"
				}
				add(o.Label, strconv.Itoa(o.Count), det)
			}
		case slides.TypeWordCloud:
			for _, w := range res.Words {
				add(w.Text, strconv.Itoa(w.Count), "")
			}
		case slides.TypeScales:
			for _, sc := range res.Scales {
				add(sc.Label, strconv.FormatFloat(sc.Avg, 'f', 2, 64), fmt.Sprintf("n=%d dist=%v", sc.N, sc.Dist))
			}
		case slides.TypeRanking:
			for i, rr := range res.Ranking {
				add(rr.Label, strconv.FormatFloat(rr.Score, 'f', 2, 64), fmt.Sprintf("rank=%d avg_pos=%.2f", i+1, rr.AvgPos))
			}
		case slides.TypeOpenEnded, slides.TypeForm:
			add("responses", strconv.Itoa(res.Responses), "")
		case slides.TypeQA:
			cnt := 0
			for _, q := range d.Questions {
				if q.SlideID == s.ID {
					cnt++
				}
			}
			add("questions", strconv.Itoa(cnt), "")
		case slides.TypeLeaderboard:
			for _, le := range slides.Leaderboard(quiz, 0) {
				add(le.Nickname, strconv.Itoa(le.Points), fmt.Sprintf("rank=%d correct=%d", le.Rank, le.Correct))
			}
		}
		if s.Type != slides.TypeContent && s.Type != slides.TypeLeaderboard && s.Type != slides.TypeQA {
			add("respondents", strconv.Itoa(res.Respondents), "")
		}
	}
	return out
}

// CSV writes either the raw responses or the summary as UTF-8 CSV with BOM
// (so Excel opens Nordic characters correctly).
func CSV(w io.Writer, d *Data, summary bool) error {
	if _, err := w.Write([]byte("\xEF\xBB\xBF")); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	rows := d.rows()
	if summary {
		rows = d.summary()
	}
	for _, r := range rows {
		for i := range r {
			r[i] = SafeCell(r[i])
		}
		if err := cw.Write(r); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// XLSX writes a workbook with "Summary" and "Responses" sheets.
func XLSX(w io.Writer, d *Data) error {
	info := [][]string{
		{"Presentation", d.Title},
		{"Join code", d.Session.Code},
		{"Started (UTC)", time.UnixMilli(d.Session.StartedAt).UTC().Format(time.RFC3339)},
		{"Participants", strconv.Itoa(len(d.Nicknames))},
		{"Responses", strconv.Itoa(len(d.Responses) + len(d.Questions))},
	}
	if d.Session.EndedAt > 0 {
		info = append(info, []string{"Ended (UTC)", time.UnixMilli(d.Session.EndedAt).UTC().Format(time.RFC3339)})
	}
	return WriteWorkbook(w, []Sheet{{"Session", info}, {"Summary", d.summary()}, {"Responses", d.rows()}})
}

// Sheet is one worksheet of string cells (first row is styled as header).
type Sheet struct {
	Name string
	Rows [][]string
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range SafeCell(s) {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// SheetName sanitises a worksheet name (max 31 chars, no []:*?/\).
func SheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '_'
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 31 {
		s = string(r[:31])
	}
	if strings.TrimSpace(s) == "" {
		s = "Sheet"
	}
	return s
}

// WriteWorkbook writes a minimal, valid Office Open XML spreadsheet.
func WriteWorkbook(w io.Writer, sheets []Sheet) error {
	zw := zip.NewWriter(w)
	write := func(name, body string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, body)
		return err
	}
	const hdr = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	var ct, wbSheets, rels strings.Builder
	ct.WriteString(hdr + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	used := map[string]bool{}
	for i, sh := range sheets {
		n := i + 1
		ct.WriteString(fmt.Sprintf(`<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n))
		name := SheetName(sh.Name)
		for used[strings.ToLower(name)] {
			name = SheetName(fmt.Sprintf("%.28s %d", name, n))
		}
		used[strings.ToLower(name)] = true
		wbSheets.WriteString(fmt.Sprintf(`<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEscape(name), n, n))
		rels.WriteString(fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n))
		var sb strings.Builder
		sb.WriteString(hdr + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
		for ri, row := range sh.Rows {
			sb.WriteString(fmt.Sprintf(`<row r="%d">`, ri+1))
			for ci, cell := range row {
				style := ""
				if ri == 0 {
					style = ` s="1"`
				}
				if len(cell) > 32767 {
					cell = cell[:32767]
				}
				sb.WriteString(fmt.Sprintf(`<c r="%s%d" t="inlineStr"%s><is><t xml:space="preserve">%s</t></is></c>`, colName(ci), ri+1, style, xmlEscape(cell)))
			}
			sb.WriteString(`</row>`)
		}
		sb.WriteString(`</sheetData></worksheet>`)
		if err := write(fmt.Sprintf("xl/worksheets/sheet%d.xml", n), sb.String()); err != nil {
			return err
		}
	}
	ct.WriteString(`</Types>`)
	steps := []struct{ name, body string }{
		{"[Content_Types].xml", ct.String()},
		{"_rels/.rels", hdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", hdr + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` + wbSheets.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", hdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() +
			fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, len(sheets)+1) + `</Relationships>`},
		{"xl/styles.xml", hdr + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="2"><xf fontId="0"/><xf fontId="1" applyFont="1"/></cellXfs></styleSheet>`},
	}
	for _, s := range steps {
		if err := write(s.name, s.body); err != nil {
			return err
		}
	}
	return zw.Close()
}

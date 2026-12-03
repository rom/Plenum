package convert

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Mentimeter has no documented export of a presentation's questions; what
// it exports is results, as an .xlsx file (paid plans). According to its
// help centre the file has two tabs:
//
//   - "By Question": one entry per question with the session number, the
//     presentation name, question number, question type, question title,
//     each possible response and the share of participants that chose it.
//   - "Participants": one row per (numbered) participant with one column
//     per question, headed by the question title.
//
// The exact cell layout is not documented, so this importer is best effort
// and only takes question data, never participant answers:
//
//  1. In the "By Question" tab (or the first tab with a header row that has
//     a question/title column), every row with a title starts a question.
//     Its type comes from the type column; the non-numeric cells to the
//     right of the title are its options (percentages and counts are
//     skipped). Rows with an empty title that carry a label continue the
//     previous question (responses listed one per row). A question that
//     repeats for later sessions is imported once.
//  2. Otherwise, from the "Participants" tab only the column headers after
//     "Session"/"Participant" are used, as open questions.
//
// Quiz questions become multiple choice (the export has no correct
// answers) and types without a Plenum counterpart are skipped with a
// warning.

// mentiType maps a Mentimeter question type label to a slide type; ok is
// false for types that cannot be imported.
func mentiType(label string, hasOptions bool) (t model.SlideType, quiz, ok bool) {
	l := strings.ToLower(label)
	has := func(ws ...string) bool {
		for _, w := range ws {
			if strings.Contains(l, w) {
				return true
			}
		}
		return false
	}
	switch {
	case l == "":
		if hasOptions {
			return model.MultipleChoice, false, true
		}
		return model.OpenText, false, true
	case has("word"):
		return model.WordCloud, false, true
	case has("open"):
		return model.OpenText, false, true
	case has("scale", "rating"):
		return model.Scale, false, true
	case has("rank"):
		return model.Ranking, false, true
	case has("q&a", "qfa", "q & a", "questions from"):
		return model.QA, false, true
	case has("pin on", "pin"):
		return "", false, false // needs the original image
	case has("leaderboard"):
		return model.Leaderboard, false, true
	case has("quiz", "select answer", "type answer"):
		if hasOptions {
			return model.MultipleChoice, true, true
		}
		return model.OpenText, true, true
	case has("100", "point"):
		return model.Points, false, true
	case has("2 x 2", "2x2", "grid", "matrix"):
		return model.Matrix, false, true
	case has("guess", "number") && !has("big number"):
		return model.Number, false, true
	case has("choice", "poll", "multiple"):
		return model.MultipleChoice, false, true
	case has("heading", "paragraph", "bullet", "content", "quote", "text", "big number", "image", "video", "instruction"):
		return model.Content, false, true
	}
	return "", false, false
}

// isNumericCell reports whether a cell holds a count or percentage.
func isNumericCell(s string) bool {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	_, ok := parseNumber(s)
	return ok
}

type mentiHeader struct {
	title, typ, number int
}

func findMentiHeader(rows []TableRow) (int, mentiHeader, bool) {
	for i, r := range rows {
		if i >= kahootMaxScan {
			break
		}
		h := mentiHeader{title: -1, typ: -1, number: -1}
		for j := range r.Cells {
			c := strings.ToLower(r.Cell(j))
			switch {
			case (c == "question title" || c == "question" || c == "title" || c == "slide title" || c == "question text") && h.title < 0:
				h.title = j
			case (c == "question type" || c == "type" || c == "slide type") && h.typ < 0:
				h.typ = j
			case (c == "question number" || c == "#" || c == "no" || c == "question no" || c == "slide number" || c == "number") && h.number < 0:
				h.number = j
			}
		}
		if h.title >= 0 {
			return i, h, true
		}
	}
	return 0, mentiHeader{}, false
}

func importMentimeter(p *model.Presentation, data []byte, res *ImportResult) error {
	var sheets []Sheet
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		var err error
		if sheets, err = ReadXLSX(data); err != nil {
			return err
		}
	} else {
		rows, enc, err := ReadCSV(data)
		if err != nil {
			return err
		}
		res.Encoding = enc
		s := Sheet{Name: ""}
		for _, r := range rows {
			s.Rows = append(s.Rows, r.Cells)
		}
		sheets = []Sheet{s}
	}
	// Prefer the "By Question" tab.
	order := make([]Sheet, 0, len(sheets))
	for _, s := range sheets {
		if strings.Contains(strings.ToLower(s.Name), "question") {
			order = append(order, s)
		}
	}
	order = append(order, sheets...)
	for _, s := range order {
		rows := tableRows(s)
		if hi, h, ok := findMentiHeader(rows); ok {
			importMentiQuestions(p, rows[hi+1:], h, s.Name, res)
			return nil
		}
	}
	for _, s := range sheets {
		rows := tableRows(s)
		if importMentiParticipants(p, rows, s.Name, res) {
			return nil
		}
	}
	return fmt.Errorf("%w: no Mentimeter question data found (expected a \"By Question\" tab with a question title column, or a \"Participants\" tab)", ErrInvalid)
}

func importMentiQuestions(p *model.Presentation, rows []TableRow, h mentiHeader, sheet string, res *ImportResult) {
	type pending struct {
		row    TableRow
		title  string
		typ    string
		labels []string
	}
	var qs []*pending
	seen := map[string]*pending{}
	var cur *pending
	for _, r := range rows {
		if r.Empty() {
			continue
		}
		title := r.Cell(h.title)
		var labels []string
		for j := h.title + 1; j < len(r.Cells); j++ {
			if j == h.typ || j == h.number {
				continue
			}
			if v := r.Cell(j); v != "" && !isNumericCell(v) {
				labels = append(labels, v)
			}
		}
		if title == "" {
			if cur != nil {
				for _, l := range labels {
					if !contains(cur.labels, l) {
						cur.labels = append(cur.labels, l)
					}
				}
			}
			continue
		}
		key := r.Cell(h.number) + "\x00" + title
		if q, ok := seen[key]; ok {
			cur = q // the same question in a later session
			for _, l := range labels {
				if !contains(q.labels, l) {
					q.labels = append(q.labels, l)
				}
			}
			continue
		}
		cur = &pending{row: r, title: title, typ: r.Cell(h.typ)}
		for _, l := range labels {
			if !contains(cur.labels, l) {
				cur.labels = append(cur.labels, l)
			}
		}
		seen[key] = cur
		qs = append(qs, cur)
	}
	for _, q := range qs {
		t, quiz, ok := mentiType(q.typ, len(q.labels) > 0)
		if !ok {
			res.issue(&res.Warnings, q.row, sheet, "type", "question type %q has no Plenum counterpart; skipped", textutil.Line(q.typ, 40))
			continue
		}
		if quiz {
			res.issue(&res.Warnings, q.row, sheet, "type", "quiz question imported without correct answers (the export has none); it is now a regular question")
		}
		s := model.Slide{Type: t, Title: q.title}
		switch t {
		case model.MultipleChoice, model.Ranking, model.Scale, model.Points, model.Matrix:
			labels := q.labels
			max := model.MaxOptions
			if t == model.Ranking || t == model.Scale {
				max = 20
			}
			if len(labels) > max {
				res.issue(&res.Warnings, q.row, sheet, "", "only the first %d of %d options imported", max, len(labels))
				labels = labels[:max]
			}
			s.Options = labelsToOptions(labels)
			if t == model.Scale && len(s.Options) == 0 {
				s.Options = labelsToOptions([]string{q.title})
			}
		}
		addSlide(p, s, q.row, sheet, res)
	}
}

// importMentiParticipants takes the question titles from the column
// headers of a Participants tab. Participant answers are never read.
func importMentiParticipants(p *model.Presentation, rows []TableRow, sheet string, res *ImportResult) bool {
	for i, r := range rows {
		if i >= kahootMaxScan {
			break
		}
		start := -1
		for j := range r.Cells {
			if c := strings.ToLower(r.Cell(j)); c == "participant" || c == "participants" || c == "voter" {
				start = j + 1
			}
		}
		if start < 0 {
			continue
		}
		n := 0
		for j := start; j < len(r.Cells); j++ {
			if t := r.Cell(j); t != "" {
				addSlide(p, model.Slide{Type: model.OpenText, Title: t}, r, sheet, res)
				n++
			}
		}
		if n > 0 {
			res.issue(&res.Warnings, r, sheet, "", "only question titles were found (Participants tab); all questions were imported as open questions — check the types")
			return true
		}
	}
	return false
}

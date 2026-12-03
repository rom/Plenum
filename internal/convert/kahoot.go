package convert

import (
	"fmt"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Kahoot's public "quiz spreadsheet template" (KahootQuizTemplate.xlsx) has
// a few rows of instructions, then a header row with the columns
//
//	(number) | Question - max 120 characters | Answer 1 - max 75 characters |
//	Answer 2 … | Answer 3 … | Answer 4 … | Time limit (sec) – 5, 10, 20, 30,
//	60, 90, 120, or 240 secs | Correct answer(s) - choose at least one
//
// and one question per row; correct answers are answer numbers such as
// "2" or "1,3". The header row is found by its texts, so instruction rows,
// extra columns (up to six answers) and column order do not matter. The
// same layout is accepted as CSV.

const kahootMaxScan = 40

type kahootCols struct {
	question, time, correct, image int
	answers                        []int
}

func findKahootHeader(rows []TableRow) (int, kahootCols, bool) {
	for i, r := range rows {
		if i >= kahootMaxScan {
			break
		}
		c := kahootCols{question: -1, time: -1, correct: -1, image: -1}
		answers := map[int]int{}
		for j := range r.Cells {
			h := strings.ToLower(r.Cell(j))
			switch {
			case strings.HasPrefix(h, "question") && c.question < 0:
				c.question = j
			case strings.HasPrefix(h, "answer"):
				rest := strings.TrimSpace(strings.TrimPrefix(h, "answer"))
				if n, ok := parseInt(strings.Fields(rest + " x")[0]); ok && n >= 1 && n <= 8 {
					answers[n] = j
				}
			case strings.HasPrefix(h, "time") && c.time < 0:
				c.time = j
			case strings.HasPrefix(h, "correct") && c.correct < 0:
				c.correct = j
			case strings.HasPrefix(h, "image") && c.image < 0:
				c.image = j
			}
		}
		for n := 1; n <= 8; n++ {
			if j, ok := answers[n]; ok {
				c.answers = append(c.answers, j)
			} else {
				break
			}
		}
		if c.question >= 0 && len(c.answers) >= 2 && c.correct >= 0 {
			return i, c, true
		}
	}
	return 0, kahootCols{}, false
}

func importKahoot(p *model.Presentation, rows []TableRow, sheet string, res *ImportResult) error {
	hi, c, ok := findKahootHeader(rows)
	if !ok {
		return fmt.Errorf("%w: no Kahoot header row found (expected columns \"Question\", \"Answer 1\" … \"Answer 4\", \"Time limit\" and \"Correct answer(s)\" as in Kahoot's quiz spreadsheet template)", ErrInvalid)
	}
	for _, r := range rows[hi+1:] {
		q := r.Cell(c.question)
		if q == "" {
			if !r.Empty() && r.Cell(c.answers[0]) != "" {
				res.issue(&res.Errors, r, sheet, "Question", "the question is empty")
			}
			continue
		}
		s := model.Slide{Type: model.Quiz, Title: q}
		// Keep answer numbers aligned with the columns: "Answer 3" stays
		// number 3 even when "Answer 2" is empty.
		byNumber := map[int]string{}
		for n, j := range c.answers {
			if a := r.Cell(j); a != "" {
				o := model.Option{ID: model.NewID(), Label: a}
				s.Options = append(s.Options, o)
				byNumber[n+1] = o.ID
			}
		}
		if c.image >= 0 {
			if img := r.Cell(c.image); img != "" {
				if model.ValidMediaRef(img) {
					s.Image = img
				} else {
					res.issue(&res.Warnings, r, sheet, "Image", "image link ignored (only https links are allowed)")
				}
			}
		}
		if c.time >= 0 {
			if v := r.Cell(c.time); v != "" {
				n, ok := parseInt(v)
				switch {
				case !ok:
					res.issue(&res.Warnings, r, sheet, "Time limit", "%q is not a number of seconds; the default is used", textutil.Line(v, 30))
				case n < 5 || n > 300:
					res.issue(&res.Warnings, r, sheet, "Time limit", "time limit %d s adjusted to the allowed range 5–300 s", n)
					s.TimeLimit = n
				default:
					s.TimeLimit = n
				}
			}
		}
		bad := ""
		for _, tok := range strings.FieldsFunc(r.Cell(c.correct), func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '|' || r == '/' }) {
			n, ok := parseInt(tok)
			id := byNumber[n]
			if !ok || id == "" {
				bad = tok
				break
			}
			if !contains(s.Correct, id) {
				s.Correct = append(s.Correct, id)
			}
		}
		if bad != "" {
			res.issue(&res.Errors, r, sheet, "Correct answer(s)", "%q is not the number of a filled-in answer (use 1–%d)", textutil.Line(bad, 30), len(c.answers))
			continue
		}
		addSlide(p, s, r, sheet, res)
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

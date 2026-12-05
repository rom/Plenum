package convert

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Import formats for question files (data only: questions, options and
// correct answers; never results or participant data).
const (
	FormatCSV        = "csv"
	FormatKahoot     = "kahoot"
	FormatMentimeter = "mentimeter"
	FormatMarkdown   = "markdown"
)

// ImportFormats lists the formats accepted by ImportQuestions.
var ImportFormats = []string{FormatCSV, FormatKahoot, FormatMentimeter, FormatMarkdown}

// ImportIssue is a problem with one row (or the whole file when Row is 0).
// Rows with errors are skipped; warnings describe changes made while
// importing a row.
type ImportIssue struct {
	Row     int    `json:"row,omitempty"`
	Sheet   string `json:"sheet,omitempty"`
	Column  string `json:"column,omitempty"`
	Message string `json:"message"`
}

// ImportResult is the outcome of an import: a draft presentation (not yet
// saved) and the row-level errors and warnings to show before confirming.
type ImportResult struct {
	Presentation *model.Presentation `json:"presentation"`
	Errors       []ImportIssue       `json:"errors"`
	Warnings     []ImportIssue       `json:"warnings"`
	// Encoding is the text encoding assumed for CSV files.
	Encoding string `json:"encoding,omitempty"`

	// Meta holds the catalogue columns (tags, difficulty, topic,
	// learning objective) of each imported CSV row, by slide id; the
	// content catalogue import uses them, presentation imports ignore
	// them.
	Meta map[string]RowMeta `json:"-"`

	full bool // the slide limit was reached and reported
}

// RowMeta is the catalogue metadata of one imported row.
type RowMeta struct {
	Tags       []string
	Difficulty int
	Topic      string
	Objective  string
}

// difficultyWords maps difficulty words (in the supported languages) to
// the 1–5 scale.
var difficultyWords = map[string]int{
	"easy": 1, "medium": 3, "hard": 5, "lätt": 1, "enkel": 1, "medel": 3, "svår": 5, "lett": 1, "middels": 3, "vanskelig": 5,
	"let": 1, "mellem": 3, "svær": 5, "svaer": 5, "helppo": 1, "keskitaso": 3, "vaikea": 5,
}

// parseDifficulty reads "1".."5" or easy/medium/hard (0, false when
// invalid).
func parseDifficulty(v string) (int, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if n, ok := difficultyWords[v]; ok {
		return n, true
	}
	n, ok := parseInt(v)
	if !ok || n < 1 || n > model.MaxDifficulty {
		return 0, false
	}
	return n, true
}

// MaxImportIssues bounds the number of reported errors and warnings.
const MaxImportIssues = 200

func (r *ImportResult) issue(list *[]ImportIssue, row TableRow, sheet, col, format string, a ...any) {
	if len(*list) >= MaxImportIssues {
		return
	}
	*list = append(*list, ImportIssue{Row: row.Num, Sheet: sheet, Column: col, Message: fmt.Sprintf(format, a...)})
}

var importTitles = map[string][3]string{
	"en": {"Imported questions", "Kahoot quiz", "Mentimeter presentation"},
	"sv": {"Importerade frågor", "Kahoot-quiz", "Mentimeter-presentation"},
	"nb": {"Importerte spørsmål", "Kahoot-quiz", "Mentimeter-presentasjon"},
	"da": {"Importerede spørgsmål", "Kahoot-quiz", "Mentimeter-præsentation"},
	"fi": {"Tuodut kysymykset", "Kahoot-tietovisa", "Mentimeter-esitys"},
}

// ImportQuestions converts a question file into a draft presentation.
// CSV-based formats also accept .xlsx files (the first worksheet for the
// CSV column format). The returned presentation is normalised; an error is
// returned only when the file cannot be read at all or yields no slides.
func ImportQuestions(format string, data []byte, title, language string) (*ImportResult, error) {
	language = supportedLang(language)
	res := &ImportResult{Errors: []ImportIssue{}, Warnings: []ImportIssue{}}
	p := &model.Presentation{}
	p.Settings.Language = language
	names := importTitles[language]
	var err error
	switch format {
	case FormatMarkdown:
		if len(data) > MaxMarkdownBytes {
			return nil, fmt.Errorf("%w: file too large", ErrInvalid)
		}
		text, _ := decodeText(data)
		p, err = ParseMarkdown(text)
		if err != nil {
			return nil, err
		}
		if title != "" && p.Title == "" {
			p.Title = title
		}
		res.Presentation = p
		return res, model.Normalize(p)
	case FormatCSV:
		p.Title = names[0]
		var rows []TableRow
		var sheet string
		if rows, sheet, err = readTable(data, res); err == nil {
			err = importCSVRows(p, rows, sheet, res)
		}
	case FormatKahoot:
		p.Title = names[1]
		var rows []TableRow
		var sheet string
		if rows, sheet, err = readTable(data, res); err == nil {
			err = importKahoot(p, rows, sheet, res)
		}
	case FormatMentimeter:
		p.Title = names[2]
		err = importMentimeter(p, data, res)
	default:
		return nil, fmt.Errorf("%w: unknown format %q", ErrInvalid, format)
	}
	if err != nil {
		return nil, err
	}
	if t := textutil.Line(title, model.MaxPresTitle); t != "" {
		p.Title = t
	}
	if len(p.Slides) == 0 {
		msg := "no questions found"
		if len(res.Errors) > 0 {
			msg = fmt.Sprintf("no questions could be imported (%d rows with errors; first: row %d: %s)", len(res.Errors), res.Errors[0].Row, res.Errors[0].Message)
		}
		return nil, fmt.Errorf("%w: %s", ErrInvalid, msg)
	}
	if err := model.Normalize(p); err != nil {
		return nil, err
	}
	res.Presentation = p
	return res, nil
}

// readTable reads CSV text, or the first worksheet of an .xlsx file.
func readTable(data []byte, res *ImportResult) ([]TableRow, string, error) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		sheets, err := ReadXLSX(data)
		if err != nil {
			return nil, "", err
		}
		return tableRows(sheets[0]), sheets[0].Name, nil
	}
	rows, enc, err := ReadCSV(data)
	res.Encoding = enc
	return rows, "", err
}

// addSlide validates s and appends it, or records a row error.
func addSlide(p *model.Presentation, s model.Slide, row TableRow, sheet string, res *ImportResult) {
	if len(p.Slides) >= model.MaxSlides {
		if !res.full {
			res.full = true
			res.issue(&res.Errors, row, sheet, "", "too many questions: only the first %d are imported", model.MaxSlides)
		}
		return
	}
	if err := model.NormalizeSlideIn(&s, len(p.Slides), p.Settings.Language); err != nil {
		var ve *model.ValidationError
		col, msg := "", err.Error()
		if errors.As(err, &ve) {
			col, msg = ve.Field, ve.Message
			if i := strings.LastIndexByte(col, '.'); i >= 0 {
				col = col[i+1:]
			}
			if j := strings.IndexByte(col, '['); j >= 0 {
				col = col[:j]
			}
		}
		res.issue(&res.Errors, row, sheet, col, "%s", msg)
		return
	}
	p.Slides = append(p.Slides, s)
}

// headerKey normalises a column header: lower case, spaces and dashes as
// underscores, anything after a " - " or "(" (Kahoot-style hints) dropped.
func headerKey(h string) string {
	h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF")))
	for _, sep := range []string{" - ", " – ", "("} {
		if i := strings.Index(h, sep); i > 0 {
			h = h[:i]
		}
	}
	h = strings.TrimSpace(h)
	return strings.NewReplacer(" ", "_", "-", "_").Replace(h)
}

var csvColumns = map[string]string{
	"type": "type", "slide_type": "type", "question_type": "type", "kind": "type",
	"title": "title", "question": "title", "question_title": "title", "heading": "title",
	"options": "options", "answers": "options", "choices": "options", "alternatives": "options", "items": "options", "statements": "options",
	"correct": "correct", "correct_answer": "correct", "correct_answers": "correct", "correct_answer(s)": "correct", "right_answer": "correct",
	"time_limit": "time_limit", "time": "time_limit", "seconds": "time_limit", "timer": "time_limit",
	"points": "points", "score": "points",
	"body": "body", "text": "body", "description": "body",
	"notes": "notes", "speaker_notes": "notes",
	"image": "image", "image_url": "image", "picture": "image",
	"multi_select": "multi_select", "multiple": "multi_select", "multiselect": "multi_select",
	"min_label": "min_label", "max_label": "max_label", "scale_min": "scale_min", "scale_max": "scale_max",
	"min": "min", "max": "max", "unit": "unit", "budget": "budget",
	"categories": "categories", "buckets": "categories", "explanation": "explanation", "partial_credit": "partial_credit",
	"fuzzy": "fuzzy", "typo_tolerance": "fuzzy", "dont_know": "dont_know", "don't_know": "dont_know",
	"tags": "tags", "tag": "tags", "difficulty": "difficulty", "level": "difficulty", "topic": "topic", "subject": "topic",
	"objective": "objective", "learning_objective": "objective", "goal": "objective",
	"preset": "preset", "template": "preset", "format": "format", "answer_format": "format",
	"rounds": "rounds", "set_size": "set_size", "items_per_round": "set_size", "steps": "steps",
	"x_label": "x_label", "x_axis": "x_label", "horizontal_axis": "x_label", "y_label": "y_label", "y_axis": "y_label", "vertical_axis": "y_label",
	"confidence": "confidence", "ask_confidence": "confidence",
	"areas": "areas", "correct_areas": "areas", "hotspots": "areas",
	"image_alt": "image_alt", "alt": "image_alt", "alt_text": "image_alt", "image_description": "image_alt",
	"card_size": "card_size", "card": "card_size", "free_center": "free_center", "free_centre": "free_center", "free_square": "free_center",
	"bingo_mode": "bingo_mode", "bingo_variant": "bingo_mode", "bingo_win": "bingo_win", "win": "bingo_win",
	"solve_share": "solve_share", "share_to_solve": "solve_share",
	"grid_size": "grid_size", "grid": "grid_size", "backwards": "backwards", "reversed": "backwards",
	"jigsaw_size": "jigsaw_size", "pieces_per_side": "jigsaw_size", "rotation": "rotation", "rotate": "rotation",
	"sudoku_size": "sudoku_size", "sudoku_givens": "sudoku_givens", "givens": "sudoku_givens",
	"nono_picture": "nono_picture", "nono_cells": "nono_cells", "nono_check": "nono_check", "error_check": "nono_check",
	"break_minutes": "break_minutes", "minutes": "break_minutes", "duration": "break_minutes", "break_sound": "break_sound",
	"feedback_url": "feedback_url", "feedback": "feedback_url", "feedback_link": "feedback_url", "contact": "contact",
	"show_summary": "show_summary", "summary": "show_summary",
}

var typeAliases = map[string]model.SlideType{
	"multiple_choice": model.MultipleChoice, "multiplechoice": model.MultipleChoice, "mc": model.MultipleChoice, "poll": model.MultipleChoice, "choice": model.MultipleChoice, "choices": model.MultipleChoice,
	"quiz":       model.Quiz,
	"word_cloud": model.WordCloud, "wordcloud": model.WordCloud, "words": model.WordCloud,
	"open_text": model.OpenText, "open": model.OpenText, "open_ended": model.OpenText, "text": model.OpenText, "open_question": model.OpenText,
	"scale": model.Scale, "scales": model.Scale, "rating": model.Scale,
	"ranking": model.Ranking, "rank": model.Ranking,
	"qa": model.QA, "q&a": model.QA, "q_and_a": model.QA,
	"content": model.Content, "slide": model.Content, "info": model.Content,
	"points": model.Points, "100_points": model.Points,
	"number": model.Number, "guess_the_number": model.Number, "numeric": model.Number,
	"slider": model.Slider, "slider_with_target": model.Slider,
	"leaderboard": model.Leaderboard,
}

// splitList splits "a | b | c" on unescaped pipes ("\|" is a literal pipe)
// and drops empty items.
func splitList(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if v := strings.TrimSpace(cur.String()); v != "" {
			out = append(out, v)
		}
		cur.Reset()
	}
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '|':
			cur.WriteByte('|')
			i++
		case s[i] == '|':
			flush()
		default:
			cur.WriteByte(s[i])
		}
	}
	flush()
	return out
}

// splitTags splits a tags cell on |, ; or , (tags never contain them).
func splitTags(s string) []string {
	var out []string
	for _, t := range strings.FieldsFunc(s, func(r rune) bool { return r == '|' || r == ';' || r == ',' }) {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func parseBool(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "y", "x", "ja", "kyllä", "sant", "sand":
		return true
	}
	return false
}

// parseNumber accepts "12", "12.5" and the Nordic decimal comma "12,5".
func parseNumber(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if s == "" {
		return 0, false
	}
	if strings.Count(s, ",") == 1 && !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

func parseInt(s string) (int, bool) {
	f, ok := parseNumber(s)
	if !ok || f != float64(int(f)) || f < -1e9 || f > 1e9 {
		return 0, false
	}
	return int(f), true
}

// matchCorrect resolves correct answers given as 1-based numbers or as
// option labels (case-insensitive).
func matchCorrect(tokens []string, opts []model.Option) ([]string, string) {
	var ids []string
	seen := map[string]bool{}
	for _, tok := range tokens {
		id := ""
		if n, ok := parseInt(tok); ok && n >= 1 && n <= len(opts) {
			id = opts[n-1].ID
		} else {
			for _, o := range opts {
				if strings.EqualFold(strings.TrimSpace(o.Label), tok) {
					id = o.ID
					break
				}
			}
		}
		if id == "" {
			return nil, tok
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, ""
}

func labelsToOptions(labels []string) []model.Option {
	out := make([]model.Option, 0, len(labels))
	for _, l := range labels {
		out = append(out, model.Option{ID: model.NewID(), Label: l})
	}
	return out
}

// importCSVRows converts the documented CSV column format (see USAGE.md).
func importCSVRows(p *model.Presentation, rows []TableRow, sheet string, res *ImportResult) error {
	hi := -1
	for i, r := range rows {
		if !r.Empty() {
			hi = i
			break
		}
	}
	if hi < 0 {
		return fmt.Errorf("%w: the file is empty", ErrInvalid)
	}
	cols := map[string]int{}
	for i, h := range rows[hi].Cells {
		key := headerKey(h)
		if name, ok := csvColumns[key]; ok {
			if _, dup := cols[name]; !dup {
				cols[name] = i
			}
		} else if key != "" {
			res.issue(&res.Warnings, rows[hi], sheet, h, "unknown column ignored")
		}
	}
	if _, ok := cols["title"]; !ok {
		return fmt.Errorf("%w: the first row must be a header with at least a \"title\" column (and usually type, options, correct)", ErrInvalid)
	}
	get := func(r TableRow, name string) string {
		i, ok := cols[name]
		if !ok {
			return ""
		}
		return r.Cell(i)
	}
	for _, r := range rows[hi+1:] {
		if r.Empty() {
			continue
		}
		opts := splitList(get(r, "options"))
		correct := splitList(get(r, "correct"))
		typ := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(get(r, "type"), " ", "_"), "-", "_"))
		var st model.SlideType
		kind := ""
		if k, isQuiz := quizAliases[typ]; isQuiz {
			st, kind = model.Quiz, k
		} else if t, isNew := newTypeAliases[typ]; isNew {
			st = t
		} else if t, isEx := exerciseAliases[typ]; isEx {
			st = t
		} else if t, isPz := puzzleAliases[typ]; isPz {
			st = t
		} else if t, isSp := specialAliases[typ]; isSp {
			st = t
		} else if typ == "" {
			switch {
			case len(opts) > 0 && len(correct) > 0:
				st = model.Quiz
			case len(opts) > 0:
				st = model.MultipleChoice
			default:
				st = model.OpenText
			}
		} else if t, ok := typeAliases[typ]; ok {
			st = t
		} else {
			res.issue(&res.Errors, r, sheet, "type", "unknown question type %q (see the list of types in the import guide)", textutil.Line(get(r, "type"), 40))
			continue
		}
		s := model.Slide{Type: st, Title: get(r, "title"), Body: get(r, "body"), Notes: get(r, "notes"), Image: get(r, "image"),
			MinLabel: get(r, "min_label"), MaxLabel: get(r, "max_label"), Options: labelsToOptions(opts), QuizKind: kind}
		if st == model.Scale && len(s.Options) == 0 {
			s.Options = []model.Option{{ID: model.NewID(), Label: s.Title}}
		}
		ok := true
		intCol := func(name string, dst *int) {
			if v := get(r, name); v != "" {
				n, good := parseInt(v)
				if !good {
					res.issue(&res.Errors, r, sheet, name, "%q is not a whole number", textutil.Line(v, 40))
					ok = false
				}
				*dst = n
			}
		}
		intCol("time_limit", &s.TimeLimit)
		intCol("points", &s.Points)
		intCol("scale_min", &s.ScaleMin)
		intCol("scale_max", &s.ScaleMax)
		intCol("budget", &s.Budget)
		if st == model.Points {
			// "points" doubles as the budget for 100-points slides.
			if s.Budget == 0 {
				s.Budget = s.Points
			}
		}
		s.MultiSelect = parseBool(get(r, "multi_select"))
		newType := kind != "" || st == model.YesNo || st == model.NPS || st == model.FillBlanks || st == model.Categorize
		if newType {
			getr := func(name string) string { return get(r, name) }
			issue := func(col, format string, a ...any) { res.issue(&res.Errors, r, sheet, col, format, a...) }
			if !csvNewType(&s, opts, correct, splitList(get(r, "categories")), getr, issue) {
				continue
			}
		}
		if isExercise(st) {
			newType = true
			getr := func(name string) string { return get(r, name) }
			issue := func(col, format string, a ...any) { res.issue(&res.Errors, r, sheet, col, format, a...) }
			if !csvExercise(&s, correct, splitList(get(r, "categories")), getr, issue) {
				continue
			}
		}
		if st.IsPuzzle() {
			newType = true
			getr := func(name string) string { return get(r, name) }
			issue := func(col, format string, a ...any) { res.issue(&res.Errors, r, sheet, col, format, a...) }
			if !csvPuzzle(&s, opts, getr, issue) {
				continue
			}
		}
		if st.IsSpecial() {
			newType = true
			getr := func(name string) string { return get(r, name) }
			issue := func(col, format string, a ...any) { res.issue(&res.Errors, r, sheet, col, format, a...) }
			if !csvSpecial(&s, opts, getr, issue) {
				continue
			}
		}
		csvConfidence(&s, func(name string) string { return get(r, name) })
		if st == model.Number || st == model.Slider || kind == model.QuizNumber || (st == model.Prediction && s.Format == model.FormatNumber) {
			s.Unit = get(r, "unit")
			for name, dst := range map[string]*float64{"min": &s.MinValue, "max": &s.MaxValue} {
				if v := get(r, name); v != "" {
					f, good := parseNumber(v)
					if !good {
						res.issue(&res.Errors, r, sheet, name, "%q is not a number", textutil.Line(v, 40))
						ok = false
					}
					*dst = f
				}
			}
			if v := get(r, "correct"); v != "" {
				f, good := parseNumber(v)
				if !good {
					res.issue(&res.Errors, r, sheet, "correct", "%q is not a number", textutil.Line(v, 40))
					ok = false
				}
				s.CorrectValue = &f
				// Without an explicit range, widen the default 0–100 to
				// include the correct value.
				if get(r, "min") == "" && get(r, "max") == "" && (f < 0 || f > 100) {
					lim := 1e3
					for lim < math.Abs(f) && lim < 1e9 {
						lim *= 10
					}
					if f > 0 {
						s.MaxValue = lim
					} else {
						s.MinValue = -lim
					}
				}
			}
		} else if len(correct) > 0 && !newType {
			if st != model.Quiz {
				res.issue(&res.Warnings, r, sheet, "correct", "correct answers are only used by quiz questions; ignored")
			} else {
				ids, bad := matchCorrect(correct, s.Options)
				if bad != "" {
					res.issue(&res.Errors, r, sheet, "correct", "%q is not one of the options (give the option text or its number, 1 = first)", textutil.Line(bad, 60))
					ok = false
				}
				s.Correct = ids
			}
		}
		if s.Type == model.Quiz && s.Explanation == "" {
			s.Explanation = get(r, "explanation")
		}
		meta := RowMeta{Tags: splitTags(get(r, "tags")), Topic: textutil.Line(get(r, "topic"), model.MaxCatalogueTopic),
			Objective: textutil.Line(get(r, "objective"), model.MaxObjectiveRunes)}
		if v := get(r, "difficulty"); v != "" {
			d, good := parseDifficulty(v)
			if !good {
				res.issue(&res.Warnings, r, sheet, "difficulty", "%q is not a difficulty (1–5 or easy, medium, hard); ignored", textutil.Line(v, 40))
			}
			meta.Difficulty = d
		}
		if !ok {
			continue
		}
		before := len(p.Slides)
		addSlide(p, s, r, sheet, res)
		if len(p.Slides) > before {
			if res.Meta == nil {
				res.Meta = map[string]RowMeta{}
			}
			res.Meta[p.Slides[before].ID] = meta
		}
	}
	return nil
}

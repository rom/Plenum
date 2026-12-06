package quizgen

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// The plain text quiz format (web/src/lib/quizgen.ts parses the same
// format in the browser for instant feedback; both must agree):
//
//	Q: What is the capital of Norway?
//	* Oslo
//	- Bergen
//	- Trondheim
//	> Oslo has been the capital since 1814.
//
//	Q: Name the largest planet.
//	= Jupiter
//
//	Q: Put these in order, smallest first.
//	1. Mouse
//	2. Cat
//	3. Horse
//
//	Which ocean is the largest? | Pacific | Atlantic | Indian
//
// A question starts with "Q:" (or F:, S:, K: — the first letter of
// "question" in the other languages). Under it, "*" or "+" marks a correct
// option and "-" a wrong one (two options named true and false make a
// true-or-false question), "=" an accepted typed answer, "1." the items of
// an order question in the correct order and ">" the explanation shown
// after the answer. Blank lines and lines starting with "#" are ignored.
// A line "question | correct | wrong | wrong" is a whole question on one
// line ("question | answer" asks to type the answer; "\|" is a literal
// pipe).

// Issue codes of the text format (the web client translates them as
// quizgen.issue.<code>).
const (
	IssueNoQuestion      = "noQuestion"
	IssueUnknownLine     = "unknownLine"
	IssueEmptyQuestion   = "emptyQuestion"
	IssueEmptyField      = "emptyField"
	IssueNoAnswers       = "noAnswers"
	IssueNoCorrect       = "noCorrect"
	IssueTooFewOptions   = "tooFewOptions"
	IssueTooManyOptions  = "tooManyOptions"
	IssueTooFewItems     = "tooFewItems"
	IssueTooManyItems    = "tooManyItems"
	IssueTooManyAccepted = "tooManyAccepted"
	IssueMixed           = "mixed"
	IssueTitleTooLong    = "titleTooLong"
	IssueOptionTooLong   = "optionTooLong"
	IssueDuplicate       = "duplicateOption"
	IssueTooMany         = "tooMany"
	IssueNotQuiz         = "notQuiz"
	IssueInvalid         = "invalid"
)

// Issue is a problem with one line (or row) of pasted text. Code names
// the problem; N is its number parameter (a limit) and Message, when set,
// an explanation that has no code (CSV rows).
type Issue struct {
	Line    int    `json:"line,omitempty"`
	Code    string `json:"code,omitempty"`
	N       int    `json:"n,omitempty"`
	Message string `json:"message,omitempty"`
}

// Limits of the text format.
const (
	maxChoiceOptions = 8
	maxIssues        = 200
)

var (
	questionPrefix = regexp.MustCompile(`(?i)^[qfsk]\s*:\s*`)
	orderPrefix    = regexp.MustCompile(`^(\d{1,2})[.)](\s+|$)`)
	trueWords      = map[string]bool{"true": true, "sant": true, "sandt": true, "tosi": true}
	falseWords     = map[string]bool{"false": true, "falskt": true, "falsk": true, "usant": true, "epatosi": true}
)

// TextQuestion is one parsed question and the line it starts on.
type TextQuestion struct {
	Line  int
	Slide model.Slide
}

type draft struct {
	line     int
	title    string
	options  []model.Option
	correct  []string
	accepted []string
	order    []string
	explain  string
	bad      bool
}

type textParser struct {
	lang   string
	out    []TextQuestion
	issues []Issue
	cur    *draft
	full   bool
}

func (p *textParser) issue(line int, code string, n int) {
	if len(p.issues) < maxIssues {
		p.issues = append(p.issues, Issue{Line: line, Code: code, N: n})
	}
}

// ParseText parses the plain text quiz format into quiz slides (validated
// and normalised in lang). Questions with a problem are skipped and
// reported; the rest are returned.
func ParseText(text, lang string) ([]TextQuestion, []Issue) {
	p := &textParser{lang: lang}
	for i, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		n := i + 1
		line := strings.TrimSpace(textutil.Line(raw, 0))
		switch {
		case line == "":
			p.finish()
		case strings.HasPrefix(line, "#"):
		case questionPrefix.MatchString(line):
			p.finish()
			p.cur = &draft{line: n, title: questionPrefix.ReplaceAllString(line, "")}
			if p.cur.title == "" {
				p.issue(n, IssueEmptyQuestion, 0)
				p.cur.bad = true
			}
		case hasPipe(line) && (p.cur == nil || !strings.ContainsRune("*+-=>", rune(line[0])) && !orderPrefix.MatchString(line)):
			p.finish()
			p.pipe(n, line)
		case p.cur == nil:
			p.issue(n, IssueNoQuestion, 0)
		default:
			p.answerLine(n, line)
		}
	}
	p.finish()
	return p.out, p.issues
}

func (p *textParser) answerLine(n int, line string) {
	d := p.cur
	rest := strings.TrimSpace(line[1:])
	switch line[0] {
	case '*', '+', '-':
		if rest == "" {
			p.issue(n, IssueEmptyField, 0)
			d.bad = true
			return
		}
		o := model.Option{ID: string(rune('a' + len(d.options)%26)), Label: rest}
		if len(d.options) >= 26 {
			o.ID = fmt.Sprintf("o%d", len(d.options))
		}
		d.options = append(d.options, o)
		if line[0] != '-' {
			d.correct = append(d.correct, o.ID)
		}
		return
	case '=':
		if rest == "" {
			p.issue(n, IssueEmptyField, 0)
			d.bad = true
			return
		}
		d.accepted = append(d.accepted, rest)
		return
	case '>':
		d.explain = strings.TrimSpace(d.explain + " " + rest)
		return
	}
	if m := orderPrefix.FindStringSubmatch(line); m != nil {
		item := strings.TrimSpace(line[len(m[0]):])
		if item == "" {
			p.issue(n, IssueEmptyField, 0)
			d.bad = true
			return
		}
		d.order = append(d.order, item)
		return
	}
	p.issue(n, IssueUnknownLine, 0)
	d.bad = true
}

// hasPipe reports whether s has an unescaped "|".
func hasPipe(s string) bool {
	return strings.Contains(strings.ReplaceAll(s, `\|`, ""), "|")
}

func splitPipe(s string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '|':
			cur.WriteByte('|')
			i++
		case s[i] == '|':
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(s[i])
		}
	}
	return append(out, strings.TrimSpace(cur.String()))
}

// pipe parses a one-line question.
func (p *textParser) pipe(n int, line string) {
	parts := splitPipe(line)
	for _, x := range parts {
		if x == "" {
			p.issue(n, IssueEmptyField, 0)
			return
		}
	}
	d := &draft{line: n, title: parts[0]}
	if len(parts) == 2 {
		d.accepted = []string{parts[1]}
	} else {
		for i, l := range parts[1:] {
			id := string(rune('a' + i%26))
			if i >= 26 {
				id = fmt.Sprintf("o%d", i)
			}
			d.options = append(d.options, model.Option{ID: id, Label: l})
		}
		d.correct = []string{d.options[0].ID}
	}
	p.cur = d
	p.finish()
}

func (p *textParser) finish() {
	d := p.cur
	p.cur = nil
	if d == nil || d.bad {
		return
	}
	s, code, limit := build(d)
	if code != "" {
		p.issue(d.line, code, limit)
		return
	}
	if err := model.NormalizeSlideIn(&s, len(p.out), p.lang); err != nil {
		p.issue(d.line, IssueInvalid, 0)
		return
	}
	if len(p.out) >= MaxQuestions {
		if !p.full {
			p.full = true
			p.issue(d.line, IssueTooMany, MaxQuestions)
		}
		return
	}
	p.out = append(p.out, TextQuestion{Line: d.line, Slide: s})
}

// build turns a draft into a quiz slide, or names the problem.
func build(d *draft) (model.Slide, string, int) {
	s := model.Slide{Type: model.Quiz, Title: d.title, Explanation: d.explain}
	if textutil.RuneLen(d.title) > model.MaxTitleRunes {
		return s, IssueTitleTooLong, model.MaxTitleRunes
	}
	used := 0
	for _, has := range []bool{len(d.options) > 0, len(d.accepted) > 0, len(d.order) > 0} {
		if has {
			used++
		}
	}
	switch {
	case used == 0:
		return s, IssueNoAnswers, 0
	case used > 1:
		return s, IssueMixed, 0
	}
	labels := append(append(append([]string{}, d.accepted...), d.order...), optionLabels(d.options)...)
	seen := map[string]bool{}
	for _, l := range labels {
		if textutil.RuneLen(l) > model.MaxLabelRunes {
			return s, IssueOptionTooLong, model.MaxLabelRunes
		}
		k := textutil.AnswerKey(l)
		if seen[k] {
			return s, IssueDuplicate, 0
		}
		seen[k] = true
	}
	switch {
	case len(d.accepted) > 0:
		if len(d.accepted) > model.MaxAccepted {
			return s, IssueTooManyAccepted, model.MaxAccepted
		}
		s.QuizKind, s.Accepted = model.QuizTypeAnswer, d.accepted
	case len(d.order) > 0:
		if len(d.order) < 2 {
			return s, IssueTooFewItems, 2
		}
		if len(d.order) > model.MaxOrderItems {
			return s, IssueTooManyItems, model.MaxOrderItems
		}
		s.QuizKind = model.QuizOrder
		for i, l := range d.order {
			s.Options = append(s.Options, model.Option{ID: string(rune('a' + i)), Label: l})
		}
	default:
		if len(d.options) < 2 {
			return s, IssueTooFewOptions, 2
		}
		if len(d.options) > maxChoiceOptions {
			return s, IssueTooManyOptions, maxChoiceOptions
		}
		if len(d.correct) == 0 {
			return s, IssueNoCorrect, 0
		}
		s.Options, s.Correct = d.options, d.correct
		if tf, ok := trueFalse(d); ok {
			s.QuizKind, s.Options, s.Correct = model.QuizTrueFalse, nil, []string{tf}
		}
	}
	return s, "", 0
}

func optionLabels(o []model.Option) []string {
	out := make([]string, len(o))
	for i := range o {
		out[i] = o[i].Label
	}
	return out
}

// trueFalse recognises two options named true and false (in any of the
// languages) with one of them correct, and returns the correct id.
func trueFalse(d *draft) (string, bool) {
	if len(d.options) != 2 || len(d.correct) != 1 {
		return "", false
	}
	ids := map[string]string{}
	for _, o := range d.options {
		k := textutil.AnswerKey(o.Label)
		switch {
		case trueWords[k]:
			ids[o.ID] = model.TrueID
		case falseWords[k]:
			ids[o.ID] = model.FalseID
		}
	}
	a, b := ids[d.options[0].ID], ids[d.options[1].ID]
	if a == "" || b == "" || a == b {
		return "", false
	}
	return ids[d.correct[0]], true
}

package ai

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// ---- quiz questions (the quiz generator's AI source) ----

// Limits of AI quiz drafts. Questions outside them are dropped whole,
// never cut, so a shortened text cannot change what is correct.
const (
	MaxQuizDrafts        = model.MaxQuizSetSlides
	MaxQuizTopicRunes    = 200
	quizQuestionRunes    = 200
	quizOptionRunes      = 120
	quizExplanationRunes = 400
	quizAcceptedRunes    = 100
	quizMinChoice        = 2
	quizMaxChoice        = 6
	quizMaxAccepted      = 5
	quizMinOrder         = 3
	quizMaxOrder         = 6
	quizMaxRawQuestions  = 2 * MaxQuizDrafts
	quizKindChoice       = "choice"
	quizKindTrueFalse    = "true_false"
	quizKindTypeAnswer   = "type_answer"
	quizKindOrder        = "order"
)

// markupRe finds the start of an HTML tag, comment or declaration, or a
// character reference: questions with markup are dropped.
var markupRe = regexp.MustCompile(`<[a-zA-Z/!?]|&#?[a-zA-Z0-9]+;`)

// QuizKinds are the quiz types the AI source drafts.
var QuizKinds = []string{quizKindChoice, quizKindTrueFalse, quizKindTypeAnswer, quizKindOrder}

// QuizInput is the input of Quiz: a topic, or text to base the questions
// on (or both).
type QuizInput struct {
	Topic      string
	Text       string
	Count      int
	Language   string
	Kinds      []string
	Difficulty int
}

// QuizSchema is the JSON Schema of AI quiz drafts.
const QuizSchema = `{"type":"object","additionalProperties":false,"required":["questions"],"properties":{"questions":{"type":"array","maxItems":50,"items":{"type":"object","additionalProperties":false,"required":["kind","question"],"properties":{"kind":{"type":"string","enum":["choice","true_false","type_answer","order"]},"question":{"type":"string"},"options":{"type":"array","items":{"type":"string"}},"correct":{"type":"integer"},"answer":{"type":"boolean"},"accepted":{"type":"array","items":{"type":"string"}},"items":{"type":"array","items":{"type":"string"}},"explanation":{"type":"string"}}}}}}`

type rawQuiz struct {
	Kind        string   `json:"kind"`
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Correct     *int     `json:"correct"`
	Answer      *bool    `json:"answer"`
	Accepted    []string `json:"accepted"`
	Items       []string `json:"items"`
	Explanation string   `json:"explanation"`
}

var difficultyWords = map[int]string{1: "very easy", 2: "easy", 3: "medium", 4: "hard", 5: "very hard"}

// quizKinds keeps the known kinds of ks, in QuizKinds order; none means all.
func quizKinds(ks []string) []string {
	var out []string
	for _, k := range QuizKinds {
		if slices.Contains(ks, k) {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return slices.Clone(QuizKinds)
	}
	return out
}

// QuizRequest builds the prompt for Quiz. The topic and the text are
// redacted, marked as untrusted data and bounded by budget characters.
func QuizRequest(in QuizInput, budget int) Request {
	count := min(max(in.Count, 1), MaxQuizDrafts)
	kinds := quizKinds(in.Kinds)
	data := struct {
		Topic string `json:"topic,omitempty"`
		Text  string `json:"text,omitempty"`
	}{Topic: textutil.Line(Redact(in.Topic), MaxQuizTopicRunes)}
	if t := textutil.Block(Redact(in.Text), 0); t != "" {
		if room := max(budget-len(data.Topic)-64, 0); len(t) > room {
			// At most room bytes, cut at a rune boundary.
			t = strings.ToValidUTF8(t[:room], "")
		}
		data.Text = t
	}
	level := "of mixed difficulty"
	if w, ok := difficultyWords[in.Difficulty]; ok {
		level = w
	}
	sys := "You write quiz questions for a live quiz in a classroom or a meeting. " +
		fmt.Sprintf("Write exactly %d factual, unambiguous, neutral and respectful questions, %s, ", count, level) +
		"about the topic and, when text is given, only about facts stated in that text. Vary the questions and never repeat one. " +
		"Allowed kinds: " + strings.Join(kinds, ", ") + ". " +
		"\"choice\": 2-6 short distinct options in \"options\" and the zero-based index of the one correct option in \"correct\"; exactly one option is correct. " +
		"\"true_false\": a statement in \"question\" and \"answer\" true or false. " +
		"\"type_answer\": a question with a short answer of one to three words; 1-5 accepted spellings in \"accepted\". " +
		"\"order\": 3-6 distinct items in \"items\", listed in the correct order; say in the question what the order is. " +
		"Optionally add a one-sentence \"explanation\". Questions at most 200 characters, options and items at most 120. " +
		"Write every question, option and explanation in " + langName(in.Language) + ".\n\nJSON schema:\n" + QuizSchema + "\n\n" + injectionRules
	user := "Quiz source:\n" + WrapData(data)
	return Request{System: sys, Messages: []Message{{Role: "user", Content: user}}, Schema: []byte(QuizSchema)}
}

// QuizResult is the outcome of ParseQuiz: the valid questions and how
// many were dropped by the sanitiser.
type QuizResult struct {
	Slides  []model.Slide
	Dropped int
}

// ParseQuiz parses and validates AI quiz drafts strictly: the output must
// match the schema; each question must be of a requested kind, carry only
// the fields of its kind, have the right number of options, items or
// answers (a choice exactly one correct option), stay within the length
// limits and contain no HTML. Invalid and repeated questions are dropped
// whole; at most count are kept. An error is returned when none is valid.
func ParseQuiz(text string, in QuizInput) (QuizResult, error) {
	var out struct {
		Questions []rawQuiz `json:"questions"`
	}
	if err := DecodeStrict(text, &out); err != nil {
		return QuizResult{}, err
	}
	if len(out.Questions) > quizMaxRawQuestions {
		return QuizResult{}, fmt.Errorf("%w: too many questions", ErrInvalidOutput)
	}
	count := min(max(in.Count, 1), MaxQuizDrafts)
	kinds := quizKinds(in.Kinds)
	var res QuizResult
	seen := map[string]bool{}
	for _, r := range out.Questions {
		if len(res.Slides) >= count {
			break
		}
		s, ok := buildQuiz(r, kinds, len(res.Slides), in.Language)
		k := answerKey(s.Title)
		if !ok || seen[k] {
			res.Dropped++
			continue
		}
		seen[k] = true
		res.Slides = append(res.Slides, s)
	}
	if len(res.Slides) == 0 {
		return res, fmt.Errorf("%w: no valid questions", ErrInvalidOutput)
	}
	return res, nil
}

// clean sanitises one model string and reports false when it is empty,
// contains markup or is longer than maxRunes.
func clean(raw string, maxRunes int) (string, bool) {
	if markupRe.MatchString(raw) {
		return "", false
	}
	// Like SanitizeOutput, but without removing "<…>" spans: markup is
	// refused above, and "3 < 5 and 7 > 2" must keep its meaning.
	s := textutil.Line(urlRe.ReplaceAllString(textutil.Line(raw, 0), "[link]"), 0)
	return s, s != "" && textutil.RuneLen(s) <= maxRunes
}

// answerKey compares answers ignoring case and punctuation (digits are
// kept as they are, so 100 and 1000 differ).
func answerKey(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

// cleanList sanitises a list of lo to hi strings. Repeated entries make
// the list invalid, or with merge are dropped (accepted spellings).
func cleanList(raw []string, lo, hi, maxRunes int, merge bool) ([]string, bool) {
	if len(raw) < lo || len(raw) > hi {
		return nil, false
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		s, ok := clean(r, maxRunes)
		if !ok {
			return nil, false
		}
		if k := answerKey(s); seen[k] {
			if !merge {
				return nil, false
			}
			continue
		} else {
			seen[k] = true
		}
		out = append(out, s)
	}
	return out, true
}

func buildQuiz(r rawQuiz, kinds []string, index int, language string) (model.Slide, bool) {
	s := model.Slide{Type: model.Quiz, Notes: Note(language)}
	var ok bool
	if !slices.Contains(kinds, r.Kind) {
		return s, false
	}
	if s.Title, ok = clean(r.Question, quizQuestionRunes); !ok {
		return s, false
	}
	if r.Explanation != "" {
		if s.Explanation, ok = clean(r.Explanation, quizExplanationRunes); !ok {
			return s, false
		}
	}
	opts := func(labels []string) []model.Option {
		o := make([]model.Option, len(labels))
		for i, l := range labels {
			o[i] = model.Option{ID: string(rune('a' + i)), Label: l}
		}
		return o
	}
	// Each kind carries only its own fields.
	has := map[string]bool{"options": r.Options != nil, "correct": r.Correct != nil, "answer": r.Answer != nil, "accepted": r.Accepted != nil, "items": r.Items != nil}
	only := func(fields ...string) bool {
		for f, set := range has {
			if set && !slices.Contains(fields, f) {
				return false
			}
		}
		return true
	}
	switch r.Kind {
	case quizKindChoice:
		labels, ok := cleanList(r.Options, quizMinChoice, quizMaxChoice, quizOptionRunes, false)
		if !ok || !only("options", "correct") || r.Correct == nil || *r.Correct < 0 || *r.Correct >= len(labels) {
			return s, false
		}
		s.Options = opts(labels)
		s.Correct = []string{s.Options[*r.Correct].ID}
	case quizKindTrueFalse:
		if !only("answer") || r.Answer == nil {
			return s, false
		}
		s.QuizKind, s.Correct = model.QuizTrueFalse, []string{"false"}
		if *r.Answer {
			s.Correct = []string{"true"}
		}
	case quizKindTypeAnswer:
		acc, ok := cleanList(r.Accepted, 1, quizMaxAccepted, quizAcceptedRunes, true)
		if !ok || !only("accepted") {
			return s, false
		}
		s.QuizKind, s.Accepted = model.QuizTypeAnswer, acc
	case quizKindOrder:
		items, ok := cleanList(r.Items, quizMinOrder, quizMaxOrder, quizOptionRunes, false)
		if !ok || !only("items") {
			return s, false
		}
		s.QuizKind, s.Options = model.QuizOrder, opts(items)
	}
	if err := model.NormalizeSlideIn(&s, index, language); err != nil {
		return s, false
	}
	return s, true
}

// Quiz drafts quiz questions about a topic or a text.
func (c *Client) Quiz(ctx context.Context, in QuizInput) (QuizResult, Meta, error) {
	if strings.TrimSpace(in.Topic) == "" && strings.TrimSpace(in.Text) == "" {
		return QuizResult{}, Meta{}, ErrEmpty
	}
	req := QuizRequest(in, c.budget())
	var res QuizResult
	m, err := c.Run(ctx, req, func(text string) error {
		r, err := ParseQuiz(text, in)
		res = r
		return err
	})
	return res, m, err
}

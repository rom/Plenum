package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Output limits applied after parsing.
const (
	MaxDraftSlides    = 30
	MaxThemes         = 8
	MaxQuotes         = 3
	MaxFollowUps      = 5
	maxOptions        = 8
	maxTitleRunes     = 200
	maxOptionRunes    = 120
	maxSummaryRunes   = 500
	maxQuoteRunes     = 240
	maxRationaleRunes = 300
	itemRunes         = 600
)

var langNames = map[string]string{"en": "English", "sv": "Swedish", "nb": "Norwegian (Bokmål)", "da": "Danish", "fi": "Finnish"}

// aiNotes labels generated slides in the speaker notes.
var aiNotes = map[string]string{
	"en": "Suggested by AI — review before presenting.",
	"sv": "Föreslagen av AI — granska innan du presenterar.",
	"nb": "Foreslått av KI — gå gjennom før du presenterer.",
	"da": "Foreslået af AI — gennemgå før du præsenterer.",
	"fi": "Tekoälyn ehdottama — tarkista ennen esittämistä.",
}

func langName(l string) string {
	if n, ok := langNames[l]; ok {
		return n
	}
	return langNames["en"]
}

// Note returns the "suggested by AI" speaker note in language l.
func Note(l string) string {
	if n, ok := aiNotes[l]; ok {
		return n
	}
	return aiNotes["en"]
}

// ---- question generation ----

// SourceSlide is one slide (or outline section) of a document to turn into
// questions.
type SourceSlide struct {
	Title   string   `json:"title"`
	Bullets []string `json:"bullets,omitempty"`
	Notes   string   `json:"notes,omitempty"`
}

// QuestionsInput is the input of Questions.
type QuestionsInput struct {
	Title    string
	Slides   []SourceSlide
	Language string
}

// QuestionsSchema is the JSON Schema of question drafts.
const QuestionsSchema = `{"type":"object","additionalProperties":false,"required":["slides"],"properties":{"slides":{"type":"array","maxItems":30,"items":{"type":"object","additionalProperties":false,"required":["type","title"],"properties":{"type":{"type":"string","enum":["multiple_choice","word_cloud","open_text","scale","ranking","quiz"]},"title":{"type":"string"},"options":{"type":"array","items":{"type":"string"}},"correct":{"type":"array","items":{"type":"integer"}},"min_label":{"type":"string"},"max_label":{"type":"string"}}}}}}`

type rawSlide struct {
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Options  []string `json:"options"`
	Correct  []int    `json:"correct"`
	MinLabel string   `json:"min_label"`
	MaxLabel string   `json:"max_label"`
}

// QuestionsRequest builds the prompt for Questions. Document text is
// redacted and bounded by budget characters.
func QuestionsRequest(in QuestionsInput, budget int) Request {
	var src []SourceSlide
	used := 0
	for _, s := range in.Slides {
		cs := SourceSlide{Title: textutil.Line(Redact(s.Title), 300), Notes: textutil.Line(Redact(s.Notes), 800)}
		for _, b := range s.Bullets {
			if b = textutil.Line(Redact(b), 300); b != "" && len(cs.Bullets) < 20 {
				cs.Bullets = append(cs.Bullets, b)
			}
		}
		n := len(cs.Title) + len(cs.Notes) + 16
		for _, b := range cs.Bullets {
			n += len(b) + 4
		}
		if cs.Title == "" && len(cs.Bullets) == 0 {
			continue
		}
		if used+n > budget {
			break
		}
		used += n
		src = append(src, cs)
	}
	sys := "You help a presenter turn slides or a document outline into interactive audience questions for a live polling tool. " +
		"Suggest 3 to 12 varied, neutral, respectful questions (multiple choice, word cloud, open text, scale, ranking, quiz) that engage the audience with the content. " +
		"Quizzes need 2-8 options and the zero-based indexes of the correct options in \"correct\". Scales use \"options\" as statements rated 1-5 with min_label and max_label. " +
		"Multiple choice and ranking need 2-8 short options. Word cloud and open text questions have no options. " +
		"Write every title and option in " + langName(in.Language) + ".\n\nJSON schema:\n" + QuestionsSchema + "\n\n" + injectionRules
	user := "Presentation title: " + textutil.Line(Redact(in.Title), 200) + "\nSlides:\n" + WrapData(src)
	return Request{System: sys, Messages: []Message{{Role: "user", Content: user}}, Schema: []byte(QuestionsSchema)}
}

// ParseQuestions parses and validates question drafts. Invalid slides are
// dropped; an error is returned when none is valid.
func ParseQuestions(text, language string) ([]model.Slide, error) {
	var out struct {
		Slides []rawSlide `json:"slides"`
	}
	if err := DecodeStrict(text, &out); err != nil {
		return nil, err
	}
	allowed := map[string]bool{"multiple_choice": true, "word_cloud": true, "open_text": true, "scale": true, "ranking": true, "quiz": true}
	var slides []model.Slide
	for _, r := range out.Slides {
		if len(slides) >= MaxDraftSlides {
			break
		}
		if !allowed[r.Type] {
			continue
		}
		if s, ok := buildSlide(r, len(slides), language); ok {
			slides = append(slides, s)
		}
	}
	if len(slides) == 0 {
		return nil, fmt.Errorf("%w: no valid slides", ErrInvalidOutput)
	}
	return slides, nil
}

// buildSlide turns a raw draft into a normalised slide, or reports false.
func buildSlide(r rawSlide, index int, language string) (model.Slide, bool) {
	s := model.Slide{Type: model.SlideType(r.Type), Title: SanitizeOutput(r.Title, maxTitleRunes), Notes: Note(language)}
	if s.Title == "" {
		return s, false
	}
	seen := map[string]bool{}
	pos := map[int]string{}
	for i, o := range r.Options {
		l := SanitizeOutput(o, maxOptionRunes)
		k := strings.ToLower(l)
		if l == "" || seen[k] || len(s.Options) >= maxOptions {
			continue
		}
		seen[k] = true
		opt := model.Option{ID: model.NewID(), Label: l}
		pos[i] = opt.ID
		s.Options = append(s.Options, opt)
	}
	switch s.Type {
	case model.Quiz:
		for _, c := range r.Correct {
			if id, ok := pos[c]; ok && !containsStr(s.Correct, id) {
				s.Correct = append(s.Correct, id)
			}
		}
	case model.Scale:
		if len(s.Options) == 0 {
			s.Options = []model.Option{{ID: model.NewID(), Label: textutil.Line(s.Title, maxOptionRunes)}}
		}
		s.ScaleMin, s.ScaleMax = 1, 5
		s.MinLabel = SanitizeOutput(r.MinLabel, 60)
		s.MaxLabel = SanitizeOutput(r.MaxLabel, 60)
	case model.WordCloud, model.OpenText:
		s.Options = nil
	}
	if err := model.NormalizeSlide(&s, index); err != nil {
		return s, false
	}
	return s, true
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Questions drafts interactive slides from document slides.
func (c *Client) Questions(ctx context.Context, in QuestionsInput) ([]model.Slide, Meta, error) {
	req := QuestionsRequest(in, c.budget())
	var slides []model.Slide
	m, err := c.Run(ctx, req, func(text string) error {
		s, err := ParseQuestions(text, in.Language)
		slides = s
		return err
	})
	return slides, m, err
}

// ---- summaries ----

// SummaryInput is the input of Summarize.
type SummaryInput struct {
	Title    string
	Items    []Item
	Language string
}

// Theme is one AI-identified theme with representative quotes.
type Theme struct {
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Quotes  []string `json:"quotes"`
	Count   int      `json:"count"`
}

// Summary is the result of Summarize.
type Summary struct {
	Overview string  `json:"overview"`
	Themes   []Theme `json:"themes"`
}

// SummarySchema is the JSON Schema of summaries.
const SummarySchema = `{"type":"object","additionalProperties":false,"required":["overview","themes"],"properties":{"overview":{"type":"string"},"themes":{"type":"array","maxItems":8,"items":{"type":"object","additionalProperties":false,"required":["title","summary","quotes"],"properties":{"title":{"type":"string"},"summary":{"type":"string"},"quotes":{"type":"array","maxItems":3,"items":{"type":"string"}},"count":{"type":"integer"}}}}}}`

// SummaryRequest builds the prompt for Summarize. Items must already be
// prepared with PrepareItems.
func SummaryRequest(in SummaryInput) Request {
	sys := "You summarise the anonymous answers and audience questions of a live session for the presenter. " +
		"Group them into 2 to 8 themes. For each theme give a short title, a one or two sentence neutral summary, " +
		"up to 3 representative quotes copied word for word from the data, and how many answers belong to it (count). " +
		"Also give a two or three sentence overview. Do not judge or identify individuals. " +
		"Write titles, summaries and the overview in " + langName(in.Language) + "; keep quotes in their original language.\n\nJSON schema:\n" +
		SummarySchema + "\n\n" + injectionRules
	user := "Session title: " + textutil.Line(Redact(in.Title), 200) + "\nAnswers and questions:\n" + WrapData(in.Items)
	return Request{System: sys, Messages: []Message{{Role: "user", Content: user}}, Schema: []byte(SummarySchema)}
}

// ParseSummary parses and validates a summary. Quotes that do not occur
// in the input items are dropped, so the model cannot put words into
// participants' mouths (or smuggle injected text out as a "quote").
func ParseSummary(text string, items []Item) (*Summary, error) {
	var raw Summary
	if err := DecodeStrict(text, &raw); err != nil {
		return nil, err
	}
	corpus := make([]string, 0, len(items))
	for _, it := range items {
		corpus = append(corpus, foldKey(it.Text))
	}
	out := &Summary{Overview: SanitizeOutput(raw.Overview, maxSummaryRunes), Themes: []Theme{}}
	for _, t := range raw.Themes {
		if len(out.Themes) >= MaxThemes {
			break
		}
		th := Theme{Title: SanitizeOutput(t.Title, 80), Summary: SanitizeOutput(t.Summary, maxSummaryRunes), Quotes: []string{}}
		if th.Title == "" {
			continue
		}
		th.Count = min(max(t.Count, 0), len(items))
		for _, q := range t.Quotes {
			q = SanitizeOutput(q, maxQuoteRunes)
			if len(th.Quotes) < MaxQuotes && quoted(q, corpus) && !containsStr(th.Quotes, q) {
				th.Quotes = append(th.Quotes, q)
			}
		}
		out.Themes = append(out.Themes, th)
	}
	if len(out.Themes) == 0 {
		return nil, fmt.Errorf("%w: no themes", ErrInvalidOutput)
	}
	return out, nil
}

// emptyOrTooLarge explains why nothing could be sent: there was no text,
// or none of it fit the input budget.
func emptyOrTooLarge(items []Item) error {
	for _, it := range items {
		if !textutil.IsBlank(it.Text) {
			return ErrInputTooLarge
		}
	}
	return ErrEmpty
}

func foldKey(s string) string { return strings.Join(strings.Fields(textutil.Fold(s)), " ") }

func quoted(q string, corpus []string) bool {
	k := foldKey(strings.Trim(q, "\"“”„«»'… ."))
	if len([]rune(k)) < 3 {
		return false
	}
	for _, c := range corpus {
		if strings.Contains(c, k) {
			return true
		}
	}
	return false
}

// Summarize groups participant text into themes with quotes.
func (c *Client) Summarize(ctx context.Context, in SummaryInput) (*Summary, Meta, error) {
	prepared := PrepareItems(in.Items, itemRunes, c.budget())
	if len(prepared) == 0 {
		return nil, Meta{}, emptyOrTooLarge(in.Items)
	}
	in.Items = prepared
	var sum *Summary
	m, err := c.Run(ctx, SummaryRequest(in), func(text string) error {
		s, err := ParseSummary(text, in.Items)
		sum = s
		return err
	})
	return sum, m, err
}

// ---- follow-up suggestions ----

// ResultLine is the aggregated result of one question: no participant
// data except counts and visible text answers.
type ResultLine struct {
	Question string `json:"question"`
	Type     string `json:"type"`
	Result   string `json:"result,omitempty"`
}

// FollowUpInput is the input of FollowUps.
type FollowUpInput struct {
	Title    string
	Results  []ResultLine
	Items    []Item
	Language string
	// Focus, when set, is the question the presenter is on: suggestions
	// follow up on that question only ("Ask follow-up" in the console).
	Focus string
	// Types limits the suggested question types (default FollowUpTypes).
	Types []string
}

// FollowUpTypes are the question types FollowUps may suggest.
var FollowUpTypes = []string{"multiple_choice", "word_cloud", "open_text", "scale", "ranking"}

// followUpSchema is the JSON Schema of follow-up suggestions of the given
// types.
func followUpSchema(types []string) string {
	enum, _ := json.Marshal(types)
	return `{"type":"object","additionalProperties":false,"required":["suggestions"],"properties":{"suggestions":{"type":"array","maxItems":5,"items":{"type":"object","additionalProperties":false,"required":["type","title","rationale"],"properties":{"type":{"type":"string","enum":` +
		string(enum) + `},"title":{"type":"string"},"options":{"type":"array","items":{"type":"string"}},"min_label":{"type":"string"},"max_label":{"type":"string"},"rationale":{"type":"string"}}}}}}`
}

// followUpTypes returns the allowed subset of types (all when empty).
func followUpTypes(types []string) []string {
	if len(types) == 0 {
		return FollowUpTypes
	}
	var out []string
	for _, t := range types {
		if slices.Contains(FollowUpTypes, t) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return FollowUpTypes
	}
	return out
}

// FollowUp is a suggested next question.
type FollowUp struct {
	Slide     model.Slide `json:"slide"`
	Rationale string      `json:"rationale"`
}

// FollowUpSchema is the JSON Schema of follow-up suggestions.
var FollowUpSchema = followUpSchema(FollowUpTypes)

type rawFollowUp struct {
	Type      string   `json:"type"`
	Title     string   `json:"title"`
	Options   []string `json:"options"`
	MinLabel  string   `json:"min_label"`
	MaxLabel  string   `json:"max_label"`
	Rationale string   `json:"rationale"`
}

// FollowUpRequest builds the prompt for FollowUps.
func FollowUpRequest(in FollowUpInput) Request {
	res := make([]ResultLine, 0, len(in.Results))
	for _, r := range in.Results {
		res = append(res, ResultLine{Question: textutil.Line(Redact(r.Question), 300), Type: r.Type, Result: textutil.Line(Redact(r.Result), 1200)})
	}
	types := followUpTypes(in.Types)
	schema := followUpSchema(types)
	task := "Based on the results so far, suggest 2 to 5 follow-up questions that deepen the discussion, clarify disagreements or check understanding. "
	if in.Focus != "" {
		task = "The presenter wants to ask a follow-up to the question they are showing now. Based on its results so far, suggest 2 to 5 follow-up questions " +
			"that dig deeper into this question's answers, clarify disagreements or check understanding. "
	}
	sys := "You help a presenter during a live session. " + task +
		"Each has a type (" + strings.Join(types, ", ") + "), " +
		"a title, options where the type needs them (2-8 short options; scale options are statements rated 1-5) and a one sentence rationale for the presenter. " +
		"Be neutral and respectful. Write everything in " + langName(in.Language) + ".\n\nJSON schema:\n" + schema + "\n\n" + injectionRules
	user := "Session title: " + textutil.Line(Redact(in.Title), 200) + "\n"
	if in.Focus != "" {
		user += "Current question: " + textutil.Line(Redact(in.Focus), 300) + "\n"
	}
	user += "Results so far:\n" + WrapData(map[string]any{"results": res, "answers": in.Items})
	return Request{System: sys, Messages: []Message{{Role: "user", Content: user}}, Schema: []byte(schema)}
}

// ParseFollowUps parses and validates follow-up suggestions.
// Only suggestions of the given types are kept (all FollowUpTypes when none
// are given).
func ParseFollowUps(text, language string, types ...string) ([]FollowUp, error) {
	var raw struct {
		Suggestions []rawFollowUp `json:"suggestions"`
	}
	if err := DecodeStrict(text, &raw); err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, t := range followUpTypes(types) {
		allowed[t] = true
	}
	out := []FollowUp{}
	for _, r := range raw.Suggestions {
		if len(out) >= MaxFollowUps {
			break
		}
		if !allowed[r.Type] {
			continue
		}
		s, ok := buildSlide(rawSlide{Type: r.Type, Title: r.Title, Options: r.Options, MinLabel: r.MinLabel, MaxLabel: r.MaxLabel}, len(out), language)
		if !ok {
			continue
		}
		out = append(out, FollowUp{Slide: s, Rationale: SanitizeOutput(r.Rationale, maxRationaleRunes)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no valid suggestions", ErrInvalidOutput)
	}
	return out, nil
}

// FollowUps suggests next questions from the results so far.
func (c *Client) FollowUps(ctx context.Context, in FollowUpInput) ([]FollowUp, Meta, error) {
	budget := c.budget()
	used := 0
	var res []ResultLine
	for _, r := range in.Results {
		n := len(r.Question) + len(r.Result) + 32
		if used+n > budget/2 {
			break
		}
		used += n
		res = append(res, r)
	}
	in.Results = res
	prepared := PrepareItems(in.Items, 300, budget-used)
	if len(res) == 0 && len(prepared) == 0 {
		return nil, Meta{}, emptyOrTooLarge(in.Items)
	}
	in.Items = prepared
	var fs []FollowUp
	m, err := c.Run(ctx, FollowUpRequest(in), func(text string) error {
		f, err := ParseFollowUps(text, in.Language, in.Types...)
		fs = f
		return err
	})
	return fs, m, err
}

// Package questionbank holds the curated question bank: ready-made
// questions (icebreakers, feedback, retrospectives, quizzes …) written in
// every supported language. The server installs them as starter content
// of the content catalogue, once per language, linked as translations of
// each other (see internal/server/catalogue_starter.go).
//
// The bank is embedded YAML, one file per category under data/. A file
// names its category, its topic and tags, and lists its questions. A
// question has a stable id, the language-neutral settings of its slide
// (type, quiz kind, correct answers, ranges …) and, for each language,
// the texts: title, options, labels, accepted answers, explanation.
// Options, categories and match partners are given per language in the
// same order; the ids of options and categories are the neutral ones (or
// a, b, c … when the neutral slide lists none), so correct answers are
// written once.
package questionbank

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rom/plenum/internal/model"
)

//go:embed data/*.yaml
var files embed.FS

// Langs are the languages every question is written in.
var Langs = model.Langs

// MaxIDLen keeps "starter:" + an id within a database key.
const MaxIDLen = 40

// SwedishStandardTag marks the Swedish standard questions: questions
// common in Swedish workplaces, schools and the public sector (employee
// and school surveys, work environment, course evaluation, customer
// satisfaction, GDPR, emergency preparedness, the right of public access,
// Swedish general knowledge and proverbs). They are written in every
// language like the rest of the bank; their files (data/*-sv-*.yaml)
// name the public sources they follow.
const SwedishStandardTag = "svensk-standard"

// Text is the language-dependent part of a question.
type Text struct {
	Title       string   `yaml:"title"`
	Body        string   `yaml:"body,omitempty"`
	Notes       string   `yaml:"notes,omitempty"`
	Options     []string `yaml:"options,omitempty"`
	Matches     []string `yaml:"matches,omitempty"`
	Categories  []string `yaml:"categories,omitempty"`
	MinLabel    string   `yaml:"min_label,omitempty"`
	MaxLabel    string   `yaml:"max_label,omitempty"`
	Accepted    []string `yaml:"accepted,omitempty"`
	Explanation string   `yaml:"explanation,omitempty"`
	Unit        string   `yaml:"unit,omitempty"`
	Cloze       string   `yaml:"cloze,omitempty"`
}

type entry struct {
	ID         string      `yaml:"id"`
	Tags       []string    `yaml:"tags,omitempty"`
	Difficulty int         `yaml:"difficulty,omitempty"`
	Slide      model.Slide `yaml:"slide"`
	EN         *Text       `yaml:"en"`
	SV         *Text       `yaml:"sv"`
	NB         *Text       `yaml:"nb"`
	DA         *Text       `yaml:"da"`
	FI         *Text       `yaml:"fi"`
}

func (e *entry) texts() map[string]*Text {
	return map[string]*Text{"en": e.EN, "sv": e.SV, "nb": e.NB, "da": e.DA, "fi": e.FI}
}

type file struct {
	Category string            `yaml:"category"`
	Topic    map[string]string `yaml:"topic"`
	// Set, when given, also makes a quiz set of the category's quiz
	// questions, titled per language.
	Set       map[string]string `yaml:"set,omitempty"`
	Tags      []string          `yaml:"tags,omitempty"`
	Questions []entry           `yaml:"questions"`
}

// Question is one question of the bank in every language.
type Question struct {
	ID         string
	Category   string
	Tags       []string
	Difficulty int
	// Topic and Slides are keyed by language.
	Topic  map[string]string
	Slides map[string]model.Slide
}

// Set is a quiz set made of a category's quiz questions.
type Set struct {
	Category string
	Title    map[string]string
	Topic    map[string]string
	Tags     []string
	// Questions are the ids of the questions, in bank order.
	Questions []string
}

// Bank is the loaded question bank.
type Bank struct {
	Questions []Question
	Sets      []Set
}

// Load parses the embedded bank and builds every question in every
// language. The slides are built, not normalised: the server validates
// them like any other catalogue content when it stores them.
func Load() (*Bank, error) { return load(files) }

func load(fsys fs.FS) (*Bank, error) {
	names, err := fs.Glob(fsys, "data/*.yaml")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	b := &Bank{}
	ids := map[string]bool{}
	cats := map[string]bool{}
	for _, n := range names {
		raw, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		var f file
		dec := yaml.NewDecoder(strings.NewReader(string(raw)))
		dec.KnownFields(true)
		if err := dec.Decode(&f); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if f.Category == "" || cats[f.Category] {
			return nil, fmt.Errorf("%s: missing or duplicate category %q", n, f.Category)
		}
		cats[f.Category] = true
		if err := allLangs(f.Topic); err != nil {
			return nil, fmt.Errorf("%s: topic: %w", n, err)
		}
		set := Set{Category: f.Category, Title: f.Set, Topic: f.Topic, Tags: f.Tags}
		for i := range f.Questions {
			e := &f.Questions[i]
			q, err := build(e)
			if err != nil {
				return nil, fmt.Errorf("%s: question %q: %w", n, e.ID, err)
			}
			if ids[q.ID] {
				return nil, fmt.Errorf("%s: duplicate question id %q", n, q.ID)
			}
			ids[q.ID] = true
			q.Category, q.Topic = f.Category, f.Topic
			q.Tags = append(append([]string{}, f.Tags...), e.Tags...)
			b.Questions = append(b.Questions, q)
			if q.Slides["en"].Type == model.Quiz {
				set.Questions = append(set.Questions, q.ID)
			}
		}
		if f.Set != nil {
			if err := allLangs(f.Set); err != nil {
				return nil, fmt.Errorf("%s: set: %w", n, err)
			}
			if len(set.Questions) < 2 || len(set.Questions) > model.MaxQuizSetSlides {
				return nil, fmt.Errorf("%s: a quiz set needs 2 to %d quiz questions", n, model.MaxQuizSetSlides)
			}
			b.Sets = append(b.Sets, set)
		}
	}
	return b, nil
}

func allLangs(m map[string]string) error {
	for _, l := range Langs {
		if strings.TrimSpace(m[l]) == "" {
			return fmt.Errorf("missing language %q", l)
		}
	}
	if len(m) != len(Langs) {
		return fmt.Errorf("unknown language among %d entries", len(m))
	}
	return nil
}

// letterIDs returns a, b, c … (n ids).
func letterIDs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = string(rune('a' + i))
	}
	return out
}

func build(e *entry) (Question, error) {
	q := Question{ID: e.ID, Difficulty: e.Difficulty, Slides: map[string]model.Slide{}}
	if e.ID == "" || len(e.ID) > MaxIDLen || !model.ValidID(e.ID) {
		return q, fmt.Errorf("invalid id")
	}
	if e.Slide.Title != "" || e.Slide.ID != "" || e.Slide.Source != nil {
		return q, fmt.Errorf("title and id belong to the texts")
	}
	for _, l := range Langs {
		t := e.texts()[l]
		if t == nil {
			return q, fmt.Errorf("missing language %q", l)
		}
		s, err := localize(e.Slide, t)
		if err != nil {
			return q, fmt.Errorf("%s: %w", l, err)
		}
		q.Slides[l] = s
	}
	return q, nil
}

// localize lays the texts of one language over the neutral slide.
func localize(n model.Slide, t *Text) (model.Slide, error) {
	s := n
	if strings.TrimSpace(t.Title) == "" {
		return s, fmt.Errorf("missing title")
	}
	s.Title, s.Body, s.Notes, s.Explanation, s.Cloze = t.Title, t.Body, t.Notes, t.Explanation, t.Cloze
	if t.MinLabel != "" || t.MaxLabel != "" {
		s.MinLabel, s.MaxLabel = t.MinLabel, t.MaxLabel
	}
	if t.Unit != "" {
		s.Unit = t.Unit
	}
	s.Correct = append([]string(nil), n.Correct...)
	s.Accepted = append([]string(nil), n.Accepted...)
	s.Accepted = append(s.Accepted, t.Accepted...)
	if len(s.Accepted) == 0 {
		s.Accepted = nil
	}
	var err error
	if s.Options, err = labels("options", n.Options, t.Options); err != nil {
		return s, err
	}
	if s.Categories, err = labels("categories", n.Categories, t.Categories); err != nil {
		return s, err
	}
	if len(t.Matches) > 0 {
		if len(t.Matches) != len(s.Options) {
			return s, fmt.Errorf("%d matches for %d options", len(t.Matches), len(s.Options))
		}
		for i := range s.Options {
			s.Options[i].Match = t.Matches[i]
		}
	}
	return s, nil
}

// labels gives the neutral options (or new ones with letter ids) the
// labels of one language.
func labels(field string, neutral []model.Option, text []string) ([]model.Option, error) {
	if len(neutral) == 0 {
		if len(text) == 0 {
			return nil, nil
		}
		neutral = make([]model.Option, len(text))
		for i, id := range letterIDs(len(text)) {
			neutral[i].ID = id
		}
	}
	if len(text) != len(neutral) {
		return nil, fmt.Errorf("%d %s for %d neutral ones", len(text), field, len(neutral))
	}
	out := make([]model.Option, len(neutral))
	copy(out, neutral)
	ids := letterIDs(len(out))
	for i := range out {
		if out[i].ID == "" {
			out[i].ID = ids[i]
		}
		out[i].Label = text[i]
	}
	return out, nil
}

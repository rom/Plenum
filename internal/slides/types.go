// Package slides defines slide types, validates their configuration,
// aggregates audience responses, and generates decks from outlines,
// PowerPoint files and conversation transcripts.
package slides

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Slide types.
const (
	TypeMultipleChoice = "multiple_choice"
	TypeWordCloud      = "word_cloud"
	TypeOpenEnded      = "open_ended"
	TypeScales         = "scales"
	TypeRanking        = "ranking"
	TypeQA             = "qa"
	TypeQuiz           = "quiz"
	TypeLeaderboard    = "leaderboard"
	TypeContent        = "content"
	TypeForm           = "form"
)

// TypeInfo describes a slide type for the editor's type picker.
type TypeInfo struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Interactive bool   `json:"interactive"`
	Group       string `json:"group"`
}

// Types is the catalogue shown in the editor.
var Types = []TypeInfo{
	{TypeMultipleChoice, "Poll", "Multiple choice with live bar, donut or dot charts", true, "Popular"},
	{TypeWordCloud, "Word cloud", "Live word or tag cloud that grows with every answer", true, "Popular"},
	{TypeOpenEnded, "Open ended", "Free-text answers shown as a live wall", true, "Popular"},
	{TypeScales, "Scales", "Rate statements on a scale; see distributions and averages", true, "Popular"},
	{TypeRanking, "Ranking", "Drag items into order; see the group's priority", true, "Popular"},
	{TypeQA, "Q&A", "Anonymous questions with upvotes and moderation", true, "Popular"},
	{TypeQuiz, "Quiz question", "Timed question with a correct answer and points", true, "Quiz"},
	{TypeLeaderboard, "Leaderboard", "Quiz standings with animated ranks", false, "Quiz"},
	{TypeForm, "Form", "Collect several fields at once (sign-ups, feedback, checklists)", true, "Collect"},
	{TypeContent, "Content", "Heading, text, bullets, image or a static word cloud", false, "Content"},
}

// IsType reports whether t is a known slide type.
func IsType(t string) bool {
	for _, x := range Types {
		if x.Type == t {
			return true
		}
	}
	return false
}

// Interactive reports whether a slide type accepts audience input.
func Interactive(t string) bool {
	for _, x := range Types {
		if x.Type == t {
			return x.Interactive
		}
	}
	return false
}

// Option is a choice, ranking item or scale statement.
type Option struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Image   string `json:"image,omitempty"`
	Correct bool   `json:"correct,omitempty"`
}

// Field is a form input.
type Field struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"` // text | textarea | number | email | select | radio | checkbox
	Required bool     `json:"required,omitempty"`
	Options  []string `json:"options,omitempty"`
	Help     string   `json:"help,omitempty"`
}

// WeightedWord seeds a static word cloud on content slides.
type WeightedWord struct {
	Text   string `json:"text"`
	Weight int    `json:"weight"`
}

// Config is the union of all slide-type settings. Unused fields are omitted.
type Config struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
	Video       string `json:"video,omitempty"`  // https link (YouTube, Vimeo or a direct .mp4/.webm)
	Layout      string `json:"layout,omitempty"` // default | image-left | image-right | image-full
	Notes       string `json:"notes,omitempty"`

	// Audience visibility
	ShowResultsToAudience  bool `json:"show_results_to_audience,omitempty"`
	HideResultsUntilReveal bool `json:"hide_results_until_reveal,omitempty"`
	AllowChange            bool `json:"allow_change,omitempty"`
	TimeLimit              int  `json:"time_limit,omitempty"` // seconds; 0 = none

	// Poll / quiz
	Options    []Option `json:"options,omitempty"`
	Multiple   bool     `json:"multiple,omitempty"`
	MaxChoices int      `json:"max_choices,omitempty"`
	Chart      string   `json:"chart,omitempty"` // bars | donut | pie | dots | columns

	// Quiz scoring
	Points     int  `json:"points,omitempty"`
	SpeedBonus bool `json:"speed_bonus,omitempty"`

	// Word cloud
	MaxEntries int    `json:"max_entries,omitempty"`
	Display    string `json:"display,omitempty"` // cloud | tags | bubbles (word cloud); wall | list | ticker (open ended)
	MaxWords   int    `json:"max_words,omitempty"`

	// Scales
	Statements []Option `json:"statements,omitempty"`
	Min        int      `json:"min,omitempty"`
	Max        int      `json:"max,omitempty"`
	MinLabel   string   `json:"min_label,omitempty"`
	MaxLabel   string   `json:"max_label,omitempty"`

	// Ranking
	Items []Option `json:"items,omitempty"`

	// Q&A
	Moderation   bool `json:"moderation,omitempty"`
	AllowUpvotes bool `json:"allow_upvotes,omitempty"`

	// Form
	Fields []Field `json:"fields,omitempty"`

	// Content
	Body    string         `json:"body,omitempty"`
	Bullets []string       `json:"bullets,omitempty"`
	Words   []WeightedWord `json:"words,omitempty"`
	Align   string         `json:"align,omitempty"` // left | center
	Size    string         `json:"size,omitempty"`  // normal | large | huge
}

var (
	idRe     = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)
	assetRe  = regexp.MustCompile(`^/api/v1/assets/[a-f0-9]{24}$`)
	httpsURL = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~%!$&*+,;=:@/-]*)?(\?[A-Za-z0-9._~%!$&*+,;=:@/?-]*)?$`)
	layouts  = set("", "default", "image-left", "image-right", "image-full")
	charts   = set("", "bars", "columns", "donut", "pie", "dots")
	displays = set("", "cloud", "tags", "bubbles", "wall", "list", "ticker")
	kinds    = set("text", "textarea", "number", "email", "select", "radio", "checkbox")
	aligns   = set("", "left", "center")
	sizes    = set("", "normal", "large", "huge")
)

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// SafeURL accepts uploaded asset URLs and plain https URLs (no quotes,
// parentheses or whitespace, so values are safe inside CSS url()).
func SafeURL(u string) bool {
	return u == "" || assetRe.MatchString(u) || (len(u) <= 1024 && httpsURL.MatchString(u))
}

func textOK(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

// Parse decodes and validates a slide configuration, filling in defaults.
func Parse(typ string, raw json.RawMessage) (*Config, error) {
	if !IsType(typ) {
		return nil, fmt.Errorf("unknown slide type %q", typ)
	}
	var c Config
	if len(raw) > 0 {
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&c); err != nil {
			return nil, fmt.Errorf("invalid slide config: %w", err)
		}
	}
	c.applyDefaults(typ)
	if err := c.validate(typ); err != nil {
		return nil, err
	}
	return &c, nil
}

// Normalize validates and re-encodes a config (dropping unknown/extra data).
func Normalize(typ string, raw json.RawMessage) (json.RawMessage, error) {
	c, err := Parse(typ, raw)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(c)
	return b, err
}

func ensureIDs(opts []Option, prefix string) {
	used := map[string]bool{}
	for i := range opts {
		if opts[i].ID == "" || used[opts[i].ID] {
			n := i + 1
			for used[fmt.Sprintf("%s%d", prefix, n)] {
				n++
			}
			opts[i].ID = fmt.Sprintf("%s%d", prefix, n)
		}
		used[opts[i].ID] = true
	}
}

func (c *Config) applyDefaults(typ string) {
	switch typ {
	case TypeMultipleChoice:
		ensureIDs(c.Options, "o")
		if c.Chart == "" {
			c.Chart = "bars"
		}
		if c.Multiple && c.MaxChoices == 0 {
			c.MaxChoices = len(c.Options)
		}
	case TypeQuiz:
		ensureIDs(c.Options, "o")
		if c.Points == 0 {
			c.Points = 1000
		}
		if c.TimeLimit == 0 {
			c.TimeLimit = 30
		}
	case TypeWordCloud:
		if c.MaxEntries == 0 {
			c.MaxEntries = 3
		}
		if c.Display == "" {
			c.Display = "cloud"
		}
		if c.MaxWords == 0 {
			c.MaxWords = 3
		}
	case TypeOpenEnded:
		if c.Display == "" {
			c.Display = "wall"
		}
		if c.MaxEntries == 0 {
			c.MaxEntries = 1
		}
	case TypeScales:
		ensureIDs(c.Statements, "s")
		if c.Min == 0 && c.Max == 0 {
			c.Min, c.Max = 1, 5
		}
	case TypeRanking:
		ensureIDs(c.Items, "i")
	case TypeForm:
		for i := range c.Fields {
			if c.Fields[i].ID == "" {
				c.Fields[i].ID = fmt.Sprintf("f%d", i+1)
			}
			if c.Fields[i].Kind == "" {
				c.Fields[i].Kind = "text"
			}
		}
	}
}

func (c *Config) validate(typ string) error {
	var errs []error
	bad := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	if !textOK(c.Title, 300) {
		bad("title too long (max 300)")
	}
	if !textOK(c.Description, 2000) || !textOK(c.Notes, 10000) || !textOK(c.Body, 10000) {
		bad("text field too long")
	}
	if !SafeURL(c.Image) {
		bad("image must be an uploaded asset or https URL")
	}
	if c.Video != "" && !httpsURL.MatchString(c.Video) {
		bad("video must be an https URL")
	}
	if !layouts[c.Layout] || !charts[c.Chart] || !displays[c.Display] || !aligns[c.Align] || !sizes[c.Size] {
		bad("invalid layout/chart/display/align/size value")
	}
	if c.TimeLimit < 0 || c.TimeLimit > 3600 {
		bad("time_limit must be 0..3600 seconds")
	}
	checkOpts := func(name string, opts []Option, min, max int) {
		if len(opts) < min || len(opts) > max {
			bad("%s: need %d to %d entries", name, min, max)
		}
		seen := map[string]bool{}
		for _, o := range opts {
			if !idRe.MatchString(o.ID) || seen[o.ID] {
				bad("%s: invalid or duplicate id %q", name, o.ID)
			}
			seen[o.ID] = true
			if !textOK(o.Label, 200) {
				bad("%s: label too long", name)
			}
			if !SafeURL(o.Image) {
				bad("%s: image must be an uploaded asset or https URL", name)
			}
		}
	}
	switch typ {
	case TypeMultipleChoice:
		checkOpts("options", c.Options, 1, 30)
		if c.MaxChoices < 0 || c.MaxChoices > len(c.Options) {
			bad("max_choices out of range")
		}
	case TypeQuiz:
		checkOpts("options", c.Options, 2, 10)
		n := 0
		for _, o := range c.Options {
			if o.Correct {
				n++
			}
		}
		if n == 0 {
			bad("quiz: mark at least one option as correct")
		}
		if c.Points < 0 || c.Points > 100000 {
			bad("points out of range")
		}
	case TypeWordCloud:
		if c.MaxEntries < 1 || c.MaxEntries > 10 {
			bad("max_entries must be 1..10")
		}
		if c.MaxWords < 1 || c.MaxWords > 10 {
			bad("max_words must be 1..10")
		}
	case TypeOpenEnded:
		if c.MaxEntries < 1 || c.MaxEntries > 10 {
			bad("max_entries must be 1..10")
		}
	case TypeScales:
		checkOpts("statements", c.Statements, 1, 20)
		if c.Min >= c.Max || c.Min < -10 || c.Max > 100 || c.Max-c.Min > 20 {
			bad("scale range invalid (min < max, span <= 20)")
		}
		if !textOK(c.MinLabel, 60) || !textOK(c.MaxLabel, 60) {
			bad("scale labels too long")
		}
	case TypeRanking:
		checkOpts("items", c.Items, 2, 20)
	case TypeForm:
		if len(c.Fields) < 1 || len(c.Fields) > 30 {
			bad("form: need 1 to 30 fields")
		}
		seen := map[string]bool{}
		for _, f := range c.Fields {
			if !idRe.MatchString(f.ID) || seen[f.ID] {
				bad("form: invalid or duplicate field id %q", f.ID)
			}
			seen[f.ID] = true
			if !kinds[f.Kind] {
				bad("form: unknown field kind %q", f.Kind)
			}
			if !textOK(f.Label, 200) || !textOK(f.Help, 300) {
				bad("form: field label/help too long")
			}
			if (f.Kind == "select" || f.Kind == "radio") && len(f.Options) == 0 { // a checkbox without options is a single yes/no box
				bad("form: field %q needs options", f.ID)
			}
			if len(f.Options) > 50 {
				bad("form: too many options")
			}
			for _, o := range f.Options {
				if !textOK(o, 200) {
					bad("form: option too long")
				}
			}
		}
	case TypeContent:
		if len(c.Bullets) > 20 {
			bad("content: max 20 bullets")
		}
		for _, b := range c.Bullets {
			if !textOK(b, 500) {
				bad("content: bullet too long")
			}
		}
		if len(c.Words) > 200 {
			bad("content: max 200 words")
		}
		for _, w := range c.Words {
			if !textOK(w.Text, 60) || w.Weight < 0 || w.Weight > 1000000 {
				bad("content: invalid word")
			}
		}
	}
	return errors.Join(errs...)
}

// PublicConfig strips information the audience must not see before reveal
// (quiz answers, speaker notes).
func PublicConfig(typ string, c *Config, reveal bool) *Config {
	cp := *c
	cp.Notes = ""
	if typ == TypeQuiz && !reveal {
		cp.Options = make([]Option, len(c.Options))
		for i, o := range c.Options {
			o.Correct = false
			cp.Options[i] = o
		}
	}
	return &cp
}

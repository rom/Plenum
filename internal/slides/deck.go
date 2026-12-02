package slides

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Deck is the portable import/export format (YAML or JSON).
//
//	title: Team retro
//	theme: aurora
//	settings: {self_paced: false}
//	slides:
//	  - type: word_cloud
//	    title: One word for this sprint?
type Deck struct {
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Theme       string          `json:"theme,omitempty"`
	Settings    json.RawMessage `json:"settings,omitempty"`
	Slides      []DeckSlide     `json:"slides"`
}

// DeckSlide is one slide in a Deck.
type DeckSlide struct {
	Type   string          `json:"type"`
	Config json.RawMessage `json:"config"`
}

// Deck limits protect the importer against resource exhaustion.
const (
	MaxDeckBytes  = 2 << 20
	MaxDeckSlides = 300
)

// ErrDeck wraps deck parse failures.
var ErrDeck = errors.New("invalid deck")

// toJSONCompatible converts yaml.v3 output (which may contain map[any]any
// in edge cases) into JSON-marshalable values.
func toJSONCompatible(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = toJSONCompatible(x)
		}
		return t
	case map[any]any:
		m := map[string]any{}
		for k, x := range t {
			m[fmt.Sprint(k)] = toJSONCompatible(x)
		}
		return m
	case []any:
		for i, x := range t {
			t[i] = toJSONCompatible(x)
		}
		return t
	default:
		return v
	}
}

// ParseDeck decodes a YAML or JSON deck and validates every slide.
func ParseDeck(data []byte) (*Deck, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty document", ErrDeck)
	}
	if len(data) > MaxDeckBytes {
		return nil, fmt.Errorf("%w: document larger than %d bytes", ErrDeck, MaxDeckBytes)
	}
	var doc map[string]any
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDeck, err)
	}
	if doc == nil {
		return nil, fmt.Errorf("%w: document is not a mapping", ErrDeck)
	}
	toJSONCompatible(doc)
	d := &Deck{}
	d.Title, _ = doc["title"].(string)
	d.Description, _ = doc["description"].(string)
	d.Theme, _ = doc["theme"].(string)
	d.Title = CleanText(d.Title, 200)
	if d.Title == "" {
		d.Title = "Untitled presentation"
	}
	if s, ok := doc["settings"]; ok && s != nil {
		raw, err := json.Marshal(s)
		if err != nil {
			return nil, fmt.Errorf("%w: settings: %v", ErrDeck, err)
		}
		norm, err := NormalizeSettings(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrDeck, err)
		}
		d.Settings = norm
	}
	list, ok := doc["slides"].([]any)
	if !ok {
		return nil, fmt.Errorf("%w: slides must be a list", ErrDeck)
	}
	if len(list) > MaxDeckSlides {
		return nil, fmt.Errorf("%w: too many slides (max %d)", ErrDeck, MaxDeckSlides)
	}
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: slide %d is not a mapping", ErrDeck, i+1)
		}
		typ, _ := m["type"].(string)
		delete(m, "type")
		raw, err := json.Marshal(m)
		if err != nil {
			return nil, fmt.Errorf("%w: slide %d: %v", ErrDeck, i+1, err)
		}
		norm, err := Normalize(typ, raw)
		if err != nil {
			return nil, fmt.Errorf("%w: slide %d (%s): %v", ErrDeck, i+1, typ, err)
		}
		d.Slides = append(d.Slides, DeckSlide{Type: typ, Config: norm})
	}
	return d, nil
}

// MarshalYAML renders a deck as human-friendly YAML (slide fields inline).
func (d *Deck) MarshalYAML() ([]byte, error) {
	type out struct {
		Title       string           `yaml:"title"`
		Description string           `yaml:"description,omitempty"`
		Theme       string           `yaml:"theme,omitempty"`
		Settings    map[string]any   `yaml:"settings,omitempty"`
		Slides      []map[string]any `yaml:"slides"`
	}
	o := out{Title: d.Title, Description: d.Description, Theme: d.Theme}
	if len(d.Settings) > 0 {
		_ = json.Unmarshal(d.Settings, &o.Settings)
	}
	for _, s := range d.Slides {
		m := map[string]any{}
		if err := json.Unmarshal(s.Config, &m); err != nil {
			return nil, err
		}
		m["type"] = s.Type
		o.Slides = append(o.Slides, m)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Settings are presentation-level options.
type Settings struct {
	SelfPaced         bool   `json:"self_paced,omitempty"`        // async mode: participants navigate themselves
	Language          string `json:"language,omitempty"`          // audience UI language hint
	CollectNicknames  bool   `json:"collect_nicknames,omitempty"` // ask for a nickname on join (quizzes)
	ShowJoinQR        bool   `json:"show_join_qr,omitempty"`
	ReactionsEnabled  bool   `json:"reactions_enabled,omitempty"`
	ProfanityFilter   *bool  `json:"profanity_filter,omitempty"`
	ResultsVisibility string `json:"results_visibility,omitempty"` // live | on_reveal
}

var languages = set("", "en", "sv", "nb", "da", "fi")

// NormalizeSettings validates presentation settings.
func NormalizeSettings(raw json.RawMessage) (json.RawMessage, error) {
	var s Settings
	if len(raw) > 0 && string(raw) != "null" {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&s); err != nil {
			return nil, fmt.Errorf("invalid settings: %w", err)
		}
	}
	if !languages[s.Language] {
		return nil, errors.New("settings.language must be en, sv, nb, da or fi")
	}
	if s.ResultsVisibility != "" && s.ResultsVisibility != "live" && s.ResultsVisibility != "on_reveal" {
		return nil, errors.New("settings.results_visibility must be live or on_reveal")
	}
	return json.Marshal(s)
}

// ParseSettings decodes stored settings (assumed valid).
func ParseSettings(raw json.RawMessage) Settings {
	var s Settings
	_ = json.Unmarshal(raw, &s)
	return s
}

//go:embed templates/*.yaml
var templateFS embed.FS

// Template is a ready-made deck.
type Template struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Slides      int    `json:"slides"`
	Theme       string `json:"theme"`
	deck        *Deck
}

// Deck returns the parsed deck of a template.
func (t *Template) Deck() *Deck { return t.deck }

// Templates returns all built-in templates, sorted by key.
func Templates() ([]*Template, error) {
	entries, err := fs.ReadDir(templateFS, "templates")
	if err != nil {
		return nil, err
	}
	var out []*Template
	for _, e := range entries {
		data, err := templateFS.ReadFile(path.Join("templates", e.Name()))
		if err != nil {
			return nil, err
		}
		d, err := ParseDeck(data)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", e.Name(), err)
		}
		var meta struct {
			Category string `yaml:"category"`
		}
		_ = yaml.Unmarshal(data, &meta)
		key := strings.TrimSuffix(e.Name(), ".yaml")
		out = append(out, &Template{Key: key, Title: d.Title, Description: d.Description, Category: meta.Category,
			Slides: len(d.Slides), Theme: d.Theme, deck: d})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// TemplateByKey finds one template.
func TemplateByKey(key string) (*Template, error) {
	ts, err := Templates()
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		if t.Key == key {
			return t, nil
		}
	}
	return nil, fmt.Errorf("template %q not found", key)
}

package catalogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/rom/plenum/internal/model"
)

// FormatName identifies a catalogue export file.
const FormatName = "plenum-catalogue"

// MaxImportItems bounds the items of one import.
const MaxImportItems = 500

// ErrFormat is returned for files that are neither a catalogue export nor
// a presentation document.
var ErrFormat = errors.New("not a catalogue or presentation file")

// File is the catalogue export format (JSON or YAML). Slides use the same
// fields as presentation documents.
type File struct {
	Format  string `json:"format" yaml:"format"`
	Version int    `json:"version" yaml:"version"`
	Items   []Item `json:"items" yaml:"items"`
}

// Item is one exported catalogue item: its metadata and the content of
// one version (Settings only for templates).
type Item struct {
	Kind        string          `json:"kind" yaml:"kind"`
	Title       string          `json:"title" yaml:"title"`
	Description string          `json:"description,omitempty" yaml:"description,omitempty"`
	Language    string          `json:"language,omitempty" yaml:"language,omitempty"`
	Topic       string          `json:"topic,omitempty" yaml:"topic,omitempty"`
	Objective   string          `json:"objective,omitempty" yaml:"objective,omitempty"`
	Difficulty  int             `json:"difficulty,omitempty" yaml:"difficulty,omitempty"`
	Tags        []string        `json:"tags,omitempty" yaml:"tags,omitempty"`
	Category    string          `json:"category,omitempty" yaml:"category,omitempty"`
	Version     int             `json:"version,omitempty" yaml:"version,omitempty"`
	Status      string          `json:"status,omitempty" yaml:"status,omitempty"`
	Settings    *model.Settings `json:"settings,omitempty" yaml:"settings,omitempty"`
	Slides      []model.Slide   `json:"slides" yaml:"slides"`
}

// Marshal writes f as YAML, or as JSON when asJSON is set.
func Marshal(f *File, asJSON bool) ([]byte, error) {
	f.Format, f.Version = FormatName, 1
	if asJSON {
		return json.MarshalIndent(f, "", "  ")
	}
	return yaml.Marshal(f)
}

// Parse reads a catalogue export file or, failing that, a presentation
// document (JSON or YAML), whose slides become one item each: questions
// for interactive slides, slides for the others.
func Parse(body []byte) (*File, error) {
	isJSON := bytes.HasPrefix(bytes.TrimSpace(body), []byte("{"))
	var probe struct {
		Format string `json:"format" yaml:"format"`
	}
	if isJSON {
		_ = json.Unmarshal(body, &probe)
	} else {
		_ = yaml.Unmarshal(body, &probe)
	}
	if probe.Format == FormatName {
		var f File
		var err error
		if isJSON {
			dec := json.NewDecoder(bytes.NewReader(body))
			dec.DisallowUnknownFields()
			err = dec.Decode(&f)
		} else {
			dec := yaml.NewDecoder(bytes.NewReader(body))
			dec.KnownFields(true)
			err = dec.Decode(&f)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrFormat, short(err))
		}
		return &f, nil
	}
	var p model.Presentation
	var err error
	if isJSON {
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		err = dec.Decode(&p)
	} else {
		dec := yaml.NewDecoder(bytes.NewReader(body))
		dec.KnownFields(true)
		err = dec.Decode(&p)
	}
	if err != nil || len(p.Slides) == 0 {
		if err == nil {
			err = errors.New("no slides")
		}
		return nil, fmt.Errorf("%w: %s", ErrFormat, short(err))
	}
	f := &File{Format: FormatName, Version: 1}
	for _, s := range p.Slides {
		kind := model.KindSlide
		if s.Type.Interactive() {
			kind = model.KindQuestion
		}
		title := s.Title
		if title == "" {
			title = p.Title
		}
		f.Items = append(f.Items, Item{Kind: kind, Title: title, Language: p.Settings.Language, Slides: []model.Slide{s}})
	}
	return f, nil
}

func short(err error) string {
	msg := err.Error()
	if len(msg) > 160 {
		msg = msg[:160]
	}
	return msg
}

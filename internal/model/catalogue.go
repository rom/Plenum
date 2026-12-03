package model

// Content catalogue: provenance of inserted slides and the per-session
// random draw. The catalogue itself (items, versions, review) lives in the
// store and server; the model only knows what a presentation carries.

import (
	"errors"
	"fmt"
)

// Catalogue item kinds.
const (
	KindQuestion = "question" // one interactive slide (any question or quiz type)
	KindSlide    = "slide"    // one slide of any type, content slides included
	KindQuiz     = "quiz"     // an ordered set of quiz questions
	KindTemplate = "template" // a whole presentation (the organisation gallery)
)

// CatalogueKinds lists the item kinds in display order.
var CatalogueKinds = []string{KindQuestion, KindSlide, KindQuiz, KindTemplate}

// Review statuses of a catalogue item version.
const (
	StatusDraft    = "draft"
	StatusReview   = "review"
	StatusApproved = "approved"
	StatusRetired  = "retired"
)

// CatalogueStatuses lists the statuses in workflow order.
var CatalogueStatuses = []string{StatusDraft, StatusReview, StatusApproved, StatusRetired}

// Visibility scopes of a catalogue item.
const (
	ScopePersonal = "personal"
	ScopeUnit     = "unit"
	ScopeOrg      = "org"
)

// CatalogueScopes lists the scopes from narrow to wide.
var CatalogueScopes = []string{ScopePersonal, ScopeUnit, ScopeOrg}

// Limits of the catalogue.
const (
	MaxDifficulty      = 5     // difficulty is 1 (easy) … 5 (hard); 0 is unset
	MaxQuizSetSlides   = 50    // slides in a quiz set or slide-kind item
	MaxItemVersions    = 10000 // versions per item
	MaxDrawCount       = 50    // questions drawn per session
	MaxDrawTags        = 5
	MaxCatalogueTopic  = 64
	MaxObjectiveRunes  = 200
	MaxDescriptionRune = 1000
)

// SlideSource records where a slide came from: the catalogue item, the
// version that was inserted and, for multi-slide items, the position of
// the slide in that version. Draw marks slides added by the random draw.
type SlideSource struct {
	Item    string `json:"item" yaml:"item"`
	Version int    `json:"version" yaml:"version"`
	Index   int    `json:"index,omitempty" yaml:"index,omitempty"`
	Draw    bool   `json:"draw,omitempty" yaml:"draw,omitempty"`
}

func normalizeSource(s *Slide, f func(string) string) error {
	src := s.Source
	if src == nil {
		return nil
	}
	switch {
	case !ValidID(src.Item):
		return verr(f("source.item"), "invalid catalogue item id")
	case src.Version < 1 || src.Version > MaxItemVersions:
		return verr(f("source.version"), "must be between 1 and %d", MaxItemVersions)
	case src.Index < 0 || src.Index >= MaxSlides:
		return verr(f("source.index"), "must be between 0 and %d", MaxSlides-1)
	}
	return nil
}

// Draw configures the random draw of catalogue questions for every new
// session of a presentation. From a quiz set (Source, a catalogue item id)
// it draws Count of its questions; without one it draws Count question
// items matching all Tags and the Difficulty (0: any), only quiz questions
// when QuizOnly is set. The draw is fixed per session and recorded.
type Draw struct {
	Enabled    bool     `json:"enabled" yaml:"enabled"`
	Source     string   `json:"source,omitempty" yaml:"source,omitempty"`
	Tags       []string `json:"tags,omitempty" yaml:"tags,omitempty"`
	Difficulty int      `json:"difficulty,omitempty" yaml:"difficulty,omitempty"`
	QuizOnly   bool     `json:"quiz_only,omitempty" yaml:"quiz_only,omitempty"`
	Count      int      `json:"count" yaml:"count"`
}

func normalizeDraw(s *Settings) error {
	d := s.Draw
	if d == nil {
		return nil
	}
	if d.Source != "" && !ValidID(d.Source) {
		return verr("settings.draw.source", "invalid catalogue item id")
	}
	if d.Count == 0 {
		d.Count = 5
	}
	if d.Count < 1 || d.Count > MaxDrawCount {
		return verr("settings.draw.count", "must be between 1 and %d", MaxDrawCount)
	}
	if d.Difficulty < 0 || d.Difficulty > MaxDifficulty {
		return verr("settings.draw.difficulty", "must be between 0 and %d", MaxDifficulty)
	}
	tags, err := NormalizeTags(d.Tags)
	if err != nil {
		msg := err.Error()
		if ve := (*ValidationError)(nil); errors.As(err, &ve) {
			msg = ve.Message
		}
		return verr("settings.draw.tags", "%s", msg)
	}
	if len(tags) > MaxDrawTags {
		return verr("settings.draw.tags", "at most %d tags", MaxDrawTags)
	}
	d.Tags = tags
	if len(d.Tags) == 0 {
		d.Tags = nil
	}
	return nil
}

// DrawnSlideID is the id a drawn slide gets in a presentation: the same
// catalogue question always lands on the same slide, so results of
// different sessions line up.
func DrawnSlideID(item string, index int) string {
	return fmt.Sprintf("dr_%s_%d", item, index)
}

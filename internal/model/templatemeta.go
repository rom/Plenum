package model

import (
	"fmt"
	"regexp"
)

// Template metadata and facets.
//
// The templates dialog filters built-in and organisation templates by
// purpose, content, length, language and audience. The purpose (category)
// and free tags are declared by the template's author (the `template:`
// block of a built-in example, or the gallery's publish form); everything
// else is derived from the slides themselves by Facets, so it can never
// disagree with what the template contains.

// TemplateCategories are the purposes a template can be filed under
// (labels are translated by the web app as gallery.cat.<name>).
var TemplateCategories = []string{"education", "event", "icebreaker", "meeting", "other", "quiz", "retrospective", "survey", "training", "workshop"}

// Limits on template metadata.
const (
	MaxTemplateTags    = 8
	MaxTemplateMinutes = 600
)

var templateTagRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidTemplateCategory reports whether c is one of TemplateCategories.
func ValidTemplateCategory(c string) bool {
	for _, x := range TemplateCategories {
		if x == c {
			return true
		}
	}
	return false
}

// TemplateMeta is what a template's author declares about it.
type TemplateMeta struct {
	// Category is the template's purpose (one of TemplateCategories).
	Category string `json:"category" yaml:"category"`
	// Tags are extra search words: lower-case kebab-case, at most
	// MaxTemplateTags, each at most 30 characters.
	Tags []string `json:"tags" yaml:"tags,omitempty"`
	// Minutes overrides the estimated running time (1–MaxTemplateMinutes;
	// 0 means estimate it from the slides).
	Minutes int `json:"minutes,omitempty" yaml:"minutes,omitempty"`
}

// Validate checks the metadata.
func (m *TemplateMeta) Validate() error {
	if !ValidTemplateCategory(m.Category) {
		return &ValidationError{Field: "template.category", Message: "choose a category"}
	}
	if len(m.Tags) > MaxTemplateTags {
		return &ValidationError{Field: "template.tags", Message: fmt.Sprintf("at most %d tags", MaxTemplateTags)}
	}
	seen := map[string]bool{}
	for _, t := range m.Tags {
		if len(t) > 30 || !templateTagRe.MatchString(t) || seen[t] {
			return &ValidationError{Field: "template.tags", Message: "tags are unique lower-case words joined by hyphens"}
		}
		seen[t] = true
	}
	if m.Minutes < 0 || m.Minutes > MaxTemplateMinutes {
		return &ValidationError{Field: "template.minutes", Message: fmt.Sprintf("minutes must be between 1 and %d", MaxTemplateMinutes)}
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	return nil
}

// TemplateFacets are derived from a template's settings and slides.
type TemplateFacets struct {
	// Types are the distinct slide types, in the order they first appear.
	Types []string `json:"types"`
	// Slides is the number of slides.
	Slides int `json:"slides"`
	// Minutes is the estimated running time, rounded up (at least 1).
	Minutes int `json:"minutes"`
	// Scored: the template has quiz questions, which award points.
	Scored bool `json:"scored"`
	// Anonymous: nobody is asked for a name (no nicknames, teams, forms
	// or scored quiz).
	Anonymous bool `json:"anonymous"`
	// SelfPaced: participants answer in their own time.
	SelfPaced bool `json:"self_paced"`
	// Teams: the quiz is played in teams.
	Teams bool `json:"teams"`
}

// slideSeconds is a rough running time of one slide, for the length
// filter: a countdown or time limit plus discussion, or a typical time for
// the kind of slide.
func slideSeconds(s *Slide) int {
	switch {
	case s.Type == Pause:
		return max(s.BreakMinutes, 1) * 60
	case s.Type == Quiz:
		tl := s.TimeLimit
		if tl <= 0 {
			tl = 30
		}
		return tl + 30
	case s.HasTimer():
		return s.Timer + 30
	case s.Type == Content, s.Type == Start, s.Type == End:
		return 60
	case s.Type == Leaderboard:
		return 30
	case s.Type == QA, s.Type.IsPuzzle():
		return 300
	case s.Type == OpenText, s.Type == WordCloud, s.Type == QuadrantNotes, s.Type == Form:
		return 120
	}
	return 90
}

// Facets derives the template facets of p. minutes, when positive,
// overrides the estimated running time.
func Facets(p *Presentation, minutes int) TemplateFacets {
	f := TemplateFacets{Types: []string{}, Slides: len(p.Slides), SelfPaced: p.Settings.Pace == "audience", Teams: p.Settings.Teams != nil}
	seen := map[SlideType]bool{}
	secs, form := 0, false
	for i := range p.Slides {
		s := &p.Slides[i]
		if !seen[s.Type] {
			seen[s.Type] = true
			f.Types = append(f.Types, string(s.Type))
		}
		secs += slideSeconds(s)
		if s.Type == Quiz {
			f.Scored = true
		}
		if s.Type == Form {
			form = true
		}
	}
	f.Minutes = (secs + 59) / 60
	if f.Minutes < 1 {
		f.Minutes = 1
	}
	if minutes > 0 {
		f.Minutes = minutes
	}
	f.Anonymous = !p.Settings.Nicknames && !f.Teams && !form && !f.Scored
	return f
}

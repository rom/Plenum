package model

import (
	"fmt"

	"github.com/rom/plenum/internal/textutil"
)

// Links between presentations. A slide can carry buttons that take the
// live session to another presentation: to its start, or to one of its
// slides. The target slide is referenced by its stable id, not its
// position, so reordering the target keeps the link working.
//
// A link only stores ids plus the titles seen when it was made (hints for
// showing a link whose target is gone). Whether the target exists and
// whether the presenter may present it is checked when the link is used,
// never trusted from the document: a link to a deleted or unshared
// presentation stays in the document as a broken link.

// Limits on slide links.
const (
	MaxSlideLinks = 6
	MaxLinkLabel  = 80
)

// SlideLink is a "go to presentation" button on a slide.
type SlideLink struct {
	// ID identifies the link within its slide (assigned when missing).
	ID string `json:"id" yaml:"id,omitempty"`
	// Label is the button text; empty shows the target's title.
	Label string `json:"label,omitempty" yaml:"label,omitempty"`
	// Presentation is the id of the target presentation.
	Presentation string `json:"presentation" yaml:"presentation"`
	// Slide is the id of the target slide; empty starts the target from
	// its first slide.
	Slide string `json:"slide,omitempty" yaml:"slide,omitempty"`
	// Title and SlideTitle are what the target was called when the link
	// was made: shown for a broken link, never used to resolve it.
	Title      string `json:"title,omitempty" yaml:"title,omitempty"`
	SlideTitle string `json:"slide_title,omitempty" yaml:"slide_title,omitempty"`
}

// LinkRef names a link target (a presentation and optionally one of its
// slides).
type LinkRef struct {
	Presentation string `json:"presentation"`
	Slide        string `json:"slide,omitempty"`
}

// Refs returns every presentation reference in p (slide links, and the
// chained next presentation), with the field path of each for messages.
func (p *Presentation) Refs() (refs []LinkRef, fields []string) {
	for i, s := range p.Slides {
		for j, l := range s.Links {
			refs = append(refs, LinkRef{Presentation: l.Presentation, Slide: l.Slide})
			fields = append(fields, fmt.Sprintf("slides[%d].links[%d]", i, j))
		}
	}
	return refs, fields
}

// normalizeLinks validates a slide's links. Targets are not looked up
// here (see the package comment): only their form is checked.
func normalizeLinks(s *Slide, f func(string) string) error {
	if len(s.Links) == 0 {
		s.Links = nil
		return nil
	}
	if len(s.Links) > MaxSlideLinks {
		return verr(f("links"), "at most %d links per slide", MaxSlideLinks)
	}
	seen := map[string]bool{}
	for i := range s.Links {
		l := &s.Links[i]
		field := func(n string) string { return f(fmt.Sprintf("links[%d].%s", i, n)) }
		if l.ID == "" {
			l.ID = NewID()
		}
		if !ValidID(l.ID) || seen[l.ID] {
			return verr(field("id"), "invalid or duplicate id")
		}
		seen[l.ID] = true
		if !ValidID(l.Presentation) {
			return verr(field("presentation"), "choose a presentation")
		}
		if l.Slide != "" && !ValidID(l.Slide) {
			return verr(field("slide"), "invalid slide id")
		}
		l.Label = textutil.Line(l.Label, MaxLinkLabel)
		l.Title = textutil.Line(l.Title, MaxPresTitle)
		l.SlideTitle = textutil.Line(l.SlideTitle, MaxTitleRunes)
	}
	return nil
}

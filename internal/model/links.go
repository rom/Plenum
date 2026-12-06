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
	if n := p.Settings.Next; n != nil {
		refs = append(refs, LinkRef{Presentation: n.Presentation})
		fields = append(fields, "settings.next")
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

// Chained presentations: Settings.Next names the presentation that follows
// when this one ends (the presenter passes the last slide or ends the
// session). The target is not looked up here; the server refuses a chain
// that leads back to the presentation unless AllowLoop is set, and the
// console stops starting presentations by itself after MaxAutoHops.
const (
	ChainButton = ""     // the console offers a button
	ChainAuto   = "auto" // the console starts it after Delay seconds

	MinChainDelay     = 3
	MaxChainDelay     = 600
	DefaultChainDelay = 10
	// MaxChainWalk bounds how far the server follows a chain when it looks
	// for a loop.
	MaxChainWalk = 50
	// MaxAutoHops is how many presentations in a row may start by
	// themselves before the console asks the presenter.
	MaxAutoHops = 10
)

// ChainNext is the presentation that follows.
type ChainNext struct {
	Presentation string `json:"presentation" yaml:"presentation"`
	// Title is what it was called when chosen (shown when it is gone).
	Title string `json:"title,omitempty" yaml:"title,omitempty"`
	// Start is ChainButton or ChainAuto.
	Start string `json:"start,omitempty" yaml:"start,omitempty"`
	// Delay is the countdown before an automatic start, in seconds.
	Delay int `json:"delay,omitempty" yaml:"delay,omitempty"`
	// AllowLoop confirms a chain that comes back to this presentation.
	AllowLoop bool `json:"allow_loop,omitempty" yaml:"allow_loop,omitempty"`
}

func normalizeNext(s *Settings) error {
	n := s.Next
	if n == nil {
		return nil
	}
	if n.Presentation == "" && n.Title == "" {
		s.Next = nil
		return nil
	}
	if !ValidID(n.Presentation) {
		return verr("settings.next.presentation", "choose a presentation")
	}
	switch n.Start {
	case ChainButton:
		n.Delay = 0
	case ChainAuto:
		if n.Delay == 0 {
			n.Delay = DefaultChainDelay
		}
		if n.Delay < MinChainDelay || n.Delay > MaxChainDelay {
			return verr("settings.next.delay", "must be between %d and %d seconds", MinChainDelay, MaxChainDelay)
		}
	default:
		return verr("settings.next.start", "must be empty or auto")
	}
	n.Title = textutil.Line(n.Title, MaxPresTitle)
	return nil
}

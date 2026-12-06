package auth

import (
	"fmt"
	"strings"
)

// Co-host capabilities: what one co-host may do during a live session,
// chosen per person when the presentation is shared with them as
// "co-host". Each capability maps to one presentation action.
const (
	CapReplies  = "replies"  // approve or hide open replies and quadrant notes
	CapQA       = "qa"       // manage the Q&A (approve, answer, merge, hide…)
	CapFollowUp = "followup" // insert follow-up questions on the fly
	CapSlides   = "slides"   // move between slides (off by default)
)

// Caps is a set of co-host capabilities.
type Caps uint8

const (
	capReplies Caps = 1 << iota
	capQA
	capFollowUp
	capSlides
)

// CohostCaps lists the capabilities in display order.
var CohostCaps = []string{CapReplies, CapQA, CapFollowUp, CapSlides}

var capBits = map[string]Caps{CapReplies: capReplies, CapQA: capQA, CapFollowUp: capFollowUp, CapSlides: capSlides}

// capActions is the action each capability allows.
var capActions = map[Caps]Action{capReplies: ActModerateReplies, capQA: ActModerate, capFollowUp: ActFollowUp, capSlides: ActNavigate}

// DefaultCohostCaps are given when a co-host grant names none: everything
// but slide control, which stays with the presenter unless chosen.
var DefaultCohostCaps = []string{CapReplies, CapQA, CapFollowUp}

// MakeCaps builds a capability set, rejecting unknown or repeated names.
func MakeCaps(names []string) (Caps, error) {
	var c Caps
	for _, n := range names {
		b, ok := capBits[n]
		if !ok {
			return 0, fmt.Errorf("unknown capability %q", n)
		}
		if c&b != 0 {
			return 0, fmt.Errorf("capability %q given twice", n)
		}
		c |= b
	}
	return c, nil
}

// ParseCaps reads the stored form ("replies,qa"); unknown names (from a
// newer version) are ignored, so a stored value never grants more than
// this version knows.
func ParseCaps(stored string) Caps {
	var c Caps
	for _, n := range strings.Split(stored, ",") {
		c |= capBits[strings.TrimSpace(n)]
	}
	return c
}

// Has reports whether the set holds capability name.
func (c Caps) Has(name string) bool {
	b, ok := capBits[name]
	return ok && c&b != 0
}

// Names lists the capabilities in display order (never nil).
func (c Caps) Names() []string {
	out := []string{}
	for _, n := range CohostCaps {
		if c&capBits[n] != 0 {
			out = append(out, n)
		}
	}
	return out
}

// String is the stored form: the names joined by commas.
func (c Caps) String() string { return strings.Join(c.Names(), ",") }

// allows reports whether a capability in the set allows action a. Any
// capability opens the co-host console.
func (c Caps) allows(a Action) bool {
	if c == 0 {
		return false
	}
	if a == ActCohost {
		return true
	}
	for b, act := range capActions {
		if c&b != 0 && act == a {
			return true
		}
	}
	return false
}

// CohostView is what a person may do in the co-host console of a
// presentation, from every source (owner, share role, co-host
// capabilities, global role).
type CohostView struct {
	Replies  bool `json:"replies"`
	QA       bool `json:"qa"`
	FollowUp bool `json:"followup"`
	Slides   bool `json:"slides"`
}

// Any reports whether at least one capability is on.
func (v CohostView) Any() bool { return v.Replies || v.QA || v.FollowUp || v.Slides }

// CohostFor works out the co-host console of s. Follow-up questions add
// a slide, so without the capability they need write access as well as
// the action (owners and editors), like the presenter console's.
func CohostFor(s Subject) CohostView {
	return CohostView{
		Replies:  Allowed(s, ActModerateReplies),
		QA:       Allowed(s, ActModerate),
		FollowUp: MayFollowUp(s),
		Slides:   Allowed(s, ActNavigate),
	}
}

// MayFollowUp reports whether s may insert follow-up questions: with the
// co-host capability, or as someone who may both edit and present.
func MayFollowUp(s Subject) bool {
	if !Allowed(s, ActFollowUp) {
		return false
	}
	return s.Caps&capFollowUp != 0 || (Allowed(s, ActWrite) && Allowed(s, ActPresent))
}

package model

// Emoji reactions: the set participants can send.
//
// Reactions are on or off for the whole presentation (Settings.Reactions).
// The set is the standard one (DefaultReactions) unless the presentation
// chooses its own (Settings.ReactionSet), and each slide can inherit it,
// use its own (Slide.ReactionMode "custom" with Slide.ReactionSet) or turn
// reactions off ("off"). A reaction is the id of an emoji of the picture
// library ("1f44f", code points in hex), so names in every language come
// from the library. The keys of the first version ("like", "clap", …) are
// still accepted everywhere and mean the matching emoji.

import (
	"strings"

	"github.com/rom/plenum/internal/art"
)

// Limits of a reaction set.
const (
	MinReactions = 1
	MaxReactions = 8
)

// Slide reaction modes (Slide.ReactionMode); empty inherits the
// presentation's set.
const (
	ReactionsInherit = "inherit"
	ReactionsCustom  = "custom"
	ReactionsOff     = "off"
)

// DefaultReactions is the standard set: thumbs up, red heart, tears of
// joy, open mouth and clapping hands.
var DefaultReactions = []string{"1f44d", "2764-fe0f", "1f602", "1f62e", "1f44f"}

// legacyReactions maps the keys of the fixed set of the first version to
// their emoji.
var legacyReactions = map[string]string{"like": "1f44d", "love": "2764-fe0f", "laugh": "1f602", "wow": "1f62e", "clap": "1f44f"}

// ReactionKey returns the canonical key of a reaction: an emoji id of the
// library for an id, an "emoji:" reference or a key of the first version;
// "" when it names no emoji of the library.
func ReactionKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 64 {
		return ""
	}
	if id, ok := legacyReactions[s]; ok {
		return id
	}
	s = strings.TrimPrefix(s, art.KindEmoji+":")
	if art.Lookup(art.KindEmoji, s) == nil {
		return ""
	}
	return s
}

// normalizeReactionSet validates a set: 1–MaxReactions emoji of the
// library without repeats, stored as canonical keys.
func normalizeReactionSet(in []string, field string) ([]string, error) {
	if len(in) < MinReactions || len(in) > MaxReactions {
		return nil, verr(field, "must have %d to %d emoji", MinReactions, MaxReactions)
	}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, r := range in {
		k := ReactionKey(r)
		if k == "" {
			return nil, verr(field, "%q is not an emoji of the library", shortValue(r))
		}
		if seen[k] {
			return nil, verr(field, "%q is listed twice", r)
		}
		seen[k] = true
		out = append(out, k)
	}
	return out, nil
}

// shortValue cuts a rejected value for an error message.
func shortValue(s string) string {
	if r := []rune(s); len(r) > 20 {
		return string(r[:20]) + "…"
	}
	return s
}

// normalizeSettingsReactions validates the presentation's set; an empty
// set means the standard one.
func normalizeSettingsReactions(s *Settings) error {
	if len(s.ReactionSet) == 0 {
		s.ReactionSet = nil
		return nil
	}
	set, err := normalizeReactionSet(s.ReactionSet, "settings.reaction_set")
	if err != nil {
		return err
	}
	s.ReactionSet = set
	return nil
}

// normalizeSlideReactions validates a slide's reaction mode and set.
func normalizeSlideReactions(s *Slide, f func(string) string) error {
	switch s.ReactionMode {
	case "", ReactionsInherit:
		s.ReactionMode, s.ReactionSet = "", nil
	case ReactionsOff:
		s.ReactionSet = nil
	case ReactionsCustom:
		set, err := normalizeReactionSet(s.ReactionSet, f("reaction_set"))
		if err != nil {
			return err
		}
		s.ReactionSet = set
	default:
		return verr(f("reaction_mode"), "must be inherit, custom or off")
	}
	return nil
}

// ReactionSetFor returns the set participants can send on a slide (nil: no
// reactions). A nil slide (audience pace, no current slide) uses the
// presentation's set.
func (s *Settings) ReactionSetFor(sl *Slide) []string {
	if !s.Reactions {
		return nil
	}
	if sl != nil {
		switch sl.ReactionMode {
		case ReactionsOff:
			return nil
		case ReactionsCustom:
			if len(sl.ReactionSet) > 0 {
				return sl.ReactionSet
			}
		}
	}
	if len(s.ReactionSet) > 0 {
		return s.ReactionSet
	}
	return DefaultReactions
}

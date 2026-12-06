package model

import (
	"net/url"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// Start, pause and end slides.
//
// Three calm screens for the edges of a session: a start (welcome) slide
// with the join code and QR, an optional agenda and an optional "starting
// in" countdown (the slide's Timer) and music (its Sound track); a pause
// (break) slide with its length, a "back at" time and an optional picture
// and end-of-break sound; and an end slide with thanks, an optional
// summary, a feedback link and contact details. None of them is
// interactive. The presenter can also show any of them at any time as an
// interstitial without a slide in the deck (see live/special.go).

// Special slide types.
const (
	Start SlideType = "start"
	Pause SlideType = "pause"
	End   SlideType = "end"
)

// IsSpecial reports whether t is a start, pause or end slide.
func (t SlideType) IsSpecial() bool { return t == Start || t == Pause || t == End }

// SpecialOnPhones reports whether phones show the start or end screen of
// kind t (Settings.HideStartOnPhones, HideEndOnPhones); pause screens and
// every other kind always are.
func (s *Settings) SpecialOnPhones(t SlideType) bool {
	switch t {
	case Start:
		return !s.HideStartOnPhones
	case End:
		return !s.HideEndOnPhones
	}
	return true
}

// Limits of special slides.
const (
	MaxAgendaItems      = 12
	DefaultBreakMinutes = 10
	MaxBreakMinutes     = 240
	MaxFeedbackURL      = 500
	MaxContactRunes     = 500
)

// normalizeSpecial validates the fields of start, pause and end slides
// and clears them on every other type. f prefixes field names.
func normalizeSpecial(s *Slide, f func(string) string) error {
	if s.Type != Start {
		s.Agenda = nil
	}
	if s.Type != Pause {
		s.BreakMinutes = 0
		s.BreakSound = ""
	}
	if s.Type != End {
		s.FeedbackURL, s.Contact, s.ShowSummary = "", "", false
	}
	if !s.Type.IsSpecial() {
		return nil
	}
	s.Options = nil
	switch s.Type {
	case Start:
		var items []string
		for _, a := range s.Agenda {
			if a = textutil.Line(a, MaxLabelRunes); a != "" {
				items = append(items, a)
			}
		}
		if len(items) > MaxAgendaItems {
			return verr(f("agenda"), "at most %d agenda items", MaxAgendaItems)
		}
		s.Agenda = items
	case Pause:
		// The break has its own length; a slide countdown would compete.
		s.Timer, s.TimerStart, s.TimerEnd, s.TimerShow = 0, "", "", ""
		if s.BreakMinutes == 0 {
			s.BreakMinutes = DefaultBreakMinutes
		}
		if s.BreakMinutes < 1 || s.BreakMinutes > MaxBreakMinutes {
			return verr(f("break_minutes"), "a break lasts 1 to %d minutes", MaxBreakMinutes)
		}
		s.BreakSound = strings.TrimSpace(s.BreakSound)
		if s.BreakSound != "" && !ValidSoundSrc(s.BreakSound) {
			return verr(f("break_sound"), "must be an uploaded audio file, a built-in sound or a library sound")
		}
	case End:
		s.Timer, s.TimerStart, s.TimerEnd, s.TimerShow = 0, "", "", ""
		u, err := FeedbackLink(s.FeedbackURL)
		if err != nil {
			return verr(f("feedback_url"), "%s", err.Error())
		}
		s.FeedbackURL = u
		s.Contact = textutil.Block(s.Contact, MaxContactRunes)
	}
	return nil
}

type linkError string

func (e linkError) Error() string { return string(e) }

// FeedbackLink validates an end slide's feedback link: empty, or an
// absolute http(s) address without credentials of at most MaxFeedbackURL
// characters. It is shown as a link and a QR code, never fetched.
func FeedbackLink(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > MaxFeedbackURL {
		return "", linkError("the link is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", linkError("must be a web address starting with https://")
	}
	if strings.ContainsAny(raw, " \t\r\n<>\"") {
		return "", linkError("must be a web address starting with https://")
	}
	return u.String(), nil
}

package model

// Sound on the big screen and on participants' phones: a background track
// for the whole presentation, a soundtrack and an opening sound per slide,
// and short effects for live events (countdown, reveal, ...). Sounds are
// either uploaded audio files ("/media/<id>") or one of the built-in
// effects ("builtin:<name>"), which the web app synthesises at runtime, so
// no third-party address is ever stored or loaded.

import (
	"sort"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// Sound targets: where a sound plays.
const (
	SoundScreen = "screen" // the big screen (and embeds that allow sound)
	SoundPhones = "phones" // participants' phones (after they opt in)
	SoundBoth   = "both"
	// SoundConsole is the presenter console (new Q&A questions only).
	SoundConsole = "console"
)

// Limits for sounds.
const (
	DefaultSoundVolume = 80
	MaxSoundFadeMs     = 10000
	MaxTranscriptRunes = 5000
	BuiltinSoundPrefix = "builtin:"
)

// BuiltinSounds are the effects the web app synthesises with WebAudio.
var BuiltinSounds = []string{"applause", "chime", "drumroll", "fail", "gong", "pop", "success", "tick", "whoosh"}

// Sound events and the targets each may use.
const (
	EventCountdown   = "countdown"   // ticks in the last seconds of a quiz or voting timer
	EventTimeUp      = "time_up"     // the countdown reached zero
	EventReveal      = "reveal"      // correct answer revealed (phones: correct or incorrect)
	EventLeaderboard = "leaderboard" // a leaderboard slide opens
	EventQAQuestion  = "qa_question" // a new Q&A question arrived (presenter console)
	EventAnswer      = "answer"      // the phone's own answer was received
	EventReaction    = "reaction"    // a reaction arrived (big screen)
)

var soundEventTargets = map[string][]string{
	EventCountdown:   {SoundScreen, SoundPhones, SoundBoth},
	EventTimeUp:      {SoundScreen, SoundPhones, SoundBoth},
	EventReveal:      {SoundScreen, SoundPhones, SoundBoth},
	EventLeaderboard: {SoundScreen, SoundPhones, SoundBoth},
	EventQAQuestion:  {SoundConsole},
	EventAnswer:      {SoundPhones},
	EventReaction:    {SoundScreen},
}

// SoundEvents lists the event names in a stable order.
func SoundEvents() []string {
	out := make([]string, 0, len(soundEventTargets))
	for k := range soundEventTargets {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Sound is one sound: an uploaded audio file or a built-in effect.
type Sound struct {
	// Src is "/media/<id>" (an uploaded audio file) or "builtin:<name>".
	Src string `json:"src" yaml:"src"`
	// Target is screen (default), phones or both.
	Target string `json:"target,omitempty" yaml:"target,omitempty"`
	// Volume is 1–100 (default 80), relative to the device's volume.
	Volume int  `json:"volume,omitempty" yaml:"volume,omitempty"`
	Loop   bool `json:"loop,omitempty" yaml:"loop,omitempty"`
	// FadeIn and FadeOut are in milliseconds (0–10000).
	FadeIn  int `json:"fade_in,omitempty" yaml:"fade_in,omitempty"`
	FadeOut int `json:"fade_out,omitempty" yaml:"fade_out,omitempty"`
	// Title names the sound for the controls and screen readers.
	Title string `json:"title,omitempty" yaml:"title,omitempty"`
	// Transcript is the text of spoken audio (shown next to the controls).
	Transcript string `json:"transcript,omitempty" yaml:"transcript,omitempty"`
}

// OnScreen reports whether the sound plays on the big screen.
func (s *Sound) OnScreen() bool {
	return s != nil && (s.Target == SoundScreen || s.Target == SoundBoth)
}

// OnPhones reports whether the sound plays on phones.
func (s *Sound) OnPhones() bool {
	return s != nil && (s.Target == SoundPhones || s.Target == SoundBoth)
}

// SlideSound is the sound of one slide.
type SlideSound struct {
	// Track plays while the slide is shown and replaces the background
	// track on this slide.
	Track *Sound `json:"track,omitempty" yaml:"track,omitempty"`
	// Open plays once when the slide opens.
	Open *Sound `json:"open,omitempty" yaml:"open,omitempty"`
	// Silence stops the background track on this slide.
	Silence bool `json:"silence,omitempty" yaml:"silence,omitempty"`
}

// SoundSettings is the presentation's sound: a background track that
// continues across slides and the effects for live events.
type SoundSettings struct {
	Background *Sound `json:"background,omitempty" yaml:"background,omitempty"`
	// Events maps an event name to its target; absent events are off.
	Events map[string]string `json:"events,omitempty" yaml:"events,omitempty"`
}

// ValidSoundSrc reports whether src is an uploaded file or a built-in
// effect. Other addresses (third-party URLs) are never accepted.
func ValidSoundSrc(src string) bool {
	if name, ok := strings.CutPrefix(src, BuiltinSoundPrefix); ok {
		return oneOf(name, BuiltinSounds)
	}
	return localMedia(src)
}

// NormalizeSound validates and cleans a sound in place.
func NormalizeSound(s *Sound, field string) error {
	s.Src = strings.TrimSpace(s.Src)
	if !ValidSoundSrc(s.Src) {
		return verr(field+".src", "must be an uploaded audio file or a built-in sound")
	}
	if s.Target == "" {
		s.Target = SoundScreen
	}
	if !oneOf(s.Target, []string{SoundScreen, SoundPhones, SoundBoth}) {
		return verr(field+".target", "must be screen, phones or both")
	}
	if s.Volume == 0 {
		s.Volume = DefaultSoundVolume
	}
	if s.Volume < 1 || s.Volume > 100 {
		return verr(field+".volume", "must be between 1 and 100")
	}
	if s.FadeIn < 0 || s.FadeIn > MaxSoundFadeMs || s.FadeOut < 0 || s.FadeOut > MaxSoundFadeMs {
		return verr(field+".fade_in", "fades must be between 0 and %d ms", MaxSoundFadeMs)
	}
	s.Title = textutil.Line(s.Title, MaxAltRunes)
	s.Transcript = textutil.Block(s.Transcript, MaxTranscriptRunes)
	return nil
}

// normalizeSlideSound validates a slide's sound; an empty one is removed.
func normalizeSlideSound(s *Slide, f func(string) string) error {
	ss := s.Sound
	if ss == nil {
		return nil
	}
	if ss.Track != nil {
		if err := NormalizeSound(ss.Track, f("sound.track")); err != nil {
			return err
		}
	}
	if ss.Open != nil {
		if err := NormalizeSound(ss.Open, f("sound.open")); err != nil {
			return err
		}
		ss.Open.Loop = false
	}
	if ss.Track == nil && ss.Open == nil && !ss.Silence {
		s.Sound = nil
	}
	return nil
}

// normalizeSoundSettings validates the presentation's sound settings.
func normalizeSoundSettings(s *Settings) error {
	ss := s.Sound
	if ss == nil {
		return nil
	}
	if ss.Background != nil {
		if err := NormalizeSound(ss.Background, "settings.sound.background"); err != nil {
			return err
		}
	}
	for ev, target := range ss.Events {
		allowed, ok := soundEventTargets[ev]
		if !ok {
			return verr("settings.sound.events", "unknown sound event %q", ev)
		}
		if target == "" || target == "off" {
			delete(ss.Events, ev)
			continue
		}
		if !oneOf(target, allowed) {
			return verr("settings.sound.events."+ev, "must be one of %s", strings.Join(allowed, ", "))
		}
	}
	if len(ss.Events) == 0 {
		ss.Events = nil
	}
	if ss.Background == nil && ss.Events == nil {
		s.Sound = nil
	}
	return nil
}

// ForPhones returns the part of a slide's sound that plays on phones, or
// nil.
func (ss *SlideSound) ForPhones() *SlideSound {
	if ss == nil {
		return nil
	}
	out := &SlideSound{Silence: ss.Silence}
	if ss.Track.OnPhones() {
		out.Track = ss.Track
	}
	if ss.Open.OnPhones() {
		out.Open = ss.Open
	}
	if out.Track == nil && out.Open == nil && !out.Silence {
		return nil
	}
	return out
}

// ForPhones returns the sound settings phones need: the background track
// and the events that play on phones, or nil when phones play nothing.
func (ss *SoundSettings) ForPhones() *SoundSettings {
	if ss == nil {
		return nil
	}
	out := &SoundSettings{}
	if ss.Background.OnPhones() {
		out.Background = ss.Background
	}
	for ev, target := range ss.Events {
		if target == SoundPhones || target == SoundBoth {
			if out.Events == nil {
				out.Events = map[string]string{}
			}
			out.Events[ev] = target
		}
	}
	if out.Background == nil && out.Events == nil {
		return nil
	}
	return out
}

// SoundRefs lists the uploaded audio files a presentation uses.
func (p *Presentation) SoundRefs() []string {
	var out []string
	add := func(s *Sound) {
		if s != nil && localMedia(s.Src) {
			out = append(out, s.Src)
		}
	}
	if p.Settings.Sound != nil {
		add(p.Settings.Sound.Background)
	}
	for i := range p.Slides {
		if ss := p.Slides[i].Sound; ss != nil {
			add(ss.Track)
			add(ss.Open)
		}
	}
	return out
}

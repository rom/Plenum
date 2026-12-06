package model

// Sound on the big screen and on participants' phones: a background track
// for the whole presentation, a soundtrack and an opening sound per slide,
// and short effects for live events (countdown, reveal, ...). Sounds are
// either uploaded audio files ("/media/<id>"), one of the built-in
// effects ("builtin:<name>") or a sound from the built-in library
// ("library:<id>", see LibrarySounds). The web app synthesises built-in
// and library sounds at runtime, so no third-party address is ever stored
// or loaded.

import (
	"math"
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
	LibrarySoundPrefix = "library:"
)

// BuiltinSounds are the effects the web app synthesises with WebAudio.
var BuiltinSounds = []string{"applause", "chime", "drumroll", "fail", "gong", "pop", "success", "tick", "whoosh"}

// LibrarySounds are the ids of the sound library (effects and music loops)
// that the web app renders from recipes (web/src/lib/soundlib/index.ts,
// kept in step by a web test). Ids are stable: one is never removed or
// reused, so presentations, exports and templates keep working.
var LibrarySounds = []string{
	// Effects.
	"applause", "cheer", "whistle", "drumroll", "correct", "wrong", "buzzer", "ding", "ticktock", "countdown",
	"alarm", "sadtrombone", "gameshow", "sting", "heartbeat", "fanfare", "tada", "cymbal", "chime", "gong",
	"bell", "harp", "pop", "coin", "levelup", "boing", "sparkle", "whoosh", "riser", "click",
	"typing", "shutter", "pageturn", "notification", "thunder", "birds", "waves", "rain",
	"wind", "fire", "stream", "breakchime", "backtowork", "singingbowl", "kitchentimer", "kettle", "doorbell", "dice",
	"powerdown", "blip", "swipe", "rewind", "drop",
	// Music loops.
	"calm", "lofi", "focus", "lounge", "thinking", "tension", "sunny", "energetic", "cinematic", "chiptune",
	"festive", "folk", "playful", "coffeebreak", "meditation",
}

var librarySet = func() map[string]bool {
	m := make(map[string]bool, len(LibrarySounds))
	for _, id := range LibrarySounds {
		m[id] = true
	}
	return m
}()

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

// Sound is one sound: an uploaded audio file, a built-in effect or a
// library sound.
type Sound struct {
	// Src is "/media/<id>" (an uploaded audio file), "builtin:<name>" or
	// "library:<id>".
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
	// Start delays a slide's opening sound or soundtrack to a time
	// relative to the slide opening, the countdown's end or the reveal
	// (see SoundStart). Absent: it starts when the slide opens.
	Start *SoundStart `json:"start,omitempty" yaml:"start,omitempty"`
}

// Anchors a sound's start time can be relative to.
const (
	StartSlide        = "slide"         // the slide opened
	StartCountdownEnd = "countdown_end" // the slide's countdown (voting timer or quiz time limit) reaches zero
	StartReveal       = "reveal"        // the answer is revealed (quiz, number or slider with a target)
)

// MaxSoundOffset bounds a start offset, in seconds (both directions).
const MaxSoundOffset = 600

// SoundStart is when a sound starts: Offset seconds (0.1 s steps) after
// the anchor, or before it when negative. Only the countdown's end is
// known ahead, so only it takes a negative offset ("3 s before the
// countdown reaches zero"). Devices schedule the start on the server
// clock, so the big screen and phones start together.
type SoundStart struct {
	At     string  `json:"at" yaml:"at"`
	Offset float64 `json:"offset,omitempty" yaml:"offset,omitempty"`
}

// StartAnchors lists the anchors in a stable order.
var StartAnchors = []string{StartSlide, StartCountdownEnd, StartReveal}

// normalizeOffset checks an offset in seconds and rounds it to 0.1 s.
func normalizeOffset(v float64, negative bool, field string) (float64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v > MaxSoundOffset || v < -MaxSoundOffset {
		return 0, verr(field, "must be between -%d and %d seconds", MaxSoundOffset, MaxSoundOffset)
	}
	if v < 0 && !negative {
		return 0, verr(field, "can only be negative before the countdown's end")
	}
	r := math.Round(v*10) / 10
	if r == 0 {
		r = 0 // no negative zero
	}
	return r, nil
}

// normalizeStart validates the start of a slide's sound against the
// slide: a countdown anchor needs a countdown, a reveal anchor something
// to reveal. A start at the slide's opening with no offset is removed.
func normalizeStart(sl *Slide, snd *Sound, field string) error {
	st := snd.Start
	if st == nil {
		return nil
	}
	st.At = strings.TrimSpace(st.At)
	if st.At == "" {
		st.At = StartSlide
	}
	switch st.At {
	case StartSlide:
	case StartCountdownEnd:
		if !sl.HasTimer() && !(sl.Type == Quiz && sl.TimeLimit > 0) {
			return verr(field+".at", "the slide has no countdown")
		}
	case StartReveal:
		if sl.Type != Quiz && !sl.HasTarget() {
			return verr(field+".at", "the slide has no answer to reveal")
		}
	default:
		return verr(field+".at", "must be one of %s", strings.Join(StartAnchors, ", "))
	}
	off, err := normalizeOffset(st.Offset, st.At == StartCountdownEnd, field+".offset")
	if err != nil {
		return err
	}
	st.Offset = off
	if st.At == StartSlide && st.Offset == 0 {
		snd.Start = nil
	}
	return nil
}

// normalizeSoundStarts validates the start times of a slide's sounds.
// It runs after the slide's countdown is normalised.
func normalizeSoundStarts(s *Slide, f func(string) string) error {
	if s.Sound == nil {
		return nil
	}
	if s.Sound.Open != nil {
		if err := normalizeStart(s, s.Sound.Open, f("sound.open.start")); err != nil {
			return err
		}
	}
	if s.Sound.Track != nil {
		if err := normalizeStart(s, s.Sound.Track, f("sound.track.start")); err != nil {
			return err
		}
	}
	return nil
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
	// Effects maps an event name to the sound it plays instead of its
	// default effect (any valid sound source); absent events keep theirs.
	Effects map[string]string `json:"effects,omitempty" yaml:"effects,omitempty"`
	// Offsets moves an event's sound in seconds (0.1 s steps, see
	// eventOffsetNegative): time_up may play before the countdown
	// reaches zero (negative), reveal and leaderboard only after.
	Offsets map[string]float64 `json:"offsets,omitempty" yaml:"offsets,omitempty"`
}

// eventOffsetNegative lists the events that take a start offset and
// whether it may be negative (only time_up has a known time ahead).
var eventOffsetNegative = map[string]bool{
	EventTimeUp:      true,
	EventReveal:      false,
	EventLeaderboard: false,
}

// ValidSoundSrc reports whether src is an uploaded file, a built-in
// effect or a library sound. Other addresses (third-party URLs) are never
// accepted.
func ValidSoundSrc(src string) bool {
	if name, ok := strings.CutPrefix(src, BuiltinSoundPrefix); ok {
		return oneOf(name, BuiltinSounds)
	}
	if id, ok := strings.CutPrefix(src, LibrarySoundPrefix); ok {
		return librarySet[id]
	}
	return localMedia(src)
}

// NormalizeSound validates and cleans a sound in place.
func NormalizeSound(s *Sound, field string) error {
	s.Src = strings.TrimSpace(s.Src)
	if !ValidSoundSrc(s.Src) {
		return verr(field+".src", "must be an uploaded audio file, a built-in sound or a library sound")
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
		if ss.Background.Start != nil {
			// The background track continues across slides.
			return verr("settings.sound.background.start", "the background track has no start time")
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
	for ev, src := range ss.Effects {
		if _, ok := soundEventTargets[ev]; !ok {
			return verr("settings.sound.effects", "unknown sound event %q", ev)
		}
		src = strings.TrimSpace(src)
		if src == "" {
			delete(ss.Effects, ev)
			continue
		}
		if !ValidSoundSrc(src) {
			return verr("settings.sound.effects."+ev, "must be an uploaded audio file, a built-in sound or a library sound")
		}
		ss.Effects[ev] = src
	}
	if len(ss.Effects) == 0 {
		ss.Effects = nil
	}
	for ev, v := range ss.Offsets {
		neg, ok := eventOffsetNegative[ev]
		if !ok {
			return verr("settings.sound.offsets", "event %q has no start offset", ev)
		}
		off, err := normalizeOffset(v, neg, "settings.sound.offsets."+ev)
		if err != nil {
			return err
		}
		if off == 0 {
			delete(ss.Offsets, ev)
			continue
		}
		ss.Offsets[ev] = off
	}
	if len(ss.Offsets) == 0 {
		ss.Offsets = nil
	}
	if ss.Background == nil && ss.Events == nil && ss.Effects == nil && ss.Offsets == nil {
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
			if src, ok := ss.Effects[ev]; ok {
				if out.Effects == nil {
					out.Effects = map[string]string{}
				}
				out.Effects[ev] = src
			}
			if off, ok := ss.Offsets[ev]; ok {
				if out.Offsets == nil {
					out.Offsets = map[string]float64{}
				}
				out.Offsets[ev] = off
			}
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
	if ss := p.Settings.Sound; ss != nil {
		add(ss.Background)
		for _, ev := range SoundEvents() {
			if src, ok := ss.Effects[ev]; ok {
				add(&Sound{Src: src})
			}
		}
	}
	for i := range p.Slides {
		if ss := p.Slides[i].Sound; ss != nil {
			add(ss.Track)
			add(ss.Open)
		}
	}
	return out
}

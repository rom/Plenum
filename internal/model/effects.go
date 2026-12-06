package model

// Slide effects: a visual effect the big screen (and, when asked, phones)
// plays over a slide's background, such as confetti, rain or a short
// earthquake. The web app draws them itself (web/src/lib/effects.ts, kept
// in step by a web test): nothing is loaded from elsewhere. Effects are
// decorative: they never cover the text, pause in hidden tabs, respect
// reduced motion and never flash more than three times a second.

import "strings"

// Effect kinds.
const (
	EffectConfetti   = "confetti"
	EffectFireworks  = "fireworks"
	EffectRain       = "rain"
	EffectSnow       = "snow"
	EffectBubbles    = "bubbles"
	EffectEarthquake = "earthquake"
	EffectLava       = "lava"
	EffectSpotlights = "spotlights"
	EffectSunshine   = "sunshine"
	EffectLeaves     = "leaves"
	EffectZoomIn     = "zoom_in"
	EffectZoomOut    = "zoom_out"
)

// EffectKinds lists the kinds in display order. Names are stable: one is
// never removed or reused, so presentations and exports keep working.
var EffectKinds = []string{EffectConfetti, EffectFireworks, EffectRain, EffectSnow, EffectBubbles, EffectEarthquake,
	EffectLava, EffectSpotlights, EffectSunshine, EffectLeaves, EffectZoomIn, EffectZoomOut}

// When an effect plays.
const (
	EffectOnStart   = "start"   // once, when the slide opens
	EffectLoop      = "loop"    // continuously while the slide is shown
	EffectOnResults = "results" // once, when the results are shown or the answer is revealed
	EffectOnClose   = "close"   // once, when voting closes (locked, countdown or quiz time over)
)

// EffectTimings lists the timings in display order.
var EffectTimings = []string{EffectOnStart, EffectLoop, EffectOnResults, EffectOnClose}

// Effect intensities.
const (
	EffectLow    = "low"
	EffectMedium = "medium"
	EffectHigh   = "high"
)

// EffectIntensities lists the intensities.
var EffectIntensities = []string{EffectLow, EffectMedium, EffectHigh}

// Bounds of SlideEffect.Duration in seconds. An earthquake is kept short
// (vestibular comfort).
const (
	MaxEffectDuration     = 20
	MaxEarthquakeDuration = 3
)

// SlideEffect is the visual effect of one slide.
type SlideEffect struct {
	// Kind is one of EffectKinds.
	Kind string `json:"kind" yaml:"kind"`
	// When is start (default), loop, results or close.
	When string `json:"when,omitempty" yaml:"when,omitempty"`
	// Intensity is low, medium (default) or high: how many particles, how
	// far the screen shakes or zooms.
	Intensity string `json:"intensity,omitempty" yaml:"intensity,omitempty"`
	// Duration of a one-off effect in seconds (0: the effect's own
	// length). A looping effect has none.
	Duration int `json:"duration,omitempty" yaml:"duration,omitempty"`
	// Phones also plays the effect on participants' phones (only the
	// particle effects: phones never shake or zoom).
	Phones bool `json:"phones,omitempty" yaml:"phones,omitempty"`
}

// normalizeSlideEffect validates a slide's effect against the slide.
func normalizeSlideEffect(s *Slide, f func(string) string) error {
	e := s.Effect
	if e == nil {
		return nil
	}
	e.Kind = strings.TrimSpace(e.Kind)
	if e.Kind == "" {
		// No effect chosen.
		s.Effect = nil
		return nil
	}
	if !oneOf(e.Kind, EffectKinds) {
		return verr(f("effect.kind"), "must be one of %s", strings.Join(EffectKinds, ", "))
	}
	e.When = strings.TrimSpace(e.When)
	if e.When == "" {
		e.When = EffectOnStart
	}
	if !oneOf(e.When, EffectTimings) {
		return verr(f("effect.when"), "must be one of %s", strings.Join(EffectTimings, ", "))
	}
	if (e.When == EffectOnResults || e.When == EffectOnClose) && !s.Type.Interactive() {
		return verr(f("effect.when"), "the slide takes no answers")
	}
	if e.When == EffectLoop && e.Kind == EffectEarthquake {
		return verr(f("effect.when"), "an earthquake cannot loop")
	}
	e.Intensity = strings.TrimSpace(e.Intensity)
	if e.Intensity == "" {
		e.Intensity = EffectMedium
	}
	if !oneOf(e.Intensity, EffectIntensities) {
		return verr(f("effect.intensity"), "must be low, medium or high")
	}
	max := MaxEffectDuration
	if e.Kind == EffectEarthquake {
		max = MaxEarthquakeDuration
	}
	if e.Duration < 0 || e.Duration > max {
		return verr(f("effect.duration"), "must be between 0 and %d seconds", max)
	}
	if e.When == EffectLoop {
		e.Duration = 0
	}
	return nil
}

// ForPhones returns the effect when it also plays on phones, or nil.
func (e *SlideEffect) ForPhones() *SlideEffect {
	if e == nil || !e.Phones || e.Kind == EffectEarthquake || e.Kind == EffectZoomIn || e.Kind == EffectZoomOut {
		return nil
	}
	c := *e
	return &c
}

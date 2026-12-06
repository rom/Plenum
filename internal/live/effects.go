package live

import (
	"errors"
	"strings"

	"github.com/rom/plenum/internal/model"
)

// "Play effect now": the presenter plays the current slide's visual effect,
// or another kind, on demand. Every big screen plays it once; phones play
// it only when the slide's own effect is marked for phones, and never a
// shake, zoom or title effect.

// EffectPlayGapMs is the shortest time between two plays of a session:
// double clicks and scripts cannot stack effects.
const EffectPlayGapMs = 1500

// ErrTooSoon refuses a play that follows the previous one too closely.
var ErrTooSoon = errors.New("wait a moment before playing another effect")

// EffectPlay is the last effect the presenter played on demand. Seq grows
// with every play, so devices start each play exactly once; At (server
// Unix ms) lets a device that joins late play only what is left.
type EffectPlay struct {
	Seq    int               `json:"seq"`
	Slide  string            `json:"slide"`
	At     int64             `json:"at"`
	Effect model.SlideEffect `json:"effect"`
}

// playEffect handles the effect_play control: Target is the kind (empty:
// the slide's own effect) and Status the intensity (empty: the slide's,
// or medium). Caller holds s.mu.
func (s *Session) playEffect(c Control) error {
	cur := s.current()
	if !s.state.Active || cur == nil || s.state.EffectsOff {
		return ErrBadAction
	}
	kind, intensity := strings.TrimSpace(c.Target), strings.TrimSpace(c.Status)
	var e model.SlideEffect
	if own := cur.Effect; own != nil && (kind == "" || kind == own.Kind) {
		// The slide's own effect, once, with its colours, wind and length.
		e = model.SlideEffect{Kind: own.Kind, Intensity: own.Intensity, Duration: own.Duration, Palette: own.Palette, Wind: own.Wind}
	} else if kind != "" {
		e = model.SlideEffect{Kind: kind}
	} else {
		return ErrBadAction
	}
	if intensity != "" {
		e.Intensity = intensity
	}
	// The slide's validation, on a content slide: a one-off at the start.
	probe := model.Slide{Type: model.Content, Title: "-", Effect: &e}
	if err := model.NormalizeSlide(&probe, 0); err != nil || probe.Effect == nil {
		return ErrBadAction
	}
	now := s.m.now().UnixMilli()
	if p := s.state.EffectPlay; p != nil && now-p.At < EffectPlayGapMs && now >= p.At {
		return ErrTooSoon
	}
	seq := 1
	if s.state.EffectPlay != nil {
		seq = s.state.EffectPlay.Seq + 1
	}
	s.state.EffectPlay = &EffectPlay{Seq: seq, Slide: cur.ID, At: now, Effect: *probe.Effect}
	return nil
}

// effectPlayForPhones is the current play as phones see it: only on the
// slide it was played on, only when that slide's effect is marked for
// phones and only an effect that does not move the screen. Caller holds
// s.mu.
func (s *Session) effectPlayForPhones(cur *model.Slide) *EffectPlay {
	p := s.state.EffectPlay
	if p == nil || cur == nil || p.Slide != cur.ID || cur.Effect == nil || !cur.Effect.Phones || s.state.EffectsOff {
		return nil
	}
	e := p.Effect
	e.Phones = true
	if e.ForPhones() == nil {
		return nil
	}
	c := *p
	c.Effect = e
	return &c
}

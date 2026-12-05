package model

import (
	"errors"
	"math"
	"testing"

	"gopkg.in/yaml.v3"
)

func startErrField(t *testing.T, s *Slide) string {
	t.Helper()
	err := NormalizeSlide(s, 0)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("no validation error: %v", err)
	}
	return ve.Field
}

func TestSoundStart_LogicAnchors(t *testing.T) {
	// A voting timer: 3 s before it reaches zero, rounded to 0.1 s.
	poll := Slide{Type: MultipleChoice, Title: "Q", Options: opts("a", "b"), Timer: 30, Sound: &SlideSound{
		Open: &Sound{Src: "builtin:drumroll", Start: &SoundStart{At: " countdown_end ", Offset: -3.04}},
	}}
	mustNorm(t, &poll)
	if st := poll.Sound.Open.Start; st == nil || st.At != StartCountdownEnd || st.Offset != -3 {
		t.Errorf("countdown start %+v", st)
	}
	// A quiz question's time limit is a countdown too; reveal works there.
	quiz := Slide{Type: Quiz, Title: "Q", Options: opts("a", "b"), Correct: []string{"o0"}, Sound: &SlideSound{
		Open:  &Sound{Src: "builtin:gong", Start: &SoundStart{At: StartCountdownEnd, Offset: -600}},
		Track: &Sound{Src: "library:calm", Start: &SoundStart{At: StartReveal, Offset: 2}},
	}}
	mustNorm(t, &quiz)
	if quiz.Sound.Open.Start.Offset != -600 || quiz.Sound.Track.Start.At != StartReveal {
		t.Errorf("quiz %+v %+v", quiz.Sound.Open.Start, quiz.Sound.Track.Start)
	}
	// An absolute time after the slide opens; an empty anchor means the slide.
	content := Slide{Type: Content, Title: "x", Sound: &SlideSound{Track: &Sound{Src: "library:calm", Start: &SoundStart{Offset: 12}}}}
	mustNorm(t, &content)
	if st := content.Sound.Track.Start; st == nil || st.At != StartSlide || st.Offset != 12 {
		t.Errorf("slide start %+v", st)
	}
	// Starting at the slide's opening is the default: the start is dropped.
	plain := Slide{Type: Content, Title: "x", Sound: &SlideSound{Open: &Sound{Src: "builtin:pop", Start: &SoundStart{At: StartSlide, Offset: 0.01}}}}
	mustNorm(t, &plain)
	if plain.Sound.Open.Start != nil {
		t.Errorf("default start kept: %+v", plain.Sound.Open.Start)
	}
	// Number with a target can be revealed.
	v := 5.0
	num := Slide{Type: Number, Title: "Guess", CorrectValue: &v, Sound: &SlideSound{Open: &Sound{Src: "builtin:success", Start: &SoundStart{At: StartReveal}}}}
	mustNorm(t, &num)
	if num.Sound.Open.Start == nil || num.Sound.Open.Start.Offset != 0 {
		t.Errorf("reveal start %+v", num.Sound.Open.Start)
	}
}

func TestSoundStart_BoundaryAndSecurity(t *testing.T) {
	timed := func(st *SoundStart) Slide {
		return Slide{Type: MultipleChoice, Title: "Q", Options: opts("a", "b"), Timer: 30, Sound: &SlideSound{Open: &Sound{Src: "builtin:pop", Start: st}}}
	}
	cases := []struct {
		name  string
		s     Slide
		field string
	}{
		{"too far ahead", timed(&SoundStart{At: StartCountdownEnd, Offset: 600.1}), "slides[0].sound.open.start.offset"},
		{"too far before", timed(&SoundStart{At: StartCountdownEnd, Offset: -601}), "slides[0].sound.open.start.offset"},
		{"NaN", timed(&SoundStart{At: StartCountdownEnd, Offset: math.NaN()}), "slides[0].sound.open.start.offset"},
		{"infinite", timed(&SoundStart{At: StartSlide, Offset: math.Inf(1)}), "slides[0].sound.open.start.offset"},
		{"negative after the slide opens", timed(&SoundStart{At: StartSlide, Offset: -1}), "slides[0].sound.open.start.offset"},
		{"unknown anchor", timed(&SoundStart{At: "wallclock", Offset: 1}), "slides[0].sound.open.start.at"},
		{"no countdown", Slide{Type: Content, Title: "x", Sound: &SlideSound{Track: &Sound{Src: "library:calm", Start: &SoundStart{At: StartCountdownEnd, Offset: -3}}}}, "slides[0].sound.track.start.at"},
		{"nothing to reveal", timed(&SoundStart{At: StartReveal, Offset: 1}), "slides[0].sound.open.start.at"},
		{"negative after the reveal", Slide{Type: Quiz, Title: "Q", Options: opts("a", "b"), Correct: []string{"o0"}, Sound: &SlideSound{Open: &Sound{Src: "builtin:pop", Start: &SoundStart{At: StartReveal, Offset: -2}}}}, "slides[0].sound.open.start.offset"},
	}
	for _, c := range cases {
		s := c.s
		if got := startErrField(t, &s); got != c.field {
			t.Errorf("%s: field %q, want %q", c.name, got, c.field)
		}
	}
	edge := timed(&SoundStart{At: StartCountdownEnd, Offset: 600})
	mustNorm(t, &edge)
}

func TestSoundSettings_LogicEventOffsets(t *testing.T) {
	set := Settings{Sound: &SoundSettings{
		Events:  map[string]string{EventTimeUp: SoundBoth, EventReveal: SoundScreen},
		Offsets: map[string]float64{EventTimeUp: -3.26, EventReveal: 2, EventLeaderboard: 0.04},
	}}
	if err := NormalizeSettings(&set); err != nil {
		t.Fatal(err)
	}
	off := set.Sound.Offsets
	if len(off) != 2 || off[EventTimeUp] != -3.3 || off[EventReveal] != 2 {
		t.Errorf("offsets %v", off)
	}
	ph := set.Sound.ForPhones()
	if ph == nil || len(ph.Offsets) != 1 || ph.Offsets[EventTimeUp] != -3.3 {
		t.Errorf("phones %+v", ph)
	}
	only := Settings{Sound: &SoundSettings{Offsets: map[string]float64{EventReveal: 0}}}
	if err := NormalizeSettings(&only); err != nil || only.Sound != nil {
		t.Errorf("empty offsets kept: %+v %v", only.Sound, err)
	}
}

func TestSoundSettings_SecurityEventOffsets(t *testing.T) {
	for _, c := range []struct {
		off   map[string]float64
		field string
	}{
		{map[string]float64{EventReveal: -1}, "settings.sound.offsets.reveal"},
		{map[string]float64{EventLeaderboard: -0.5}, "settings.sound.offsets.leaderboard"},
		{map[string]float64{EventTimeUp: -700}, "settings.sound.offsets.time_up"},
		{map[string]float64{EventTimeUp: math.NaN()}, "settings.sound.offsets.time_up"},
		{map[string]float64{EventCountdown: 1}, "settings.sound.offsets"},
		{map[string]float64{EventReaction: 1}, "settings.sound.offsets"},
		{map[string]float64{"siren": 1}, "settings.sound.offsets"},
	} {
		set := Settings{Sound: &SoundSettings{Offsets: c.off}}
		err := NormalizeSettings(&set)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != c.field {
			t.Errorf("%v: %v", c.off, err)
		}
	}
	bg := Settings{Sound: &SoundSettings{Background: &Sound{Src: "library:calm", Start: &SoundStart{At: StartSlide, Offset: 5}}}}
	err := NormalizeSettings(&bg)
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Field != "settings.sound.background.start" {
		t.Errorf("background start %v", err)
	}
}

func TestSoundStart_EncodingYAMLRoundTrip(t *testing.T) {
	s := Slide{Type: MultipleChoice, Title: "Q", Options: opts("a", "b"), Timer: 20, Sound: &SlideSound{
		Open: &Sound{Src: "builtin:drumroll", Start: &SoundStart{At: StartCountdownEnd, Offset: -3}},
	}}
	mustNorm(t, &s)
	b, err := yaml.Marshal(s.Sound)
	if err != nil {
		t.Fatal(err)
	}
	var back SlideSound
	if err := yaml.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Open == nil || back.Open.Start == nil || *back.Open.Start != *s.Sound.Open.Start {
		t.Errorf("round trip %s → %+v", b, back.Open)
	}
}

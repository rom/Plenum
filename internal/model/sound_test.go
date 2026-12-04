package model

import (
	"errors"
	"strings"
	"testing"
)

func TestSound_LogicDefaults(t *testing.T) {
	s := Slide{Type: Content, Title: "Hello", Sound: &SlideSound{
		Track: &Sound{Src: " /media/abcdefgh ", Loop: true, FadeIn: 500, Title: "  Theme\n", Transcript: "Hello\nworld"},
		Open:  &Sound{Src: "builtin:gong", Target: SoundBoth, Loop: true, Volume: 40},
	}}
	mustNorm(t, &s)
	tr, op := s.Sound.Track, s.Sound.Open
	if tr.Src != "/media/abcdefgh" || tr.Target != SoundScreen || tr.Volume != DefaultSoundVolume || !tr.Loop || tr.Title != "Theme" {
		t.Errorf("track %+v", tr)
	}
	if tr.Transcript != "Hello\nworld" {
		t.Errorf("transcript %q", tr.Transcript)
	}
	if op.Loop || op.Volume != 40 || !op.OnScreen() || !op.OnPhones() {
		t.Errorf("open %+v", op)
	}
	empty := Slide{Type: Content, Title: "x", Sound: &SlideSound{}}
	mustNorm(t, &empty)
	if empty.Sound != nil {
		t.Errorf("empty sound kept: %+v", empty.Sound)
	}
	silent := Slide{Type: Content, Title: "x", Sound: &SlideSound{Silence: true}}
	mustNorm(t, &silent)
	if silent.Sound == nil || !silent.Sound.Silence {
		t.Error("silence dropped")
	}
	for _, name := range BuiltinSounds {
		if !ValidSoundSrc(BuiltinSoundPrefix + name) {
			t.Errorf("builtin %s refused", name)
		}
	}
	if got := SoundEvents(); len(got) != 7 || got[0] != EventAnswer {
		t.Errorf("events %v", got)
	}
}

func TestSound_SecurityRejectsForeignSources(t *testing.T) {
	for _, src := range []string{
		"", "https://example.org/a.mp3", "http://evil.example/x.ogg", "//evil.example/a.mp3", "javascript:alert(1)",
		"data:audio/wav;base64,AAAA", "/media/../etc/passwd", "/media/", "/media/a b", "builtin:", "builtin:siren", "builtin:../gong",
		"BUILTIN:gong", "/api/v1/media/abcdefgh",
	} {
		s := Slide{Type: Content, Title: "x", Sound: &SlideSound{Open: &Sound{Src: src}}}
		err := NormalizeSlide(&s, 0)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != "slides[0].sound.open.src" {
			t.Errorf("%q: %v", src, err)
		}
	}
}

func TestSound_BoundaryLimits(t *testing.T) {
	cases := []struct {
		s     Sound
		field string
	}{
		{Sound{Src: "builtin:tick", Target: "everyone"}, "target"},
		{Sound{Src: "builtin:tick", Target: SoundConsole}, "target"},
		{Sound{Src: "builtin:tick", Volume: 101}, "volume"},
		{Sound{Src: "builtin:tick", Volume: -1}, "volume"},
		{Sound{Src: "builtin:tick", FadeIn: -1}, "fade_in"},
		{Sound{Src: "builtin:tick", FadeOut: MaxSoundFadeMs + 1}, "fade_in"},
	}
	for _, c := range cases {
		s := c.s
		err := NormalizeSound(&s, "x")
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != "x."+c.field {
			t.Errorf("%+v: %v", c.s, err)
		}
	}
	ok := Sound{Src: "builtin:tick", Volume: 100, FadeIn: MaxSoundFadeMs, FadeOut: MaxSoundFadeMs,
		Title: strings.Repeat("t", MaxAltRunes+50), Transcript: strings.Repeat("w", MaxTranscriptRunes+50)}
	if err := NormalizeSound(&ok, "x"); err != nil {
		t.Fatal(err)
	}
	if len([]rune(ok.Title)) > MaxAltRunes || len([]rune(ok.Transcript)) > MaxTranscriptRunes {
		t.Errorf("not truncated: %d %d", len(ok.Title), len(ok.Transcript))
	}
	tr := Slide{Type: Content, Title: "x", Sound: &SlideSound{Track: &Sound{Src: "builtin:tick", Volume: 500}}}
	if err := NormalizeSlide(&tr, 2); err == nil || !strings.Contains(err.Error(), "slides[2].sound.track.volume") {
		t.Errorf("track error %v", err)
	}
}

func TestSoundSettings_Logic(t *testing.T) {
	set := Settings{Sound: &SoundSettings{
		Background: &Sound{Src: "/media/bgtrack1", Target: SoundBoth, Loop: true},
		Events: map[string]string{EventCountdown: SoundBoth, EventReveal: SoundScreen, EventQAQuestion: SoundConsole,
			EventAnswer: SoundPhones, EventReaction: "off", EventLeaderboard: ""},
	}}
	if err := NormalizeSettings(&set); err != nil {
		t.Fatal(err)
	}
	ev := set.Sound.Events
	if len(ev) != 4 || ev[EventReaction] != "" || ev[EventLeaderboard] != "" {
		t.Errorf("events %v", ev)
	}
	ph := set.Sound.ForPhones()
	if ph.Background == nil || len(ph.Events) != 2 || ph.Events[EventCountdown] != SoundBoth || ph.Events[EventAnswer] != SoundPhones {
		t.Errorf("phones %+v", ph)
	}
	off := Settings{Sound: &SoundSettings{Events: map[string]string{EventReaction: "off"}}}
	if err := NormalizeSettings(&off); err != nil || off.Sound != nil {
		t.Errorf("all-off sound kept: %+v %v", off.Sound, err)
	}
	screenOnly := &SoundSettings{Background: &Sound{Src: "builtin:chime", Target: SoundScreen}, Events: map[string]string{EventReveal: SoundScreen}}
	if screenOnly.ForPhones() != nil {
		t.Error("screen-only sound sent to phones")
	}
	var nilSet *SoundSettings
	if nilSet.ForPhones() != nil {
		t.Error("nil settings")
	}
}

func TestSoundSettings_SecurityBadEvents(t *testing.T) {
	for _, ev := range []map[string]string{
		{"siren": SoundScreen},
		{EventQAQuestion: SoundPhones}, // Q&A sounds never go to phones
		{EventAnswer: SoundScreen},     // a participant's answer is not announced on the big screen
		{EventReaction: SoundPhones},   // nor are reactions sent to phones
		{EventCountdown: SoundConsole}, // console is only for Q&A
		{EventReveal: "<script>"},
	} {
		set := Settings{Sound: &SoundSettings{Events: ev}}
		if err := NormalizeSettings(&set); err == nil {
			t.Errorf("%v accepted", ev)
		}
	}
	bad := Settings{Sound: &SoundSettings{Background: &Sound{Src: "https://cdn.example/a.mp3"}}}
	if err := NormalizeSettings(&bad); err == nil || !strings.Contains(err.Error(), "settings.sound.background.src") {
		t.Errorf("third-party background %v", err)
	}
}

func TestSlideSound_ForPhones(t *testing.T) {
	ss := &SlideSound{Track: &Sound{Src: "builtin:drumroll", Target: SoundScreen}, Open: &Sound{Src: "builtin:pop", Target: SoundPhones}}
	ph := ss.ForPhones()
	if ph == nil || ph.Track != nil || ph.Open == nil {
		t.Errorf("phones %+v", ph)
	}
	if (&SlideSound{Track: &Sound{Src: "builtin:pop", Target: SoundScreen}}).ForPhones() != nil {
		t.Error("screen-only slide sound sent to phones")
	}
	if (&SlideSound{Silence: true}).ForPhones() == nil {
		t.Error("silence not sent to phones")
	}
	var none *SlideSound
	if none.ForPhones() != nil {
		t.Error("nil slide sound")
	}
}

func TestPresentation_SoundRefs(t *testing.T) {
	p := &Presentation{Settings: Settings{Sound: &SoundSettings{Background: &Sound{Src: "/media/bgbgbgbg"}}}, Slides: []Slide{
		{Sound: &SlideSound{Track: &Sound{Src: "/media/trtrtrtr"}, Open: &Sound{Src: "builtin:gong"}}},
		{},
	}}
	refs := p.SoundRefs()
	if len(refs) != 2 || refs[0] != "/media/bgbgbgbg" || refs[1] != "/media/trtrtrtr" {
		t.Errorf("refs %v", refs)
	}
}

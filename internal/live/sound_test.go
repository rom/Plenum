package live

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func soundDeck() *model.Presentation {
	p := &model.Presentation{ID: "pres-snd", Title: "Sound", Code: "818181", Settings: model.Settings{
		Sound: &model.SoundSettings{
			Background: &model.Sound{Src: "/media/bgtrack1", Target: model.SoundScreen, Loop: true, Transcript: "screen only words"},
			Events: map[string]string{model.EventCountdown: model.SoundBoth, model.EventQAQuestion: model.SoundConsole,
				model.EventReaction: model.SoundScreen, model.EventAnswer: model.SoundPhones},
		}},
		Slides: []model.Slide{
			{ID: "s1", Type: model.Content, Title: "One", Sound: &model.SlideSound{
				Track: &model.Sound{Src: "/media/sectrack", Target: model.SoundScreen, Title: "secret screen track"},
				Open:  &model.Sound{Src: "builtin:gong", Target: model.SoundBoth},
			}},
			{ID: "s2", Type: model.Content, Title: "Two", Sound: &model.SlideSound{Track: &model.Sound{Src: "/media/screenon", Target: model.SoundScreen}}},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

// Phones only receive the sounds meant for phones; the big screen and the
// presenter receive everything.
func TestSound_ParticipantProjectionSecurity(t *testing.T) {
	_, s, _, _ := started(t, soundDeck())
	b, _ := json.Marshal(s.ParticipantSnapshot())
	for _, leak := range []string{"sectrack", "secret screen track", "bgtrack1", "screen only words", "qa_question", `"reaction":`} {
		if strings.Contains(string(b), leak) {
			t.Errorf("%s sent to phones: %s", leak, b)
		}
	}
	f := s.ParticipantSnapshot()
	if f.Slide == nil || f.Slide.Sound == nil || f.Slide.Sound.Open == nil || f.Slide.Sound.Track != nil {
		t.Fatalf("slide sound on phones: %+v", f.Slide)
	}
	if f.Settings.Sound == nil || f.Settings.Sound.Events[model.EventCountdown] != model.SoundBoth || f.Settings.Sound.Events[model.EventAnswer] != model.SoundPhones {
		t.Fatalf("phone events %+v", f.Settings.Sound)
	}
	goTo(t, s, "s2")
	if f := s.ParticipantSnapshot(); f.Slide.Sound != nil {
		t.Errorf("screen-only slide sound on phones: %+v", f.Slide.Sound)
	}
	pf := s.Snapshot()
	if pf.Slide.Sound == nil || pf.Settings.Sound.Background == nil || pf.Settings.Sound.Events[model.EventQAQuestion] != model.SoundConsole {
		t.Errorf("presenter frame lacks sound: %+v", pf.Settings.Sound)
	}
	sf := s.ScreenSnapshot()
	if sf.Slide.Sound == nil || sf.Settings.Sound == nil {
		t.Errorf("screen frame lacks sound")
	}
}

func TestSound_MuteControlsLogic(t *testing.T) {
	_, s, _, _ := started(t, soundDeck())
	for _, a := range []string{"sound_mute", "phones_mute"} {
		if err := s.Control(Control{Action: a}); err != nil {
			t.Fatal(a, err)
		}
	}
	if st := s.Snapshot().State; !st.SoundMuted || !st.PhonesMuted {
		t.Errorf("state %+v", st)
	}
	if !s.ParticipantSnapshot().SoundMuted {
		t.Error("phones not told to mute")
	}
	_ = s.Control(Control{Action: "sound_unmute"})
	if st := s.Snapshot().State; st.SoundMuted || !st.PhonesMuted {
		t.Errorf("unmute screen %+v", st)
	}
	_ = s.Control(Control{Action: "phones_unmute"})
	if s.ParticipantSnapshot().SoundMuted {
		t.Error("phones still muted")
	}
	b, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), "sound_muted") {
		t.Errorf("empty mute flag sent: %s", b)
	}
}

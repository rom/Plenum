package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// mediaDeck has an image choice, two sliders and slides with videos.
func mediaDeck() *model.Presentation {
	img := func(id, label, alt string) model.Option {
		return model.Option{ID: id, Label: label, Image: "/media/img" + id, Alt: alt}
	}
	p := &model.Presentation{ID: "pres3", Title: "Media", Code: "777777", Settings: model.Settings{ResultsOnPhones: true},
		Slides: []model.Slide{
			{ID: "ic", Type: model.ImageChoice, Title: "IC", Options: []model.Option{img("a", "Red", "A red logo"), img("b", "", "A blue logo"), img("c", "Green", "x")}},
			{ID: "sl", Type: model.Slider, Title: "SL", MinValue: 0, MaxValue: 10, Step: 1, CorrectValue: f64(7), Tolerance: f64(1), MinLabel: "cold", MaxLabel: "hot"},
			{ID: "sx", Type: model.Slider, Title: "No target", MinValue: 0, MaxValue: 1000, Step: 1},
			{ID: "vf", Type: model.Content, Title: "Watch", Video: &model.Video{Kind: "file", Src: "/media/vid1", Captions: "/media/vtt1"}},
			{ID: "vp", Type: model.MultipleChoice, Title: "Watch and vote", Options: []model.Option{opt("y", "Yes")}, Video: &model.Video{Kind: "youtube", Src: "dQw4w9WgXcQ", OnPhones: true}},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestRespond_ImageChoiceLogic(t *testing.T) {
	_, s, _, _ := started(t, mediaDeck())
	pids := join(t, s, 3)
	respondOK(t, s, pids[0], "ic", model.Answer{Choices: []string{"b"}})
	respondOK(t, s, pids[1], "ic", model.Answer{Choices: []string{"b"}})
	respondOK(t, s, pids[2], "ic", model.Answer{Choices: []string{"a"}})
	if _, err := s.Respond(pids[0], "ic", model.Answer{Choices: []string{"a", "b"}}); !model.IsValidation(err) {
		t.Fatalf("two choices on a single-select slide: %v", err)
	}
	r := s.Snapshot().Results
	want := []OptionResult{
		{ID: "a", Label: "Red", Image: "/media/imga", Alt: "A red logo", Count: 1, Percent: 33.3},
		{ID: "b", Label: "A blue logo", Image: "/media/imgb", Alt: "A blue logo", Count: 2, Percent: 66.7},
		{ID: "c", Label: "Green", Image: "/media/imgc", Alt: "x", Count: 0, Percent: 0},
	}
	if r.Type != model.ImageChoice || !reflect.DeepEqual(r.Options, want) {
		t.Fatalf("got %+v", r.Options)
	}
	// Image choice is not a quiz: there is nothing to reveal.
	if err := s.Control(Control{Action: "reveal"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("reveal on image choice: %v", err)
	}
}

func TestRespond_SliderRevealSecurity(t *testing.T) {
	_, s, _, _ := started(t, mediaDeck())
	goTo(t, s, "sl")
	pids := join(t, s, 4)
	for i, v := range []float64{7, 8, 5, 10} {
		respondOK(t, s, pids[i], "sl", model.Answer{Number: f64(v)})
	}
	b, _ := json.Marshal(s.ParticipantSnapshot())
	for _, leak := range []string{"correct_value", `"correct"`, "tolerance", `"mae"`, `"within"`} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("%s leaked before reveal: %s", leak, b)
		}
	}
	if !strings.Contains(string(b), `"min_label":"cold"`) {
		t.Fatalf("end labels missing: %s", b)
	}
	// The presenter sees the target and the closeness figures.
	nr := s.Snapshot().Results.Number
	if nr.Correct == nil || *nr.Correct != 7 || nr.MAE == nil || nr.Within == nil {
		t.Fatalf("presenter %+v", nr)
	}
	// |0|+|1|+|2|+|3| = 6 / 4 = 1.5; within ±1: 7 and 8 → 50 %.
	if *nr.MAE != 1.5 || *nr.Within != 50 || *nr.Tolerance != 1 || nr.Mean != 7.5 || nr.Median != 7.5 {
		t.Fatalf("closeness %+v mae=%v within=%v", nr, *nr.MAE, *nr.Within)
	}
	if len(nr.Bins) != 11 || nr.Bins[7].Count != 1 || nr.Bins[10].Count != 1 || nr.Bins[0].From != 0 || nr.Bins[10].To != 10 {
		t.Fatalf("bins %+v", nr.Bins)
	}
	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	f := s.ParticipantSnapshot()
	if f.Slide.CorrectValue == nil || *f.Slide.Tolerance != 1 || f.Results == nil || f.Results.Number.MAE == nil {
		t.Fatalf("after reveal %+v", f)
	}
	if _, err := s.Respond(pids[0], "sl", model.Answer{Number: f64(1)}); !errors.Is(err, ErrLocked) {
		t.Fatalf("answer after reveal: %v", err)
	}
	goTo(t, s, "sx")
	if err := s.Control(Control{Action: "reveal"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("reveal without target: %v", err)
	}
}

func TestTallySlider_BoundaryBins(t *testing.T) {
	sl := &model.Slide{ID: "s", Type: model.Slider, Title: "s", MinValue: -50, MaxValue: 50, Step: 0.5, CorrectValue: f64(0)}
	d := newSlideData(0)
	for i, v := range []float64{-50, -45.5, 0, 49.5, 50} {
		d.responses[fmt.Sprint("p", i)] = &store.Response{ParticipantID: fmt.Sprint("p", i), Answer: model.Answer{Number: f64(v)}}
	}
	nr := tallySlider(sl, sortedResponses(d), true)
	if len(nr.Bins) != MaxBins || nr.Bins[0].From != -50 || nr.Bins[MaxBins-1].To != 50 {
		t.Fatalf("bins %+v", nr.Bins)
	}
	if nr.Bins[0].Count != 2 || nr.Bins[10].Count != 1 || nr.Bins[MaxBins-1].Count != 2 {
		t.Fatalf("counts %+v", nr.Bins)
	}
	// Default tolerance: 5 % of 100 = 5; only 0 is within.
	if *nr.Tolerance != 5 || *nr.Within != 20 {
		t.Fatalf("tolerance %v within %v", *nr.Tolerance, *nr.Within)
	}
	// Without the target, no closeness figures.
	if nr := tallySlider(sl, sortedResponses(d), false); nr.Correct != nil || nr.MAE != nil {
		t.Fatalf("hidden target %+v", nr)
	}
}

func TestTallySlider_EdgeEmptyAndInvalid(t *testing.T) {
	sl := &model.Slide{Type: model.Slider, MinValue: 0, MaxValue: 4, Step: 1, CorrectValue: f64(2)}
	nr := tallySlider(sl, nil, true)
	if nr.Count != 0 || len(nr.Bins) != 5 || nr.MAE != nil || nr.Correct == nil {
		t.Fatalf("empty %+v", nr)
	}
	if b := rangeBins(&model.Slide{MinValue: 1, MaxValue: 1, Step: 1}, nil); len(b) != 0 {
		t.Fatalf("degenerate range %+v", b)
	}
	d := newSlideData(0)
	d.responses["p"] = &store.Response{ParticipantID: "p", Answer: model.Answer{}}
	if nr := tallySlider(sl, sortedResponses(d), true); nr.Count != 0 {
		t.Fatalf("missing number counted %+v", nr)
	}
}

func TestVideo_LogicPresenterControls(t *testing.T) {
	_, s, ck, _ := started(t, mediaDeck())
	// No video on the first slide.
	if err := s.Control(Control{Action: "video_play"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("play without video: %v", err)
	}
	if s.Snapshot().Video != nil {
		t.Fatal("video view without video")
	}
	goTo(t, s, "vf")
	v := s.Snapshot().Video
	if v == nil || v.Playing || v.Position != 0 {
		t.Fatalf("initial %+v", v)
	}
	if err := s.Control(Control{Action: "video_play"}); err != nil {
		t.Fatal(err)
	}
	ck.add(2500 * time.Millisecond)
	if v := s.Snapshot().Video; !v.Playing || v.Position != 2.5 {
		t.Fatalf("playing %+v", v)
	}
	if err := s.Control(Control{Action: "video_pause"}); err != nil {
		t.Fatal(err)
	}
	ck.add(10 * time.Second)
	v = s.Snapshot().Video
	if v.Playing || v.Position != 2.5 {
		t.Fatalf("paused %+v", v)
	}
	seq := v.Seq
	if err := s.Control(Control{Action: "video_seek", Position: 30}); err != nil {
		t.Fatal(err)
	}
	if v := s.Snapshot().Video; v.Position != 30 || v.Seq != seq+1 {
		t.Fatalf("seek %+v", v)
	}
	if err := s.Control(Control{Action: "video_restart"}); err != nil {
		t.Fatal(err)
	}
	if v := s.Snapshot().Video; v.Position != 0 || v.Seq != seq+2 {
		t.Fatalf("restart %+v", v)
	}
	// Leaving the slide stops playback.
	_ = s.Control(Control{Action: "video_play"})
	goTo(t, s, "vp")
	if v := s.Snapshot().Video; v == nil || v.Playing {
		t.Fatalf("after navigation %+v", v)
	}
}

func TestVideo_UnexpectedControls(t *testing.T) {
	_, s, _, _ := started(t, mediaDeck())
	goTo(t, s, "vf")
	for _, pos := range []float64{-1, MaxVideoPosition + 1} {
		if err := s.Control(Control{Action: "video_seek", Position: pos}); !errors.Is(err, ErrBadAction) {
			t.Fatalf("seek %v: %v", pos, err)
		}
	}
	_ = s.Control(Control{Action: "stop"})
	if err := s.Control(Control{Action: "video_play"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("play when stopped: %v", err)
	}
	// A state from before the slide got its video is reset on first use.
	_ = s.Control(Control{Action: "start"})
	s.mu.Lock()
	s.state.VideoSlide = "other"
	s.mu.Unlock()
	if s.Snapshot().Video != nil {
		t.Fatal("stale video state shown")
	}
	if err := s.Control(Control{Action: "video_play"}); err != nil || !s.Snapshot().Video.Playing {
		t.Fatalf("play after stale state: %v", err)
	}
}

func TestVideo_SecurityPhonesOnlyWhenOffered(t *testing.T) {
	_, s, _, _ := started(t, mediaDeck())
	goTo(t, s, "vf")
	b, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), "/media/vid1") || strings.Contains(string(b), `"video"`) {
		t.Fatalf("video sent to phones without on_phones: %s", b)
	}
	goTo(t, s, "vp")
	f := s.ParticipantSnapshot()
	if f.Slide.Video == nil || f.Slide.Video.Src != "dQw4w9WgXcQ" {
		t.Fatalf("offered video missing: %+v", f.Slide)
	}
	// Playback state is for the big screen only.
	b, _ = json.Marshal(f)
	if strings.Contains(string(b), "video_pos") || strings.Contains(string(b), "playing") {
		t.Fatalf("playback state leaked: %s", b)
	}
}

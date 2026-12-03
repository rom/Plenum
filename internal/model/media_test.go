package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func imgOpts(n int) []Option {
	out := make([]Option, n)
	for i := range out {
		out[i] = Option{ID: "i" + string(rune('a'+i)), Image: "/media/img" + string(rune('a'+i)), Alt: "Picture " + string(rune('A'+i))}
	}
	return out
}

func imageChoice() Slide {
	return Slide{Type: ImageChoice, Title: "Which logo?", Options: imgOpts(3)}
}

func TestImageChoice_LogicDefaults(t *testing.T) {
	s := imageChoice()
	s.Chart = "donut"
	s.Correct, s.TimeLimit, s.Budget = []string{"ia"}, 20, 50
	mustNorm(t, &s)
	if s.Chart != "bars" || s.MaxChoices != 1 || s.MultiSelect {
		t.Errorf("defaults %+v", s)
	}
	if s.Correct != nil || s.TimeLimit != 0 || s.Budget != 0 {
		t.Errorf("foreign fields kept: %+v", s)
	}
	m := imageChoice()
	m.MultiSelect, m.Chart = true, "columns"
	mustNorm(t, &m)
	if m.MaxChoices != 3 || m.Chart != "columns" {
		t.Errorf("multi %+v", m)
	}
	if !ImageChoice.Interactive() || !ImageChoice.Valid() || !ImageChoice.Branchable() || !ImageChoice.SelfPaced() {
		t.Error("image choice flags")
	}
}

func TestImageChoice_NegativeMissingImageOrAlt(t *testing.T) {
	s := imageChoice()
	s.Options[1].Image = ""
	s.Options[1].Label = "label only"
	if err := NormalizeSlide(&s, 0); err == nil || !strings.Contains(err.Error(), "image") {
		t.Errorf("no image accepted: %v", err)
	}
	s = imageChoice()
	s.Options[2].Alt = " ​ "
	if err := NormalizeSlide(&s, 0); err == nil || !strings.Contains(err.Error(), "alt") {
		t.Errorf("blank alt accepted: %v", err)
	}
}

func TestImageChoice_BoundaryOptionCount(t *testing.T) {
	for n, ok := range map[int]bool{1: false, 2: true, MaxImageOptions: true, MaxImageOptions + 1: false} {
		s := Slide{Type: ImageChoice, Title: "q", Options: imgOpts(n)}
		if err := NormalizeSlide(&s, 0); (err == nil) != ok {
			t.Errorf("%d options: %v", n, err)
		}
	}
}

func TestImageChoice_SecurityImageRefs(t *testing.T) {
	for _, bad := range []string{"javascript:alert(1)", "http://example.com/a.png", "/media/../x", "data:image/png;base64,AA"} {
		s := imageChoice()
		s.Options[0].Image = bad
		if err := NormalizeSlide(&s, 0); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestImageChoice_EncodingAltCleaned(t *testing.T) {
	s := imageChoice()
	s.Options[0].Alt = "  Röd‮ logga\n" + strings.Repeat("å", MaxAltRunes)
	mustNorm(t, &s)
	if a := s.Options[0].Alt; strings.ContainsRune(a, '‮') || strings.Contains(a, "\n") || len([]rune(a)) != MaxAltRunes {
		t.Errorf("alt %q", a)
	}
}

func TestImageChoice_LogicAnswers(t *testing.T) {
	s := imageChoice()
	mustNorm(t, &s)
	if a, err := NormalizeAnswer(&s, Answer{Choices: []string{"ib"}, Text: "x"}); err != nil || len(a.Choices) != 1 || a.Text != "" {
		t.Errorf("single %v %+v", err, a)
	}
	for _, bad := range []Answer{{}, {Choices: []string{"ia", "ib"}}, {Choices: []string{"zz"}}, {Number: fp(1)}} {
		if _, err := NormalizeAnswer(&s, bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	s.MultiSelect, s.MaxChoices = true, 2
	mustNorm(t, &s)
	if _, err := NormalizeAnswer(&s, Answer{Choices: []string{"ia", "ib"}}); err != nil {
		t.Error(err)
	}
	if _, err := NormalizeAnswer(&s, Answer{Choices: []string{"ia", "ia"}}); err == nil {
		t.Error("duplicate accepted")
	}
}

func TestSlider_LogicDefaultsAndTolerance(t *testing.T) {
	s := Slide{Type: Slider, Title: "How warm?", MinLabel: " cold ", MaxLabel: "hot"}
	mustNorm(t, &s)
	if s.MinValue != 0 || s.MaxValue != 100 || s.Step != 1 || s.MinLabel != "cold" || s.CorrectValue != nil {
		t.Errorf("defaults %+v", s)
	}
	if got := s.SliderTolerance(); got != 5 {
		t.Errorf("default tolerance %v", got)
	}
	if s.HasTarget() {
		t.Error("target without value")
	}
	s.CorrectValue, s.Tolerance = fp(42), fp(2.5)
	mustNorm(t, &s)
	if !s.HasTarget() || s.SliderTolerance() != 2.5 {
		t.Errorf("target %+v", s)
	}
	// Changing type drops the tolerance.
	s.Type = Number
	mustNorm(t, &s)
	if s.Tolerance != nil || !s.HasTarget() {
		t.Errorf("number kept tolerance %+v", s)
	}
}

func TestSlider_BoundaryTolerance(t *testing.T) {
	for tol, ok := range map[float64]bool{-0.1: false, 0: true, 10: true, 10.01: false} {
		s := Slide{Type: Slider, Title: "q", MinValue: 0, MaxValue: 10, Tolerance: fp(tol)}
		if err := NormalizeSlide(&s, 0); (err == nil) != ok {
			t.Errorf("tolerance %v: %v", tol, err)
		}
	}
	s := Slide{Type: Slider, Title: "q", MinValue: 0, MaxValue: 10, CorrectValue: fp(11)}
	if err := NormalizeSlide(&s, 0); err == nil {
		t.Error("target outside range accepted")
	}
}

func TestSlider_UnexpectedAnswers(t *testing.T) {
	s := Slide{Type: Slider, Title: "q", MinValue: -10, MaxValue: 10, Step: 0.5}
	mustNorm(t, &s)
	if a, err := NormalizeAnswer(&s, Answer{Number: fp(2.5), Choices: []string{"x"}}); err != nil || *a.Number != 2.5 || a.Choices != nil {
		t.Errorf("%v %+v", err, a)
	}
	for _, bad := range []Answer{{}, {Number: fp(10.5)}, {Number: fp(0.3)}, {Choices: []string{"a"}}} {
		if _, err := NormalizeAnswer(&s, bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	if !Slider.Interactive() || !Slider.Branchable() {
		t.Error("slider flags")
	}
	r := BranchRule{Min: fp(0), Max: fp(5)}
	if !r.Matches(&s, &Answer{Number: fp(3)}) || r.Matches(&s, &Answer{Number: fp(6)}) {
		t.Error("slider branching")
	}
	ic := imageChoice()
	mustNorm(t, &ic)
	if !(&BranchRule{Option: "ia"}).Matches(&ic, &Answer{Choices: []string{"ia"}}) {
		t.Error("image choice branching")
	}
}

func TestVideo_LogicNormalize(t *testing.T) {
	cases := []struct {
		in Video
		ok bool
	}{
		{Video{Kind: "file", Src: "/media/abc", Captions: "/media/vtt1", CaptionsLang: "sv"}, true},
		{Video{Kind: " YouTube ", Src: "dQw4w9WgXcQ", Captions: "/media/x"}, true},
		{Video{Kind: "vimeo", Src: "76979871"}, true},
		{Video{Kind: "peertube", Host: "Video.Example.org", Src: "9c9de5e8-0a1e-484a-b099-e80766180a6d"}, true},
		{Video{Kind: "file", Src: "https://example.com/a.mp4"}, false},
		{Video{Kind: "file", Src: "/media/abc", Captions: "https://x.org/a.vtt"}, false},
		{Video{Kind: "file", Src: "/media/abc", Captions: "/media/v", CaptionsLang: "english!"}, false},
		{Video{Kind: "youtube", Src: "short"}, false},
		{Video{Kind: "vimeo", Src: "abc"}, false},
		{Video{Kind: "peertube", Host: "localhost", Src: "9c9de5e8-0a1e"}, false},
		{Video{Kind: "peertube", Host: "10.0.0.1", Src: "9c9de5e8-0a1e"}, false},
		{Video{Kind: "peertube", Host: "video.example.org", Src: "../../x"}, false},
		{Video{Kind: "flash", Src: "x"}, false},
	}
	for _, c := range cases {
		v := c.in
		err := NormalizeVideo(&v, "video")
		if (err == nil) != c.ok {
			t.Errorf("%+v: %v", c.in, err)
		}
		if err == nil && v.Kind != VideoFile && v.Captions != "" {
			t.Errorf("captions kept on embed %+v", v)
		}
	}
	v := Video{Kind: "file", Src: "/media/abc", CaptionsLang: "sv"}
	if NormalizeVideo(&v, "v") != nil || v.CaptionsLang != "" {
		t.Errorf("language without captions kept %+v", v)
	}
}

func TestVideo_LogicSlideAndOrigin(t *testing.T) {
	s := Slide{Type: Content, Title: "Watch", Video: &Video{Kind: "youtube", Src: "dQw4w9WgXcQ", Title: " Intro​ "}}
	mustNorm(t, &s)
	if s.Video.Title != "Intro" || s.Video.EmbedOrigin() != "https://www.youtube-nocookie.com" {
		t.Errorf("%+v", s.Video)
	}
	bad := Slide{Type: MultipleChoice, Title: "q", Options: opts("a"), Video: &Video{Kind: "file", Src: "x"}}
	if err := NormalizeSlide(&bad, 3); err == nil || !strings.Contains(err.Error(), "slides[3].video.src") {
		t.Errorf("bad video: %v", err)
	}
	for kind, want := range map[string]string{VideoVimeo: "https://player.vimeo.com", VideoFile: ""} {
		if got := (&Video{Kind: kind}).EmbedOrigin(); got != want {
			t.Errorf("%s origin %q", kind, got)
		}
	}
	if got := (&Video{Kind: VideoPeerTube, Host: "tube.example"}).EmbedOrigin(); got != "https://tube.example" {
		t.Error(got)
	}
}

func TestParseVideoURL_Logic(t *testing.T) {
	cases := map[string]Video{
		"/media/abc123": {Kind: VideoFile, Src: "/media/abc123"},
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=1":                            {Kind: VideoYouTube, Src: "dQw4w9WgXcQ"},
		"https://youtu.be/dQw4w9WgXcQ":                                               {Kind: VideoYouTube, Src: "dQw4w9WgXcQ"},
		"https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ":                         {Kind: VideoYouTube, Src: "dQw4w9WgXcQ"},
		"https://youtube.com/shorts/dQw4w9WgXcQ":                                     {Kind: VideoYouTube, Src: "dQw4w9WgXcQ"},
		"https://vimeo.com/76979871":                                                 {Kind: VideoVimeo, Src: "76979871"},
		"https://player.vimeo.com/video/76979871?h=x":                                {Kind: VideoVimeo, Src: "76979871"},
		"https://vimeo.com/channels/staff/76979871":                                  {Kind: VideoVimeo, Src: "76979871"},
		"https://Tube.Example.org/w/kkGMgK9ZtnKfYAgnEtQxbv":                          {Kind: VideoPeerTube, Host: "tube.example.org", Src: "kkGMgK9ZtnKfYAgnEtQxbv"},
		"https://tube.example.org/videos/watch/9c9de5e8-0a1e-484a-b099-e80766180a6d": {Kind: VideoPeerTube, Host: "tube.example.org", Src: "9c9de5e8-0a1e-484a-b099-e80766180a6d"},
		"  https://tube.example.org/videos/embed/9c9de5e8-0a1e  ":                    {Kind: VideoPeerTube, Host: "tube.example.org", Src: "9c9de5e8-0a1e"},
	}
	for in, want := range cases {
		got, err := ParseVideoURL(in)
		if err != nil || *got != want {
			t.Errorf("%q: %+v %v", in, got, err)
		}
	}
}

func TestParseVideoURL_Malformed(t *testing.T) {
	for _, in := range []string{"", "not a url", "javascript:alert(1)", "ftp://youtube.com/watch?v=dQw4w9WgXcQ",
		"https://user:pw@youtube.com/watch?v=dQw4w9WgXcQ", "https://youtube.com/watch", "https://example.org/some/page",
		"https://tube.example.org:8443/w/kkGMgK9ZtnKfYAgnEtQxbv", "https://127.0.0.1/w/kkGMgK9ZtnKfYAgnEtQxbv",
		"https://" + strings.Repeat("a", MaxURLLength) + ".org/w/x", "https://vimeo.com/about"} {
		if v, err := ParseVideoURL(in); err == nil {
			t.Errorf("%q parsed as %+v", in, v)
		}
	}
}

func TestVideo_DeterminismJSONRoundTrip(t *testing.T) {
	s := Slide{Type: Slider, Title: "q", CorrectValue: fp(3), Tolerance: fp(1), Video: &Video{Kind: "file", Src: "/media/a", OnPhones: true}}
	mustNorm(t, &s)
	b, _ := json.Marshal(s)
	var back Slide
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	mustNorm(t, &back)
	b2, _ := json.Marshal(back)
	if string(b) != string(b2) {
		t.Errorf("%s\n%s", b, b2)
	}
}

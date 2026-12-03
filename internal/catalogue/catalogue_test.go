package catalogue

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func quiz(id string) model.Slide {
	return model.Slide{ID: id, Type: model.Quiz, Title: "Capital of Norway?", Points: 1000, TimeLimit: 20,
		Options: []model.Option{{ID: "a", Label: "Oslo"}, {ID: "b", Label: "Bergen"}, {ID: "c", Label: "Tromsø"}}, Correct: []string{"a"}}
}

// class builds one presentation use: n participants answer the item
// slide; participant i scores i on another quiz slide, and picks pick(i).
func class(n int, pick func(i int) string) Use {
	sl := quiz("item")
	other := model.Slide{ID: "other", Type: model.Quiz}
	u := Use{Slide: &sl, Slides: []model.Slide{sl, other}}
	for i := 0; i < n; i++ {
		pid := fmt.Sprintf("p%03d", i)
		c := pick(i)
		score := 0
		if c == "a" {
			score = 500
		}
		u.Responses = append(u.Responses,
			store.Response{SlideID: "item", ParticipantID: pid, Answer: model.Answer{Choices: []string{c}, Elapsed: int64(1000 + i)}, Score: score},
			store.Response{SlideID: "other", ParticipantID: pid, Score: i * 100})
	}
	return u
}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func TestStats_LogicCorrectTimeOptions(t *testing.T) {
	ref := quiz("ref")
	// Strong participants (high i) answer right: good discrimination.
	u := class(40, func(i int) string {
		if i >= 20 {
			return "a"
		}
		return []string{"b", "c"}[i%2]
	})
	st := Compute(&ref, []Use{u, {}}, 5)
	if st.Uses != 1 || st.Responses != 40 || st.CorrectShare == nil || *st.CorrectShare != 50 {
		t.Fatalf("%+v", st)
	}
	if st.AvgTimeMS == nil || *st.AvgTimeMS != 1019 {
		t.Fatalf("time %v", st.AvgTimeMS)
	}
	if len(st.Options) != 3 || st.Options[0].Count != 20 || !st.Options[0].Correct || st.Options[0].Share != 50 || st.Options[1].Count != 10 {
		t.Fatalf("%+v", st.Options)
	}
	if st.Discrimination == nil || *st.Discrimination != 1 || *st.UpperShare != 100 || *st.LowerShare != 0 {
		t.Fatalf("disc %v", st.Discrimination)
	}
	if len(st.Flags) != 0 {
		t.Fatalf("flags %v", st.Flags)
	}
}

func TestStats_LogicFlags(t *testing.T) {
	ref := quiz("ref")
	easy := Compute(&ref, []Use{class(40, func(int) string { return "a" })}, 5)
	if !has(easy.Flags, FlagTooEasy) || !has(easy.Flags, FlagLowDisc) {
		t.Fatalf("easy %v", easy.Flags)
	}
	hard := Compute(&ref, []Use{class(40, func(i int) string {
		if i%10 == 0 {
			return "a"
		}
		return "b"
	})}, 5)
	if !has(hard.Flags, FlagTooHard) {
		t.Fatalf("hard %v", hard.Flags)
	}
	// The best scorers prefer distractor "c": possibly ambiguous.
	amb := Compute(&ref, []Use{class(40, func(i int) string {
		switch {
		case i >= 30:
			return "c"
		case i >= 10:
			return "a"
		}
		return "b"
	})}, 5)
	if !has(amb.Flags, FlagAmbiguous) {
		t.Fatalf("ambiguous %v %+v", amb.Flags, amb.Options)
	}
	small := Compute(&ref, []Use{class(12, func(int) string { return "a" })}, 5)
	if !has(small.Flags, FlagSmallSample) || small.Discrimination != nil {
		t.Fatalf("small %v", small.Flags)
	}
}

func TestStats_PrivacySuppressesSmallGroups(t *testing.T) {
	ref := quiz("ref")
	st := Compute(&ref, []Use{class(3, func(int) string { return "b" })}, 5)
	if !st.Suppressed || st.CorrectShare != nil || st.AvgTimeMS != nil || len(st.Options) != 0 || st.Responses != 3 {
		t.Fatalf("%+v", st)
	}
	// Nothing at all.
	empty := Compute(nil, nil, 5)
	if empty.Responses != 0 || empty.Suppressed || !has(empty.Flags, FlagSmallSample) {
		t.Fatalf("%+v", empty)
	}
}

func TestStats_LogicPollsAndOtherTypes(t *testing.T) {
	poll := model.Slide{ID: "p", Type: model.MultipleChoice, Options: []model.Option{{ID: "x", Label: "X"}, {ID: "y", Label: "Y"}}}
	var resp []store.Response
	for i := 0; i < 6; i++ {
		resp = append(resp, store.Response{SlideID: "p", ParticipantID: fmt.Sprint(i), Answer: model.Answer{Choices: []string{"y"}}})
	}
	st := Compute(&poll, []Use{{Slide: &poll, Slides: []model.Slide{poll}, Responses: resp}}, 5)
	if st.CorrectShare != nil || st.Options[1].Count != 6 || st.Options[1].Correct {
		t.Fatalf("%+v", st)
	}
	// Options added in another version still count.
	v2 := poll
	v2.Options = append([]model.Option{}, poll.Options...)
	v2.Options = append(v2.Options, model.Option{ID: "z", Label: "Z"})
	resp2 := []store.Response{{SlideID: "p", ParticipantID: "q", Answer: model.Answer{Choices: []string{"z"}}}}
	st = Compute(&poll, []Use{{Slide: &poll, Responses: resp}, {Slide: &v2, Responses: resp2}}, 1)
	if len(st.Options) != 3 || st.Options[2].Count != 1 {
		t.Fatalf("%+v", st.Options)
	}
	tf := model.Slide{ID: "t", Type: model.Quiz, QuizKind: model.QuizTypeAnswer, Accepted: []string{"Oslo"}}
	st = Compute(&tf, []Use{{Slide: &tf, Responses: []store.Response{{SlideID: "t", Answer: model.Answer{Text: "oslo"}}}}}, 1)
	if st.CorrectShare == nil || *st.CorrectShare != 100 || len(st.Options) != 0 {
		t.Fatalf("%+v", st)
	}
}

func cand(item string, i int) Candidate {
	return Candidate{ItemID: item, Version: 2, Index: i, Slide: model.Slide{ID: "orig", Type: model.Quiz, Title: item, Hidden: true,
		Branching: &model.Branching{}}}
}

func TestDraw_LogicSampleAndApply(t *testing.T) {
	var cs []Candidate
	for i := 0; i < 5; i++ {
		cs = append(cs, cand(fmt.Sprintf("item%d", i), 0))
	}
	first := func(n int) int { return 0 }
	got := Sample(cs, 3, first)
	if len(got) != 3 {
		t.Fatal(len(got))
	}
	if all := Sample(cs, 10, first); len(all) != 5 {
		t.Fatal("sample larger than pool")
	}
	p := &model.Presentation{Slides: []model.Slide{{ID: "intro", Type: model.Content}, {ID: "lb", Type: model.Leaderboard}}}
	if err := ApplyDraw(p, got); err != nil {
		t.Fatal(err)
	}
	order := func() string {
		var b []string
		for _, s := range p.Slides {
			x := s.ID
			if s.Hidden {
				x += "(h)"
			}
			b = append(b, x)
		}
		return strings.Join(b, " ")
	}
	want := "intro " + model.DrawnSlideID(got[0].ItemID, 0) + " " + model.DrawnSlideID(got[1].ItemID, 0) + " " + model.DrawnSlideID(got[2].ItemID, 0) + " lb"
	if order() != want {
		t.Fatalf("%s\nwant %s", order(), want)
	}
	s := p.Slides[1]
	if s.Source == nil || !s.Source.Draw || s.Source.Version != 2 || s.Hidden || s.Branching != nil {
		t.Fatalf("%+v", s)
	}
	// A second draw keeps the block in place and hides what was not drawn
	// again.
	again := []Candidate{got[2], cs[4]}
	if got[2].ItemID == "item4" {
		again = []Candidate{got[2], cs[3]}
	}
	if err := ApplyDraw(p, again); err != nil {
		t.Fatal(err)
	}
	if len(p.Slides) != 6 || p.Slides[1].ID != model.DrawnSlideID(again[0].ItemID, 0) || p.Slides[2].ID != model.DrawnSlideID(again[1].ItemID, 0) ||
		!p.Slides[3].Hidden || !p.Slides[4].Hidden || p.Slides[5].ID != "lb" {
		t.Fatalf("%s", order())
	}
	// Too many slides.
	big := &model.Presentation{}
	for i := 0; i < model.MaxSlides; i++ {
		big.Slides = append(big.Slides, model.Slide{ID: fmt.Sprint(i), Type: model.Content})
	}
	if err := ApplyDraw(big, got); !model.IsValidation(err) {
		t.Fatal(err)
	}
	// An empty deck gets the block at the start.
	empty := &model.Presentation{}
	if err := ApplyDraw(empty, got[:1]); err != nil || len(empty.Slides) != 1 {
		t.Fatal(err)
	}
	kept := PrepareSlide(model.Slide{ID: "x"}, "it", 1, 0, "")
	if kept.ID == "x" || kept.ID == "" || kept.Source.Item != "it" {
		t.Fatalf("%+v", kept)
	}
}

func TestFormat_LogicRoundTrip(t *testing.T) {
	f := &File{Items: []Item{{Kind: model.KindQuestion, Title: "Capital", Tags: []string{"geo"}, Difficulty: 2,
		Slides: []model.Slide{{Type: model.Quiz, Title: "Capital of Norway?", Explanation: "Oslo since 1814",
			Options: []model.Option{{ID: "a", Label: "Oslo"}}, Correct: []string{"a"}}}}}}
	for _, asJSON := range []bool{true, false} {
		b, err := Marshal(f, asJSON)
		if err != nil {
			t.Fatal(err)
		}
		back, err := Parse(b)
		if err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
		if len(back.Items) != 1 || back.Items[0].Difficulty != 2 || back.Items[0].Slides[0].Explanation != "Oslo since 1814" {
			t.Fatalf("%+v", back)
		}
	}
	// A presentation document becomes one item per slide.
	deck := []byte("title: Deck\nsettings:\n  language: sv\nslides:\n  - type: content\n    title: Hej\n  - type: word_cloud\n    title: Ord\n")
	back, err := Parse(deck)
	if err != nil || len(back.Items) != 2 || back.Items[0].Kind != "slide" || back.Items[1].Kind != "question" || back.Items[1].Language != "sv" {
		t.Fatalf("%+v %v", back, err)
	}
	untitled, err := Parse([]byte(`{"title":"Deck","slides":[{"type":"content"}]}`))
	if err != nil || untitled.Items[0].Title != "Deck" {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "{", `{"title":"x","slides":[]}`, "format: plenum-catalogue\nitems: 3\n", `{"format":"plenum-catalogue","bogus":1}`,
		"title: x\nnonsense: " + strings.Repeat("y", 300) + "\n"} {
		if _, err := Parse([]byte(bad)); !errors.Is(err, ErrFormat) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

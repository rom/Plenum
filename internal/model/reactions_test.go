package model

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestReactionKey(t *testing.T) {
	for in, want := range map[string]string{
		"like": "1f44d", "LOVE": "2764-fe0f", " laugh ": "1f602", "wow": "1f62e", "clap": "1f44f",
		"1f389": "1f389", "emoji:1f389": "1f389", "1F389": "1f389",
		"": "", "bomb": "", "1f": "", "emoji:zz": "", "icon:rocket": "", "0041": "",
		strings.Repeat("1", 100): "",
	} {
		if got := ReactionKey(in); got != want {
			t.Errorf("ReactionKey(%q) = %q, want %q", in, got, want)
		}
	}
	for _, k := range DefaultReactions {
		if ReactionKey(k) != k {
			t.Fatalf("standard reaction %q is not in the library", k)
		}
	}
}

func TestReactionSet_Settings(t *testing.T) {
	s := Settings{ReactionSet: []string{"clap", "emoji:1f389", "1F525"}}
	if err := NormalizeSettings(&s); err != nil || !slices.Equal(s.ReactionSet, []string{"1f44f", "1f389", "1f525"}) {
		t.Fatal(err, s.ReactionSet)
	}
	s = Settings{ReactionSet: []string{}}
	if err := NormalizeSettings(&s); err != nil || s.ReactionSet != nil {
		t.Fatal(err, s.ReactionSet)
	}
	for name, set := range map[string][]string{
		"too many":  {"1f600", "1f603", "1f604", "1f601", "1f606", "1f605", "1f923", "1f602", "1f642"},
		"repeated":  {"1f44f", "clap"},
		"unknown":   {"1f44f", "<script>"},
		"not emoji": {"icon:rocket"},
	} {
		s := Settings{ReactionSet: set}
		err := NormalizeSettings(&s)
		if !IsValidation(err) || !strings.Contains(err.Error(), "settings.reaction_set") {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
	max := Settings{ReactionSet: []string{"1f600", "1f603", "1f604", "1f601", "1f606", "1f605", "1f923", "1f602"}}
	if err := NormalizeSettings(&max); err != nil || len(max.ReactionSet) != MaxReactions {
		t.Fatal(err)
	}
}

func TestReactionSet_Slide(t *testing.T) {
	s := Slide{Type: Content, ReactionMode: "inherit", ReactionSet: []string{"1f389"}}
	if err := NormalizeSlide(&s, 0); err != nil || s.ReactionMode != "" || s.ReactionSet != nil {
		t.Fatal(err, s.ReactionMode, s.ReactionSet)
	}
	s = Slide{Type: Content, ReactionMode: ReactionsOff, ReactionSet: []string{"1f389"}}
	if err := NormalizeSlide(&s, 0); err != nil || s.ReactionMode != ReactionsOff || s.ReactionSet != nil {
		t.Fatal(err)
	}
	s = Slide{Type: Content, ReactionMode: ReactionsCustom, ReactionSet: []string{"wow", "1f389"}}
	if err := NormalizeSlide(&s, 0); err != nil || !slices.Equal(s.ReactionSet, []string{"1f62e", "1f389"}) {
		t.Fatal(err, s.ReactionSet)
	}
	for _, bad := range []Slide{
		{Type: Content, ReactionMode: ReactionsCustom},
		{Type: Content, ReactionMode: ReactionsCustom, ReactionSet: []string{"nope"}},
		{Type: Content, ReactionMode: "loud"},
	} {
		err := NormalizeSlide(&bad, 2)
		if !IsValidation(err) || !strings.Contains(err.Error(), "slides[2].reaction_") {
			t.Errorf("%+v accepted: %v", bad.ReactionMode, err)
		}
	}
}

func TestReactionSetFor(t *testing.T) {
	set := Settings{}
	if set.ReactionSetFor(nil) != nil {
		t.Fatal("reactions off")
	}
	set.Reactions = true
	if !slices.Equal(set.ReactionSetFor(nil), DefaultReactions) {
		t.Fatal(set.ReactionSetFor(nil))
	}
	inherit := &Slide{}
	set.ReactionSet = []string{"1f389"}
	if !slices.Equal(set.ReactionSetFor(inherit), []string{"1f389"}) {
		t.Fatal("inherit")
	}
	if got := set.ReactionSetFor(&Slide{ReactionMode: ReactionsCustom, ReactionSet: []string{"1f525"}}); !slices.Equal(got, []string{"1f525"}) {
		t.Fatal(got)
	}
	if got := set.ReactionSetFor(&Slide{ReactionMode: ReactionsCustom}); !slices.Equal(got, []string{"1f389"}) {
		t.Fatal("an empty custom set falls back", got)
	}
	if set.ReactionSetFor(&Slide{ReactionMode: ReactionsOff}) != nil {
		t.Fatal("off")
	}
}

func TestReactionSet_RoundTrip(t *testing.T) {
	p := Presentation{Title: "R", Settings: Settings{Reactions: true, ReactionSet: []string{"1f389", "1f44f"}},
		Slides: []Slide{{Type: Content, Title: "A", ReactionMode: ReactionsCustom, ReactionSet: []string{"1f525"}}, {Type: Content, Title: "B", ReactionMode: ReactionsOff}, {Type: Content, Title: "C"}}}
	if err := Normalize(&p); err != nil {
		t.Fatal(err)
	}
	check := func(q Presentation) {
		t.Helper()
		if err := Normalize(&q); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(q.Settings.ReactionSet, p.Settings.ReactionSet) || !slices.Equal(q.Slides[0].ReactionSet, []string{"1f525"}) ||
			q.Slides[1].ReactionMode != ReactionsOff || q.Slides[2].ReactionMode != "" {
			t.Fatalf("%+v", q.Settings.ReactionSet)
		}
	}
	y, _ := yaml.Marshal(p)
	if !strings.Contains(string(y), "reaction_set:") || !strings.Contains(string(y), "reaction_mode: custom") {
		t.Fatal(string(y))
	}
	var fromYAML Presentation
	if err := yaml.Unmarshal(y, &fromYAML); err != nil {
		t.Fatal(err)
	}
	check(fromYAML)
	j, _ := json.Marshal(p)
	var fromJSON Presentation
	if err := json.Unmarshal(j, &fromJSON); err != nil {
		t.Fatal(err)
	}
	check(fromJSON)
	// A deck without the fields (stored before) loads unchanged.
	var old Presentation
	if err := yaml.Unmarshal([]byte("title: Old\nsettings:\n  reactions: true\nslides:\n  - type: content\n    title: A\n"), &old); err != nil {
		t.Fatal(err)
	}
	if err := Normalize(&old); err != nil || old.Settings.ReactionSet != nil || !slices.Equal(old.Settings.ReactionSetFor(&old.Slides[0]), DefaultReactions) {
		t.Fatal(err)
	}
}

func TestAvatarID(t *testing.T) {
	for in, want := range map[string]string{
		"person-hijab": "person-hijab", "avatar:person-hijab": "person-hijab", " avatar:person-hijab ": "person-hijab",
		"": "", "nope": "", "icon:rocket": "", "avatar:": "", "avatar:person-hijab?size=l": "", strings.Repeat("a", 80): "",
	} {
		if got := AvatarID(in); got != want {
			t.Errorf("AvatarID(%q) = %q, want %q", in, got, want)
		}
	}
	y, _ := yaml.Marshal(Settings{Avatars: true})
	if !strings.Contains(string(y), "avatars: true") {
		t.Fatal(string(y))
	}
}

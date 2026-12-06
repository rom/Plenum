package server

import (
	"slices"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func TestReactions_SlideSets(t *testing.T) {
	e := newEnv(t)
	d := quizDeck()
	d.Settings.ReactionSet = []string{"1f389", "clap"}
	d.Slides[1].ReactionMode, d.Slides[1].ReactionSet = model.ReactionsCustom, []string{"1f525"}
	d.Slides[2].ReactionMode = model.ReactionsOff
	p := e.admin.createPres(d)
	if !slices.Equal(p.Settings.ReactionSet, []string{"1f389", "1f44f"}) || p.Slides[1].ReactionMode != "custom" {
		t.Fatalf("%+v %+v", p.Settings.ReactionSet, p.Slides[1])
	}
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	react := func(kind string) int {
		return a.do("POST", "/api/v1/live/"+p.Code+"/react", map[string]string{"kind": kind}).code
	}
	var st live.ParticipantFrame
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if !slices.Equal(st.ReactionSet, []string{"1f389", "1f44f"}) {
		t.Fatal(st.ReactionSet)
	}
	if c := react("1f389"); c != 204 {
		t.Fatal(c)
	}
	if c := react("clap"); c != 204 {
		t.Fatal("a key of the first version", c)
	}
	if c := react("like"); c != 400 {
		t.Fatal("outside the set", c)
	}
	e.admin.control(p.ID, live.Control{Action: "next"})
	if c := react("1f389"); c != 400 {
		t.Fatal(c)
	}
	if c := react("1f525"); c != 204 {
		t.Fatal(c)
	}
	e.admin.control(p.ID, live.Control{Action: "next"})
	if c := react("1f525"); c != 409 {
		t.Fatal("reactions off on this slide", c)
	}
	// Invalid sets are refused when saving.
	for _, bad := range [][]string{{"nope"}, {"1f389", "1f389"}, {"1f600", "1f603", "1f604", "1f601", "1f606", "1f605", "1f923", "1f602", "1f642"}} {
		d := quizDeck()
		d.Settings.ReactionSet = bad
		if r := e.admin.do("POST", "/api/v1/presentations", d); r.code != 400 && r.code != 422 {
			t.Fatalf("%v: %d %s", bad, r.code, r.body)
		}
	}
}

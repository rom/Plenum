package live

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rom/plenum/internal/art"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func TestDefaultAvatar(t *testing.T) {
	a, b := DefaultAvatar("p1"), DefaultAvatar("p2")
	if a == "" || art.Lookup(art.KindAvatar, a) == nil || DefaultAvatar("p1") != a {
		t.Fatal(a)
	}
	seen := map[string]bool{a: true, b: true}
	for i := range 50 {
		seen[DefaultAvatar(FunName(string(rune('a'+i))))] = true
	}
	if len(seen) < 10 {
		t.Fatalf("defaults are not spread: %d", len(seen))
	}
	if s := fnvShare("x"); s < 0 || s >= 1 {
		t.Fatal(s)
	}
}

func TestSetAvatar(t *testing.T) {
	p := deck()
	_, s, _, st := started(t, p)
	pid := join(t, s, 1)[0]
	if _, err := s.SetAvatar(pid, "person-hijab"); !errors.Is(err, ErrClosed) {
		t.Fatalf("avatars off: %v", err)
	}
	s.mu.Lock()
	s.pres.Settings.Avatars = true
	s.mu.Unlock()
	id := art.Avatars()[0].ID
	if got, err := s.SetAvatar(pid, "avatar:"+id); err != nil || got != id {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"nope", "icon:rocket", "avatar:", "../x"} {
		if _, err := s.SetAvatar(pid, bad); !errors.Is(err, ErrBadAction) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	if _, err := s.SetAvatar("ghost", id); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
	// Stored with the participant, and the nickname keeps it.
	if _, err := s.SetNickname(pid, "Ada"); err != nil {
		t.Fatal(err)
	}
	s.m.w.Flush()
	var last store.Participant
	st.mu.Lock()
	for _, op := range st.ops {
		if pp, ok := op.(store.PutParticipant); ok {
			last = pp.P
		}
	}
	st.mu.Unlock()
	if last.Avatar != id || last.Nickname != "Ada" {
		t.Fatalf("%+v", last)
	}
	mine, _ := s.Mine(pid)
	if mine.Avatar != id || !mine.AvatarPicked {
		t.Fatalf("%+v", mine)
	}
	// Empty goes back to the default.
	if got, err := s.SetAvatar(pid, ""); err != nil || got != DefaultAvatar(pid) {
		t.Fatal(got, err)
	}
	mine, _ = s.Mine(pid)
	if mine.Avatar != DefaultAvatar(pid) || mine.AvatarPicked {
		t.Fatalf("%+v", mine)
	}
}

func TestAvatars_OnLeaderboardAndRestore(t *testing.T) {
	p := deck()
	p.Settings.Avatars = true
	m, s, _, st := started(t, p)
	pids := join(t, s, 2)
	id := art.Avatars()[1].ID
	s.SetAvatar(pids[0], id)
	goTo(t, s, "qz")
	for _, pid := range pids {
		if _, err := s.Respond(pid, "qz", model.Answer{Choices: []string{"a"}}); err != nil {
			t.Fatal(err)
		}
	}
	goTo(t, s, "lb")
	s.mu.Lock()
	lb := s.results(s.current(), true).Leaderboard
	s.mu.Unlock()
	if len(lb) != 2 {
		t.Fatal(lb)
	}
	got := map[string]bool{}
	for _, e := range lb {
		got[e.Avatar] = true
	}
	if !got[id] || !got[DefaultAvatar(pids[1])] {
		t.Fatalf("%+v", lb)
	}
	// Without the setting no avatars are sent.
	s.mu.Lock()
	s.pres.Settings.Avatars = false
	if lb := s.results(s.current(), true).Leaderboard; lb[0].Avatar != "" {
		t.Fatal(lb)
	}
	s.pres.Settings.Avatars = true
	s.mu.Unlock()
	// Restored from the database.
	st.mu.Lock()
	st.results = &store.Results{Participants: []store.Participant{{ID: pids[0], Avatar: id}, {ID: pids[1], Avatar: "not-an-avatar"}}}
	st.mu.Unlock()
	m.Unload(s.ID())
	s2, err := m.Get(context.Background(), s.ID())
	if err != nil {
		t.Fatal(err)
	}
	s2.mu.Lock()
	defer s2.mu.Unlock()
	if s2.participants[pids[0]].avatar != id || s2.participants[pids[1]].avatar != "" {
		t.Fatal("restore")
	}
}

func TestSummary_RichDetails(t *testing.T) {
	x := newSbx(t, SandboxConfig{})
	p := deck()
	p.Settings.Avatars = true
	p.Slides[0].Timer = 30
	p.Slides[2].Hidden = true
	r := x.start(t, p, SimOptions{Participants: 30, Skill: 0.6, Seed: 5})
	x.run(13 * time.Second)
	s := r.Session()
	x.run(20 * time.Second)
	goTo(t, s, "wc")
	x.run(25 * time.Second)
	goTo(t, s, "qz")
	x.run(15 * time.Second)
	sum := r.Summary(x.ck.now())
	by := map[string]SlideSummary{}
	for _, sl := range sum.Slides {
		by[sl.ID] = sl
	}
	if by["mc"].Planned != 30 || by["qz"].Planned != 10 || !by["ot"].Hidden || by["wc"].Planned != 0 {
		t.Fatalf("%+v", sum.Slides)
	}
	mc := by["mc"].Mini
	if len(mc) == 0 || len(mc) > MaxMiniResult || mc[0].Count < mc[len(mc)-1].Count || mc[0].Label == "" {
		t.Fatalf("mini %+v", mc)
	}
	if len(by["wc"].Mini) == 0 {
		t.Fatal("word mini")
	}
	if len(by["ct"].Mini) != 0 || len(by["rk"].Mini) != 0 {
		t.Fatal("slides without answers have no mini result")
	}
	if len(sum.Leaders) == 0 || len(sum.Leaders) > MaxSummaryLeaders || sum.Leaders[0].Avatar == "" {
		t.Fatalf("leaders %+v", sum.Leaders)
	}
	// Simulated participants picked avatars.
	s.mu.Lock()
	picked := 0
	for _, pp := range s.participants {
		if pp.avatar != "" {
			picked++
		}
	}
	s.mu.Unlock()
	if picked < 10 {
		t.Fatalf("only %d avatars picked", picked)
	}
}

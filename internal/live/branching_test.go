package live

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/model"
)

// branchDeck is a self-paced survey:
//
//	role (mc): ops → ops_q, pm → end
//	dev_q (mc)
//	ct (content)
//	ops_q (number): ≥ 10 → last
//	mid (open text)
//	qz (quiz, never self-paced)
//	last (mc)
func branchDeck() *model.Presentation {
	ten := 10.0
	p := &model.Presentation{ID: "pres", Title: "Survey", Code: "123456", Settings: model.Settings{Pace: "audience"},
		Slides: []model.Slide{
			{ID: "role", Type: model.MultipleChoice, Title: "Role", Options: []model.Option{opt("dev", "Dev"), opt("ops", "Ops"), opt("pm", "PM")},
				Branching: &model.Branching{Rules: []model.BranchRule{{Option: "ops", Goto: "ops_q"}, {Option: "pm", Goto: model.EndSurvey}}}},
			{ID: "dev_q", Type: model.MultipleChoice, Title: "Dev", Options: []model.Option{opt("y", "Y")}},
			{ID: "ct", Type: model.Content, Title: "Content"},
			{ID: "ops_q", Type: model.Number, Title: "Pages", MaxValue: 100, Branching: &model.Branching{Rules: []model.BranchRule{{Min: &ten, Goto: "last"}}}},
			{ID: "mid", Type: model.OpenText, Title: "Mid", MaxEntries: 2},
			{ID: "qz", Type: model.Quiz, Title: "QZ", Options: []model.Option{opt("a", "A"), opt("b", "B")}, Correct: []string{"a"}},
			{ID: "last", Type: model.MultipleChoice, Title: "Last", Options: []model.Option{opt("y", "Y")}},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func choose(c string) model.Answer { return model.Answer{Choices: []string{c}} }

func TestBranching_LogicServerDecidesPath(t *testing.T) {
	_, s, _, _ := started(t, branchDeck())
	pid := join(t, s, 1)[0]
	m, _ := s.Mine(pid)
	if got := strings.Join(m.Path, " "); got != "role dev_q ops_q mid last" {
		t.Fatalf("default path %q", got)
	}
	rc, err := s.Respond(pid, "role", choose("pm"))
	if err != nil || rc.Next != model.EndSurvey {
		t.Fatalf("pm must end: %+v %v", rc, err)
	}
	// A required path cannot be bypassed: slides after the end are refused.
	for _, id := range []string{"dev_q", "last"} {
		if _, err := s.Respond(pid, id, choose("y")); !errors.Is(err, ErrNotOnPath) {
			t.Fatalf("%s: want ErrNotOnPath, got %v", id, err)
		}
	}
	// Going back and changing the answer opens another path.
	rc, err = s.Respond(pid, "role", choose("ops"))
	if err != nil || rc.Next != "ops_q" {
		t.Fatalf("ops: %+v %v", rc, err)
	}
	if _, err := s.Respond(pid, "dev_q", choose("y")); !errors.Is(err, ErrNotOnPath) {
		t.Fatal("dev question must be skipped for ops")
	}
	n := 12.0
	rc, err = s.Respond(pid, "ops_q", model.Answer{Number: &n})
	if err != nil || rc.Next != "last" {
		t.Fatalf("number jump: %+v %v", rc, err)
	}
	if _, err := s.Respond(pid, "mid", model.Answer{Text: "hi"}); !errors.Is(err, ErrNotOnPath) {
		t.Fatal("open text skipped by the jump")
	}
	rc, err = s.Respond(pid, "last", choose("y"))
	if err != nil || rc.Next != model.EndSurvey {
		t.Fatalf("last: %+v %v", rc, err)
	}
	m, _ = s.Mine(pid)
	if got := strings.Join(m.Path, " "); got != "role ops_q last" {
		t.Fatalf("path %q", got)
	}
	// Quizzes are never self-paced, branching or not.
	if _, err := s.Respond(pid, "qz", choose("a")); !errors.Is(err, ErrNotCurrent) {
		t.Fatal(err)
	}
}

func TestBranching_LogicOtherParticipantsIndependent(t *testing.T) {
	_, s, _, _ := started(t, branchDeck())
	pids := join(t, s, 2)
	s.Respond(pids[0], "role", choose("pm"))
	if _, err := s.Respond(pids[1], "dev_q", choose("y")); err != nil {
		t.Fatalf("another participant's answers must not change my path: %v", err)
	}
}

func TestBranching_FramesCarryRules(t *testing.T) {
	_, s, _, _ := started(t, branchDeck())
	f := s.ParticipantSnapshot()
	if len(f.Slides) != 5 || f.Slides[0].Branching == nil || len(f.Slides[0].Branching.Rules) != 2 {
		t.Fatalf("rules not sent to phones: %+v", f.Slides)
	}
	// Presenter pace ignores the rules entirely.
	p := branchDeck()
	p.Settings.Pace = "presenter"
	_, s2, _, _ := started(t, p)
	pid := join(t, s2, 1)[0]
	goTo(t, s2, "dev_q")
	rc, err := s2.Respond(pid, "dev_q", choose("y"))
	if err != nil || rc.Next != "" {
		t.Fatalf("presenter pace: %+v %v", rc, err)
	}
	if m, _ := s2.Mine(pid); m.Path != nil {
		t.Fatal("no path in presenter pace")
	}
}

// Editing the deck while people are answering: paths follow the new rules.
func TestBranching_EdgeDeckEditedLive(t *testing.T) {
	_, s, _, _ := started(t, branchDeck())
	pid := join(t, s, 1)[0]
	s.Respond(pid, "role", choose("pm"))
	p := branchDeck()
	p.Slides[0].Options = p.Slides[0].Options[:2] // "pm" deleted, its rule with it
	p.Slides[0].Branching.Rules = p.Slides[0].Branching.Rules[:1]
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	s.UpdatePresentation(p)
	if _, err := s.Respond(pid, "dev_q", choose("y")); err != nil {
		t.Fatalf("after the rule was removed the default path applies: %v", err)
	}
	// A deleted target slide: the remaining rules still validate.
	p2 := branchDeck()
	p2.Slides = append(p2.Slides[:3], p2.Slides[4:]...)
	p2.Slides[0].Branching.Rules = p2.Slides[0].Branching.Rules[1:]
	p2.Slides[2].Branching = nil
	if err := model.Normalize(p2); err != nil {
		t.Fatal(err)
	}
	s.UpdatePresentation(p2)
	m, _ := s.Mine(pid)
	if got := strings.Join(m.Path, " "); got != "role" {
		t.Fatalf("pm still ends the survey: %q", got)
	}
}

func TestBranching_IdempotentReplayKeepsNext(t *testing.T) {
	_, s, _, _ := started(t, branchDeck())
	pid := join(t, s, 1)[0]
	key := "key-0123456789abcdef"
	rc, _, err := s.RespondKeyed(pid, key, "role", choose("ops"))
	if err != nil {
		t.Fatal(err)
	}
	rc2, replayed, err := s.RespondKeyed(pid, key, "role", choose("ops"))
	if err != nil || !replayed || rc2.Next != rc.Next || rc.Next != "ops_q" {
		t.Fatalf("%+v %+v %v", rc, rc2, err)
	}
}

func TestBranching_Concurrency(t *testing.T) {
	_, s, _, _ := started(t, branchDeck())
	pids := join(t, s, 60)
	var wg sync.WaitGroup
	var bad sync.Map
	for i, pid := range pids {
		wg.Add(1)
		go func(i int, pid string) {
			defer wg.Done()
			role := []string{"dev", "ops", "pm"}[i%3]
			if _, err := s.Respond(pid, "role", choose(role)); err != nil {
				bad.Store(pid, err)
				return
			}
			_, err := s.Respond(pid, "dev_q", choose("y"))
			if (role == "dev") != (err == nil) {
				bad.Store(pid, fmt.Errorf("role %s: dev_q err %v", role, err))
			}
			s.Mine(pid)
		}(i, pid)
	}
	// The presenter edits the deck at the same time (same rules).
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.UpdatePresentation(branchDeck())
			s.ParticipantSnapshot()
		}()
	}
	wg.Wait()
	bad.Range(func(k, v any) bool {
		t.Errorf("%v: %v", k, v)
		return true
	})
}

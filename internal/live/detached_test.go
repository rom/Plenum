package live

import (
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func TestDetached_RestoresOneRound(t *testing.T) {
	p := deck()
	m, _ := newMgr(t, newFake(p), cfg())
	res := &store.Results{
		Participants: []store.Participant{{ID: "p1"}, {ID: "p2"}},
		Responses: []store.Response{
			{SlideID: "mc", Round: 1, ParticipantID: "p1", Answer: model.Answer{Choices: []string{"a"}}},
			{SlideID: "mc", Round: 1, ParticipantID: "p2", Answer: model.Answer{Choices: []string{"b"}}},
			{SlideID: "mc", Round: 0, ParticipantID: "p1", Answer: model.Answer{Choices: []string{"c"}}},
		},
		Questions: []store.Question{{ID: "q1", Body: "Why?", Status: store.StatusVisible}},
	}
	s := m.Detached(p, State{Active: true, Rounds: map[string]int{"mc": 1}}, res)
	if s.State().Active {
		t.Fatal("a detached session is never active")
	}
	r, err := s.ResultsFor("mc")
	if err != nil || r.Respondents != 2 || r.Round != 1 {
		t.Fatalf("results = %+v %v", r, err)
	}
	snap := s.Snapshot()
	if snap.Participants != 2 || len(snap.Questions) != 1 {
		t.Fatalf("snapshot participants %d questions %d", snap.Participants, len(snap.Questions))
	}
	// Never persisted, never registered.
	s.persistState(true)
	if m.Loaded(p.ID) != nil {
		t.Fatal("detached session registered")
	}
}

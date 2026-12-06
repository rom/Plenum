package live

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestCohost_PresenceAndActivity: heartbeats list co-hosts in the
// presenter frame until they leave or stop beating; repeated actions of
// one kind merge; the big screen and participants see none of it.
func TestCohost_PresenceAndActivity(t *testing.T) {
	s, ck, _ := startedQA(t, deck())
	s.CohostBeat("u2", "Bo", false)
	ck.add(time.Second)
	s.CohostBeat("u1", "Anna", false)
	s.CohostBeat("u1", "Anna Andersson", false)
	f := s.Snapshot()
	if len(f.Cohosts) != 2 || f.Cohosts[0].Name != "Bo" || f.Cohosts[1].Name != "Anna Andersson" {
		t.Fatalf("presence %+v", f.Cohosts)
	}
	s.NoteCohost("u1", "Anna", "replies_approved", 1)
	s.NoteCohost("u1", "Anna", "replies_approved", 2)
	s.NoteCohost("u2", "Bo", "questions_answered", 1)
	s.NoteCohost("u1", "Anna", "bogus", 1)
	s.NoteCohost("u1", "Anna", "slide", 0)
	f = s.Snapshot()
	if len(f.CohostActivity) != 2 || f.CohostActivity[0].Count != 3 || f.CohostActivity[0].Kind != "replies_approved" || f.CohostActivity[1].Name != "Bo" {
		t.Fatalf("activity %+v", f.CohostActivity)
	}
	// After a pause the same kind starts a new entry.
	ck.add(3 * time.Minute)
	s.NoteCohost("u2", "Bo", "questions_answered", 1)
	if a := s.Snapshot().CohostActivity; len(a) != 3 || a[2].Count != 1 {
		t.Fatalf("after a pause %+v", a)
	}
	// Bounded.
	for i := 0; i < 2*maxActivity; i++ {
		s.NoteCohost("u"+string(rune('a'+i%26)), "X", "slide", 1)
	}
	if a := s.Snapshot().CohostActivity; len(a) != maxActivity {
		t.Fatalf("activity not bounded: %d", len(a))
	}
	// Not for the room.
	for name, v := range map[string]any{"screen": s.screenFrame(), "participant": s.ParticipantSnapshot()} {
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), "cohost") || strings.Contains(string(b), "Anna") {
			t.Fatalf("%s frame names co-hosts: %s", name, b)
		}
	}
	// Leaving and expiry.
	s.CohostBeat("u2", "Bo", true)
	s.CohostBeat("nobody", "", true)
	if c := s.Snapshot().Cohosts; len(c) != 1 || c[0].ID != "u1" {
		t.Fatalf("after leave %+v", c)
	}
	ck.add(time.Duration(CohostTTL+1000) * time.Millisecond)
	v := s.Snapshot().Version
	s.tick()
	if f := s.Snapshot(); len(f.Cohosts) != 0 || f.Version == v {
		t.Fatalf("not expired %+v", f.Cohosts)
	}
	for i := 0; i < maxCohosts+5; i++ {
		s.CohostBeat(strings.Repeat("x", i+1), "X", false)
	}
	if c := s.Snapshot().Cohosts; len(c) != maxCohosts {
		t.Fatalf("presence not bounded: %d", len(c))
	}
}

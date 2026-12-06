package store

import (
	"testing"
	"time"
)

func TestParticipantAvatar(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		pid := "presav"
		now := time.Now().UnixMilli()
		ops := []Op{
			PutParticipant{Participant{PresentationID: pid, ID: "p1", CreatedAt: now}},
			PutParticipant{Participant{PresentationID: pid, ID: "p1", Nickname: "Otter", CreatedAt: now, Avatar: "person-hijab"}},
			PutParticipant{Participant{PresentationID: pid, ID: "p2", CreatedAt: now + 1}},
		}
		if err := s.Apply(ctx, ops); err != nil {
			t.Fatal(err)
		}
		r, err := s.LoadResults(ctx, pid)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Participants) != 2 || r.Participants[0].Avatar != "person-hijab" || r.Participants[0].Nickname != "Otter" || r.Participants[1].Avatar != "" {
			t.Fatalf("%+v", r.Participants)
		}
		// Clearing the avatar keeps the nickname.
		if err := s.Apply(ctx, []Op{PutParticipant{Participant{PresentationID: pid, ID: "p1", Nickname: "Otter", CreatedAt: now}}}); err != nil {
			t.Fatal(err)
		}
		r, _ = s.LoadResults(ctx, pid)
		if r.Participants[0].Avatar != "" || r.Participants[0].Nickname != "Otter" {
			t.Fatalf("%+v", r.Participants)
		}
	})
}

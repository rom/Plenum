package store

import (
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestPresentationCounts(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p1, p2, p3 := mkPres(t, s, "u1", "One"), mkPres(t, s, "u1", "Two"), mkPres(t, s, "u1", "Three")
		for _, u := range []string{"a", "b", "c"} {
			if _, err := s.PutGrant(ctx, &Grant{PresentationID: p1.ID, UserID: u, Role: "viewer", GrantedBy: "u1"}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.PutGroupGrant(ctx, &GroupGrant{PresentationID: p1.ID, GroupID: model.NewID(), Role: "viewer", GrantedBy: "u1"}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if err := s.CreateRunSession(ctx, &RunSession{PresentationID: p2.ID, StartedAt: int64(i + 1)}); err != nil {
				t.Fatal(err)
			}
		}
		// More ids than one chunk, most of them unknown.
		ids := []string{p1.ID, p2.ID, p3.ID}
		for i := 0; i < countChunk+5; i++ {
			ids = append(ids, model.NewID())
		}
		m, err := s.PresentationCounts(ctx, ids)
		if err != nil {
			t.Fatal(err)
		}
		if c := m[p1.ID]; c.SharedUsers != 3 || c.SharedGroups != 1 || c.Runs != 0 {
			t.Fatalf("p1 = %+v", c)
		}
		if c := m[p2.ID]; c.SharedUsers != 0 || c.Runs != 2 {
			t.Fatalf("p2 = %+v", c)
		}
		if _, ok := m[p3.ID]; ok || len(m) != 2 {
			t.Fatalf("m = %+v", m)
		}
		if m, err := s.PresentationCounts(ctx, nil); err != nil || len(m) != 0 {
			t.Fatalf("empty = %v %v", m, err)
		}
	})
}

func TestFolders_Color(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		f := &Folder{ID: model.NewID(), OwnerID: "u1", Name: "Red", Color: "red"}
		if err := s.CreateFolder(ctx, f); err != nil {
			t.Fatal(err)
		}
		if g, err := s.GetFolder(ctx, f.ID); err != nil || g.Color != "red" {
			t.Fatalf("get = %+v %v", g, err)
		}
		f.Name, f.Color = "Blue", "blue"
		if err := s.UpdateFolder(ctx, f); err != nil {
			t.Fatal(err)
		}
		// Unchanged update still succeeds.
		if err := s.UpdateFolder(ctx, f); err != nil {
			t.Fatal(err)
		}
		list, err := s.ListFolders(ctx, "u1")
		if err != nil || len(list) != 1 || list[0].Color != "blue" || list[0].Name != "Blue" {
			t.Fatalf("list = %+v %v", list, err)
		}
		if err := s.UpdateFolder(ctx, &Folder{ID: model.NewID(), Name: "x"}); err == nil {
			t.Fatal("unknown folder updated")
		}
		g := &Folder{ID: model.NewID(), OwnerID: "u1", Name: "Other"}
		if err := s.CreateFolder(ctx, g); err != nil {
			t.Fatal(err)
		}
		g.Name = "blue"
		if err := s.UpdateFolder(ctx, g); err == nil {
			t.Fatal("duplicate name accepted")
		}
	})
}

func TestRunSessionsOfAndActivity(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p1, p2 := mkPres(t, s, "u1", "One"), mkPres(t, s, "u1", "Two")
		for _, pid := range []string{p1.ID, p2.ID, p1.ID} {
			if err := s.CreateRunSession(ctx, &RunSession{PresentationID: pid, StartedAt: 5}); err != nil {
				t.Fatal(err)
			}
		}
		list, err := s.ListRunSessionsOf(ctx, []string{p1.ID, p2.ID, model.NewID()})
		if err != nil || len(list) != 3 {
			t.Fatalf("list = %+v %v", list, err)
		}
		for i := 1; i < len(list); i++ {
			a, b := list[i-1], list[i]
			if a.PresentationID > b.PresentationID || (a.PresentationID == b.PresentationID && a.Seq >= b.Seq) {
				t.Fatalf("order %+v", list)
			}
		}
		ops := []Op{
			PutResponse{Response{PresentationID: p1.ID, SlideID: "s", ParticipantID: "a", Answer: model.Answer{Choices: []string{"x"}}, CreatedAt: 10}},
			PutResponse{Response{PresentationID: p1.ID, SlideID: "s2", ParticipantID: "b", Answer: model.Answer{Choices: []string{"x"}}, CreatedAt: 30}},
			PutResponse{Response{PresentationID: p2.ID, SlideID: "s", ParticipantID: "c", Answer: model.Answer{Choices: []string{"x"}}, CreatedAt: 40}},
			PutEntry{Entry{ID: model.NewID(), PresentationID: p2.ID, SlideID: "t", ParticipantID: "d", Body: "hi", Status: StatusVisible, CreatedAt: 50}},
		}
		if err := s.Apply(ctx, ops); err != nil {
			t.Fatal(err)
		}
		acts, err := s.ListActivity(ctx, []string{p1.ID}, 20)
		if err != nil || len(acts) != 1 || acts[0].ParticipantID != "b" || acts[0].CreatedAt != 30 {
			t.Fatalf("activity = %+v %v", acts, err)
		}
		if acts, _ := s.ListActivity(ctx, []string{p1.ID, p2.ID}, 0); len(acts) != 4 {
			t.Fatalf("all activity = %+v", acts)
		}
	})
}

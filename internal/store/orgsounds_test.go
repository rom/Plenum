package store

import (
	"errors"
	"testing"
)

func TestOrgSounds_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		if err := s.CreateUser(ctx, &User{ID: "u1", Email: "ann@example.com", Name: "Ann", Role: "presenter"}); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"a1", "a2"} {
			if err := s.PutMedia(ctx, &Media{ID: id, OwnerID: "u1", MIME: "audio/ogg", Data: []byte("OggS....")}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.AddOrgSound(ctx, &OrgSound{MediaID: "a1", Title: "Bell", Kind: "effect", AddedBy: "u1", CreatedAt: 10}); err != nil {
			t.Fatal(err)
		}
		if err := s.AddOrgSound(ctx, &OrgSound{MediaID: "a1", Title: "Again", Kind: "effect", AddedBy: "u1"}); !errors.Is(err, ErrConflict) {
			t.Fatalf("shared twice: %v", err)
		}
		if err := s.AddOrgSound(ctx, &OrgSound{MediaID: "a2", Title: "Theme", Kind: "music", AddedBy: "gone", CreatedAt: 20}); err != nil {
			t.Fatal(err)
		}
		list, err := s.ListOrgSounds(ctx)
		if err != nil || len(list) != 2 || list[0].MediaID != "a2" || list[1].AddedByName != "Ann" || list[0].AddedByName != "" ||
			list[1].MIME != "audio/ogg" || list[1].Size != 8 || list[1].Kind != "effect" {
			t.Fatalf("list %+v %v", list, err)
		}
		if n, err := s.CountOrgSounds(ctx); err != nil || n != 2 {
			t.Fatal(n, err)
		}
		got, err := s.GetOrgSound(ctx, "a1")
		if err != nil || got.Title != "Bell" || got.AddedBy != "u1" {
			t.Fatalf("get %+v %v", got, err)
		}
		if _, err := s.GetOrgSound(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Deleting the upload removes its share.
		if err := s.DeleteMedia(ctx, "a2"); err != nil {
			t.Fatal(err)
		}
		if n, _ := s.CountOrgSounds(ctx); n != 1 {
			t.Fatalf("share of deleted media kept: %d", n)
		}
		if err := s.RemoveOrgSound(ctx, "a1"); err != nil {
			t.Fatal(err)
		}
		if err := s.RemoveOrgSound(ctx, "a1"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := s.GetMedia(ctx, "a1"); err != nil {
			t.Fatalf("unsharing deleted the upload: %v", err)
		}
	})
}

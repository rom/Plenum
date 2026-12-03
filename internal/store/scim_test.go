package store

import (
	"errors"
	"testing"
	"time"
)

func TestSAMLState_SecuritySingleUse(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		now := time.Now().UnixMilli()
		if err := s.CreateSAMLRequest(ctx, "_r1", now+60000); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateSAMLRequest(ctx, "_r1", now+60000); !errors.Is(err, ErrConflict) {
			t.Fatal(err)
		}
		if err := s.ConsumeSAMLRequest(ctx, "_r1", now); err != nil {
			t.Fatal(err)
		}
		if err := s.ConsumeSAMLRequest(ctx, "_r1", now); !errors.Is(err, ErrNotFound) {
			t.Fatal("request consumed twice")
		}
		_ = s.CreateSAMLRequest(ctx, "_old", now-1)
		if err := s.ConsumeSAMLRequest(ctx, "_old", now); !errors.Is(err, ErrNotFound) {
			t.Fatal("expired request accepted")
		}
		if err := s.RecordSAMLAssertion(ctx, "idp", "_a1", now+60000); err != nil {
			t.Fatal(err)
		}
		if err := s.RecordSAMLAssertion(ctx, "idp", "_a1", now+60000); !errors.Is(err, ErrConflict) {
			t.Fatal("replay not detected")
		}
		if err := s.RecordSAMLAssertion(ctx, "other-idp", "_a1", now+60000); err != nil {
			t.Fatal("IDs are per issuer")
		}
		n, err := s.PurgeSAML(ctx, now+120000)
		if err != nil || n != 4 {
			t.Fatal(n, err)
		}
	})
}

func TestSCIMStore_Logic(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		a, b := newUser("a@x.se", "presenter"), newUser("b@x.se", "presenter")
		for _, u := range []*User{a, b} {
			if err := s.CreateUser(ctx, u); err != nil {
				t.Fatal(err)
			}
		}
		su := &SCIMUser{UserID: a.ID, ExternalID: "ext-a", UserName: "Alice@X.se", GivenName: "Alice", FamilyName: "Ek"}
		if err := s.PutSCIMUser(ctx, su); err != nil {
			t.Fatal(err)
		}
		su.GivenName = "Alicia"
		if err := s.PutSCIMUser(ctx, su); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetSCIMUserByUserName(ctx, "alice@x.SE")
		if err != nil || got.GivenName != "Alicia" || got.ExternalID != "ext-a" {
			t.Fatal(got, err)
		}
		if err := s.PutSCIMUser(ctx, &SCIMUser{UserID: b.ID, UserName: "ALICE@x.se"}); !errors.Is(err, ErrConflict) {
			t.Fatal("duplicate userName accepted", err)
		}
		all, err := s.ListSCIMUsers(ctx)
		if err != nil || len(all) != 1 || all[a.ID] == nil {
			t.Fatal(all, err)
		}
		if _, err := s.GetSCIMUser(ctx, b.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}

		g := &SCIMGroup{ID: "g1", DisplayName: "Teachers", ExternalID: "e1", Members: []string{a.ID}}
		if err := s.CreateSCIMGroup(ctx, g); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateSCIMGroup(ctx, &SCIMGroup{ID: "g2", DisplayName: "teachers"}); !errors.Is(err, ErrConflict) {
			t.Fatal("duplicate group name accepted", err)
		}
		if err := s.AddSCIMGroupMembers(ctx, "g1", []string{a.ID, b.ID}); err != nil {
			t.Fatal(err)
		}
		got2, err := s.GetSCIMGroup(ctx, "g1")
		if err != nil || len(got2.Members) != 2 {
			t.Fatal(got2, err)
		}
		if err := s.RemoveSCIMGroupMembers(ctx, "g1", []string{a.ID}); err != nil {
			t.Fatal(err)
		}
		g.DisplayName = "Lärare"
		if err := s.UpdateSCIMGroup(ctx, g, nil); err != nil {
			t.Fatal(err)
		}
		list, err := s.ListSCIMGroups(ctx)
		if err != nil || len(list) != 1 || list[0].DisplayName != "Lärare" || len(list[0].Members) != 1 || list[0].Members[0] != b.ID {
			t.Fatal(list, err)
		}
		if err := s.UpdateSCIMGroup(ctx, g, []string{a.ID}); err != nil {
			t.Fatal(err)
		}
		ug, err := s.UserSCIMGroups(ctx, a.ID)
		if err != nil || len(ug) != 1 {
			t.Fatal(ug, err)
		}
		if err := s.UpdateSCIMGroup(ctx, &SCIMGroup{ID: "nope", DisplayName: "x"}, nil); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Deleting a user removes their SCIM data and memberships.
		if err := s.DeleteUser(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetSCIMUser(ctx, a.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if got2, _ = s.GetSCIMGroup(ctx, "g1"); len(got2.Members) != 0 {
			t.Fatal(got2.Members)
		}
		if err := s.CreateSCIMGroup(ctx, &SCIMGroup{ID: "g3", DisplayName: "Empty"}); err != nil {
			t.Fatal(err)
		}
		if list, _ = s.ListSCIMGroups(ctx); len(list) != 2 || list[1].Members == nil {
			t.Fatal(list)
		}
		if err := s.DeleteSCIMGroup(ctx, "g1"); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteSCIMGroup(ctx, "g1"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := s.GetSCIMGroup(ctx, "g1"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

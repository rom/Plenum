package store

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestGrants_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner, ann, bo := newUser("owner@x.se", "presenter"), newUser("ann@x.se", "presenter"), newUser("bo@x.se", "analyst")
		for _, u := range []*User{owner, ann, bo} {
			if err := s.CreateUser(ctx, u); err != nil {
				t.Fatal(err)
			}
		}
		p, p2 := samplePres(owner.ID), samplePres(owner.ID)
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if err := s.CreatePresentation(ctx, p2, 6); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetGrantRole(ctx, p.ID, ann.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("grant before sharing")
		}
		prev, err := s.PutGrant(ctx, &Grant{PresentationID: p.ID, UserID: ann.ID, Role: "editor", GrantedBy: owner.ID})
		if err != nil || prev != "" {
			t.Fatal(prev, err)
		}
		prev, err = s.PutGrant(ctx, &Grant{PresentationID: p.ID, UserID: ann.ID, Role: "co-owner", GrantedBy: owner.ID})
		if err != nil || prev != "editor" {
			t.Fatal("update", prev, err)
		}
		if _, err := s.PutGrant(ctx, &Grant{PresentationID: p.ID, UserID: bo.ID, Role: "viewer", GrantedBy: ann.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.PutGrant(ctx, &Grant{PresentationID: p2.ID, UserID: ann.ID, Role: "viewer", GrantedBy: owner.ID}); err != nil {
			t.Fatal(err)
		}
		if r, _ := s.GetGrantRole(ctx, p.ID, ann.ID); r != "co-owner" {
			t.Fatal("role", r)
		}
		list, err := s.ListGrants(ctx, p.ID)
		if err != nil || len(list) != 2 || list[0].Email != "ann@x.se" || list[1].Email != "bo@x.se" || list[1].GrantedBy != ann.ID || list[0].CreatedAt == 0 {
			t.Fatalf("list %+v %v", list, err)
		}
		if n, _ := s.CountGrants(ctx, p.ID); n != 2 {
			t.Fatal("count", n)
		}
		shared, err := s.ListSharedWith(ctx, ann.ID)
		if err != nil || len(shared) != 2 || shared[0].OwnerEmail != "owner@x.se" || shared[0].Title != p.Title || len(shared[0].Slides) != 1 {
			t.Fatalf("shared %+v %v", shared, err)
		}
		if mine, _ := s.ListSharedWith(ctx, owner.ID); len(mine) != 0 {
			t.Fatal("owner sees own as shared")
		}
		if err := s.DeleteGrant(ctx, p.ID, bo.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteGrant(ctx, p.ID, bo.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("double revoke", err)
		}
		// Deleting a presentation removes its access list.
		if err := s.DeletePresentation(ctx, p2.ID); err != nil {
			t.Fatal(err)
		}
		if shared, _ := s.ListSharedWith(ctx, ann.ID); len(shared) != 1 {
			t.Fatal("grant survived presentation delete")
		}
		// Deleting a user removes their grants and tokens.
		if err := s.CreateUserToken(ctx, &UserToken{ID: "sel-ann", UserID: ann.ID, Purpose: TokenInvite, VerifierHash: "h", ExpiresAt: s.ms() + 1000}); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteUser(ctx, ann.ID); err != nil {
			t.Fatal(err)
		}
		if n, _ := s.CountGrants(ctx, p.ID); n != 0 {
			t.Fatal("grant survived user delete")
		}
		if _, err := s.GetUserToken(ctx, "sel-ann"); !errors.Is(err, ErrNotFound) {
			t.Fatal("token survived user delete")
		}
	})
}

func TestGrants_ConcurrentPut(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		o, u := newUser("o@x.se", "presenter"), newUser("u@x.se", "presenter")
		s.CreateUser(ctx, o)
		s.CreateUser(ctx, u)
		p := samplePres(o.ID)
		s.CreatePresentation(ctx, p, 6)
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := s.PutGrant(ctx, &Grant{PresentationID: p.ID, UserID: u.ID, Role: "viewer", GrantedBy: o.ID})
				if err != nil && !errors.Is(err, ErrConflict) {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if n, _ := s.CountGrants(ctx, p.ID); n != 1 {
			t.Fatal("duplicate grants", n)
		}
	})
}

func TestSearchUsers(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		mk := func(email, name string, disabled bool) *User {
			u := newUser(email, "presenter")
			u.Name, u.Disabled = name, disabled
			if err := s.CreateUser(ctx, u); err != nil {
				t.Fatal(err)
			}
			return u
		}
		me := mk("anna.me@x.se", "Anna Me", false)
		mk("anna.svensson@x.se", "Anna Svensson", false)
		mk("annika@x.se", "Annika Berg", false)
		mk("anna.gone@x.se", "Anna Gone", true)
		mk("bo_1@x.se", "Åsa Öberg", false)
		mk("bo11@x.se", "B", false)
		mk("percent%@x.se", "P", false)
		got := func(q string, exact bool) []string {
			list, err := s.SearchUsers(ctx, q, exact, me.ID, 8)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, m := range list {
				out = append(out, m.Email)
			}
			return out
		}
		if r := got("ann", false); len(r) != 2 || r[0] != "anna.svensson@x.se" || r[1] != "annika@x.se" {
			t.Fatalf("prefix (no self, no disabled): %v", r)
		}
		if r := got("  ANNA ", false); len(r) != 1 {
			t.Fatalf("case/trim: %v", r)
		}
		if r := got("annika berg", false); len(r) != 1 {
			t.Fatalf("name: %v", r)
		}
		// A later word of the name matches from its start, not inside it.
		if r := got("svens", false); len(r) != 1 || r[0] != "anna.svensson@x.se" {
			t.Fatalf("later word: %v", r)
		}
		if r := got("BERG", false); len(r) != 1 || r[0] != "annika@x.se" {
			t.Fatalf("later word, not inside a word: %v", r)
		}
		if r := got("vensson", false); len(r) != 0 {
			t.Fatalf("inside a word: %v", r)
		}
		// LIKE wildcards are literal.
		if r := got("bo_", false); len(r) != 1 || r[0] != "bo_1@x.se" {
			t.Fatalf("underscore: %v", r)
		}
		if r := got("%", false); len(r) != 0 {
			t.Fatalf("percent is a wildcard: %v", r)
		}
		if r := got("percent%", false); len(r) != 1 || r[0] != "percent%@x.se" {
			t.Fatalf("percent: %v", r)
		}
		if r := got("!", false); len(r) != 0 {
			t.Fatalf("escape char: %v", r)
		}
		if r := got("ann", true); len(r) != 0 {
			t.Fatalf("exact partial: %v", r)
		}
		if r := got("ANNIKA@x.se", true); len(r) != 1 {
			t.Fatalf("exact: %v", r)
		}
		if r := got("anna.gone@x.se", true); len(r) != 0 {
			t.Fatal("disabled found")
		}
		if list, _ := s.SearchUsers(ctx, "a", false, "", 2); len(list) != 2 {
			t.Fatal("limit")
		}
	})
}

func TestUserTokens_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		now := s.ms()
		tok := &UserToken{ID: "sel1", UserID: "u1", Purpose: TokenPasswordReset, VerifierHash: "hash", ExpiresAt: now + 60_000}
		if err := s.CreateUserToken(ctx, tok); err != nil || tok.CreatedAt == 0 {
			t.Fatal(err)
		}
		if err := s.CreateUserToken(ctx, &UserToken{ID: "sel1", UserID: "u2"}); !errors.Is(err, ErrConflict) {
			t.Fatal("duplicate selector", err)
		}
		got, err := s.GetUserToken(ctx, "sel1")
		if err != nil || got.VerifierHash != "hash" || got.Purpose != TokenPasswordReset || got.UsedAt != 0 {
			t.Fatal(got, err)
		}
		if _, err := s.GetUserToken(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Expired at now+60s: cannot be consumed then or later.
		if err := s.ConsumeUserToken(ctx, "sel1", now+60_000); !errors.Is(err, ErrNotFound) {
			t.Fatal("expired consumed", err)
		}
		// Exactly one of many concurrent consumers wins.
		var wins atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if s.ConsumeUserToken(ctx, "sel1", now+1) == nil {
					wins.Add(1)
				}
			}()
		}
		wg.Wait()
		if wins.Load() != 1 {
			t.Fatal("winners", wins.Load())
		}
		if got, _ := s.GetUserToken(ctx, "sel1"); got.UsedAt != now+1 {
			t.Fatal("used_at", got.UsedAt)
		}
		s.CreateUserToken(ctx, &UserToken{ID: "sel2", UserID: "u1", Purpose: TokenInvite, ExpiresAt: now + 10})
		s.CreateUserToken(ctx, &UserToken{ID: "sel3", UserID: "u1", Purpose: TokenPasswordReset, ExpiresAt: now + 999_999})
		s.CreateUserToken(ctx, &UserToken{ID: "sel4", UserID: "u2", Purpose: TokenInvite, ExpiresAt: now + 999_999})
		if err := s.DeleteUserTokens(ctx, "u1", TokenInvite); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetUserToken(ctx, "sel2"); !errors.Is(err, ErrNotFound) {
			t.Fatal("purpose delete")
		}
		if _, err := s.GetUserToken(ctx, "sel3"); err != nil {
			t.Fatal("other purpose deleted")
		}
		// Purge removes used (sel1) and expired tokens, keeps live ones.
		n, err := s.PurgeUserTokens(ctx, now+100)
		if err != nil || n != 1 {
			t.Fatal("purge", n, err)
		}
		if err := s.DeleteUserTokens(ctx, "u1", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetUserToken(ctx, "sel3"); !errors.Is(err, ErrNotFound) {
			t.Fatal("delete all")
		}
		if _, err := s.GetUserToken(ctx, "sel4"); err != nil {
			t.Fatal("other user's token deleted")
		}
	})
}

func TestSharing_ClosedStore(t *testing.T) {
	s := backends(t)["sqlite"]
	s.Close()
	if _, err := s.PutGrant(ctx, &Grant{PresentationID: "p", UserID: "u"}); err == nil {
		t.Fatal("put")
	}
	if _, err := s.ListGrants(ctx, "p"); err == nil {
		t.Fatal("list")
	}
	if _, err := s.ListSharedWith(ctx, "u"); err == nil {
		t.Fatal("shared")
	}
	if _, err := s.SearchUsers(ctx, "abc", false, "", 8); err == nil {
		t.Fatal("search")
	}
	if _, err := s.PurgeUserTokens(ctx, 1); err == nil {
		t.Fatal("purge")
	}
	if err := s.DeleteUserTokens(ctx, "u", "x"); err == nil {
		t.Fatal("delete tokens")
	}
	if err := s.DeleteUserTokens(ctx, "u", ""); err == nil {
		t.Fatal("delete all tokens")
	}
	if err := s.DeleteGrants(ctx, "p"); err == nil {
		t.Fatal("delete grants")
	}
	if err := s.deleteUserLinks(ctx, "u"); err == nil {
		t.Fatal("delete links")
	}
}

// TestGrants_CohostCaps: a co-host grant keeps its capabilities, a role
// change replaces them and the access list returns them.
func TestGrants_CohostCaps(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner, ann := newUser("owner@x.se", "presenter"), newUser("ann@x.se", "presenter")
		for _, u := range []*User{owner, ann} {
			if err := s.CreateUser(ctx, u); err != nil {
				t.Fatal(err)
			}
		}
		p := samplePres(owner.ID)
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.GetGrant(ctx, p.ID, ann.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("grant before sharing", err)
		}
		if _, err := s.PutGrant(ctx, &Grant{PresentationID: p.ID, UserID: ann.ID, Role: "co-host", Caps: "replies,qa", GrantedBy: owner.ID}); err != nil {
			t.Fatal(err)
		}
		if r, c, err := s.GetGrant(ctx, p.ID, ann.ID); err != nil || r != "co-host" || c != "replies,qa" {
			t.Fatal(r, c, err)
		}
		if list, _ := s.ListGrants(ctx, p.ID); len(list) != 1 || list[0].Caps != "replies,qa" {
			t.Fatalf("%+v", list)
		}
		prev, err := s.PutGrant(ctx, &Grant{PresentationID: p.ID, UserID: ann.ID, Role: "co-host", Caps: "slides", GrantedBy: owner.ID})
		if err != nil || prev != "co-host" {
			t.Fatal(prev, err)
		}
		if _, c, _ := s.GetGrant(ctx, p.ID, ann.ID); c != "slides" {
			t.Fatal("caps not replaced", c)
		}
		if _, err := s.PutGrant(ctx, &Grant{PresentationID: p.ID, UserID: ann.ID, Role: "viewer", GrantedBy: owner.ID}); err != nil {
			t.Fatal(err)
		}
		if r, c, _ := s.GetGrant(ctx, p.ID, ann.ID); r != "viewer" || c != "" {
			t.Fatal("role change kept capabilities", r, c)
		}
	})
}

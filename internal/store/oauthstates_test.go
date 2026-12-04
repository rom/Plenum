package store

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestOAuthStates_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		st := &OAuthState{ID: "h1", Purpose: "google_import", UserID: "u1", SessionID: "s1", Doc: []byte(`{"file":"abc"}`), CreatedAt: 1000, ExpiresAt: 2000}
		if err := s.PutOAuthState(ctx, st); err != nil {
			t.Fatal(err)
		}
		if err := s.PutOAuthState(ctx, st); !errors.Is(err, ErrConflict) {
			t.Fatalf("duplicate: %v", err)
		}
		// Another purpose does not take it.
		if _, err := s.TakeOAuthState(ctx, "h1", "other", 1500); !errors.Is(err, ErrNotFound) {
			t.Fatalf("purpose: %v", err)
		}
		got, err := s.TakeOAuthState(ctx, "h1", "google_import", 1500)
		if err != nil || got.UserID != "u1" || got.SessionID != "s1" || string(got.Doc) != `{"file":"abc"}` || got.ExpiresAt != 2000 {
			t.Fatalf("%v %+v", err, got)
		}
		// Single use.
		if _, err := s.TakeOAuthState(ctx, "h1", "google_import", 1500); !errors.Is(err, ErrNotFound) {
			t.Fatalf("second take: %v", err)
		}
		// An empty document is stored as an empty object.
		if err := s.PutOAuthState(ctx, &OAuthState{ID: "h0", Purpose: "p", UserID: "u0", SessionID: "s", CreatedAt: 1, ExpiresAt: 9}); err != nil {
			t.Fatal(err)
		}
		if got, err := s.TakeOAuthState(ctx, "h0", "p", 2); err != nil || string(got.Doc) != "{}" {
			t.Fatalf("%v %+v", err, got)
		}
	})
}

func TestOAuthStates_Boundary(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		// Expired states are not taken and are purged.
		if err := s.PutOAuthState(ctx, &OAuthState{ID: "old", Purpose: "p", UserID: "u2", SessionID: "s", CreatedAt: 1, ExpiresAt: 100}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.TakeOAuthState(ctx, "old", "p", 100); !errors.Is(err, ErrNotFound) {
			t.Fatalf("expired: %v", err)
		}
		if n, err := s.PurgeOAuthStates(ctx, 101); err != nil || n != 1 {
			t.Fatalf("purge: %d %v", n, err)
		}
		// At most MaxOAuthStates pending states per user.
		for i := 0; i < MaxOAuthStates; i++ {
			if err := s.PutOAuthState(ctx, &OAuthState{ID: fmt.Sprintf("u3-%d", i), Purpose: "p", UserID: "u3", SessionID: "s", CreatedAt: 10, ExpiresAt: 1000}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.PutOAuthState(ctx, &OAuthState{ID: "u3-x", Purpose: "p", UserID: "u3", SessionID: "s", CreatedAt: 10, ExpiresAt: 1000}); !errors.Is(err, ErrConflict) {
			t.Fatalf("limit: %v", err)
		}
		// Other users are not affected; deleting a user's states frees them.
		if err := s.PutOAuthState(ctx, &OAuthState{ID: "u4", Purpose: "p", UserID: "u4", SessionID: "s", CreatedAt: 10, ExpiresAt: 1000}); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteUserOAuthStates(ctx, "u3"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.TakeOAuthState(ctx, "u3-0", "p", 20); !errors.Is(err, ErrNotFound) {
			t.Fatalf("deleted: %v", err)
		}
	})
}

func TestOAuthStates_Concurrent(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		if err := s.PutOAuthState(ctx, &OAuthState{ID: "race", Purpose: "p", UserID: "u5", SessionID: "s", CreatedAt: 1, ExpiresAt: 1000}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		won := 0
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := s.TakeOAuthState(ctx, "race", "p", 2); err == nil {
					mu.Lock()
					won++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if won != 1 {
			t.Fatalf("%d callers took the state", won)
		}
	})
}

package store

import "testing"

// The sign-in history: successful sign-ins of one account, newest first,
// and its failed attempts after a time.
func TestSignInHistory(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		add := func(id string, ts int64, actor, action, outcome string) {
			t.Helper()
			if err := s.AppendAudit(ctx, &AuditEvent{ID: id, TS: ts, Actor: actor, Action: action, Outcome: outcome, Detail: "{}"}); err != nil {
				t.Fatal(err)
			}
		}
		add("a", 100, "me@example.com", "auth.login", "success")
		add("b", 200, "me@example.com", "auth.login", "failure")
		add("c", 300, "me@example.com", "auth.mfa", "failure")
		add("d", 400, "me@example.com", "auth.lockout", "locked")
		add("e", 500, "you@example.com", "auth.login", "success")
		add("f", 600, "you@example.com", "auth.login", "failure")
		add("g", 700, "me@example.com", "auth.login", "success")
		add("h", 800, "me@example.com", "auth.logout", "success")
		got, err := s.ListSignIns(ctx, "ME@example.com ", 5)
		if err != nil || len(got) != 2 || got[0].ID != "g" || got[1].ID != "a" {
			t.Fatalf("list: %v %+v", err, got)
		}
		if got, _ := s.ListSignIns(ctx, "me@example.com", 0); len(got) != 2 {
			t.Fatalf("default limit: %d", len(got))
		}
		if got, _ := s.ListSignIns(ctx, "me@example.com", 1); len(got) != 1 || got[0].ID != "g" {
			t.Fatalf("limit 1: %+v", got)
		}
		for after, want := range map[int64]int{0: 2, 100: 2, 200: 1, 300: 0} {
			if n, err := s.CountFailedSignIns(ctx, "me@example.com", after); err != nil || n != want {
				t.Fatalf("failed after %d: %d %v", after, n, err)
			}
		}
	})
}

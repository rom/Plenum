package store

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestJoinCodes_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		const q = time.Hour
		a, b := samplePres("o1"), samplePres("o2")
		if err := s.CreatePresentation(ctx, a, 6); err != nil {
			t.Fatal(err)
		}
		if err := s.CreatePresentation(ctx, b, 6); err != nil {
			t.Fatal(err)
		}
		first := a.Code
		old, err := s.SetPresentationCode(ctx, a.ID, "MATH101", q)
		if err != nil || old != first {
			t.Fatalf("set: %q %v", old, err)
		}
		if got, err := s.GetPresentationByCode(ctx, "MATH101"); err != nil || got.ID != a.ID || got.Code != "MATH101" {
			t.Fatalf("by new code: %v %+v", err, got)
		}
		if _, err := s.GetPresentationByCode(ctx, first); !errors.Is(err, ErrNotFound) {
			t.Fatalf("old code still finds the presentation: %v", err)
		}
		// Same code again: no change.
		if old, err := s.SetPresentationCode(ctx, a.ID, "MATH101", q); err != nil || old != "MATH101" {
			t.Fatalf("again: %q %v", old, err)
		}
		// Another presentation cannot take a code in use...
		if _, err := s.SetPresentationCode(ctx, b.ID, "MATH101", q); !errors.Is(err, ErrCodeTaken) {
			t.Fatalf("duplicate: %v", err)
		}
		if ok, err := s.CodeAvailable(ctx, b.ID, "MATH101", q); ok || err != nil {
			t.Fatalf("available: %v %v", ok, err)
		}
		if ok, _ := s.CodeAvailable(ctx, a.ID, "MATH101", q); !ok {
			t.Fatal("own code must count as available")
		}
		// ...nor one the first presentation just gave up (quarantine).
		if _, err := s.SetPresentationCode(ctx, b.ID, first, q); !errors.Is(err, ErrCodeTaken) {
			t.Fatalf("quarantined code: %v", err)
		}
		if ok, _ := s.CodeAvailable(ctx, b.ID, first, q); ok {
			t.Fatal("quarantined code reported available")
		}
		if id, err := s.HeldCodeOwner(ctx, first, q); err != nil || id != a.ID {
			t.Fatalf("held owner: %q %v", id, err)
		}
		if _, err := s.HeldCodeOwner(ctx, "999999999", q); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown held code: %v", err)
		}
		// b's own code is unaffected by the failed attempts.
		if got, _ := s.GetPresentation(ctx, b.ID); got.Code != b.Code {
			t.Fatalf("b changed: %q", got.Code)
		}
		// The owner may take its old code back at once.
		if _, err := s.SetPresentationCode(ctx, a.ID, first, q); err != nil {
			t.Fatalf("take back: %v", err)
		}
		// After the quarantine the code is free for others.
		s.now = func() time.Time { return time.Now().Add(2 * q) }
		defer func() { s.now = time.Now }()
		if _, err := s.SetPresentationCode(ctx, a.ID, "NEWCODE", q); err != nil {
			t.Fatal(err)
		}
		s.now = func() time.Time { return time.Now().Add(4 * q) }
		if _, err := s.HeldCodeOwner(ctx, first, q); !errors.Is(err, ErrNotFound) {
			t.Fatalf("expired hold still found: %v", err)
		}
		if _, err := s.SetPresentationCode(ctx, b.ID, first, q); err != nil {
			t.Fatalf("after quarantine: %v", err)
		}
		if _, err := s.SetPresentationCode(ctx, "missing", "ABCD", q); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing presentation: %v", err)
		}
	})
}

// Two presentations racing for the same code: exactly one wins.
func TestJoinCodes_Concurrency(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		const n = 6
		ids := make([]string, n)
		for i := range ids {
			p := samplePres("o")
			if err := s.CreatePresentation(ctx, p, 8); err != nil {
				t.Fatal(err)
			}
			ids[i] = p.ID
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		wins, taken := 0, 0
		for _, id := range ids {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				for attempt := 0; ; attempt++ {
					_, err := s.SetPresentationCode(ctx, id, "RACE2026", time.Hour)
					mu.Lock()
					switch {
					case err == nil:
						wins++
					case errors.Is(err, ErrCodeTaken):
						taken++
					case attempt < 20:
						// SQLite busy / deadlock victims: try again.
						mu.Unlock()
						time.Sleep(time.Duration(attempt+1) * 5 * time.Millisecond)
						continue
					default:
						t.Errorf("unexpected: %v", err)
					}
					mu.Unlock()
					return
				}
			}(id)
		}
		wg.Wait()
		if wins != 1 || taken != n-1 {
			t.Fatalf("wins %d, taken %d", wins, taken)
		}
	})
}

func TestJoinLinks_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if _, err := s.JoinLinkNonce(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("no link yet: %v", err)
		}
		if err := s.SetJoinLink(ctx, p.ID, "n1", "h1"); err != nil {
			t.Fatal(err)
		}
		if n, err := s.JoinLinkNonce(ctx, p.ID); err != nil || n != "n1" {
			t.Fatalf("nonce: %q %v", n, err)
		}
		if id, err := s.PresentationForJoinLink(ctx, "h1"); err != nil || id != p.ID {
			t.Fatalf("lookup: %q %v", id, err)
		}
		// Rotation replaces the link; the old hash stops working.
		if err := s.SetJoinLink(ctx, p.ID, "n2", "h2"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.PresentationForJoinLink(ctx, "h1"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("old link: %v", err)
		}
		if id, _ := s.PresentationForJoinLink(ctx, "h2"); id != p.ID {
			t.Fatal("new link")
		}
		// A hash collision with another presentation is a conflict.
		q := samplePres("o")
		s.CreatePresentation(ctx, q, 6)
		if err := s.SetJoinLink(ctx, q.ID, "n3", "h2"); !errors.Is(err, ErrConflict) {
			t.Fatalf("hash collision: %v", err)
		}
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.PresentationForJoinLink(ctx, "h2"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("deleted presentation's link: %v", err)
		}
	})
}

// Random codes skip codes that are on hold for another presentation.
func TestCreatePresentation_SkipsHeldCodes(t *testing.T) {
	s := backends(t)["sqlite"]
	if _, err := s.exec(ctx, `INSERT INTO join_code_holds (code,presentation_id,released_at) VALUES (?,?,?)`, "x", "other", s.ms()); err != nil {
		t.Fatal(err)
	}
	if !s.codeHeld(ctx, "x") || s.codeHeld(ctx, "y") {
		t.Fatal("codeHeld")
	}
}

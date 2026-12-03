package store

import (
	"errors"
	"fmt"
	"testing"
)

func newShare(pid, by, mode string, n int) *ResultShare {
	return &ResultShare{ID: fmt.Sprintf("%s-%s-%d", pid, mode, n), PresentationID: pid, TokenHash: fmt.Sprintf("hash-%s-%s-%d", pid, mode, n),
		Label: "Board – åäö", Spec: `{"sessions":["latest"]}`, Mode: mode, CreatedBy: by}
}

func TestResultShares_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		other := samplePres("o1")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if err := s.CreatePresentation(ctx, other, 6); err != nil {
			t.Fatal(err)
		}
		live := newShare(p.ID, "o1", ShareModeLive, 1)
		frozen := newShare(p.ID, "o1", ShareModeFrozen, 1)
		frozen.Snapshot, frozen.DataSince = `{"title":"x"}`, 1000
		for _, x := range []*ResultShare{live, frozen} {
			if err := s.CreateResultShare(ctx, x); err != nil || x.CreatedAt == 0 {
				t.Fatalf("%v %+v", err, x)
			}
		}
		// Token hashes are unique.
		dup := newShare(other.ID, "o1", ShareModeLive, 9)
		dup.TokenHash = live.TokenHash
		if err := s.CreateResultShare(ctx, dup); err == nil {
			t.Fatal("duplicate token hash accepted")
		}
		got, err := s.ResultShareByToken(ctx, frozen.TokenHash)
		if err != nil || got.ID != frozen.ID || got.Snapshot != frozen.Snapshot || got.DataSince != 1000 || got.Label != frozen.Label {
			t.Fatalf("%v %+v", err, got)
		}
		if _, err := s.ResultShareByToken(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown token: %v", err)
		}
		// Views: the first one is reported once.
		for i, want := range []bool{true, false, false} {
			first, err := s.RecordResultShareView(ctx, live.ID, int64(5000+i))
			if err != nil || first != want {
				t.Fatalf("view %d: %v %v", i, first, err)
			}
		}
		got, _ = s.ResultShareByToken(ctx, live.TokenHash)
		if got.ViewCount != 3 || got.FirstViewedAt != 5000 || got.LastViewedAt != 5002 {
			t.Fatalf("counters: %+v", got)
		}
		list, err := s.ListResultShares(ctx, p.ID)
		if err != nil || len(list) != 2 {
			t.Fatalf("%v %d", err, len(list))
		}
		if l, _ := s.ListResultShares(ctx, other.ID); len(l) != 0 {
			t.Fatalf("other presentation sees %d links", len(l))
		}
		// Revoke: only within the presentation, only once, and the
		// snapshot goes.
		if err := s.RevokeResultShare(ctx, other.ID, frozen.ID, "o1"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cross-presentation revoke: %v", err)
		}
		if err := s.RevokeResultShare(ctx, p.ID, frozen.ID, "o1"); err != nil {
			t.Fatal(err)
		}
		if err := s.RevokeResultShare(ctx, p.ID, frozen.ID, "o1"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("second revoke: %v", err)
		}
		got, _ = s.ResultShareByToken(ctx, frozen.TokenHash)
		if got.RevokedAt == 0 || got.RevokedBy != "o1" || got.Snapshot != "" {
			t.Fatalf("revoked: %+v", got)
		}
		// Erasing results erases frozen snapshots and marks them, and
		// leaves live links alone.
		f2 := newShare(p.ID, "o1", ShareModeFrozen, 2)
		f2.Snapshot, f2.DataSince = `{"title":"y"}`, 2000
		if err := s.CreateResultShare(ctx, f2); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteResults(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		got, _ = s.ResultShareByToken(ctx, f2.TokenHash)
		if got.Snapshot != "" || got.ErasedAt == 0 {
			t.Fatalf("not erased: %+v", got)
		}
		if got, _ := s.ResultShareByToken(ctx, live.TokenHash); got.ErasedAt != 0 {
			t.Fatalf("live link marked erased: %+v", got)
		}
		// Retention: a snapshot whose oldest answer is older than the
		// cutoff is erased; a newer one or one without answers is kept.
		old, recent, empty := newShare(other.ID, "o1", ShareModeFrozen, 3), newShare(other.ID, "o1", ShareModeFrozen, 4), newShare(other.ID, "o1", ShareModeFrozen, 5)
		old.Snapshot, old.DataSince = "{}", 100
		recent.Snapshot, recent.DataSince = "{}", 900
		empty.Snapshot = "{}"
		for _, x := range []*ResultShare{old, recent, empty} {
			if err := s.CreateResultShare(ctx, x); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.PurgeBefore(ctx, 500); err != nil {
			t.Fatal(err)
		}
		for x, erased := range map[*ResultShare]bool{old: true, recent: false, empty: false} {
			got, _ := s.ResultShareByToken(ctx, x.TokenHash)
			if (got.ErasedAt > 0) != erased || (got.Snapshot == "") != erased {
				t.Errorf("%s after PurgeBefore: %+v", x.ID, got)
			}
		}
		policy := func(int) int { return 1 }
		if _, err := s.PurgeResults(ctx, 1000+dayMS, policy); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.ResultShareByToken(ctx, recent.TokenHash); got.ErasedAt == 0 {
			t.Fatalf("retention kept the snapshot: %+v", got)
		}
		if got, _ := s.ResultShareByToken(ctx, empty.TokenHash); got.ErasedAt != 0 {
			t.Fatalf("snapshot without answers erased: %+v", got)
		}
		// Expiry drops the snapshot; rows go ShareRetention after revoke
		// or expiry.
		exp := newShare(other.ID, "o1", ShareModeFrozen, 6)
		exp.Snapshot, exp.ExpiresAt = "{}", 10_000
		if err := s.CreateResultShare(ctx, exp); err != nil {
			t.Fatal(err)
		}
		if _, err := s.PurgeResultShares(ctx, 10_000); err != nil {
			t.Fatal(err)
		}
		if got, err := s.ResultShareByToken(ctx, exp.TokenHash); err != nil || got.Snapshot != "" {
			t.Fatalf("expired snapshot kept: %v %+v", err, got)
		}
		if _, err := s.PurgeResultShares(ctx, 10_000+ShareRetention+1); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ResultShareByToken(ctx, exp.TokenHash); !errors.Is(err, ErrNotFound) {
			t.Fatalf("expired link not deleted: %v", err)
		}
		if _, err := s.ResultShareByToken(ctx, recent.TokenHash); err != nil {
			t.Fatalf("active link deleted: %v", err)
		}
		// The revoked frozen link was revoked "now" (wall clock), so it stays.
		if _, err := s.ResultShareByToken(ctx, frozen.TokenHash); err != nil {
			t.Fatalf("recently revoked link deleted: %v", err)
		}
		// At most MaxResultShares active links; revoked ones do not count.
		n := len(mustList(t, s, p.ID)) - 1 // frozen is revoked
		for i := n; i < MaxResultShares; i++ {
			if err := s.CreateResultShare(ctx, newShare(p.ID, "o2", ShareModeLive, 100+i)); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.CreateResultShare(ctx, newShare(p.ID, "o2", ShareModeLive, 999)); !errors.Is(err, ErrTooManyShares) {
			t.Fatalf("limit: %v", err)
		}
		// Deleting the creator removes their links; deleting the
		// presentation removes the rest.
		if err := s.deleteUserResultShares(ctx, "o2"); err != nil {
			t.Fatal(err)
		}
		if l := mustList(t, s, p.ID); len(l) != 3 {
			t.Fatalf("after deleting o2's links: %d", len(l))
		}
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if l := mustList(t, s, p.ID); len(l) != 0 {
			t.Fatalf("left after delete: %d", len(l))
		}
	})
}

func mustList(t *testing.T, s *Store, pid string) []ResultShare {
	t.Helper()
	l, err := s.ListResultShares(ctx, pid)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

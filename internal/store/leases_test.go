package store

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLeases(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		ctx := context.Background()
		base := time.UnixMilli(1_700_000_000_000)
		var clock atomic.Int64
		clock.Store(base.UnixMilli())
		s.now = func() time.Time { return time.UnixMilli(clock.Load()) }
		advance := func(d time.Duration) { clock.Add(d.Milliseconds()) }
		ttl := 10 * time.Second

		if _, err := s.GetLease(ctx, "p1"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unleased: %v", err)
		}
		// Fresh acquire inserts epoch 1.
		l, ok, err := s.AcquireLease(ctx, "p1", "a", "http://a:8080", ttl)
		if err != nil || !ok || l.Epoch != 1 || l.NodeID != "a" {
			t.Fatalf("acquire: %+v %v %v", l, ok, err)
		}
		// Re-acquire by the holder keeps the epoch and extends.
		advance(time.Second)
		l, ok, err = s.AcquireLease(ctx, "p1", "a", "http://a:8080", ttl)
		if err != nil || !ok || l.Epoch != 1 || l.ExpiresAt != clock.Load()+ttl.Milliseconds() {
			t.Fatalf("re-acquire: %+v %v %v", l, ok, err)
		}
		// Another node sees the holder.
		l, ok, err = s.AcquireLease(ctx, "p1", "b", "http://b:8080", ttl)
		if err != nil || ok || l.NodeID != "a" || l.Addr != "http://a:8080" {
			t.Fatalf("held elsewhere: %+v %v %v", l, ok, err)
		}
		if !l.Live(time.UnixMilli(clock.Load())) {
			t.Fatal("lease should be live")
		}
		// Renew keeps it alive past the original expiry.
		advance(8 * time.Second)
		held, err := s.RenewLeases(ctx, "a", "http://a2:8080", ttl)
		if err != nil || len(held) != 1 || held[0] != "p1" {
			t.Fatalf("renew: %v %v", held, err)
		}
		advance(8 * time.Second)
		if _, ok, _ := s.AcquireLease(ctx, "p1", "b", "http://b:8080", ttl); ok {
			t.Fatal("renewed lease was taken over")
		}
		if l, _ := s.GetLease(ctx, "p1"); l.Addr != "http://a2:8080" {
			t.Fatalf("renew did not update addr: %+v", l)
		}
		// An expired lease nobody took over is recovered by its holder's
		// next renewal (a database hiccup must not drop the session), with
		// the same epoch.
		before, _ := s.GetLease(ctx, "p1")
		advance(11 * time.Second)
		held, err = s.RenewLeases(ctx, "a", "http://a2:8080", ttl)
		if err != nil || len(held) != 1 || held[0] != "p1" {
			t.Fatalf("renew after a missed interval: %v %v", held, err)
		}
		if l, _ := s.GetLease(ctx, "p1"); l.Epoch != before.Epoch || !l.Live(time.UnixMilli(clock.Load())) {
			t.Fatalf("recovered lease: %+v (was %+v)", l, before)
		}
		// Expiry: b takes over and the epoch increases.
		advance(11 * time.Second)
		l, ok, err = s.AcquireLease(ctx, "p1", "b", "http://b:8080", ttl)
		if err != nil || !ok || l.Epoch != 2 || l.NodeID != "b" {
			t.Fatalf("takeover: %+v %v %v", l, ok, err)
		}
		// a's renew no longer reports p1; its release does nothing.
		held, err = s.RenewLeases(ctx, "a", "http://a:8080", ttl)
		if err != nil || len(held) != 0 {
			t.Fatalf("renew after loss: %v %v", held, err)
		}
		if err := s.ReleaseLease(ctx, "p1", "a"); err != nil {
			t.Fatal(err)
		}
		if l, _ := s.GetLease(ctx, "p1"); l.NodeID != "b" || !l.Live(time.UnixMilli(clock.Load())) {
			t.Fatalf("foreign release changed the lease: %+v", l)
		}
		leases, err := s.LiveLeases(ctx)
		if err != nil || len(leases) != 1 || leases[0].NodeID != "b" {
			t.Fatalf("live leases: %+v %v", leases, err)
		}
		// A released lease is never renewed, not even by its last holder.
		if err := s.ReleaseLease(ctx, "p1", "b"); err != nil {
			t.Fatal(err)
		}
		if held, err := s.RenewLeases(ctx, "b", "http://b:8080", ttl); err != nil || len(held) != 0 {
			t.Fatalf("renewed a released lease: %v %v", held, err)
		}
		// Released by the holder, it is free at once; a takes it with a new epoch.
		if leases, _ := s.LiveLeases(ctx); len(leases) != 0 {
			t.Fatalf("released lease still listed: %+v", leases)
		}
		l, ok, err = s.AcquireLease(ctx, "p1", "a", "http://a:8080", ttl)
		if err != nil || !ok || l.Epoch != 3 {
			t.Fatalf("acquire after release: %+v %v %v", l, ok, err)
		}
		// The holder re-acquiring its own expired lease bumps the epoch too.
		advance(11 * time.Second)
		l, ok, err = s.AcquireLease(ctx, "p1", "a", "http://a:8080", ttl)
		if err != nil || !ok || l.Epoch != 4 {
			t.Fatalf("own expired: %+v %v %v", l, ok, err)
		}
	})
}

func TestLeaseRace(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		ctx := context.Background()
		for round := 0; round < 5; round++ {
			pres := "race" + string(rune('a'+round))
			var wg sync.WaitGroup
			var winners atomic.Int32
			owners := make([]string, 6)
			for i := range owners {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					node := "n" + string(rune('0'+i))
					l, ok, err := s.AcquireLease(ctx, pres, node, "http://"+node, 5*time.Second)
					if err != nil {
						t.Errorf("acquire %s: %v", node, err)
						return
					}
					if ok {
						winners.Add(1)
					}
					owners[i] = l.NodeID
				}(i)
			}
			wg.Wait()
			if winners.Load() != 1 {
				t.Fatalf("round %d: %d winners", round, winners.Load())
			}
			for _, o := range owners {
				if o != owners[0] {
					t.Fatalf("round %d: nodes disagree on the owner: %v", round, owners)
				}
			}
		}
	})
}

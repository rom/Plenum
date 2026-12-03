package store

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSchedules_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ScheduleOf(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("no schedule: %v", err)
		}
		x := &Schedule{PresentationID: p.ID, Spec: `{"a":1}`, CreatedBy: "o1"}
		if err := s.SaveSchedule(ctx, x); err != nil || x.Version != 1 || x.ID == "" {
			t.Fatalf("%v %+v", err, x)
		}
		id := x.ID
		// Occurrences of version 1: one scheduled, one opened.
		o1 := &Occurrence{ScheduleID: id, PresentationID: p.ID, Key: 1000, Version: 1, StartsAt: 1000, EndsAt: 2000, RemindAt: 500}
		o2 := &Occurrence{ScheduleID: id, PresentationID: p.ID, Key: 3000, Version: 1, StartsAt: 3000}
		for _, o := range []*Occurrence{o1, o2} {
			if ok, err := s.InsertOccurrence(ctx, o); !ok || err != nil {
				t.Fatalf("insert: %v %v", ok, err)
			}
		}
		// The same key again is ignored, whatever the other fields say.
		dup := &Occurrence{ScheduleID: id, PresentationID: p.ID, Key: 1000, Version: 1, StartsAt: 1111}
		if ok, err := s.InsertOccurrence(ctx, dup); ok || err != nil {
			t.Fatalf("duplicate: %v %v", ok, err)
		}
		got, err := s.GetOccurrence(ctx, id, 1000)
		if err != nil || got.ID != o1.ID || got.StartsAt != 1000 || got.Status != OccScheduled {
			t.Fatalf("%v %+v", err, got)
		}
		if _, err := s.GetOccurrence(ctx, id, 42); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Reminders.
		due, err := s.DueReminders(ctx, 600, 10)
		if err != nil || len(due) != 1 || due[0].ID != o1.ID {
			t.Fatalf("%v %+v", err, due)
		}
		for i, want := range []bool{true, false} {
			if ok, err := s.ClaimReminder(ctx, o1.ID, 600); ok != want || err != nil {
				t.Fatalf("reminder claim %d: %v %v", i, ok, err)
			}
		}
		if due, _ := s.DueReminders(ctx, 600, 10); len(due) != 0 {
			t.Fatal("reminder due twice")
		}
		// Open o2: claim, then mark open.
		if ok, err := s.ClaimOccurrence(ctx, o2, "n1", 3000, 0); !ok || err != nil {
			t.Fatalf("claim: %v %v", ok, err)
		}
		if ok, _ := s.ClaimOccurrence(ctx, o2, "n2", 3001, 0); ok {
			t.Fatal("claimed twice")
		}
		// A stale claim can be taken over.
		if ok, err := s.ClaimOccurrence(ctx, o2, "n2", 9000, 5000); !ok || err != nil || o2.ClaimedBy != "n2" {
			t.Fatalf("takeover: %v %v", ok, err)
		}
		if ok, _ := s.MarkOccurrenceOpen(ctx, o2.ID, "n1", o2.ID, 9001); ok {
			t.Fatal("old claimer marked it open")
		}
		if ok, err := s.MarkOccurrenceOpen(ctx, o2.ID, "n2", o2.ID, 9001); !ok || err != nil {
			t.Fatalf("open: %v %v", ok, err)
		}
		cur, err := s.CurrentOccurrences(ctx, []string{p.ID, "nope"})
		if err != nil || cur[p.ID].ID != o2.ID || len(cur) != 1 {
			t.Fatalf("current: %v %+v", err, cur)
		}
		list, err := s.OccurrencesWithStatus(ctx, 10000, 10, OccScheduled, OccOpen)
		if err != nil || len(list) != 2 {
			t.Fatalf("%v %+v", err, list)
		}
		// Editing bumps the version and drops version-1 occurrences that
		// have not opened; the open one stays.
		x2 := &Schedule{PresentationID: p.ID, Spec: `{"a":2}`, AnchorPresentation: "other"}
		if err := s.SaveSchedule(ctx, x2); err != nil || x2.ID != id || x2.Version != 2 || x2.Spec != `{"a":2}` || x2.CreatedBy != "o1" {
			t.Fatalf("%v %+v", err, x2)
		}
		if _, err := s.GetOccurrence(ctx, id, 1000); !errors.Is(err, ErrNotFound) {
			t.Fatal("stale occurrence kept")
		}
		if o, err := s.GetOccurrence(ctx, id, 3000); err != nil || o.Status != OccOpen || o.SessionID != o2.ID {
			t.Fatalf("%v %+v", err, o)
		}
		// A late writer with the old version: its row can never open and
		// is cleaned up.
		late := &Occurrence{ScheduleID: id, PresentationID: p.ID, Key: 5000, Version: 1, StartsAt: 5000}
		if ok, _ := s.InsertOccurrence(ctx, late); !ok {
			t.Fatal("late insert")
		}
		if ok, _ := s.ClaimOccurrence(ctx, late, "n1", 6000, 0); ok {
			t.Fatal("stale version claimed")
		}
		if err := s.DeleteStaleOccurrences(ctx, id, 2); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetOccurrence(ctx, id, 5000); !errors.Is(err, ErrNotFound) {
			t.Fatal("stale not deleted")
		}
		// Paused schedules cannot open anything.
		o3 := &Occurrence{ScheduleID: id, PresentationID: p.ID, Key: 7000, Version: 2, StartsAt: 7000}
		s.InsertOccurrence(ctx, o3)
		if err := s.SetSchedulePaused(ctx, id, true); err != nil {
			t.Fatal(err)
		}
		if ok, _ := s.ClaimOccurrence(ctx, o3, "n1", 8000, 0); ok {
			t.Fatal("claimed while paused")
		}
		s.SetSchedulePaused(ctx, id, false)
		if err := s.SetSchedulePaused(ctx, "nope", true); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Status moves are exactly-once.
		if ok, _ := s.MoveOccurrence(ctx, o3.ID, OccScheduled, OccSkipped, 1); !ok {
			t.Fatal("skip")
		}
		if ok, _ := s.MoveOccurrence(ctx, o3.ID, OccScheduled, OccMissed, 1); ok {
			t.Fatal("moved from the wrong status")
		}
		if ok, _ := s.MoveOccurrence(ctx, o2.ID, OccOpen, OccClosed, 12345); !ok {
			t.Fatal("close")
		}
		if o, _ := s.GetOccurrence(ctx, id, 3000); o.ClosedAt != 12345 {
			t.Fatalf("%+v", o)
		}
		if l, _ := s.OccurrencesOf(ctx, id, 0, 8000, 10); len(l) != 2 || l[0].Key != 3000 {
			t.Fatalf("%+v", l)
		}
		if l, _ := s.RecentOccurrences(ctx, id, 8000, 1); len(l) != 1 || l[0].Key != 7000 {
			t.Fatalf("%+v", l)
		}
		all, err := s.ListSchedules(ctx)
		if err != nil || len(all) != 1 || all[0].AnchorPresentation != "other" {
			t.Fatalf("%v %+v", err, all)
		}
		// Recipients.
		r := &ScheduleRecipient{ScheduleID: id, PresentationID: p.ID, Email: " Ann@Example.org ", Lang: "sv"}
		if ok, err := s.AddScheduleRecipient(ctx, r); !ok || err != nil || r.Email != "ann@example.org" {
			t.Fatalf("%v %v %+v", ok, err, r)
		}
		if ok, err := s.AddScheduleRecipient(ctx, &ScheduleRecipient{ScheduleID: id, PresentationID: p.ID, Email: "ANN@example.org"}); ok || err != nil {
			t.Fatalf("duplicate recipient: %v %v", ok, err)
		}
		if err := s.MarkRecipientInvited(ctx, r.ID, 77); err != nil {
			t.Fatal(err)
		}
		if g, err := s.ScheduleRecipient(ctx, r.ID); err != nil || g.InvitedAt != 77 || g.Lang != "sv" {
			t.Fatalf("%v %+v", err, g)
		}
		if _, err := s.ScheduleRecipient(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if l, _ := s.ScheduleRecipients(ctx, id); len(l) != 1 {
			t.Fatalf("%+v", l)
		}
		if err := s.DeleteScheduleRecipient(ctx, "other", r.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("deleted through another schedule")
		}
		if err := s.DeleteScheduleRecipient(ctx, id, r.ID); err != nil {
			t.Fatal(err)
		}
		// Deleting the presentation deletes everything.
		s.AddScheduleRecipient(ctx, &ScheduleRecipient{ScheduleID: id, PresentationID: p.ID, Email: "b@example.org"})
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ScheduleOf(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("schedule kept")
		}
		if l, _ := s.ScheduleRecipients(ctx, id); len(l) != 0 {
			t.Fatal("recipients kept")
		}
		if l, _ := s.OccurrencesOf(ctx, id, 0, 1<<50, 10); len(l) != 0 {
			t.Fatal("occurrences kept")
		}
		if err := s.DeleteSchedule(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

func TestSchedules_RecipientLimit(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		for i := 0; i < MaxScheduleRecipients; i++ {
			if _, err := s.AddScheduleRecipient(ctx, &ScheduleRecipient{ScheduleID: "s1", PresentationID: "p1", Email: fmt.Sprintf("r%d@example.org", i)}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.AddScheduleRecipient(ctx, &ScheduleRecipient{ScheduleID: "s1", PresentationID: "p1", Email: "one-more@example.org"}); !errors.Is(err, ErrTooManyRecipients) {
			t.Fatalf("limit: %v", err)
		}
	})
}

// TestSchedules_ConcurrentExactlyOnce runs many concurrent "schedulers"
// (separate connection pools, as separate nodes would have) that all
// create the same occurrences and race to open them: every occurrence
// exists once and is opened by exactly one of them.
func TestSchedules_ConcurrentExactlyOnce(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		x := &Schedule{PresentationID: "p-conc", Spec: `{}`}
		if err := s.SaveSchedule(ctx, x); err != nil {
			t.Fatal(err)
		}
		const nodes, occs = 8, 20
		var created, claimed, reminded atomic.Int64
		var wg sync.WaitGroup
		for n := 0; n < nodes; n++ {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				node := fmt.Sprintf("n%d", n)
				for k := 0; k < occs; k++ {
					o := &Occurrence{ScheduleID: x.ID, PresentationID: x.PresentationID, Key: int64(k * 1000), Version: x.Version, StartsAt: int64(k * 1000), RemindAt: 1}
					ok, err := s.InsertOccurrence(ctx, o)
					if err != nil && !retryable(err) {
						t.Errorf("insert: %v", err)
						return
					}
					if ok {
						created.Add(1)
					}
				}
				for k := 0; k < occs; k++ {
					o, err := s.GetOccurrence(ctx, x.ID, int64(k*1000))
					if err != nil {
						t.Errorf("get: %v", err)
						return
					}
					for attempt := 0; attempt < 5; attempt++ {
						ok, err := s.ClaimOccurrence(ctx, o, node, 1, 0)
						if err != nil && retryable(err) {
							continue
						}
						if ok {
							claimed.Add(1)
						}
						break
					}
					for attempt := 0; attempt < 5; attempt++ {
						ok, err := s.ClaimReminder(ctx, o.ID, 1)
						if err != nil && retryable(err) {
							continue
						}
						if ok {
							reminded.Add(1)
						}
						break
					}
				}
			}(n)
		}
		wg.Wait()
		if created.Load() != occs || claimed.Load() != occs || reminded.Load() != occs {
			t.Fatalf("created %d, claimed %d, reminded %d; want %d each", created.Load(), claimed.Load(), reminded.Load(), occs)
		}
		if l, _ := s.OccurrencesOf(ctx, x.ID, 0, 1<<50, 100); len(l) != occs {
			t.Fatalf("%d rows", len(l))
		}
	})
}

// TestSchedules_ConcurrentCreate: two editors saving the first definition
// at once end up with one schedule.
func TestSchedules_ConcurrentCreate(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		var wg sync.WaitGroup
		errs := make(chan error, 6)
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				var err error
				for attempt := 0; attempt < 5; attempt++ {
					if err = s.SaveSchedule(ctx, &Schedule{PresentationID: "p-race", Spec: fmt.Sprint(i)}); err == nil || !retryable(err) {
						break
					}
				}
				errs <- err
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		all, _ := s.ListSchedules(ctx)
		if len(all) != 1 || all[0].Version != 6 {
			t.Fatalf("%+v", all)
		}
	})
}

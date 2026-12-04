package store

import (
	"testing"
)

func startOp(pres, pid, slide string, round int, at int64) PutCountdownStart {
	return PutCountdownStart{C: CountdownStart{PresentationID: pres, ParticipantID: pid, SlideID: slide, Round: round, StartedAt: at}}
}

func countdowns(t *testing.T, s *Store, pres string) []CountdownStart {
	t.Helper()
	r, err := s.LoadResults(ctx, pres)
	if err != nil {
		t.Fatal(err)
	}
	return r.Countdowns
}

func TestCountdownStarts_FirstStartWins(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		// The first start is stored; a later start of the same countdown
		// (a reload, a replayed write) is ignored and is not an error.
		if err := s.Apply(ctx, []Op{startOp("p", "u1", "s1", 0, 1000)}); err != nil {
			t.Fatal(err)
		}
		if err := s.Apply(ctx, []Op{startOp("p", "u1", "s1", 0, 9000), Atomic{startOp("p", "u1", "s1", 0, 9500)}}); err != nil {
			t.Fatal(err)
		}
		// Another round, another participant, slide and presentation are
		// separate countdowns.
		if err := s.Apply(ctx, []Op{
			startOp("p", "u1", "s1", 1, 2000),
			startOp("p", "u2", "s1", 0, 3000),
			startOp("p", "u1", "s2", 0, 4000),
			startOp("other", "u1", "s1", 0, 5000),
		}); err != nil {
			t.Fatal(err)
		}
		got := countdowns(t, s, "p")
		want := []CountdownStart{
			{PresentationID: "p", ParticipantID: "u1", SlideID: "s1", Round: 0, StartedAt: 1000},
			{PresentationID: "p", ParticipantID: "u1", SlideID: "s1", Round: 1, StartedAt: 2000},
			{PresentationID: "p", ParticipantID: "u2", SlideID: "s1", Round: 0, StartedAt: 3000},
			{PresentationID: "p", ParticipantID: "u1", SlideID: "s2", Round: 0, StartedAt: 4000},
		}
		if len(got) != len(want) {
			t.Fatalf("got %+v", got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("row %d: got %+v, want %+v", i, got[i], want[i])
			}
		}
	})
}

func TestCountdownStarts_ErasedWithResults(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner := newUser("cd@x.se", "presenter")
		if err := s.CreateUser(ctx, owner); err != nil {
			t.Fatal(err)
		}
		mk := func() string {
			p := samplePres(owner.ID)
			if err := s.CreatePresentation(ctx, p, 6); err != nil {
				t.Fatal(err)
			}
			return p.ID
		}
		def, held, erased, deleted := mk(), mk(), mk(), mk()
		const now = 100 * dayMS
		for _, id := range []string{def, held, erased, deleted} {
			if err := s.Apply(ctx, []Op{startOp(id, "old", "s", 0, now-20*dayMS), startOp(id, "new", "s", 0, now-dayMS)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.CreateHold(ctx, &LegalHold{ID: "cd-h", TargetType: HoldPresentation, TargetID: held, Reason: "r"}); err != nil {
			t.Fatal(err)
		}
		// Retention removes starts older than the cutoff, except under a
		// legal hold.
		if _, err := s.PurgeResults(ctx, now, func(int) int { return 15 }); err != nil {
			t.Fatal(err)
		}
		if c := countdowns(t, s, def); len(c) != 1 || c[0].ParticipantID != "new" {
			t.Fatalf("retention: %+v", c)
		}
		if c := countdowns(t, s, held); len(c) != 2 {
			t.Fatalf("held presentation lost starts: %+v", c)
		}
		// Erasing results (also by an approved erasure request) and deleting
		// the presentation remove all of them; others stay.
		if err := s.DeleteResults(ctx, erased); err != nil {
			t.Fatal(err)
		}
		if err := s.DeletePresentation(ctx, deleted); err != nil {
			t.Fatal(err)
		}
		if len(countdowns(t, s, erased)) != 0 || len(countdowns(t, s, deleted)) != 0 {
			t.Fatal("erasure left countdown starts")
		}
		if len(countdowns(t, s, def)) != 1 {
			t.Fatal("another presentation's starts must stay")
		}
		// The global purge (PurgeBefore) removes old starts everywhere.
		if _, err := s.PurgeBefore(ctx, now); err != nil {
			t.Fatal(err)
		}
		if len(countdowns(t, s, def)) != 0 || len(countdowns(t, s, held)) != 0 {
			t.Fatal("PurgeBefore left old countdown starts")
		}
	})
}

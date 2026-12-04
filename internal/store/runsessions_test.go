package store

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestRunSessions_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		if l, err := s.ListRunSessions(ctx, "p"); err != nil || len(l) != 0 {
			t.Fatalf("empty list %v %v", l, err)
		}
		a := &RunSession{PresentationID: "p", StartedAt: 100}
		if err := s.CreateRunSession(ctx, a); err != nil || a.Seq != 1 || a.ID == "" || a.CreatedAt == 0 {
			t.Fatalf("create %+v %v", a, err)
		}
		b := &RunSession{ID: "fixed", PresentationID: "p", StartedAt: 200, Label: "Run två – Åbo", Cohort: "Vår 2027"}
		if err := s.CreateRunSession(ctx, b); err != nil || b.Seq != 2 {
			t.Fatalf("create %+v %v", b, err)
		}
		other := &RunSession{PresentationID: "q", StartedAt: 1}
		if err := s.CreateRunSession(ctx, other); err != nil || other.Seq != 1 {
			t.Fatalf("sequence is per presentation: %+v %v", other, err)
		}
		a.EndedAt, a.Closed, a.Label = 150, true, "Pilot"
		if err := s.UpdateRunSession(ctx, a); err != nil {
			t.Fatal(err)
		}
		// An update that changes nothing still succeeds (MySQL reports 0 rows).
		if err := s.UpdateRunSession(ctx, a); err != nil {
			t.Fatal(err)
		}
		l, err := s.ListRunSessions(ctx, "p")
		if err != nil || len(l) != 2 || l[0].Label != "Pilot" || !l[0].Closed || l[0].EndedAt != 150 || l[1].Cohort != "Vår 2027" || l[1].Label != b.Label {
			t.Fatalf("list %+v %v", l, err)
		}
	})
}

func TestRunSessions_NegativeUnknown(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		r := &RunSession{PresentationID: "p", StartedAt: 1}
		if err := s.CreateRunSession(ctx, r); err != nil {
			t.Fatal(err)
		}
		// IDOR: the id of another presentation's session is not found.
		if err := s.UpdateRunSession(ctx, &RunSession{ID: r.ID, PresentationID: "other"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cross-presentation update: %v", err)
		}
		if err := s.UpdateRunSession(ctx, &RunSession{ID: "nope", PresentationID: "p"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown: %v", err)
		}
		dup := &RunSession{ID: r.ID, PresentationID: "p"}
		if err := s.CreateRunSession(ctx, dup); err == nil {
			t.Fatal("duplicate id accepted")
		}
	})
}

func TestRunSessions_SizeLimit(t *testing.T) {
	s := backends(t)["sqlite"]
	tx, _ := s.db.Begin()
	for i := 1; i <= MaxRunSessions; i++ {
		if _, err := tx.Exec(`INSERT INTO presentation_sessions (`+runSessionCols+`) VALUES (?,?,?,?,?,?,?,?,?)`,
			model.NewID(), "p", i, "", "", 0, 0, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	if err := s.CreateRunSession(ctx, &RunSession{PresentationID: "p"}); !errors.Is(err, ErrTooManySessions) {
		t.Fatalf("limit: %v", err)
	}
}

func TestRunSessions_Concurrency(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs <- s.CreateRunSession(ctx, &RunSession{PresentationID: "p"})
			}()
		}
		wg.Wait()
		close(errs)
		ok := 0
		for err := range errs {
			if err == nil {
				ok++
			}
		}
		l, _ := s.ListRunSessions(ctx, "p")
		seen := map[int]bool{}
		for _, r := range l {
			if seen[r.Seq] {
				t.Fatalf("duplicate seq %d", r.Seq)
			}
			seen[r.Seq] = true
		}
		if len(l) != ok || ok == 0 {
			t.Fatalf("created %d, listed %d", ok, len(l))
		}
	})
}

func TestRunSessions_ResilienceClosed(t *testing.T) {
	s := backends(t)["sqlite"]
	s.Close()
	if _, err := s.ListRunSessions(ctx, "p"); err == nil {
		t.Fatal("list on closed store")
	}
	if err := s.CreateRunSession(ctx, &RunSession{PresentationID: "p"}); err == nil {
		t.Fatal("create on closed store")
	}
	if err := s.UpdateRunSession(ctx, &RunSession{PresentationID: "p", ID: "x"}); err == nil {
		t.Fatal("update on closed store")
	}
}

func TestRunSessions_LogicErasedAndPurged(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		for _, r := range []*RunSession{
			{PresentationID: "p", StartedAt: 10, EndedAt: 20},
			{PresentationID: "p", StartedAt: 30, EndedAt: 0}, // still open: kept by the purge
			{PresentationID: "q", StartedAt: 10, EndedAt: 5000},
		} {
			if err := s.CreateRunSession(ctx, r); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.PurgeBefore(ctx, 1000); err != nil {
			t.Fatal(err)
		}
		if l, _ := s.ListRunSessions(ctx, "p"); len(l) != 1 || l[0].Seq != 2 {
			t.Fatalf("purge kept %+v", l)
		}
		if l, _ := s.ListRunSessions(ctx, "q"); len(l) != 1 {
			t.Fatal("purge removed a session that ended after the cutoff")
		}
		if err := s.DeleteResults(ctx, "p"); err != nil {
			t.Fatal(err)
		}
		if l, _ := s.ListRunSessions(ctx, "p"); len(l) != 0 {
			t.Fatal("erase results kept sessions")
		}
		if l, _ := s.ListRunSessions(ctx, "q"); len(l) != 1 {
			t.Fatal("erase must be scoped to the presentation")
		}
	})
}

// TestRunSessions_RegressionMigrationBackfill opens a database at the
// previous schema version with answers, then upgrades it: every
// presentation with answers gets one session spanning them.
func TestRunSessions_RegressionMigrationBackfill(t *testing.T) {
	old := migrations
	defer func() { migrations = old }()
	dsn := "file:" + filepath.Join(t.TempDir(), "m.db")
	// Stop just before the analytics migration; later migrations (for
	// example the revision column) do not exist yet either.
	at := -1
	for i, m := range old {
		if len(m) > 0 && len(runSessionsMigration) > 0 && &m[0] == &runSessionsMigration[0] {
			at = i
		}
	}
	if at < 0 {
		t.Fatal("runSessionsMigration not registered")
	}
	migrations = old[:at]
	s, err := Open(ctx, "sqlite", dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	u := newUser("o@example.com", "presenter")
	// Raw insert with the user columns of that schema version.
	if _, err := s.exec(ctx, `INSERT INTO users (id,email,name,role,password_hash,totp_secret,totp_last,mfa_enabled,oidc_subject,disabled,failed_logins,locked_until,created_at,last_login) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, u.Email, u.Name, u.Role, "", "", 0, 0, "", 0, 0, 0, 1, 0); err != nil {
		t.Fatal(err)
	}
	mk := func(title string) *model.Presentation {
		// Raw insert with the columns of that schema version.
		p := &model.Presentation{ID: model.NewID(), OwnerID: u.ID, Title: title}
		if _, err := s.exec(ctx, `INSERT INTO presentations (id,owner_id,title,code,doc,created_at,updated_at,archived) VALUES (?,?,?,?,?,?,?,?)`,
			p.ID, p.OwnerID, title, "c"+p.ID[:6], "{}", 1, 1, 0); err != nil {
			t.Fatal(err)
		}
		return p
	}
	withAnswers, withWords, empty := mk("A"), mk("B"), mk("C")
	if err := s.Apply(ctx, []Op{
		PutResponse{Response{PresentationID: withAnswers.ID, SlideID: "s", ParticipantID: "x", CreatedAt: 500}},
		PutResponse{Response{PresentationID: withAnswers.ID, SlideID: "s", Round: 1, ParticipantID: "x", CreatedAt: 900}},
	}); err != nil {
		t.Fatal(err)
	}
	// Raw insert: text entries of that schema version have no tag column.
	if _, err := s.exec(ctx, `INSERT INTO text_entries (id,presentation_id,slide_id,round,participant_id,body,status,created_at) VALUES (?,?,?,?,?,?,?,?)`,
		"e", withWords.ID, "w", 0, "y", "hej", StatusVisible, 700); err != nil {
		t.Fatal(err)
	}
	s.Close()
	migrations = old
	s, err = Open(ctx, "sqlite", dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	l, _ := s.ListRunSessions(ctx, withAnswers.ID)
	if len(l) != 1 || l[0].ID != withAnswers.ID || l[0].Seq != 1 || l[0].StartedAt != 500 || l[0].EndedAt != 900 || l[0].Closed {
		t.Fatalf("backfill %+v", l)
	}
	if l, _ := s.ListRunSessions(ctx, withWords.ID); len(l) != 1 || l[0].StartedAt != 700 {
		t.Fatalf("backfill from entries %+v", l)
	}
	if l, _ := s.ListRunSessions(ctx, empty.ID); len(l) != 0 {
		t.Fatal("presentation without answers got a session")
	}
	// New sessions continue the sequence.
	next := &RunSession{PresentationID: withAnswers.ID, StartedAt: 1000}
	if err := s.CreateRunSession(ctx, next); err != nil || next.Seq != 2 {
		t.Fatalf("next %+v %v", next, err)
	}
}

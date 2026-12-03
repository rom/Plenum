package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/auditchain"
	"github.com/rom/plenum/internal/model"
)

func walk(t *testing.T, s *Store) []auditchain.Entry {
	t.Helper()
	var out []auditchain.Entry
	if err := s.WalkAudit(ctx, 1, 0, func(e auditchain.Entry) error { out = append(out, e); return nil }); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAuditChain_Concurrency(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		const writers, per = 16, 25
		var wg sync.WaitGroup
		errs := make(chan error, writers*per)
		for w := 0; w < writers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for i := 0; i < per; i++ {
					if err := s.AppendAudit(ctx, &AuditEvent{ID: model.NewID(), Action: "x", ActorID: fmt.Sprint(w), Detail: fmt.Sprint(i)}); err != nil {
						errs <- err
					}
				}
			}(w)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		all := walk(t, s)
		if len(all) != writers*per {
			t.Fatalf("got %d entries", len(all))
		}
		if b := auditchain.Verify(all, auditchain.Genesis); b != nil {
			t.Fatal(b)
		}
		st, err := s.VerifyAuditChain(ctx)
		if err != nil || !st.OK || st.Entries != writers*per || st.HeadSeq != writers*per || st.Purged {
			t.Fatalf("%+v %v", st, err)
		}
	})
}

func TestAuditChain_SecurityTamperDetected(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		seq  int64
	}{
		{"modify", `UPDATE audit_log SET detail='{"forged":true}' WHERE seq=4`, 4},
		{"delete middle", `DELETE FROM audit_log WHERE seq=6`, 7},
		{"delete newest", `DELETE FROM audit_log WHERE seq=10`, 9},
		{"reorder", `UPDATE audit_log SET seq=99 WHERE seq=3`, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			each(t, func(t *testing.T, s *Store) {
				for i := 0; i < 10; i++ {
					s.AppendAudit(ctx, &AuditEvent{ID: fmt.Sprintf("e%d", i), Action: "a"})
				}
				if _, err := s.exec(ctx, tc.sql); err != nil {
					t.Fatal(err)
				}
				st, err := s.VerifyAuditChain(ctx)
				if err != nil || st.OK || st.Break.Seq != tc.seq {
					t.Fatalf("%+v %v", st.Break, err)
				}
			})
		})
	}
}

func TestAuditChain_LogicBackfillLegacyRows(t *testing.T) {
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, "legacy.db")
	s, err := Open(ctx, "sqlite", dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Rows written by an older binary have no chain.
	tx, _ := s.db.Begin()
	for i := 0; i < 2500; i++ {
		if _, err := tx.Exec(`INSERT INTO audit_log (id,ts,actor_id,actor,action,target_type,target_id,ip,outcome,detail) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("old%05d", i), 1000+i%7, "", "", "legacy", "", "", "", "ok", ""); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	s.Close()
	s, err = Open(ctx, "sqlite", dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.AppendAudit(ctx, &AuditEvent{ID: "new", Action: "x", TS: 1})
	all := walk(t, s)
	if len(all) != 2501 || all[2500].ID != "new" {
		t.Fatalf("%d", len(all))
	}
	for i := 1; i < 2500; i++ {
		if all[i].TS < all[i-1].TS || (all[i].TS == all[i-1].TS && all[i].ID < all[i-1].ID) {
			t.Fatal("legacy rows must be chained in (ts, id) order")
		}
	}
	if b := auditchain.Verify(all, auditchain.Genesis); b != nil {
		t.Fatal(b)
	}
}

func TestAuditPurge_LogicPrefixAndHolds(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		for i := 0; i < 10; i++ {
			target := "t"
			if i == 4 {
				target = "held-user"
			}
			s.AppendAudit(ctx, &AuditEvent{ID: fmt.Sprintf("e%d", i), TS: int64(100 + i), Action: "a", TargetID: target})
		}
		s.CreateHold(ctx, &LegalHold{ID: "h1", TargetType: HoldUser, TargetID: "held-user", Reason: "r"})
		n, err := s.PurgeAuditBefore(ctx, 108)
		if err != nil || n != 4 {
			t.Fatalf("held entry must stop the purge: %d %v", n, err)
		}
		s.ReleaseHold(ctx, "h1", "admin", "done")
		if n, _ := s.PurgeAuditBefore(ctx, 108); n != 4 {
			t.Fatalf("after release: %d", n)
		}
		st, _ := s.VerifyAuditChain(ctx)
		if !st.OK || !st.Purged || st.FirstSeq != 9 || st.Entries != 2 {
			t.Fatalf("%+v", st)
		}
		// Everything old: the table empties but the head survives.
		s.PurgeAuditBefore(ctx, 1<<50)
		s.AppendAudit(ctx, &AuditEvent{ID: "next", Action: "a"})
		all := walk(t, s)
		if len(all) != 1 || all[0].Seq != 11 || all[0].PrevHash == auditchain.Genesis {
			t.Fatalf("%+v", all)
		}
	})
}

func TestHolds_Logic(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner := newUser("o@x.se", "presenter")
		s.CreateUser(ctx, owner)
		p := samplePres(owner.ID)
		s.CreatePresentation(ctx, p, 6)
		if h, _ := s.PresentationHeld(ctx, p.ID); h {
			t.Fatal("held before any hold")
		}
		s.CreateHold(ctx, &LegalHold{ID: "h1", TargetType: HoldUser, TargetID: owner.ID, Reason: "case", CaseRef: "C-1", CreatedBy: "a"})
		if h, _ := s.PresentationHeld(ctx, p.ID); !h {
			t.Fatal("owner hold must cover presentations")
		}
		if h, _ := s.UserHeld(ctx, owner.ID); !h {
			t.Fatal("user hold")
		}
		if err := s.CreateHold(ctx, &LegalHold{ID: "h1", TargetType: HoldUser, TargetID: "x"}); !errors.Is(err, ErrConflict) {
			t.Fatal(err)
		}
		if err := s.ReleaseHold(ctx, "h1", "a", "closed"); err != nil {
			t.Fatal(err)
		}
		if err := s.ReleaseHold(ctx, "h1", "a", "again"); !errors.Is(err, ErrNotFound) {
			t.Fatal("double release")
		}
		active, _ := s.ListHolds(ctx, false)
		all, _ := s.ListHolds(ctx, true)
		if len(active) != 0 || len(all) != 1 || all[0].ReleaseReason != "closed" {
			t.Fatalf("%+v %+v", active, all)
		}
		if _, err := s.GetHold(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

func seedResults(t *testing.T, s *Store, pid string, at int64) {
	t.Helper()
	err := s.Apply(ctx, []Op{
		PutParticipant{Participant{PresentationID: pid, ID: "p1", Nickname: "N", CreatedAt: at}},
		PutResponse{Response{PresentationID: pid, SlideID: "s", ParticipantID: "p1", Answer: model.Answer{Choices: []string{"a"}}, CreatedAt: at}},
		PutEntry{Entry{ID: pid + "e", PresentationID: pid, SlideID: "s", ParticipantID: "p1", Body: "hi", Status: StatusVisible, CreatedAt: at}},
		PutQuestion{Question{ID: pid + "q", PresentationID: pid, ParticipantID: "p1", Body: "?", Status: StatusVisible, CreatedAt: at}},
		SetVote{V: QAVote{QuestionID: pid + "q", ParticipantID: "p1", PresentationID: pid}, On: true},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func remaining(t *testing.T, s *Store, pid string) int {
	r, err := s.LoadResults(ctx, pid)
	if err != nil {
		t.Fatal(err)
	}
	return len(r.Responses) + len(r.Entries) + len(r.Participants) + len(r.Questions) + len(r.Votes)
}

func TestPurgeResults_LogicOverridesAndHolds(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner := newUser("o@x.se", "presenter")
		heldOwner := newUser("h@x.se", "presenter")
		s.CreateUser(ctx, owner)
		s.CreateUser(ctx, heldOwner)
		mk := func(o string) string {
			p := samplePres(o)
			if err := s.CreatePresentation(ctx, p, 6); err != nil {
				t.Fatal(err)
			}
			return p.ID
		}
		def, short, forever, long, heldP, heldByOwner := mk(owner.ID), mk(owner.ID), mk(owner.ID), mk(owner.ID), mk(owner.ID), mk(heldOwner.ID)
		const now = 100 * dayMS
		for _, id := range []string{def, short, forever, long, heldP, heldByOwner} {
			seedResults(t, s, id, now-20*dayMS) // 20 days old
		}
		s.SetRetention(ctx, short, 10, "u")
		s.SetRetention(ctx, forever, RetentionForever, "u")
		s.SetRetention(ctx, long, 30, "u")
		s.CreateHold(ctx, &LegalHold{ID: "h1", TargetType: HoldPresentation, TargetID: heldP, Reason: "r"})
		s.CreateHold(ctx, &LegalHold{ID: "h2", TargetType: HoldUser, TargetID: heldOwner.ID, Reason: "r"})
		policy := func(o int) int {
			switch {
			case o == RetentionInherit:
				return 15
			case o < 0:
				return 0
			}
			return o
		}
		n, err := s.PurgeResults(ctx, now, policy)
		if err != nil || n != 10 {
			t.Fatalf("removed %d: %v", n, err)
		}
		want := map[string]int{def: 0, short: 0, forever: 5, long: 5, heldP: 5, heldByOwner: 5}
		for id, w := range want {
			if got := remaining(t, s, id); got != w {
				t.Errorf("%s: %d rows left, want %d", id, got, w)
			}
		}
		// Boundary: a row exactly at the cutoff is kept, one ms older is not.
		edge := mk(owner.ID)
		seedResults(t, s, edge, now-15*dayMS)
		if s.PurgeResults(ctx, now, policy); remaining(t, s, edge) != 5 {
			t.Fatal("row at the cutoff must be kept")
		}
		if s.PurgeResults(ctx, now+1, policy); remaining(t, s, edge) != 0 {
			t.Fatal("row older than the cutoff must go")
		}
		// No global retention: only overrides purge.
		s.ReleaseHold(ctx, "h1", "a", "x")
		if n, _ := s.PurgeResults(ctx, now+100*dayMS, func(o int) int {
			if o > 0 {
				return o
			}
			return 0
		}); n != 5 || remaining(t, s, long) != 0 || remaining(t, s, heldP) != 5 {
			t.Fatalf("override-only purge removed %d", n)
		}
		if _, err := s.GetRetention(ctx, "none"); err != nil {
			t.Fatal(err)
		}
		s.SetRetention(ctx, short, RetentionInherit, "u")
		if d, _ := s.GetRetention(ctx, short); d != RetentionInherit {
			t.Fatal("inherit removes the override")
		}
	})
}

func TestTrash_Logic(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner := newUser("o@x.se", "presenter")
		s.CreateUser(ctx, owner)
		p := samplePres(owner.ID)
		s.CreatePresentation(ctx, p, 6)
		s.SetRetention(ctx, p.ID, 5, owner.ID)
		if err := s.TrashPresentation(ctx, &TrashItem{TargetID: p.ID, OwnerID: owner.ID, Label: "T", PurgeAt: 500}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetPresentation(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("trashed presentation must be hidden")
		}
		if _, err := s.GetPresentationByCode(ctx, p.Code); !errors.Is(err, ErrNotFound) {
			t.Fatal("trashed presentation joinable")
		}
		if l, _ := s.ListPresentations(ctx, owner.ID); len(l) != 0 {
			t.Fatal("listed")
		}
		if l, _ := s.ListOwnedAll(ctx, owner.ID); len(l) != 1 {
			t.Fatal("DSAR must see trashed presentations")
		}
		if _, err := s.GetPresentationAny(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if l, _ := s.ListTrash(ctx, owner.ID); len(l) != 1 || l[0].Label != "T" {
			t.Fatalf("%+v", l)
		}
		if l, _ := s.DueTrash(ctx, 499); len(l) != 0 {
			t.Fatal("not due yet")
		}
		if l, _ := s.DueTrash(ctx, 500); len(l) != 1 {
			t.Fatal("due")
		}
		if err := s.RestoreTrash(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetPresentation(ctx, p.ID); err != nil {
			t.Fatal("restored presentation visible again")
		}
		if err := s.RestoreTrash(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Users: disabled while trashed, restored to their previous state.
		u := newUser("u@x.se", "presenter")
		s.CreateUser(ctx, u)
		s.CreateSession(ctx, &Session{ID: "s1", UserID: u.ID, ExpiresAt: 1 << 50})
		if err := s.TrashUser(ctx, &TrashItem{TargetID: u.ID, Label: u.Email, PurgeAt: 1}); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.GetUser(ctx, u.ID); !got.Disabled {
			t.Fatal("trashed user must be disabled")
		}
		if _, err := s.GetSession(ctx, "s1"); !errors.Is(err, ErrNotFound) {
			t.Fatal("sessions must end")
		}
		if l, _ := s.ListTrash(ctx, ""); len(l) != 1 || l[0].TargetType != HoldUser {
			t.Fatalf("%+v", l)
		}
		s.RestoreTrash(ctx, u.ID)
		if got, _ := s.GetUser(ctx, u.ID); got.Disabled {
			t.Fatal("restore re-enables")
		}
		if err := s.TrashUser(ctx, &TrashItem{TargetID: "missing"}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Hard delete forgets the trash entry and the override.
		s.TrashPresentation(ctx, &TrashItem{TargetID: p.ID, OwnerID: owner.ID})
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetTrash(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("trash entry left behind")
		}
		if m, _ := s.ListRetention(ctx); len(m) != 0 {
			t.Fatal("retention left behind")
		}
	})
}

func TestRequests_LogicFourEyes(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		r := &DeletionRequest{ID: "r1", Action: "user.delete", TargetType: "user", TargetID: "u9", RequestedBy: "a1", ExpiresAt: 1000}
		if err := s.CreateRequest(ctx, r); err != nil {
			t.Fatal(err)
		}
		if got, err := s.PendingRequest(ctx, "user.delete", "u9", 999); err != nil || got.ID != "r1" {
			t.Fatal(err)
		}
		if _, err := s.PendingRequest(ctx, "user.delete", "u9", 1000); !errors.Is(err, ErrNotFound) {
			t.Fatal("expired request must not count as pending")
		}
		if err := s.DecideRequest(ctx, "r1", "a1", RequestApproved, 10, true); !errors.Is(err, ErrNotFound) {
			t.Fatal("requester approved their own request")
		}
		if err := s.DecideRequest(ctx, "r1", "a2", RequestCancelled, 10, false); !errors.Is(err, ErrNotFound) {
			t.Fatal("someone else cancelled")
		}
		if err := s.DecideRequest(ctx, "r1", "a2", RequestApproved, 1000, true); !errors.Is(err, ErrNotFound) {
			t.Fatal("approved after expiry")
		}
		// Concurrent approvals: exactly one wins.
		var wg sync.WaitGroup
		var mu sync.Mutex
		wins := 0
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				if s.DecideRequest(ctx, "r1", fmt.Sprintf("b%d", i), RequestApproved, 10, true) == nil {
					mu.Lock()
					wins++
					mu.Unlock()
				}
			}(i)
		}
		wg.Wait()
		if wins != 1 {
			t.Fatalf("%d winners", wins)
		}
		got, _ := s.GetRequest(ctx, "r1")
		if got.Status != RequestApproved || got.DecidedAt != 10 {
			t.Fatalf("%+v", got)
		}
		s.CreateRequest(ctx, &DeletionRequest{ID: "r2", Action: "results.erase", TargetID: "p", RequestedBy: "a1", ExpiresAt: 50})
		if n, _ := s.ExpireRequests(ctx, 50); n != 1 {
			t.Fatal("expire")
		}
		pending, _ := s.ListRequests(ctx, false)
		all, _ := s.ListRequests(ctx, true)
		if len(pending) != 0 || len(all) != 2 {
			t.Fatal(len(pending), len(all))
		}
		if _, err := s.GetRequest(ctx, "zz"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

func TestDSARQueries_Logic(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		a, b := newUser("a@x.se", "presenter"), newUser("b@x.se", "presenter")
		s.CreateUser(ctx, a)
		s.CreateUser(ctx, b)
		pa, pb := samplePres(a.ID), samplePres(b.ID)
		s.CreatePresentation(ctx, pa, 6)
		s.CreatePresentation(ctx, pb, 6)
		s.PutGrant(ctx, &Grant{PresentationID: pa.ID, UserID: b.ID, Role: "viewer", GrantedBy: a.ID})
		s.PutGrant(ctx, &Grant{PresentationID: pb.ID, UserID: a.ID, Role: "editor", GrantedBy: b.ID})
		third := newUser("c@x.se", "presenter")
		s.CreateUser(ctx, third)
		s.PutGrant(ctx, &Grant{PresentationID: pb.ID, UserID: third.ID, Role: "viewer", GrantedBy: b.ID})
		gs, err := s.ListGrantRefs(ctx, a.ID)
		if err != nil || len(gs) != 2 {
			t.Fatalf("%+v %v", gs, err)
		}
		for _, g := range gs {
			if g.UserID == third.ID {
				t.Fatal("grants between other people leaked")
			}
		}
		s.CreateSession(ctx, &Session{ID: "s", UserID: a.ID, ExpiresAt: 5, UserAgent: "UA", CSRF: "secret"})
		ss, _ := s.ListUserSessions(ctx, a.ID)
		if len(ss) != 1 || ss[0].UserAgent != "UA" {
			t.Fatal(ss)
		}
		s.AppendAudit(ctx, &AuditEvent{ID: "1", ActorID: a.ID, Action: "x"})
		s.AppendAudit(ctx, &AuditEvent{ID: "2", ActorID: b.ID, TargetID: a.ID, Action: "y"})
		s.AppendAudit(ctx, &AuditEvent{ID: "3", ActorID: b.ID, TargetID: b.ID, Action: "z"})
		evs, _ := s.ListAuditAbout(ctx, a.ID, 100)
		if len(evs) != 2 || evs[0].ID != "1" {
			t.Fatalf("%+v", evs)
		}
		seedResults(t, s, pa.ID, 10)
		s.Apply(ctx, []Op{PutResponse{Response{PresentationID: pa.ID, SlideID: "s", ParticipantID: "other", Answer: model.Answer{Choices: []string{"b"}}}}})
		d, err := s.LoadParticipantData(ctx, pa.ID, "p1")
		if err != nil || len(d.Responses) != 1 || len(d.Entries) != 1 || len(d.Questions) != 1 || len(d.Votes) != 1 || d.Nickname != "N" {
			t.Fatalf("%+v %v", d, err)
		}
	})
}

func TestCompliance_ResilienceClosedStore(t *testing.T) {
	s, err := Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "c.db"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	checks := []error{
		s.AppendAudit(ctx, &AuditEvent{ID: "x"}),
		s.initAuditChain(ctx),
		s.WalkAudit(ctx, 1, 5, func(auditchain.Entry) error { return nil }),
		s.CreateHold(ctx, &LegalHold{}),
		s.SetRetention(ctx, "p", 5, ""),
		s.SetRetention(ctx, "p", 0, ""),
		s.TrashPresentation(ctx, &TrashItem{}),
		s.RestoreTrash(ctx, "x"),
		s.CreateRequest(ctx, &DeletionRequest{}),
	}
	_, _, e1 := s.AuditHead(ctx)
	_, e2 := s.VerifyAuditChain(ctx)
	_, e3 := s.ListHolds(ctx, true)
	_, e4 := s.GetHold(ctx, "x")
	_, e5 := s.UserHeld(ctx, "x")
	_, e6 := s.PresentationHeld(ctx, "x")
	_, e7 := s.GetRetention(ctx, "x")
	_, e8 := s.PurgeResults(ctx, 1, func(int) int { return 1 })
	_, e9 := s.ListTrash(ctx, "")
	_, e10 := s.DueTrash(ctx, 1)
	_, e11 := s.GetRequest(ctx, "x")
	_, e12 := s.PendingRequest(ctx, "a", "b", 1)
	_, e13 := s.ListRequests(ctx, true)
	_, e14 := s.ExpireRequests(ctx, 1)
	_, e15 := s.ListUserSessions(ctx, "x")
	_, e16 := s.ListGrantRefs(ctx, "x")
	_, e17 := s.ListAuditAbout(ctx, "x", 1)
	_, e18 := s.LoadParticipantData(ctx, "p", "x")
	_, e19 := s.ListOwnedAll(ctx, "x")
	_, e20 := s.purgeAuditPrefix(ctx, 1)
	e21 := s.DecideRequest(ctx, "x", "y", RequestApproved, 1, true)
	e22 := s.TrashUser(ctx, &TrashItem{TargetID: "x"})
	_, e23 := s.ListRetention(ctx)
	checks = append(checks, e1, e2, e3, e4, e5, e6, e7, e8, e9, e10, e11, e12, e13, e14, e15, e16, e17, e18, e19, e20, e21, e22, e23)
	for i, err := range checks {
		if err == nil {
			t.Errorf("check %d: expected an error on a closed store", i)
		}
	}
}

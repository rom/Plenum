package store

import (
	"errors"
	"testing"
)

func TestLTI_Platforms(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := &LTIPlatform{ID: "p1", Name: "Moodle", Issuer: "https://moodle.example.org", ClientID: "c1", Deployments: []string{"1"},
			AuthURL: "https://moodle.example.org/auth", JWKSURL: "https://moodle.example.org/jwks", TokenURL: "https://moodle.example.org/token",
			InstructorAccess: LTIAccessEditor, Enabled: true}
		if err := s.CreateLTIPlatform(ctx, p); err != nil {
			t.Fatal(err)
		}
		dup := *p
		dup.ID = "p2"
		if err := s.CreateLTIPlatform(ctx, &dup); !errors.Is(err, ErrConflict) {
			t.Fatalf("duplicate issuer+client: %v", err)
		}
		dup.ClientID = "c2"
		if err := s.CreateLTIPlatform(ctx, &dup); err != nil {
			t.Fatal(err)
		}
		got, err := s.FindLTIPlatform(ctx, p.Issuer, "c1")
		if err != nil || got.ID != "p1" || got.Deployments[0] != "1" {
			t.Fatalf("find: %+v %v", got, err)
		}
		// Ambiguous without client id.
		if _, err := s.FindLTIPlatform(ctx, p.Issuer, ""); !errors.Is(err, ErrNotFound) {
			t.Fatalf("ambiguous: %v", err)
		}
		if _, err := s.FindLTIPlatform(ctx, "https://nope", ""); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown: %v", err)
		}
		if err := s.DeleteLTIPlatform(ctx, "p2"); err != nil {
			t.Fatal(err)
		}
		if got, err := s.FindLTIPlatform(ctx, p.Issuer, ""); err != nil || got.ID != "p1" {
			t.Fatalf("unique: %v", err)
		}
		p.Name = "Moodle 2"
		if err := s.UpdateLTIPlatform(ctx, p); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateLTIPlatform(ctx, &LTIPlatform{ID: "zz"}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		list, err := s.ListLTIPlatforms(ctx)
		if err != nil || len(list) != 1 || list[0].Name != "Moodle 2" {
			t.Fatalf("list: %+v %v", list, err)
		}
		if _, err := s.GetLTIPlatform(ctx, "zz"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

func TestLTI_KeysOnceStates(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		if err := s.PutLTIKey(ctx, &LTIKey{KID: "k1", Sealed: "s", PublicJWK: "{}", Status: LTIKeyActive, CreatedAt: 1}); err != nil {
			t.Fatal(err)
		}
		if err := s.PutLTIKey(ctx, &LTIKey{KID: "k2", Sealed: "s", PublicJWK: "{}", Status: LTIKeyActive}); err != nil {
			t.Fatal(err)
		}
		if err := s.RetireLTIKeys(ctx, "k2", 100); err != nil {
			t.Fatal(err)
		}
		keys, _ := s.ListLTIKeys(ctx)
		if len(keys) != 2 || keys[0].KID != "k2" || keys[1].Status != LTIKeyRetiring || keys[1].RetiredAt != 100 {
			t.Fatalf("keys: %+v", keys)
		}
		if n, err := s.PurgeLTIKeys(ctx, 101); err != nil || n != 1 {
			t.Fatalf("purge keys: %d %v", n, err)
		}
		// One-time values.
		if err := s.UseLTIOnce(ctx, "n1", 1000); err != nil {
			t.Fatal(err)
		}
		if err := s.UseLTIOnce(ctx, "n1", 1000); !errors.Is(err, ErrConflict) {
			t.Fatalf("replay: %v", err)
		}
		// States.
		type st struct{ Nonce string }
		if err := s.PutLTIState(ctx, "s1", st{"x"}, 1000); err != nil {
			t.Fatal(err)
		}
		var got st
		if err := s.GetLTIState(ctx, "s1", 2000, &got); !errors.Is(err, ErrNotFound) {
			t.Fatalf("expired state: %v", err)
		}
		if err := s.TakeLTIState(ctx, "s1", 10, &got); err != nil || got.Nonce != "x" {
			t.Fatalf("take: %v", err)
		}
		if err := s.TakeLTIState(ctx, "s1", 10, &got); !errors.Is(err, ErrNotFound) {
			t.Fatalf("take twice: %v", err)
		}
		_ = s.PutLTIState(ctx, "s2", st{}, 5)
		if n, err := s.PurgeLTI(ctx, 2000); err != nil || n != 2 {
			t.Fatalf("purge: %d %v", n, err)
		}
		if err := s.UseLTIOnce(ctx, "n1", 3000); err != nil {
			t.Fatalf("purged once reusable: %v", err)
		}
	})
}

func TestLTI_AccountsLinksLearners(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := &User{ID: "u1", Email: "t@example.org", Name: "T", Role: "presenter"}
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		if err := s.PutLTIAccount(ctx, "p1", "sub-hash", "u1"); err != nil {
			t.Fatal(err)
		}
		if err := s.PutLTIAccount(ctx, "p1", "sub-hash", "u1"); err != nil {
			t.Fatal(err)
		}
		if uid, err := s.GetLTIAccount(ctx, "p1", "sub-hash"); err != nil || uid != "u1" {
			t.Fatalf("account: %s %v", uid, err)
		}
		l := &LTILink{ID: "l1", PlatformID: "p1", ResourceLinkID: "rl", PresentationID: "pres", LineItemsURL: "https://x/li", Gradable: true}
		if err := s.PutLTILink(ctx, l); err != nil {
			t.Fatal(err)
		}
		l.Title = "Week 1"
		if err := s.PutLTILink(ctx, l); err != nil {
			t.Fatal(err)
		}
		links, _ := s.ListLTILinks(ctx, "pres")
		if len(links) != 1 || links[0].Title != "Week 1" || !links[0].Gradable {
			t.Fatalf("links: %+v", links)
		}
		if _, err := s.GetLTILink(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		le := &LTILearner{LinkID: "l1", ParticipantID: "pid1", PresentationID: "pres", PlatformID: "p1", UserSub: "sub1"}
		if err := s.TouchLTILearner(ctx, le); err != nil {
			t.Fatal(err)
		}
		le.Name = "Åsa"
		if err := s.TouchLTILearner(ctx, le); err != nil {
			t.Fatal(err)
		}
		_ = s.TouchLTILearner(ctx, &LTILearner{LinkID: "l1", ParticipantID: "pid2", PresentationID: "pres", PlatformID: "p1", UserSub: "sub2"})
		ls, _ := s.ListLTILearners(ctx, "pres")
		if len(ls) != 2 || ls[0].Name != "Åsa" || ls[0].Status != LTIGradeNone {
			t.Fatalf("learners: %+v", ls)
		}
		if err := s.SetLTIGrade(ctx, "l1", "pid1", LTIGradePending, 50, LTIGrade{ScoreGiven: 3, ScoreMaximum: 4}); err != nil {
			t.Fatal(err)
		}
		if err := s.SetLTIGrade(ctx, "l1", "nobody", LTIGradePending, 50, LTIGrade{}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		due, _ := s.DueLTIGrades(ctx, 49, 10)
		if len(due) != 0 {
			t.Fatal("not due yet")
		}
		due, _ = s.DueLTIGrades(ctx, 50, 10)
		if len(due) != 1 || due[0].Grade.ScoreGiven != 3 || due[0].UserSub != "sub1" {
			t.Fatalf("due: %+v", due)
		}
		if ok, err := s.ClaimLTIGrade(ctx, "l1", "pid1", 50, 500); !ok || err != nil {
			t.Fatalf("claim: %v %v", ok, err)
		}
		if ok, _ := s.ClaimLTIGrade(ctx, "l1", "pid1", 50, 500); ok {
			t.Fatal("claimed twice")
		}
		g, err := s.GetLTILearner(ctx, "l1", "pid1")
		if err != nil || g.NextAt != 500 {
			t.Fatalf("learner: %+v %v", g, err)
		}
		// Results erasure and retention take the learners along.
		if err := s.DeleteResults(ctx, "pres"); err != nil {
			t.Fatal(err)
		}
		if ls, _ := s.ListLTILearners(ctx, "pres"); len(ls) != 0 {
			t.Fatal("learners survived erasure")
		}
		_ = s.TouchLTILearner(ctx, &LTILearner{LinkID: "l1", ParticipantID: "pid3", PresentationID: "pres", PlatformID: "p1"})
		if _, err := s.PurgeBefore(ctx, s.ms()+1); err != nil {
			t.Fatal(err)
		}
		if ls, _ := s.ListLTILearners(ctx, "pres"); len(ls) != 0 {
			t.Fatal("learners survived retention")
		}
		// Deleting the user forgets its LTI identities; deleting the
		// platform its links.
		if err := s.DeleteUser(ctx, "u1"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetLTIAccount(ctx, "p1", "sub-hash"); !errors.Is(err, ErrNotFound) {
			t.Fatal("account link survived user deletion")
		}
		_ = s.CreateLTIPlatform(ctx, &LTIPlatform{ID: "p1", Issuer: "i", ClientID: "c"})
		if err := s.DeleteLTIPlatform(ctx, "p1"); err != nil {
			t.Fatal(err)
		}
		if links, _ := s.ListLTILinks(ctx, "pres"); len(links) != 0 {
			t.Fatal("links survived platform deletion")
		}
	})
}

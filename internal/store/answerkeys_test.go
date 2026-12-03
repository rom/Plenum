package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/rom/plenum/internal/model"
)

// failOp always fails (a row the database refuses).
type failOp struct{}

func (failOp) apply(context.Context, *sql.Tx, dialect) error { return errors.New("refused") }

func keyOp(pres, pid, key string, at int64) PutAnswerKey {
	return PutAnswerKey{K: AnswerKey{PresentationID: pres, ParticipantID: pid, Key: key, SlideID: "s1", Round: 1, CreatedAt: at}}
}

func TestAnswerKeys_Logic(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		resp := PutResponse{R: Response{PresentationID: "p", SlideID: "s1", Round: 1, ParticipantID: "u1", Answer: model.Answer{Choices: []string{"a"}}, CreatedAt: 10}}
		// An answer and its key are written together; writing them again
		// (a retry) changes nothing and is not an error.
		for i := 0; i < 2; i++ {
			if err := s.Apply(ctx, []Op{Atomic{resp, keyOp("p", "u1", "key-0000000000000001", 10)}}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Apply(ctx, []Op{keyOp("p", "u2", "key-0000000000000001", 20), keyOp("other", "u1", "key-0000000000000001", 20)}); err != nil {
			t.Fatal(err)
		}
		r, err := s.LoadResults(ctx, "p")
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Keys) != 2 || len(r.Responses) != 1 {
			t.Fatalf("%+v", r.Keys)
		}
		k := r.Keys[0]
		if k.ParticipantID != "u1" || k.Key != "key-0000000000000001" || k.SlideID != "s1" || k.Round != 1 || k.CreatedAt != 10 || k.PresentationID != "p" {
			t.Fatalf("%+v", k)
		}
		// Retention removes old keys with the answers; erasing results all.
		if _, err := s.PurgeBefore(ctx, 15); err != nil {
			t.Fatal(err)
		}
		if r, _ := s.LoadResults(ctx, "p"); len(r.Keys) != 1 || r.Keys[0].ParticipantID != "u2" {
			t.Fatalf("%+v", r.Keys)
		}
		if err := s.DeleteResults(ctx, "p"); err != nil {
			t.Fatal(err)
		}
		if r, _ := s.LoadResults(ctx, "p"); len(r.Keys) != 0 {
			t.Fatalf("%+v", r.Keys)
		}
		if r, _ := s.LoadResults(ctx, "other"); len(r.Keys) != 1 {
			t.Fatal("another presentation's keys must stay")
		}
	})
}

func TestApply_NegativeReportsFailedOps(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		ops := []Op{keyOp("p", "u1", "key-a000000000000001", 1), failOp{}, Atomic{keyOp("p", "u1", "key-b000000000000001", 1), failOp{}}, keyOp("p", "u1", "key-c000000000000001", 1)}
		err := s.Apply(ctx, ops)
		var ae *ApplyError
		if !errors.As(err, &ae) || len(ae.Failed) != 2 || ae.Failed[0] != 1 || ae.Failed[1] != 2 || ae.Total != 4 {
			t.Fatalf("%v", err)
		}
		if ae.Error() == "" || !errors.Is(err, ae.Err) {
			t.Fatal("error text and unwrap")
		}
		failed, ok := FailedOps(err, len(ops))
		if !ok || len(failed) != 2 {
			t.Fatal(failed, ok)
		}
		// The atomic unit failed as a whole: its key was not stored.
		r, _ := s.LoadResults(ctx, "p")
		got := map[string]bool{}
		for _, k := range r.Keys {
			got[k.Key] = true
		}
		if !got["key-a000000000000001"] || got["key-b000000000000001"] || !got["key-c000000000000001"] {
			t.Fatalf("%v", got)
		}
	})
	all, ok := FailedOps(errors.New("db down"), 3)
	if ok || len(all) != 3 || all[2] != 2 {
		t.Fatal(all, ok)
	}
}

func TestRetention_LogicAnswerKeysPurged(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner := newUser("keys@x.se", "presenter")
		s.CreateUser(ctx, owner)
		p := samplePres(owner.ID)
		s.CreatePresentation(ctx, p, 6)
		if err := s.Apply(ctx, []Op{keyOp(p.ID, "u1", "key-0000000000000001", 1)}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.PurgeResults(ctx, 10*dayMS, func(int) int { return 1 }); err != nil {
			t.Fatal(err)
		}
		if r, _ := s.LoadResults(ctx, p.ID); len(r.Keys) != 0 {
			t.Fatalf("%+v", r.Keys)
		}
	})
}

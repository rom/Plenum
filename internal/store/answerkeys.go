package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Durable answer receipts (see live/durable.go). Every answer a phone sends
// carries a client-generated idempotency key. The key is written in the same
// transaction as the answer itself, and the primary key makes it unique per
// participant, so a retry after a crash is recognised from the database:
// it is confirmed as saved and never applied twice.
var answerKeysMigration = []string{
	`CREATE TABLE answer_keys (
		presentation_id {KEY} NOT NULL,
		participant_id {KEY} NOT NULL,
		idem_key {KEY} NOT NULL,
		slide_id {KEY} NOT NULL,
		round {INT} NOT NULL,
		created_at {BIGINT} NOT NULL,
		PRIMARY KEY (presentation_id, participant_id, idem_key)
	){TABLEOPTS}`,
	`CREATE INDEX answer_keys_created ON answer_keys (created_at)`,
}

// AnswerKey records that the answer sent with an idempotency key is stored.
type AnswerKey struct {
	PresentationID string
	ParticipantID  string
	Key            string
	SlideID        string
	Round          int
	CreatedAt      int64
}

// PutAnswerKey stores an answer's idempotency key. A key that is already
// stored is left alone, so replaying the op is harmless.
type PutAnswerKey struct{ K AnswerKey }

func (o PutAnswerKey) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	k := o.K
	_, err := tx.ExecContext(ctx, d.rebind(d.insertIgnore("answer_keys",
		[]string{"presentation_id", "participant_id", "idem_key", "slide_id", "round", "created_at"})),
		k.PresentationID, k.ParticipantID, k.Key, k.SlideID, k.Round, k.CreatedAt)
	return err
}

// Atomic applies several ops as one unit: they always end up in the same
// transaction, also when a failed batch is retried op by op. An answer and
// its idempotency key are written as one Atomic, so the key can never be
// stored without the answer.
type Atomic []Op

func (g Atomic) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	for _, op := range g {
		if err := op.apply(ctx, tx, d); err != nil {
			return err
		}
	}
	return nil
}

// ApplyError is returned by Apply when some ops of a batch could not be
// written even on their own. Every op not listed in Failed is committed.
type ApplyError struct {
	Failed []int // indexes into the ops passed to Apply
	Total  int
	Err    error // the last failure
}

func (e *ApplyError) Error() string {
	return fmt.Sprintf("store: %d of %d writes failed: %v", len(e.Failed), e.Total, e.Err)
}

func (e *ApplyError) Unwrap() error { return e.Err }

// FailedOps returns which ops of a batch failed: the indexes listed by an
// *ApplyError, or every op for any other error. ok reports whether err was
// an *ApplyError (the other ops are known to be committed).
func FailedOps(err error, n int) (failed []int, ok bool) {
	var ae *ApplyError
	if errors.As(err, &ae) {
		return ae.Failed, true
	}
	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	return all, false
}

func (s *Store) loadAnswerKeys(ctx context.Context, pid string) ([]AnswerKey, error) {
	rows, err := s.query(ctx, `SELECT participant_id,idem_key,slide_id,round,created_at FROM answer_keys WHERE presentation_id=? ORDER BY created_at, idem_key`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AnswerKey
	for rows.Next() {
		k := AnswerKey{PresentationID: pid}
		if err := rows.Scan(&k.ParticipantID, &k.Key, &k.SlideID, &k.Round, &k.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

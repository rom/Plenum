package store

// Presentation sessions ("runs") for analytics over time.
//
// A session is one run of a presentation: it has a start and end time, an
// optional label and an optional cohort label. Answers are not tagged with
// a session; a response or text entry belongs to the latest session that
// started at or before the answer's time (the first session also takes
// anything older). A new session always follows a reset of all results, so
// answers of different sessions never share a round.

import (
	"context"
	"errors"

	"github.com/rom/plenum/internal/model"
)

// runSessionsMigration adds the presentation_sessions table and moves the
// existing results of every presentation into one session.
var runSessionsMigration = []string{
	`CREATE TABLE presentation_sessions (
		id {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		seq {INT} NOT NULL,
		label {TEXT} NOT NULL,
		cohort {TEXT} NOT NULL,
		started_at {BIGINT} NOT NULL,
		ended_at {BIGINT} NOT NULL,
		closed {BOOL} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX presentation_sessions_seq ON presentation_sessions (presentation_id, seq)`,
	runSessionsBackfill,
}

// runSessionsBackfill creates session 1 of every presentation that already
// has answers, spanning its first to its last answer. The presentation id
// doubles as the session id (both are random and the table is new).
const runSessionsBackfill = `INSERT INTO presentation_sessions
	(id, presentation_id, seq, label, cohort, started_at, ended_at, closed, created_at)
	SELECT p.id, p.id, 1, '', '',
		COALESCE((SELECT MIN(r.created_at) FROM responses r WHERE r.presentation_id=p.id),
			(SELECT MIN(e.created_at) FROM text_entries e WHERE e.presentation_id=p.id), p.created_at),
		COALESCE((SELECT MAX(r.created_at) FROM responses r WHERE r.presentation_id=p.id),
			(SELECT MAX(e.created_at) FROM text_entries e WHERE e.presentation_id=p.id), p.updated_at),
		0, p.updated_at
	FROM presentations p
	WHERE EXISTS (SELECT 1 FROM responses r WHERE r.presentation_id=p.id)
		OR EXISTS (SELECT 1 FROM text_entries e WHERE e.presentation_id=p.id)`

// MaxRunSessions bounds the sessions kept per presentation.
const MaxRunSessions = 1000

// ErrTooManySessions is returned when a presentation already has
// MaxRunSessions sessions.
var ErrTooManySessions = errors.New("too many sessions")

// RunSession is one run of a presentation. EndedAt is 0 while the session
// is current (open); Closed is set once its results were reset, so the next
// start begins a new session.
type RunSession struct {
	ID             string `json:"id"`
	PresentationID string `json:"-"`
	Seq            int    `json:"seq"`
	Label          string `json:"label"`
	Cohort         string `json:"cohort"`
	StartedAt      int64  `json:"started_at"`
	EndedAt        int64  `json:"ended_at"`
	Closed         bool   `json:"closed"`
	CreatedAt      int64  `json:"created_at"`
}

const runSessionCols = `id,presentation_id,seq,label,cohort,started_at,ended_at,closed,created_at`

// ListRunSessions returns the sessions of a presentation, oldest first.
func (s *Store) ListRunSessions(ctx context.Context, pid string) ([]RunSession, error) {
	rows, err := s.query(ctx, `SELECT `+runSessionCols+` FROM presentation_sessions WHERE presentation_id=? ORDER BY seq`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunSession
	for rows.Next() {
		var r RunSession
		var closed int
		if err := rows.Scan(&r.ID, &r.PresentationID, &r.Seq, &r.Label, &r.Cohort, &r.StartedAt, &r.EndedAt, &closed, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Closed = closed != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateRunSession appends a session to a presentation, assigning its id
// (if empty), sequence number and creation time. Concurrent creations are
// serialised by the unique (presentation, seq) index and retried.
func (s *Store) CreateRunSession(ctx context.Context, r *RunSession) error {
	if r.ID == "" {
		r.ID = model.NewID()
	}
	r.CreatedAt = s.ms()
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		var n, max int
		if err = s.queryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(seq),0) FROM presentation_sessions WHERE presentation_id=?`, r.PresentationID).Scan(&n, &max); err != nil {
			return err
		}
		if n >= MaxRunSessions {
			return ErrTooManySessions
		}
		r.Seq = max + 1
		_, err = s.exec(ctx, `INSERT INTO presentation_sessions (`+runSessionCols+`) VALUES (?,?,?,?,?,?,?,?,?)`,
			r.ID, r.PresentationID, r.Seq, r.Label, r.Cohort, r.StartedAt, r.EndedAt, b2i(r.Closed), r.CreatedAt)
		if err == nil || !s.d.isUniqueViolation(err) {
			return err
		}
	}
	return s.conflict(err)
}

// UpdateRunSession stores the label, cohort, times and closed flag of a
// session of the given presentation.
func (s *Store) UpdateRunSession(ctx context.Context, r *RunSession) error {
	res, err := s.exec(ctx, `UPDATE presentation_sessions SET label=?, cohort=?, started_at=?, ended_at=?, closed=? WHERE presentation_id=? AND id=?`,
		r.Label, r.Cohort, r.StartedAt, r.EndedAt, b2i(r.Closed), r.PresentationID, r.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	// MySQL reports changed rows only: an unchanged row still exists.
	var one int
	return notFound(s.queryRow(ctx, `SELECT 1 FROM presentation_sessions WHERE presentation_id=? AND id=?`, r.PresentationID, r.ID).Scan(&one))
}

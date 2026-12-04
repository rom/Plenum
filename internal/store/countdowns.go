package store

import (
	"context"
	"database/sql"
)

// Per-participant countdowns (see live/timer.go). In a self-paced survey a
// countdown that starts by itself runs per participant, from when the
// server first heard that the participant opened the slide. The start is
// stored here so that a restart, or another cluster node taking over the
// session, keeps the same deadline instead of giving the participant the
// full time again. The primary key makes the first start win: a repeated
// start of the same countdown (same slide round) is ignored.
//
// A start is participant data: it is deleted with the presentation's
// results (DeleteResults), by approved erasures and by the retention purge
// (by started_at, with the same legal-hold rules as answers).
var countdownStartsMigration = []string{
	`CREATE TABLE countdown_starts (
		presentation_id {KEY} NOT NULL,
		participant_id {KEY} NOT NULL,
		slide_id {KEY} NOT NULL,
		round {INT} NOT NULL,
		started_at {BIGINT} NOT NULL,
		PRIMARY KEY (presentation_id, participant_id, slide_id, round)
	){TABLEOPTS}`,
	`CREATE INDEX countdown_starts_started ON countdown_starts (started_at)`,
}

// CountdownStart is when a participant's own countdown on a slide started
// (server Unix milliseconds), in the slide's round.
type CountdownStart struct {
	PresentationID string
	ParticipantID  string
	SlideID        string
	Round          int
	StartedAt      int64
}

// PutCountdownStart stores the start of a countdown. The first start is
// kept: writing a start that is already stored (a replay, or a later start
// of the same countdown) changes nothing and is not an error.
type PutCountdownStart struct{ C CountdownStart }

func (o PutCountdownStart) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	c := o.C
	_, err := tx.ExecContext(ctx, d.rebind(d.insertIgnore("countdown_starts",
		[]string{"presentation_id", "participant_id", "slide_id", "round", "started_at"})),
		c.PresentationID, c.ParticipantID, c.SlideID, c.Round, c.StartedAt)
	return err
}

func (s *Store) loadCountdownStarts(ctx context.Context, pid string) ([]CountdownStart, error) {
	rows, err := s.query(ctx, `SELECT participant_id,slide_id,round,started_at FROM countdown_starts WHERE presentation_id=? ORDER BY started_at, participant_id, slide_id`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CountdownStart
	for rows.Next() {
		c := CountdownStart{PresentationID: pid}
		if err := rows.Scan(&c.ParticipantID, &c.SlideID, &c.Round, &c.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

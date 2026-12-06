package store

// Dashboard figures of many presentations at once: how many people and
// groups each is shared with and how many times it was run. A fixed number
// of grouped queries per 200 presentations, never one query per item.

import (
	"context"
	"strings"
)

// PresentationCounts are the dashboard figures of one presentation.
type PresentationCounts struct {
	// SharedUsers and SharedGroups count the people and groups the
	// presentation is shared with (not counting the owner).
	SharedUsers  int
	SharedGroups int
	// Runs is the number of sessions (runs) in the presentation's session
	// history: see runsessions.go. Rehearsals and demos are never stored
	// as sessions; erasing the results clears the history.
	Runs int
}

// countChunk bounds the ids in one IN list.
const countChunk = 200

// PresentationCounts returns the figures of the given presentations;
// presentations without shares or runs are absent from the map.
func (s *Store) PresentationCounts(ctx context.Context, ids []string) (map[string]PresentationCounts, error) {
	out := map[string]PresentationCounts{}
	err := inChunks(ids, func(in string, args []any) error {
		for _, q := range []struct {
			table string
			set   func(*PresentationCounts, int)
		}{
			{"presentation_access", func(c *PresentationCounts, n int) { c.SharedUsers = n }},
			{"presentation_group_access", func(c *PresentationCounts, n int) { c.SharedGroups = n }},
			{"presentation_sessions", func(c *PresentationCounts, n int) { c.Runs = n }},
		} {
			rows, err := s.query(ctx, `SELECT presentation_id, COUNT(*) FROM `+q.table+` WHERE presentation_id IN (`+in+`) GROUP BY presentation_id`, args...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id string
				var n int
				if err := rows.Scan(&id, &n); err != nil {
					rows.Close()
					return err
				}
				c := out[id]
				q.set(&c, n)
				out[id] = c
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// inChunks calls fn with the ids split into IN lists of at most countChunk.
func inChunks(ids []string, fn func(in string, args []any) error) error {
	for len(ids) > 0 {
		n := min(len(ids), countChunk)
		args := make([]any, n)
		for i, id := range ids[:n] {
			args[i] = id
		}
		ids = ids[n:]
		if err := fn(strings.TrimSuffix(strings.Repeat("?,", n), ","), args); err != nil {
			return err
		}
	}
	return nil
}

// ListRunSessionsOf returns the sessions of the given presentations,
// ordered by presentation and sequence.
func (s *Store) ListRunSessionsOf(ctx context.Context, ids []string) ([]RunSession, error) {
	var out []RunSession
	err := inChunks(ids, func(in string, args []any) error {
		rows, err := s.query(ctx, `SELECT `+runSessionCols+` FROM presentation_sessions WHERE presentation_id IN (`+in+`) ORDER BY presentation_id, seq`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r RunSession
			var closed int
			if err := rows.Scan(&r.ID, &r.PresentationID, &r.Seq, &r.Label, &r.Cohort, &r.StartedAt, &r.EndedAt, &closed, &r.CreatedAt); err != nil {
				return err
			}
			r.Closed = closed != 0
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// Activity is one stored answer or text entry, without its content: who
// answered which presentation when.
type Activity struct {
	PresentationID string
	ParticipantID  string
	CreatedAt      int64
}

// ListActivity returns the answers and text entries of the given
// presentations given at or after since (participant and time only).
func (s *Store) ListActivity(ctx context.Context, ids []string, since int64) ([]Activity, error) {
	var out []Activity
	err := inChunks(ids, func(in string, args []any) error {
		for _, table := range []string{"responses", "text_entries"} {
			rows, err := s.query(ctx, `SELECT presentation_id, participant_id, created_at FROM `+table+` WHERE presentation_id IN (`+in+`) AND created_at>=?`, append(args, since)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var a Activity
				if err := rows.Scan(&a.PresentationID, &a.ParticipantID, &a.CreatedAt); err != nil {
					rows.Close()
					return err
				}
				out = append(out, a)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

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
	for len(ids) > 0 {
		n := min(len(ids), countChunk)
		chunk := ids[:n]
		ids = ids[n:]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		in := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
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
				return nil, err
			}
			for rows.Next() {
				var id string
				var n int
				if err := rows.Scan(&id, &n); err != nil {
					rows.Close()
					return nil, err
				}
				c := out[id]
				q.set(&c, n)
				out[id] = c
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

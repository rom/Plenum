package store

import (
	"context"
	"encoding/json"
)

// AuditEntry is one tamper-evident audit record.
type AuditEntry struct {
	ID         int64           `json:"id"`
	TS         int64           `json:"ts"`
	ActorID    string          `json:"actor_id"`
	Actor      string          `json:"actor"`
	Action     string          `json:"action"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	IP         string          `json:"ip"`
	Outcome    string          `json:"outcome"`
	Details    json.RawMessage `json:"details,omitempty"`
	PrevHash   string          `json:"prev_hash"`
	Hash       string          `json:"hash"`
}

// LastAuditHash returns the hash of the newest entry ("" if none).
func (s *Store) LastAuditHash(ctx context.Context) (string, error) {
	var h string
	err := s.queryRow(ctx, `SELECT hash FROM audit_log ORDER BY id DESC LIMIT 1`).Scan(&h)
	if err != nil {
		if mapErr(err) == ErrNotFound {
			return "", nil
		}
		return "", err
	}
	return h, nil
}

// InsertAudit appends an entry.
func (s *Store) InsertAudit(ctx context.Context, e *AuditEntry) error {
	details := string(e.Details)
	if details == "" {
		details = "{}"
	}
	_, err := s.exec(ctx, `INSERT INTO audit_log (ts, actor_id, actor, action, target_type, target_id, ip, outcome, details, prev_hash, hash)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, e.TS, e.ActorID, e.Actor, e.Action, e.TargetType, e.TargetID, e.IP, e.Outcome, details, e.PrevHash, e.Hash)
	return err
}

// AuditFilter narrows audit queries.
type AuditFilter struct {
	Action  string
	ActorID string
	Since   int64
	Until   int64
	AfterID int64
	Limit   int
	Asc     bool
}

// ListAudit returns entries matching the filter (newest first unless Asc).
func (s *Store) ListAudit(ctx context.Context, f AuditFilter) ([]*AuditEntry, error) {
	q := `SELECT id, ts, actor_id, actor, action, target_type, target_id, ip, outcome, COALESCE(details,'{}'), prev_hash, hash FROM audit_log WHERE 1=1`
	var args []any
	if f.Action != "" {
		q += ` AND action=?`
		args = append(args, f.Action)
	}
	if f.ActorID != "" {
		q += ` AND actor_id=?`
		args = append(args, f.ActorID)
	}
	if f.Since > 0 {
		q += ` AND ts>=?`
		args = append(args, f.Since)
	}
	if f.Until > 0 {
		q += ` AND ts<=?`
		args = append(args, f.Until)
	}
	if f.AfterID > 0 {
		q += ` AND id>?`
		args = append(args, f.AfterID)
	}
	if f.Asc {
		q += ` ORDER BY id ASC`
	} else {
		q += ` ORDER BY id DESC`
	}
	if f.Limit <= 0 || f.Limit > 5000 {
		f.Limit = 200
	}
	q += ` LIMIT ?`
	args = append(args, f.Limit)
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var d string
		if err := rows.Scan(&e.ID, &e.TS, &e.ActorID, &e.Actor, &e.Action, &e.TargetType, &e.TargetID, &e.IP, &e.Outcome, &d, &e.PrevHash, &e.Hash); err != nil {
			return nil, err
		}
		e.Details = json.RawMessage(d)
		out = append(out, &e)
	}
	return out, rows.Err()
}

// PurgeAudit deletes entries older than the cutoff. The chain remains
// verifiable from the first surviving entry onward.
func (s *Store) PurgeAudit(ctx context.Context, before int64) (int64, error) {
	res, err := s.exec(ctx, `DELETE FROM audit_log WHERE ts < ?`, before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

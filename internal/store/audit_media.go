package store

import (
	"context"
	"strings"
)

// AuditEvent records a security relevant action.
type AuditEvent struct {
	ID         string `json:"id"`
	TS         int64  `json:"ts"`
	ActorID    string `json:"actor_id"`
	Actor      string `json:"actor"`
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	IP         string `json:"ip"`
	Outcome    string `json:"outcome"`
	Detail     string `json:"detail"`
}

// AppendAudit writes an audit event. The audit log is append-only from the
// application's point of view; only the retention job deletes rows.
func (s *Store) AppendAudit(ctx context.Context, e *AuditEvent) error {
	if e.TS == 0 {
		e.TS = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO audit_log (id,ts,actor_id,actor,action,target_type,target_id,ip,outcome,detail) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.TS, e.ActorID, e.Actor, e.Action, e.TargetType, e.TargetID, e.IP, e.Outcome, e.Detail)
	return err
}

// AuditFilter narrows ListAudit.
type AuditFilter struct {
	ActorID  string
	Action   string
	TargetID string
	Before   int64
	Limit    int
}

// ListAudit returns events newest first.
func (s *Store) ListAudit(ctx context.Context, f AuditFilter) ([]AuditEvent, error) {
	var where []string
	var args []any
	if f.ActorID != "" {
		where = append(where, "actor_id=?")
		args = append(args, f.ActorID)
	}
	if f.Action != "" {
		where = append(where, "action=?")
		args = append(args, f.Action)
	}
	if f.TargetID != "" {
		where = append(where, "target_id=?")
		args = append(args, f.TargetID)
	}
	if f.Before > 0 {
		where = append(where, "ts<?")
		args = append(args, f.Before)
	}
	q := `SELECT id,ts,actor_id,actor,action,target_type,target_id,ip,outcome,detail FROM audit_log`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	q += " ORDER BY ts DESC, id DESC LIMIT ?"
	args = append(args, f.Limit)
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEvent{}
	for rows.Next() {
		var e AuditEvent
		if err := rows.Scan(&e.ID, &e.TS, &e.ActorID, &e.Actor, &e.Action, &e.TargetType, &e.TargetID, &e.IP, &e.Outcome, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PurgeAuditBefore removes audit events older than cutoff.
func (s *Store) PurgeAuditBefore(ctx context.Context, cutoff int64) (int64, error) {
	res, err := s.exec(ctx, `DELETE FROM audit_log WHERE ts<?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Media is an uploaded image.
type Media struct {
	ID        string `json:"id"`
	OwnerID   string `json:"owner_id"`
	MIME      string `json:"mime"`
	Size      int64  `json:"size"`
	Data      []byte `json:"-"`
	CreatedAt int64  `json:"created_at"`
}

// PutMedia stores an image.
func (s *Store) PutMedia(ctx context.Context, m *Media) error {
	if m.CreatedAt == 0 {
		m.CreatedAt = s.ms()
	}
	m.Size = int64(len(m.Data))
	_, err := s.exec(ctx, `INSERT INTO media (id,owner_id,mime,size,data,created_at) VALUES (?,?,?,?,?,?)`,
		m.ID, m.OwnerID, m.MIME, m.Size, m.Data, m.CreatedAt)
	return s.conflict(err)
}

// GetMedia loads an image including its bytes.
func (s *Store) GetMedia(ctx context.Context, id string) (*Media, error) {
	var m Media
	err := s.queryRow(ctx, `SELECT id,owner_id,mime,size,data,created_at FROM media WHERE id=?`, id).
		Scan(&m.ID, &m.OwnerID, &m.MIME, &m.Size, &m.Data, &m.CreatedAt)
	if err != nil {
		return nil, notFound(err)
	}
	return &m, nil
}

// ListMedia lists images (without bytes) of an owner, or all if owner is "".
func (s *Store) ListMedia(ctx context.Context, owner string) ([]Media, error) {
	q := `SELECT id,owner_id,mime,size,created_at FROM media`
	var args []any
	if owner != "" {
		q += ` WHERE owner_id=?`
		args = append(args, owner)
	}
	rows, err := s.query(ctx, q+` ORDER BY created_at DESC, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Media{}
	for rows.Next() {
		var m Media
		if err := rows.Scan(&m.ID, &m.OwnerID, &m.MIME, &m.Size, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteMedia removes an image.
func (s *Store) DeleteMedia(ctx context.Context, id string) error {
	return affected(s.exec(ctx, `DELETE FROM media WHERE id=?`, id))
}

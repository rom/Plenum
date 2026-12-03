package store

// Result sharing links: read-only links to the aggregate results of a
// presentation for people without an account. Only a hash of the link's
// token is stored. A frozen link also stores a rendered copy of the
// results (the snapshot); because that copy is derived from participant
// data, it is erased together with the results (erase results, retention
// purge, deleting the presentation) while the link row itself stays so
// that recipients see "erased" instead of "invalid".

import (
	"context"
	"errors"
)

// resultSharesMigration adds result sharing links (schema version 17).
var resultSharesMigration = []string{
	`CREATE TABLE result_shares (
		id {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		token_hash {KEY} NOT NULL,
		label {TEXT} NOT NULL,
		spec {DOC} NOT NULL,
		mode {KEY} NOT NULL,
		snapshot {DOC} NOT NULL,
		data_since {BIGINT} NOT NULL,
		erased_at {BIGINT} NOT NULL,
		created_by {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		expires_at {BIGINT} NOT NULL,
		revoked_at {BIGINT} NOT NULL,
		revoked_by {KEY} NOT NULL,
		first_viewed_at {BIGINT} NOT NULL,
		last_viewed_at {BIGINT} NOT NULL,
		view_count {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX result_shares_token ON result_shares (token_hash)`,
	`CREATE INDEX result_shares_pres ON result_shares (presentation_id)`,
	`CREATE INDEX result_shares_creator ON result_shares (created_by)`,
}

// Result share modes.
const (
	ShareModeLive   = "live"
	ShareModeFrozen = "frozen"
)

// MaxResultShares bounds the active (not revoked) links per presentation.
const MaxResultShares = 50

// ErrTooManyShares is returned when a presentation already has
// MaxResultShares active links.
var ErrTooManyShares = errors.New("too many result sharing links")

// ResultShare is a result sharing link. TokenHash, Spec and Snapshot are
// never sent to clients as they are.
type ResultShare struct {
	ID             string `json:"id"`
	PresentationID string `json:"presentation_id"`
	TokenHash      string `json:"-"`
	Label          string `json:"label"`
	Spec           string `json:"-"`
	Mode           string `json:"mode"`
	Snapshot       string `json:"-"`
	// DataSince is the time of the oldest answer a frozen snapshot was
	// built from; the retention purge erases the snapshot once that
	// answer would have been purged.
	DataSince     int64  `json:"-"`
	ErasedAt      int64  `json:"erased_at,omitempty"`
	CreatedBy     string `json:"created_by"`
	CreatedAt     int64  `json:"created_at"`
	ExpiresAt     int64  `json:"expires_at,omitempty"`
	RevokedAt     int64  `json:"revoked_at,omitempty"`
	RevokedBy     string `json:"revoked_by,omitempty"`
	FirstViewedAt int64  `json:"first_viewed_at,omitempty"`
	LastViewedAt  int64  `json:"last_viewed_at,omitempty"`
	ViewCount     int64  `json:"view_count"`
}

const shareCols = `id,presentation_id,token_hash,label,spec,mode,snapshot,data_since,erased_at,created_by,created_at,expires_at,revoked_at,revoked_by,first_viewed_at,last_viewed_at,view_count`

func scanShare(sc interface{ Scan(...any) error }) (*ResultShare, error) {
	var x ResultShare
	if err := sc.Scan(&x.ID, &x.PresentationID, &x.TokenHash, &x.Label, &x.Spec, &x.Mode, &x.Snapshot, &x.DataSince, &x.ErasedAt,
		&x.CreatedBy, &x.CreatedAt, &x.ExpiresAt, &x.RevokedAt, &x.RevokedBy, &x.FirstViewedAt, &x.LastViewedAt, &x.ViewCount); err != nil {
		return nil, err
	}
	return &x, nil
}

// CreateResultShare stores a new link. ID and TokenHash must be set.
func (s *Store) CreateResultShare(ctx context.Context, x *ResultShare) error {
	n, err := s.count(ctx, `SELECT COUNT(*) FROM result_shares WHERE presentation_id=? AND revoked_at=0`, x.PresentationID)
	if err != nil {
		return err
	}
	if n >= MaxResultShares {
		return ErrTooManyShares
	}
	if x.CreatedAt == 0 {
		x.CreatedAt = s.ms()
	}
	_, err = s.exec(ctx, `INSERT INTO result_shares (`+shareCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		x.ID, x.PresentationID, x.TokenHash, x.Label, x.Spec, x.Mode, x.Snapshot, x.DataSince, x.ErasedAt,
		x.CreatedBy, x.CreatedAt, x.ExpiresAt, x.RevokedAt, x.RevokedBy, x.FirstViewedAt, x.LastViewedAt, x.ViewCount)
	return err
}

// ListResultShares returns the links of a presentation, newest first.
func (s *Store) ListResultShares(ctx context.Context, pid string) ([]ResultShare, error) {
	rows, err := s.query(ctx, `SELECT `+shareCols+` FROM result_shares WHERE presentation_id=? ORDER BY created_at DESC, id`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ResultShare{}
	for rows.Next() {
		x, err := scanShare(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *x)
	}
	return out, rows.Err()
}

// ResultShareByToken returns the link whose token hashes to hash.
func (s *Store) ResultShareByToken(ctx context.Context, hash string) (*ResultShare, error) {
	x, err := scanShare(s.queryRow(ctx, `SELECT `+shareCols+` FROM result_shares WHERE token_hash=?`, hash))
	if err != nil {
		return nil, notFound(err)
	}
	return x, nil
}

// RevokeResultShare revokes an active link of a presentation and drops
// its snapshot. ErrNotFound when there is no such active link.
func (s *Store) RevokeResultShare(ctx context.Context, pid, id, by string) error {
	return affected(s.exec(ctx, `UPDATE result_shares SET revoked_at=?, revoked_by=?, snapshot=? WHERE presentation_id=? AND id=? AND revoked_at=0`,
		s.ms(), by, "", pid, id))
}

// RecordResultShareView counts a view and reports whether it was the
// first one.
func (s *Store) RecordResultShareView(ctx context.Context, id string, now int64) (first bool, err error) {
	res, err := s.exec(ctx, `UPDATE result_shares SET first_viewed_at=? WHERE id=? AND first_viewed_at=0`, now, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	_, err = s.exec(ctx, `UPDATE result_shares SET view_count=view_count+1, last_viewed_at=? WHERE id=?`, now, id)
	return n > 0, err
}

// eraseSnapshotsSQL erases frozen snapshots (keeping the link, marked
// erased) that match a condition appended by the caller.
const eraseSnapshotsSQL = `UPDATE result_shares SET snapshot=?, erased_at=? WHERE mode='` + ShareModeFrozen + `' AND erased_at=0`

// EraseResultSnapshots erases the frozen snapshots of a presentation, as
// erasing its results does.
func (s *Store) EraseResultSnapshots(ctx context.Context, pid string) error {
	_, err := s.exec(ctx, eraseSnapshotsSQL+` AND presentation_id=?`, "", s.ms(), pid)
	return err
}

// deleteResultShares removes every link of a deleted presentation.
func (s *Store) deleteResultShares(ctx context.Context, pid string) error {
	_, err := s.exec(ctx, `DELETE FROM result_shares WHERE presentation_id=?`, pid)
	return err
}

// ShareRetention is how long revoked and expired links stay listed (so
// recipients see "revoked" or "expired") before they are deleted.
const ShareRetention = 90 * dayMS

// PurgeResultShares drops the snapshots of expired links at now (Unix ms)
// and deletes links that were revoked or expired more than ShareRetention
// ago. It returns the number of rows changed.
func (s *Store) PurgeResultShares(ctx context.Context, now int64) (int64, error) {
	var total int64
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE result_shares SET snapshot=? WHERE expires_at>0 AND expires_at<=? AND snapshot<>?`, []any{"", now, ""}},
		{`DELETE FROM result_shares WHERE (revoked_at>0 AND revoked_at<?) OR (expires_at>0 AND expires_at<?)`, []any{now - ShareRetention, now - ShareRetention}},
	} {
		res, err := s.exec(ctx, q.sql, q.args...)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

// deleteUserResultShares removes the links a deleted account created:
// they stop working anyway (the creator must still exist) and the rows
// name the account.
func (s *Store) deleteUserResultShares(ctx context.Context, userID string) error {
	_, err := s.exec(ctx, `DELETE FROM result_shares WHERE created_by=?`, userID)
	return err
}

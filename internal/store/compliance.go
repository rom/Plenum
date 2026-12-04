package store

// Compliance data: legal holds, per-presentation retention overrides, the
// trash (soft-deleted presentations and users) and four-eyes deletion
// requests. See docs/SECURITY.md.

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rom/plenum/internal/model"
)

// complianceMigration adds the compliance tables and the audit chain
// columns. Existing audit rows are chained by initAuditChain at startup.
var complianceMigration = []string{
	`ALTER TABLE audit_log ADD COLUMN seq {BIGINT} NOT NULL DEFAULT 0`,
	`ALTER TABLE audit_log ADD COLUMN prev_hash {KEY} NOT NULL DEFAULT ''`,
	`ALTER TABLE audit_log ADD COLUMN hash {KEY} NOT NULL DEFAULT ''`,
	`CREATE INDEX audit_log_seq ON audit_log (seq)`,
	`CREATE TABLE audit_head (
		id {INT} PRIMARY KEY,
		seq {BIGINT} NOT NULL,
		hash {KEY} NOT NULL
	){TABLEOPTS}`,
	`INSERT INTO audit_head (id,seq,hash) VALUES (1,0,'0000000000000000000000000000000000000000000000000000000000000000')`,
	`CREATE TABLE legal_holds (
		id {KEY} PRIMARY KEY,
		target_type {KEY} NOT NULL,
		target_id {KEY} NOT NULL,
		reason {TEXT} NOT NULL,
		case_ref {TEXT} NOT NULL,
		created_by {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		released_by {KEY} NOT NULL,
		released_at {BIGINT} NOT NULL,
		release_reason {TEXT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX legal_holds_target ON legal_holds (target_id)`,
	`CREATE TABLE presentation_retention (
		presentation_id {KEY} PRIMARY KEY,
		days {INT} NOT NULL,
		updated_by {KEY} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE TABLE trash (
		target_id {KEY} PRIMARY KEY,
		target_type {KEY} NOT NULL,
		owner_id {KEY} NOT NULL,
		label {TEXT} NOT NULL,
		deleted_by {KEY} NOT NULL,
		deleted_at {BIGINT} NOT NULL,
		purge_at {BIGINT} NOT NULL,
		prev_disabled {BOOL} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX trash_owner ON trash (owner_id)`,
	`CREATE TABLE deletion_requests (
		id {KEY} PRIMARY KEY,
		action {KEY} NOT NULL,
		target_type {KEY} NOT NULL,
		target_id {KEY} NOT NULL,
		label {TEXT} NOT NULL,
		reason {TEXT} NOT NULL,
		requested_by {KEY} NOT NULL,
		requested_at {BIGINT} NOT NULL,
		expires_at {BIGINT} NOT NULL,
		status {KEY} NOT NULL,
		decided_by {KEY} NOT NULL,
		decided_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX deletion_requests_status ON deletion_requests (status)`,
}

// SQL fragments that hide trashed presentations from normal reads.
const (
	notTrashed  = ` AND NOT EXISTS (SELECT 1 FROM trash t WHERE t.target_id=presentations.id)`
	notTrashedP = ` AND NOT EXISTS (SELECT 1 FROM trash t WHERE t.target_id=p.id)`
)

// ---- legal holds ----

// Hold target types.
const (
	HoldPresentation = "presentation"
	HoldUser         = "user"
)

// LegalHold freezes a presentation or a user's data.
type LegalHold struct {
	ID            string `json:"id"`
	TargetType    string `json:"target_type"`
	TargetID      string `json:"target_id"`
	Reason        string `json:"reason"`
	CaseRef       string `json:"case_ref"`
	CreatedBy     string `json:"created_by"`
	CreatedAt     int64  `json:"created_at"`
	ReleasedBy    string `json:"released_by,omitempty"`
	ReleasedAt    int64  `json:"released_at,omitempty"`
	ReleaseReason string `json:"release_reason,omitempty"`
}

const holdCols = `id,target_type,target_id,reason,case_ref,created_by,created_at,released_by,released_at,release_reason`

// CreateHold stores a new active hold.
func (s *Store) CreateHold(ctx context.Context, h *LegalHold) error {
	if h.CreatedAt == 0 {
		h.CreatedAt = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO legal_holds (`+holdCols+`) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		h.ID, h.TargetType, h.TargetID, h.Reason, h.CaseRef, h.CreatedBy, h.CreatedAt, "", 0, "")
	return s.conflict(err)
}

// ReleaseHold ends an active hold; ErrNotFound if it is unknown or
// already released.
func (s *Store) ReleaseHold(ctx context.Context, id, by, reason string) error {
	return affected(s.exec(ctx, `UPDATE legal_holds SET released_by=?,released_at=?,release_reason=? WHERE id=? AND released_at=0`,
		by, s.ms(), reason, id))
}

func scanHolds(rows *sql.Rows) ([]LegalHold, error) {
	defer rows.Close()
	out := []LegalHold{}
	for rows.Next() {
		var h LegalHold
		if err := rows.Scan(&h.ID, &h.TargetType, &h.TargetID, &h.Reason, &h.CaseRef, &h.CreatedBy, &h.CreatedAt,
			&h.ReleasedBy, &h.ReleasedAt, &h.ReleaseReason); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// GetHold loads one hold.
func (s *Store) GetHold(ctx context.Context, id string) (*LegalHold, error) {
	rows, err := s.query(ctx, `SELECT `+holdCols+` FROM legal_holds WHERE id=?`, id)
	if err != nil {
		return nil, err
	}
	hs, err := scanHolds(rows)
	if err != nil {
		return nil, err
	}
	if len(hs) == 0 {
		return nil, ErrNotFound
	}
	return &hs[0], nil
}

// ListHolds returns holds, newest first; active only unless all is set.
func (s *Store) ListHolds(ctx context.Context, all bool) ([]LegalHold, error) {
	q := `SELECT ` + holdCols + ` FROM legal_holds`
	if !all {
		q += ` WHERE released_at=0`
	}
	rows, err := s.query(ctx, q+` ORDER BY created_at DESC, id LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	return scanHolds(rows)
}

// UserHeld reports whether a user is under an active hold.
func (s *Store) UserHeld(ctx context.Context, userID string) (bool, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM legal_holds WHERE released_at=0 AND target_type='user' AND target_id=?`, userID).Scan(&n)
	return n > 0, err
}

// PresentationHeld reports whether a presentation is under an active hold,
// directly or through a hold on its owner.
func (s *Store) PresentationHeld(ctx context.Context, presID string) (bool, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM legal_holds WHERE released_at=0 AND (
		(target_type='presentation' AND target_id=?) OR
		(target_type='user' AND target_id IN (SELECT owner_id FROM presentations WHERE id=?)))`, presID, presID).Scan(&n)
	return n > 0, err
}

// heldPresentations is a subquery listing presentations under hold.
const heldPresentations = `SELECT target_id FROM legal_holds WHERE released_at=0 AND target_type='presentation'
	UNION SELECT id FROM presentations WHERE owner_id IN (SELECT target_id FROM legal_holds WHERE released_at=0 AND target_type='user')`

// ---- retention ----

// Retention override values.
const (
	// RetentionInherit means "use the global setting" (no override row).
	RetentionInherit = 0
	// RetentionForever keeps results until the presentation is deleted.
	RetentionForever = -1
)

// SetRetention stores a per-presentation override (days > 0 or
// RetentionForever); RetentionInherit removes it.
func (s *Store) SetRetention(ctx context.Context, presID string, days int, by string) error {
	if days == RetentionInherit {
		_, err := s.exec(ctx, `DELETE FROM presentation_retention WHERE presentation_id=?`, presID)
		return err
	}
	_, err := s.exec(ctx, s.d.upsert("presentation_retention", []string{"presentation_id", "days", "updated_by", "updated_at"},
		[]string{"presentation_id"}, []string{"days", "updated_by", "updated_at"}), presID, days, by, s.ms())
	return err
}

// GetRetention returns the override of a presentation (RetentionInherit
// when none is set).
func (s *Store) GetRetention(ctx context.Context, presID string) (int, error) {
	var d int
	err := s.queryRow(ctx, `SELECT days FROM presentation_retention WHERE presentation_id=?`, presID).Scan(&d)
	if errors.Is(err, sql.ErrNoRows) {
		return RetentionInherit, nil
	}
	return d, err
}

// ListRetention returns every override.
func (s *Store) ListRetention(ctx context.Context) (map[string]int, error) {
	rows, err := s.query(ctx, `SELECT presentation_id,days FROM presentation_retention`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var d int
		if err := rows.Scan(&id, &d); err != nil {
			return nil, err
		}
		out[id] = d
	}
	return out, rows.Err()
}

// RetentionPolicy maps an override (RetentionInherit, RetentionForever or
// days) to the effective number of days; 0 means never purge.
type RetentionPolicy func(override int) int

const dayMS = int64(24 * 60 * 60 * 1000)

// PurgeResults deletes participant data older than each presentation's
// effective retention at now (Unix ms). Presentations under legal hold
// (directly or via their owner) are skipped. It returns the rows removed.
func (s *Store) PurgeResults(ctx context.Context, now int64, policy RetentionPolicy) (int64, error) {
	overrides, err := s.ListRetention(ctx)
	if err != nil {
		return 0, err
	}
	var total int64
	if g := policy(RetentionInherit); g > 0 {
		n, err := s.purgeWhere(ctx, now-int64(g)*dayMS, func(c string) string {
			return c + ` NOT IN (SELECT presentation_id FROM presentation_retention) AND ` + c + ` NOT IN (` + heldPresentations + `)`
		})
		total += n
		if err != nil {
			return total, err
		}
	}
	for id, o := range overrides {
		d := policy(o)
		if d <= 0 {
			continue
		}
		n, err := s.purgeWhere(ctx, now-int64(d)*dayMS, func(c string) string {
			return c + `=? AND ` + c + ` NOT IN (` + heldPresentations + `)`
		}, id)
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// purgeWhere deletes participant rows older than cutoff that match cond,
// a condition on the presentation id column it is given (with optional
// arguments).
func (s *Store) purgeWhere(ctx context.Context, cutoff int64, cond func(col string) string, args ...any) (int64, error) {
	c := cond("presentation_id")
	stmts := []string{
		`DELETE FROM responses WHERE created_at<? AND ` + c,
		`DELETE FROM answer_keys WHERE created_at<? AND ` + c,
		`DELETE FROM countdown_starts WHERE started_at<? AND ` + c,
		`DELETE FROM text_entries WHERE created_at<? AND ` + c,
	}
	// Votes, replies and labels of the questions that go (see qa.go).
	stmts = append(stmts, s.purgeChildren(func(col string) string { return " AND " + cond(col) })...)
	stmts = append(stmts,
		`DELETE FROM qa_questions WHERE created_at<? AND `+c,
		`DELETE FROM participants WHERE created_at<? AND `+c,
		`DELETE FROM lti_learners WHERE created_at<? AND `+c,
	)
	var total int64
	for _, q := range stmts {
		res, err := s.exec(ctx, q, append([]any{cutoff}, args...)...)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	// Frozen result snapshots built from answers older than the cutoff
	// are copies of purged data: erase them too.
	res, err := s.exec(ctx, eraseSnapshotsSQL+` AND data_since>0 AND data_since<? AND `+c, append([]any{"", s.ms(), cutoff}, args...)...)
	if err != nil {
		return total, err
	}
	n, _ := res.RowsAffected()
	return total + n, nil
}

// ---- trash ----

// TrashItem is a soft-deleted presentation or user.
type TrashItem struct {
	TargetID     string `json:"target_id"`
	TargetType   string `json:"target_type"`
	OwnerID      string `json:"owner_id"`
	Label        string `json:"label"`
	DeletedBy    string `json:"deleted_by"`
	DeletedAt    int64  `json:"deleted_at"`
	PurgeAt      int64  `json:"purge_at"`
	PrevDisabled bool   `json:"-"`
}

const trashCols = `target_id,target_type,owner_id,label,deleted_by,deleted_at,purge_at,prev_disabled`

// TrashPresentation moves a presentation to the trash: it disappears from
// every list and lookup until it is restored or purged.
func (s *Store) TrashPresentation(ctx context.Context, it *TrashItem) error {
	it.TargetType = HoldPresentation
	return s.putTrash(ctx, it)
}

// TrashUser moves a user to the trash: the account is disabled and signed
// out; restoring re-enables it if it was enabled before.
func (s *Store) TrashUser(ctx context.Context, it *TrashItem) error {
	u, err := s.GetUser(ctx, it.TargetID)
	if err != nil {
		return err
	}
	it.TargetType, it.OwnerID, it.PrevDisabled = HoldUser, u.ID, u.Disabled
	if err := s.putTrash(ctx, it); err != nil {
		return err
	}
	if _, err := s.exec(ctx, `UPDATE users SET disabled=1 WHERE id=?`, u.ID); err != nil {
		return err
	}
	return s.DeleteUserSessions(ctx, u.ID)
}

func (s *Store) putTrash(ctx context.Context, it *TrashItem) error {
	if it.DeletedAt == 0 {
		it.DeletedAt = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO trash (`+trashCols+`) VALUES (?,?,?,?,?,?,?,?)`,
		it.TargetID, it.TargetType, it.OwnerID, it.Label, it.DeletedBy, it.DeletedAt, it.PurgeAt, b2i(it.PrevDisabled))
	return s.conflict(err)
}

func scanTrash(rows *sql.Rows) ([]TrashItem, error) {
	defer rows.Close()
	out := []TrashItem{}
	for rows.Next() {
		var it TrashItem
		var pd int
		if err := rows.Scan(&it.TargetID, &it.TargetType, &it.OwnerID, &it.Label, &it.DeletedBy, &it.DeletedAt, &it.PurgeAt, &pd); err != nil {
			return nil, err
		}
		it.PrevDisabled = pd == 1
		out = append(out, it)
	}
	return out, rows.Err()
}

// GetTrash loads one trash entry.
func (s *Store) GetTrash(ctx context.Context, id string) (*TrashItem, error) {
	rows, err := s.query(ctx, `SELECT `+trashCols+` FROM trash WHERE target_id=?`, id)
	if err != nil {
		return nil, err
	}
	its, err := scanTrash(rows)
	if err != nil {
		return nil, err
	}
	if len(its) == 0 {
		return nil, ErrNotFound
	}
	return &its[0], nil
}

// ListTrash lists the trash, newest first: of one owner's presentations,
// or everything when owner is "".
func (s *Store) ListTrash(ctx context.Context, owner string) ([]TrashItem, error) {
	q, args := `SELECT `+trashCols+` FROM trash`, []any{}
	if owner != "" {
		q, args = q+` WHERE owner_id=? AND target_type='presentation'`, append(args, owner)
	}
	rows, err := s.query(ctx, q+` ORDER BY deleted_at DESC, target_id LIMIT 1000`, args...)
	if err != nil {
		return nil, err
	}
	return scanTrash(rows)
}

// DueTrash lists entries whose grace period ended at now.
func (s *Store) DueTrash(ctx context.Context, now int64) ([]TrashItem, error) {
	rows, err := s.query(ctx, `SELECT `+trashCols+` FROM trash WHERE purge_at<=? ORDER BY purge_at LIMIT 500`, now)
	if err != nil {
		return nil, err
	}
	return scanTrash(rows)
}

// RestoreTrash takes an entry out of the trash (re-enabling a user who
// was enabled before).
func (s *Store) RestoreTrash(ctx context.Context, id string) error {
	it, err := s.GetTrash(ctx, id)
	if err != nil {
		return err
	}
	if it.TargetType == HoldUser {
		if _, err := s.exec(ctx, `UPDATE users SET disabled=? WHERE id=?`, b2i(it.PrevDisabled), id); err != nil {
			return err
		}
	}
	return s.RemoveTrash(ctx, id)
}

// RemoveTrash forgets a trash entry (after a hard delete).
func (s *Store) RemoveTrash(ctx context.Context, id string) error {
	_, err := s.exec(ctx, `DELETE FROM trash WHERE target_id=?`, id)
	return err
}

// forgetCompliance removes the trash entry and retention override of a
// presentation or user that is being deleted for good. Legal holds and
// deletion requests stay as historical records.
func (s *Store) forgetCompliance(ctx context.Context, id string) error {
	if _, err := s.exec(ctx, `DELETE FROM presentation_retention WHERE presentation_id=?`, id); err != nil {
		return err
	}
	return s.RemoveTrash(ctx, id)
}

// GetPresentationAny loads a presentation even when it is in the trash.
func (s *Store) GetPresentationAny(ctx context.Context, id string) (*model.Presentation, error) {
	return scanPres(s.queryRow(ctx, `SELECT `+presCols+` FROM presentations WHERE id=?`, id))
}

// ListOwnedAll lists every presentation of an owner, trashed ones included
// (for data subject access exports).
func (s *Store) ListOwnedAll(ctx context.Context, owner string) ([]*model.Presentation, error) {
	rows, err := s.query(ctx, `SELECT `+presCols+` FROM presentations WHERE owner_id=? ORDER BY created_at, id`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*model.Presentation{}
	for rows.Next() {
		p, err := scanPres(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ---- four-eyes deletion requests ----

// Request statuses.
const (
	RequestPending   = "pending"
	RequestApproved  = "approved"
	RequestRejected  = "rejected"
	RequestCancelled = "cancelled"
	RequestExpired   = "expired"
)

// DeletionRequest is a destructive action waiting for a second admin.
type DeletionRequest struct {
	ID          string `json:"id"`
	Action      string `json:"action"`
	TargetType  string `json:"target_type"`
	TargetID    string `json:"target_id"`
	Label       string `json:"label"`
	Reason      string `json:"reason"`
	RequestedBy string `json:"requested_by"`
	RequestedAt int64  `json:"requested_at"`
	ExpiresAt   int64  `json:"expires_at"`
	Status      string `json:"status"`
	DecidedBy   string `json:"decided_by,omitempty"`
	DecidedAt   int64  `json:"decided_at,omitempty"`
}

const reqCols = `id,action,target_type,target_id,label,reason,requested_by,requested_at,expires_at,status,decided_by,decided_at`

// CreateRequest stores a pending request.
func (s *Store) CreateRequest(ctx context.Context, r *DeletionRequest) error {
	if r.RequestedAt == 0 {
		r.RequestedAt = s.ms()
	}
	r.Status = RequestPending
	_, err := s.exec(ctx, `INSERT INTO deletion_requests (`+reqCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.Action, r.TargetType, r.TargetID, r.Label, r.Reason, r.RequestedBy, r.RequestedAt, r.ExpiresAt, r.Status, "", 0)
	return s.conflict(err)
}

func scanRequests(rows *sql.Rows) ([]DeletionRequest, error) {
	defer rows.Close()
	out := []DeletionRequest{}
	for rows.Next() {
		var r DeletionRequest
		if err := rows.Scan(&r.ID, &r.Action, &r.TargetType, &r.TargetID, &r.Label, &r.Reason, &r.RequestedBy, &r.RequestedAt,
			&r.ExpiresAt, &r.Status, &r.DecidedBy, &r.DecidedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRequest loads one request.
func (s *Store) GetRequest(ctx context.Context, id string) (*DeletionRequest, error) {
	rows, err := s.query(ctx, `SELECT `+reqCols+` FROM deletion_requests WHERE id=?`, id)
	if err != nil {
		return nil, err
	}
	rs, err := scanRequests(rows)
	if err != nil {
		return nil, err
	}
	if len(rs) == 0 {
		return nil, ErrNotFound
	}
	return &rs[0], nil
}

// PendingRequest finds an unexpired pending request for action on target.
func (s *Store) PendingRequest(ctx context.Context, action, targetID string, now int64) (*DeletionRequest, error) {
	rows, err := s.query(ctx, `SELECT `+reqCols+` FROM deletion_requests WHERE action=? AND target_id=? AND status='pending' AND expires_at>? ORDER BY requested_at LIMIT 1`,
		action, targetID, now)
	if err != nil {
		return nil, err
	}
	rs, err := scanRequests(rows)
	if err != nil {
		return nil, err
	}
	if len(rs) == 0 {
		return nil, ErrNotFound
	}
	return &rs[0], nil
}

// ListRequests lists requests, newest first; pending only unless all.
func (s *Store) ListRequests(ctx context.Context, all bool) ([]DeletionRequest, error) {
	q := `SELECT ` + reqCols + ` FROM deletion_requests`
	if !all {
		q += ` WHERE status='pending'`
	}
	rows, err := s.query(ctx, q+` ORDER BY requested_at DESC, id LIMIT 500`)
	if err != nil {
		return nil, err
	}
	return scanRequests(rows)
}

// DecideRequest moves a pending, unexpired request to status. When
// otherThanRequester is set, the decider must not be the requester (four
// eyes); otherwise the decider must be the requester (cancel). Exactly one
// concurrent caller succeeds; the others get ErrNotFound.
func (s *Store) DecideRequest(ctx context.Context, id, by, status string, now int64, otherThanRequester bool) error {
	cmp := "requested_by<>?"
	if !otherThanRequester {
		cmp = "requested_by=?"
	}
	return affected(s.exec(ctx, `UPDATE deletion_requests SET status=?,decided_by=?,decided_at=? WHERE id=? AND status='pending' AND expires_at>? AND `+cmp,
		status, by, now, id, now, by))
}

// ExpireRequests marks overdue pending requests expired.
func (s *Store) ExpireRequests(ctx context.Context, now int64) (int64, error) {
	res, err := s.exec(ctx, `UPDATE deletion_requests SET status='expired',decided_at=? WHERE status='pending' AND expires_at<=?`, now, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---- data subject access ----

// SessionInfo is the non-secret metadata of an operator session.
type SessionInfo struct {
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	MFAOK     bool   `json:"mfa_verified"`
	UserAgent string `json:"user_agent"`
}

// ListUserSessions returns a user's sessions without ids or CSRF tokens.
func (s *Store) ListUserSessions(ctx context.Context, userID string) ([]SessionInfo, error) {
	rows, err := s.query(ctx, `SELECT created_at,expires_at,mfa_ok,user_agent FROM auth_sessions WHERE user_id=? ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SessionInfo{}
	for rows.Next() {
		var si SessionInfo
		var m int
		if err := rows.Scan(&si.CreatedAt, &si.ExpiresAt, &m, &si.UserAgent); err != nil {
			return nil, err
		}
		si.MFAOK = m == 1
		out = append(out, si)
	}
	return out, rows.Err()
}

// GrantRef is a grant without anyone's personal data.
type GrantRef struct {
	PresentationID string `json:"presentation_id"`
	UserID         string `json:"user_id"`
	Role           string `json:"role"`
	CreatedAt      int64  `json:"created_at"`
	GrantedBy      string `json:"granted_by"`
}

// ListGrantRefs returns grants on presentations owned by userID and grants
// given to userID, as ids only.
func (s *Store) ListGrantRefs(ctx context.Context, userID string) ([]GrantRef, error) {
	rows, err := s.query(ctx, `SELECT presentation_id,user_id,role,created_at,granted_by FROM presentation_access
		WHERE user_id=? OR presentation_id IN (SELECT id FROM presentations WHERE owner_id=?) ORDER BY presentation_id, user_id`, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GrantRef{}
	for rows.Next() {
		var g GrantRef
		if err := rows.Scan(&g.PresentationID, &g.UserID, &g.Role, &g.CreatedAt, &g.GrantedBy); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ListAuditAbout returns audit entries a user performed or that target
// them, oldest first, at most limit.
func (s *Store) ListAuditAbout(ctx context.Context, userID string, limit int) ([]AuditEvent, error) {
	rows, err := s.query(ctx, `SELECT `+auditCols+` FROM audit_log WHERE actor_id=? OR target_id=? ORDER BY seq LIMIT ?`, userID, userID, limit)
	if err != nil {
		return nil, err
	}
	return scanAudit(rows)
}

// ParticipantData is everything stored about one participant of one
// presentation.
type ParticipantData struct {
	Nickname  string
	JoinedAt  int64
	Responses []Response
	Entries   []Entry
	Questions []Question
	Votes     []string // question ids
}

// LoadParticipantData loads one participant's rows.
func (s *Store) LoadParticipantData(ctx context.Context, presID, pid string) (*ParticipantData, error) {
	all, err := s.LoadResults(ctx, presID)
	if err != nil {
		return nil, err
	}
	d := &ParticipantData{Responses: []Response{}, Entries: []Entry{}, Questions: []Question{}, Votes: []string{}}
	for _, p := range all.Participants {
		if p.ID == pid {
			d.Nickname, d.JoinedAt = p.Nickname, p.CreatedAt
		}
	}
	for _, r := range all.Responses {
		if r.ParticipantID == pid {
			d.Responses = append(d.Responses, r)
		}
	}
	for _, e := range all.Entries {
		if e.ParticipantID == pid {
			d.Entries = append(d.Entries, e)
		}
	}
	for _, q := range all.Questions {
		if q.ParticipantID == pid {
			d.Questions = append(d.Questions, q)
		}
	}
	for _, v := range all.Votes {
		if v.ParticipantID == pid {
			d.Votes = append(d.Votes, v.QuestionID)
		}
	}
	return d, nil
}

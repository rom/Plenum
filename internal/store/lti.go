package store

// LMS integration with LTI 1.3 (see internal/lti and internal/server/lti*.go).
//
//   - lti_platforms: registered LMS platforms (issuer + client id), with
//     their settings as a JSON document.
//   - lti_keys: the tool's signing keys. The private key is sealed with a
//     key derived from the master secret (never stored in clear); the
//     public JWK is published while the key is active or retiring.
//   - lti_once: one-time values (id_token nonces, launch tickets) until
//     they expire, for replay protection.
//   - lti_states: OIDC login states (with the platform's login hints)
//     until the launch arrives.
//   - lti_accounts: which operator account an LTI instructor identity
//     (platform + hashed subject) is linked to.
//   - lti_links: resource links (an activity in a course) and the
//     presentation each one opens, with AGS endpoints.
//   - lti_learners: learners who launched a link, their pseudonymous
//     participant id, the platform user id needed to post scores, and the
//     grade passback status. Name and e-mail only when the platform sends
//     them and the registration allows storing them.
//
// The tables are independent of every other table (no foreign keys, no
// new columns elsewhere); learners go with the presentation's results.

import (
	"context"
	"encoding/json"
	"strings"
)

var ltiMigration = []string{
	`CREATE TABLE lti_platforms (
		id {KEY} PRIMARY KEY,
		issuer {EMAIL} NOT NULL,
		client_id {EMAIL} NOT NULL,
		doc {DOC} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX lti_platforms_client ON lti_platforms (issuer, client_id)`,
	`CREATE TABLE lti_keys (
		kid {KEY} PRIMARY KEY,
		sealed {TEXT} NOT NULL,
		public_jwk {TEXT} NOT NULL,
		status {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		retired_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE TABLE lti_once (
		id {KEY} PRIMARY KEY,
		expires_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX lti_once_expires ON lti_once (expires_at)`,
	`CREATE TABLE lti_states (
		id {KEY} PRIMARY KEY,
		doc {TEXT} NOT NULL,
		expires_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX lti_states_expires ON lti_states (expires_at)`,
	`CREATE TABLE lti_accounts (
		platform_id {KEY} NOT NULL,
		subject {KEY} NOT NULL,
		user_id {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		PRIMARY KEY (platform_id, subject)
	){TABLEOPTS}`,
	`CREATE INDEX lti_accounts_user ON lti_accounts (user_id)`,
	`CREATE TABLE lti_links (
		id {KEY} PRIMARY KEY,
		platform_id {KEY} NOT NULL,
		presentation_id {KEY} NOT NULL,
		doc {TEXT} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX lti_links_pres ON lti_links (presentation_id)`,
	`CREATE INDEX lti_links_platform ON lti_links (platform_id)`,
	`CREATE TABLE lti_learners (
		link_id {KEY} NOT NULL,
		participant_id {KEY} NOT NULL,
		presentation_id {KEY} NOT NULL,
		platform_id {KEY} NOT NULL,
		user_sub {TEXT} NOT NULL,
		name {TEXT} NOT NULL,
		email {TEXT} NOT NULL,
		status {KEY} NOT NULL,
		next_at {BIGINT} NOT NULL,
		grade {TEXT} NOT NULL,
		created_at {BIGINT} NOT NULL,
		last_launch {BIGINT} NOT NULL,
		PRIMARY KEY (link_id, participant_id)
	){TABLEOPTS}`,
	`CREATE INDEX lti_learners_pres ON lti_learners (presentation_id)`,
	`CREATE INDEX lti_learners_due ON lti_learners (status, next_at)`,
	`CREATE INDEX lti_learners_created ON lti_learners (created_at)`,
}

// Instructor access levels a platform grants on linked presentations.
const (
	LTIAccessNone   = "none"
	LTIAccessViewer = "viewer"
	LTIAccessEditor = "editor"
)

// LTIPlatform is a registered LMS.
type LTIPlatform struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Issuer   string `json:"issuer"`
	ClientID string `json:"client_id"`
	// Deployments are the accepted deployment_id values.
	Deployments []string `json:"deployments"`
	AuthURL     string   `json:"auth_url"`
	JWKSURL     string   `json:"jwks_url"`
	TokenURL    string   `json:"token_url"`
	// TokenAudience is the aud of client assertions ("" = TokenURL).
	TokenAudience string `json:"token_audience,omitempty"`
	// UnitID is the unit new instructor accounts are placed in.
	UnitID string `json:"unit_id,omitempty"`
	// FrameOrigins may frame Plenum's LTI views (CSP frame-ancestors);
	// the issuer's and the authorization endpoint's origins are added.
	FrameOrigins []string `json:"frame_origins"`
	// StorePII keeps learners' names and e-mail addresses when the
	// platform sends them (off by default).
	StorePII bool `json:"store_pii"`
	// LinkByEmail lets an instructor launch link to an existing account
	// with the same e-mail address (only together with
	// auth.oidc.link_by_email, never for administrators).
	LinkByEmail bool `json:"link_by_email"`
	// NRPS allows reading course rosters (Names and Role Provisioning).
	NRPS bool `json:"nrps"`
	// InstructorAccess is the share role course instructors get on a
	// linked presentation they do not own: none, viewer or editor.
	InstructorAccess string `json:"instructor_access"`
	Enabled          bool   `json:"enabled"`
	CreatedBy        string `json:"created_by,omitempty"`
	CreatedAt        int64  `json:"created_at"`
	UpdatedAt        int64  `json:"updated_at"`
}

// CreateLTIPlatform inserts a registration.
func (s *Store) CreateLTIPlatform(ctx context.Context, p *LTIPlatform) error {
	now := s.ms()
	p.CreatedAt, p.UpdatedAt = now, now
	_, err := s.exec(ctx, `INSERT INTO lti_platforms (id,issuer,client_id,doc,created_at,updated_at) VALUES (?,?,?,?,?,?)`,
		p.ID, p.Issuer, p.ClientID, mustJSON(p), p.CreatedAt, p.UpdatedAt)
	return s.conflict(err)
}

// UpdateLTIPlatform replaces a registration.
func (s *Store) UpdateLTIPlatform(ctx context.Context, p *LTIPlatform) error {
	p.UpdatedAt = s.ms()
	res, err := s.exec(ctx, `UPDATE lti_platforms SET issuer=?,client_id=?,doc=?,updated_at=? WHERE id=?`,
		p.Issuer, p.ClientID, mustJSON(p), p.UpdatedAt, p.ID)
	if err != nil {
		return s.conflict(err)
	}
	return affected(res, nil)
}

func scanPlatform(sc interface{ Scan(...any) error }) (*LTIPlatform, error) {
	var doc string
	if err := sc.Scan(&doc); err != nil {
		return nil, notFound(err)
	}
	var p LTIPlatform
	if err := json.Unmarshal([]byte(doc), &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// GetLTIPlatform loads a registration by id.
func (s *Store) GetLTIPlatform(ctx context.Context, id string) (*LTIPlatform, error) {
	return scanPlatform(s.queryRow(ctx, `SELECT doc FROM lti_platforms WHERE id=?`, id))
}

// FindLTIPlatform loads the registration of an issuer and client id. With
// an empty client id it succeeds only when the issuer has exactly one.
func (s *Store) FindLTIPlatform(ctx context.Context, issuer, clientID string) (*LTIPlatform, error) {
	if clientID != "" {
		return scanPlatform(s.queryRow(ctx, `SELECT doc FROM lti_platforms WHERE issuer=? AND client_id=?`, issuer, clientID))
	}
	rows, err := s.query(ctx, `SELECT doc FROM lti_platforms WHERE issuer=?`, issuer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found *LTIPlatform
	for rows.Next() {
		p, err := scanPlatform(rows)
		if err != nil {
			return nil, err
		}
		if found != nil {
			return nil, ErrNotFound // ambiguous: the platform must send client_id
		}
		found = p
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if found == nil {
		return nil, ErrNotFound
	}
	return found, nil
}

// ListLTIPlatforms returns all registrations, by name.
func (s *Store) ListLTIPlatforms(ctx context.Context) ([]LTIPlatform, error) {
	rows, err := s.query(ctx, `SELECT doc FROM lti_platforms ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LTIPlatform{}
	for rows.Next() {
		p, err := scanPlatform(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// DeleteLTIPlatform removes a registration with its account links,
// resource links and learner records.
func (s *Store) DeleteLTIPlatform(ctx context.Context, id string) error {
	for _, t := range []string{"lti_accounts", "lti_links", "lti_learners"} {
		if _, err := s.exec(ctx, `DELETE FROM `+t+` WHERE platform_id=?`, id); err != nil {
			return err
		}
	}
	return affected(s.exec(ctx, `DELETE FROM lti_platforms WHERE id=?`, id))
}

// Tool key states.
const (
	LTIKeyActive   = "active"
	LTIKeyRetiring = "retiring"
)

// LTIKey is a stored tool key.
type LTIKey struct {
	KID       string `json:"kid"`
	Sealed    string `json:"-"`
	PublicJWK string `json:"-"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
	RetiredAt int64  `json:"retired_at,omitempty"`
}

// PutLTIKey stores a new key.
func (s *Store) PutLTIKey(ctx context.Context, k *LTIKey) error {
	if k.CreatedAt == 0 {
		k.CreatedAt = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO lti_keys (kid,sealed,public_jwk,status,created_at,retired_at) VALUES (?,?,?,?,?,?)`,
		k.KID, k.Sealed, k.PublicJWK, k.Status, k.CreatedAt, k.RetiredAt)
	return s.conflict(err)
}

// ListLTIKeys returns all keys, newest first.
func (s *Store) ListLTIKeys(ctx context.Context) ([]LTIKey, error) {
	rows, err := s.query(ctx, `SELECT kid,sealed,public_jwk,status,created_at,retired_at FROM lti_keys ORDER BY created_at DESC, kid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LTIKey
	for rows.Next() {
		var k LTIKey
		if err := rows.Scan(&k.KID, &k.Sealed, &k.PublicJWK, &k.Status, &k.CreatedAt, &k.RetiredAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RetireLTIKeys marks every active key except keep as retiring at now.
func (s *Store) RetireLTIKeys(ctx context.Context, keep string, now int64) error {
	_, err := s.exec(ctx, `UPDATE lti_keys SET status=?, retired_at=? WHERE status=? AND kid<>?`, LTIKeyRetiring, now, LTIKeyActive, keep)
	return err
}

// PurgeLTIKeys deletes keys that retired before cutoff.
func (s *Store) PurgeLTIKeys(ctx context.Context, cutoff int64) (int64, error) {
	res, err := s.exec(ctx, `DELETE FROM lti_keys WHERE status=? AND retired_at<?`, LTIKeyRetiring, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// UseLTIOnce records a one-time value until expiresAt. It returns
// ErrConflict when the value was used before (a replay).
func (s *Store) UseLTIOnce(ctx context.Context, id string, expiresAt int64) error {
	_, err := s.exec(ctx, `INSERT INTO lti_once (id,expires_at) VALUES (?,?)`, id, expiresAt)
	return s.conflict(err)
}

// PutLTIState stores a login state.
func (s *Store) PutLTIState(ctx context.Context, id string, doc any, expiresAt int64) error {
	_, err := s.exec(ctx, `INSERT INTO lti_states (id,doc,expires_at) VALUES (?,?,?)`, id, mustJSON(doc), expiresAt)
	return s.conflict(err)
}

// GetLTIState reads a login state that has not expired at now.
func (s *Store) GetLTIState(ctx context.Context, id string, now int64, out any) error {
	var doc string
	if err := s.queryRow(ctx, `SELECT doc FROM lti_states WHERE id=? AND expires_at>?`, id, now).Scan(&doc); err != nil {
		return notFound(err)
	}
	return json.Unmarshal([]byte(doc), out)
}

// TakeLTIState reads and deletes a login state; of concurrent callers only
// one gets it.
func (s *Store) TakeLTIState(ctx context.Context, id string, now int64, out any) error {
	if err := s.GetLTIState(ctx, id, now, out); err != nil {
		return err
	}
	return affected(s.exec(ctx, `DELETE FROM lti_states WHERE id=?`, id))
}

// PurgeLTI deletes expired one-time values and login states.
func (s *Store) PurgeLTI(ctx context.Context, now int64) (int64, error) {
	var total int64
	for _, q := range []string{`DELETE FROM lti_once WHERE expires_at<?`, `DELETE FROM lti_states WHERE expires_at<?`} {
		res, err := s.exec(ctx, q, now)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

// GetLTIAccount returns the user linked to an LTI identity.
func (s *Store) GetLTIAccount(ctx context.Context, platformID, subject string) (string, error) {
	var uid string
	err := s.queryRow(ctx, `SELECT user_id FROM lti_accounts WHERE platform_id=? AND subject=?`, platformID, subject).Scan(&uid)
	return uid, notFound(err)
}

// PutLTIAccount links an LTI identity to a user.
func (s *Store) PutLTIAccount(ctx context.Context, platformID, subject, userID string) error {
	_, err := s.exec(ctx, s.d.upsert("lti_accounts", []string{"platform_id", "subject", "user_id", "created_at"},
		[]string{"platform_id", "subject"}, []string{"user_id"}), platformID, subject, userID, s.ms())
	return err
}

// deleteUserLTI forgets a deleted user's LTI identities.
func (s *Store) deleteUserLTI(ctx context.Context, userID string) error {
	_, err := s.exec(ctx, `DELETE FROM lti_accounts WHERE user_id=?`, userID)
	return err
}

// LTILink is a resource link (an activity in a course) and the
// presentation it opens.
type LTILink struct {
	ID             string `json:"id"`
	PlatformID     string `json:"platform_id"`
	DeploymentID   string `json:"deployment_id"`
	ContextID      string `json:"context_id"`
	ContextTitle   string `json:"context_title,omitempty"`
	ResourceLinkID string `json:"resource_link_id"`
	Title          string `json:"title,omitempty"`
	PresentationID string `json:"presentation_id"`
	// AGS endpoints from the latest launch (absent: no grade passback).
	LineItemsURL string   `json:"lineitems_url,omitempty"`
	LineItemURL  string   `json:"lineitem_url,omitempty"`
	AGSScopes    []string `json:"ags_scopes,omitempty"`
	// Gradable: the instructor asked for grade passback (deep linking
	// with a line item, or later in the grades panel).
	Gradable bool `json:"gradable"`
	// NRPSURL is the course roster endpoint from the latest launch.
	NRPSURL   string `json:"nrps_url,omitempty"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// PutLTILink inserts or replaces a link.
func (s *Store) PutLTILink(ctx context.Context, l *LTILink) error {
	now := s.ms()
	if l.CreatedAt == 0 {
		l.CreatedAt = now
	}
	l.UpdatedAt = now
	_, err := s.exec(ctx, s.d.upsert("lti_links", []string{"id", "platform_id", "presentation_id", "doc", "created_at", "updated_at"},
		[]string{"id"}, []string{"platform_id", "presentation_id", "doc", "updated_at"}),
		l.ID, l.PlatformID, l.PresentationID, mustJSON(l), l.CreatedAt, l.UpdatedAt)
	return err
}

func scanLink(sc interface{ Scan(...any) error }) (*LTILink, error) {
	var doc string
	if err := sc.Scan(&doc); err != nil {
		return nil, notFound(err)
	}
	var l LTILink
	return &l, json.Unmarshal([]byte(doc), &l)
}

// GetLTILink loads a link.
func (s *Store) GetLTILink(ctx context.Context, id string) (*LTILink, error) {
	return scanLink(s.queryRow(ctx, `SELECT doc FROM lti_links WHERE id=?`, id))
}

// ListLTILinks returns the links that open a presentation.
func (s *Store) ListLTILinks(ctx context.Context, presentationID string) ([]LTILink, error) {
	rows, err := s.query(ctx, `SELECT doc FROM lti_links WHERE presentation_id=? ORDER BY created_at, id`, presentationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LTILink{}
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// Grade passback states of a learner.
const (
	LTIGradeNone    = ""        // nothing to send yet
	LTIGradePending = "pending" // queued (next_at says when)
	LTIGradeSent    = "sent"
	LTIGradeFailed  = "failed" // gave up after the retries, or permanent error
)

// LTIGrade is the grade passback state of a learner on a link.
type LTIGrade struct {
	ScoreGiven       float64 `json:"score_given"`
	ScoreMaximum     float64 `json:"score_maximum"`
	ActivityProgress string  `json:"activity_progress,omitempty"`
	GradingProgress  string  `json:"grading_progress,omitempty"`
	Attempts         int     `json:"attempts"`
	LastError        string  `json:"last_error,omitempty"`
	// Reason classifies the last failure for the grades view: see the
	// LTIReason constants.
	Reason   string `json:"reason,omitempty"`
	SentAt   int64  `json:"sent_at,omitempty"`
	QueuedAt int64  `json:"queued_at,omitempty"`
}

// Why a grade is not in the LMS (LTIGrade.Reason).
const (
	LTIReasonUnavailable = "unavailable" // network error, 5xx, 429 or 401 (retried)
	LTIReasonRejected    = "rejected"    // the platform refused it (4xx)
	LTIReasonNewer       = "newer"       // 409: the platform holds a newer score
	LTIReasonLink        = "link"        // registration disabled, link gone or no grade access
	LTIReasonInterrupted = "interrupted" // attempts cut short (restarts) until the limit
)

// LTILearner is a learner who launched a link.
type LTILearner struct {
	LinkID         string   `json:"link_id"`
	ParticipantID  string   `json:"participant_id"`
	PresentationID string   `json:"-"`
	PlatformID     string   `json:"-"`
	UserSub        string   `json:"-"`
	Name           string   `json:"name,omitempty"`
	Email          string   `json:"email,omitempty"`
	Status         string   `json:"status"`
	NextAt         int64    `json:"next_at,omitempty"`
	Grade          LTIGrade `json:"grade"`
	CreatedAt      int64    `json:"created_at"`
	LastLaunch     int64    `json:"last_launch"`

	gradeRaw string // the grade column as read, for compare-and-swap updates
}

const learnerCols = `link_id,participant_id,presentation_id,platform_id,user_sub,name,email,status,next_at,grade,created_at,last_launch`

func scanLearner(sc interface{ Scan(...any) error }) (*LTILearner, error) {
	var l LTILearner
	var grade string
	if err := sc.Scan(&l.LinkID, &l.ParticipantID, &l.PresentationID, &l.PlatformID, &l.UserSub, &l.Name, &l.Email,
		&l.Status, &l.NextAt, &grade, &l.CreatedAt, &l.LastLaunch); err != nil {
		return nil, notFound(err)
	}
	l.gradeRaw = grade
	if grade != "" {
		if err := json.Unmarshal([]byte(grade), &l.Grade); err != nil {
			return nil, err
		}
	}
	return &l, nil
}

// TouchLTILearner records a learner launch: inserted the first time, the
// platform user id, name, e-mail and launch time updated afterwards
// (grade state untouched).
func (s *Store) TouchLTILearner(ctx context.Context, l *LTILearner) error {
	now := s.ms()
	l.LastLaunch = now
	res, err := s.exec(ctx, `UPDATE lti_learners SET user_sub=?,name=?,email=?,last_launch=? WHERE link_id=? AND participant_id=?`,
		l.UserSub, l.Name, l.Email, now, l.LinkID, l.ParticipantID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	l.CreatedAt = now
	_, err = s.exec(ctx, s.d.insertIgnore("lti_learners", strings.Split(learnerCols, ",")),
		l.LinkID, l.ParticipantID, l.PresentationID, l.PlatformID, l.UserSub, l.Name, l.Email, LTIGradeNone, 0, mustJSON(l.Grade), now, now)
	return err
}

// ListLTILearners returns the learners of a presentation (all links).
func (s *Store) ListLTILearners(ctx context.Context, presentationID string) ([]LTILearner, error) {
	return s.learners(ctx, `SELECT `+learnerCols+` FROM lti_learners WHERE presentation_id=? ORDER BY link_id, created_at, participant_id`, presentationID)
}

// GetLTILearner loads one learner.
func (s *Store) GetLTILearner(ctx context.Context, linkID, participantID string) (*LTILearner, error) {
	return scanLearner(s.queryRow(ctx, `SELECT `+learnerCols+` FROM lti_learners WHERE link_id=? AND participant_id=?`, linkID, participantID))
}

// DueLTIGrades returns pending grades due at now (oldest first).
func (s *Store) DueLTIGrades(ctx context.Context, now int64, limit int) ([]LTILearner, error) {
	return s.learners(ctx, `SELECT `+learnerCols+` FROM lti_learners WHERE status=? AND next_at<=? ORDER BY next_at LIMIT `+itoa(limit), LTIGradePending, now)
}

func (s *Store) learners(ctx context.Context, q string, args ...any) ([]LTILearner, error) {
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LTILearner{}
	for rows.Next() {
		l, err := scanLearner(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// SetLTIGrade writes a learner's grade state.
func (s *Store) SetLTIGrade(ctx context.Context, linkID, participantID, status string, nextAt int64, g LTIGrade) error {
	return affected(s.exec(ctx, `UPDATE lti_learners SET status=?, next_at=?, grade=? WHERE link_id=? AND participant_id=?`,
		status, nextAt, mustJSON(g), linkID, participantID))
}

// ClaimLTIGrade claims a due pending grade for sending. It is a
// compare-and-swap on the row as DueLTIGrades read it (status, next_at and
// grade), so of several nodes only one wins. It moves next_at to until,
// when the claim expires and the grade is due again (the sender crashed),
// and stores claimed: the grade with this attempt counted, so attempts cut
// short by crashes still count towards the limit. It reports whether this
// caller won the claim.
func (s *Store) ClaimLTIGrade(ctx context.Context, le *LTILearner, until int64, claimed LTIGrade) (bool, error) {
	res, err := s.exec(ctx, `UPDATE lti_learners SET next_at=?, grade=? WHERE link_id=? AND participant_id=? AND status=? AND next_at=? AND grade=?`,
		until, mustJSON(claimed), le.LinkID, le.ParticipantID, LTIGradePending, le.NextAt, le.gradeRaw)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// FinishLTIGrade records the outcome of a claimed attempt (status, next_at
// and grade) if the claim still holds: the row is as ClaimLTIGrade left
// it. It reports false, changing nothing, when the grade was queued again
// meanwhile (a newer grade that must still be sent) or the claim expired
// and another node took it over.
func (s *Store) FinishLTIGrade(ctx context.Context, linkID, participantID string, until int64, claimed LTIGrade, status string, nextAt int64, g LTIGrade) (bool, error) {
	res, err := s.exec(ctx, `UPDATE lti_learners SET status=?, next_at=?, grade=? WHERE link_id=? AND participant_id=? AND status=? AND next_at=? AND grade=?`,
		status, nextAt, mustJSON(g), linkID, participantID, LTIGradePending, until, mustJSON(claimed))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// RetryLTIGrades queues the failed grades of a presentation again (of one
// link when linkID is not ""), with their stored score and no attempts,
// due at once (queuedAt). It returns how many it queued.
func (s *Store) RetryLTIGrades(ctx context.Context, presentationID, linkID string, queuedAt int64) (int, error) {
	q := `SELECT ` + learnerCols + ` FROM lti_learners WHERE presentation_id=? AND status=?`
	args := []any{presentationID, LTIGradeFailed}
	if linkID != "" {
		q += ` AND link_id=?`
		args = append(args, linkID)
	}
	failed, err := s.learners(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, le := range failed {
		g := le.Grade
		g.Attempts, g.LastError, g.Reason, g.QueuedAt = 0, "", "", queuedAt
		res, err := s.exec(ctx, `UPDATE lti_learners SET status=?, next_at=?, grade=? WHERE link_id=? AND participant_id=? AND status=? AND grade=?`,
			LTIGradePending, queuedAt, mustJSON(g), le.LinkID, le.ParticipantID, LTIGradeFailed, le.gradeRaw)
		if err != nil {
			return n, err
		}
		if k, _ := res.RowsAffected(); k == 1 {
			n++
		}
	}
	return n, nil
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

package store

import (
	"context"
	"database/sql"
	"strings"
)

// User is an authenticated account (presenter, admin or auditor).
type User struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	Role          string `json:"role"`
	PasswordHash  string `json:"-"`
	TOTPSecret    string `json:"-"`
	TOTPEnabled   bool   `json:"mfa_enabled"`
	RecoveryCodes string `json:"-"`
	OIDCIssuer    string `json:"oidc_issuer,omitempty"`
	OIDCSubject   string `json:"-"`
	Disabled      bool   `json:"disabled"`
	FailedLogins  int    `json:"-"`
	LockedUntil   int64  `json:"locked_until,omitempty"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
	LastLoginAt   int64  `json:"last_login_at"`
}

const userCols = `id, email, name, role, password_hash, totp_secret, totp_enabled, COALESCE(recovery_codes,''),
	oidc_issuer, oidc_subject, disabled, failed_logins, locked_until, created_at, updated_at, last_login_at`

type scanner interface{ Scan(dest ...any) error }

func scanUser(r scanner) (*User, error) {
	var u User
	var totp, dis int
	err := r.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash, &u.TOTPSecret, &totp, &u.RecoveryCodes,
		&u.OIDCIssuer, &u.OIDCSubject, &dis, &u.FailedLogins, &u.LockedUntil, &u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt)
	if err != nil {
		return nil, mapErr(err)
	}
	u.TOTPEnabled, u.Disabled = totp == 1, dis == 1
	return &u, nil
}

// NormalizeEmail lower-cases and trims an email address.
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// CreateUser inserts a new user. ID and timestamps are filled in.
func (s *Store) CreateUser(ctx context.Context, u *User) error {
	if u.ID == "" {
		u.ID = NewID()
	}
	u.Email = NormalizeEmail(u.Email)
	now := Now()
	u.CreatedAt, u.UpdatedAt = now, now
	_, err := s.exec(ctx, `INSERT INTO users (id, email, name, role, password_hash, totp_secret, totp_enabled, recovery_codes,
		oidc_issuer, oidc_subject, disabled, failed_logins, locked_until, created_at, updated_at, last_login_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, u.Email, u.Name, u.Role, u.PasswordHash, u.TOTPSecret, boolInt(u.TOTPEnabled), u.RecoveryCodes,
		u.OIDCIssuer, u.OIDCSubject, boolInt(u.Disabled), 0, 0, now, now, 0)
	return err
}

// UpdateUser persists mutable user fields.
func (s *Store) UpdateUser(ctx context.Context, u *User) error {
	u.UpdatedAt = Now()
	res, err := s.exec(ctx, `UPDATE users SET email=?, name=?, role=?, password_hash=?, totp_secret=?, totp_enabled=?,
		recovery_codes=?, oidc_issuer=?, oidc_subject=?, disabled=?, failed_logins=?, locked_until=?, updated_at=?, last_login_at=?
		WHERE id=?`,
		NormalizeEmail(u.Email), u.Name, u.Role, u.PasswordHash, u.TOTPSecret, boolInt(u.TOTPEnabled), u.RecoveryCodes,
		u.OIDCIssuer, u.OIDCSubject, boolInt(u.Disabled), u.FailedLogins, u.LockedUntil, u.UpdatedAt, u.LastLoginAt, u.ID)
	if err != nil {
		return err
	}
	return mustAffect(res)
}

func mustAffect(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UserByID loads a user.
func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	return scanUser(s.queryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=?`, id))
}

// UserByEmail loads a user by normalised email.
func (s *Store) UserByEmail(ctx context.Context, email string) (*User, error) {
	return scanUser(s.queryRow(ctx, `SELECT `+userCols+` FROM users WHERE email=?`, NormalizeEmail(email)))
}

// UserByOIDC loads a user by issuer + subject.
func (s *Store) UserByOIDC(ctx context.Context, issuer, subject string) (*User, error) {
	return scanUser(s.queryRow(ctx, `SELECT `+userCols+` FROM users WHERE oidc_issuer=? AND oidc_subject=?`, issuer, subject))
}

// ListUsers returns all users ordered by email.
func (s *Store) ListUsers(ctx context.Context) ([]*User, error) {
	rows, err := s.query(ctx, `SELECT `+userCols+` FROM users ORDER BY email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// DeleteUser removes a user and (by cascade) their content.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM users WHERE id=?`, id)
	if err != nil {
		return err
	}
	return mustAffect(res)
}

// CountUsers returns the number of accounts.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// UserSession is a server-side login session. Only the SHA-256 of the
// session token is stored so a database leak does not leak live sessions.
type UserSession struct {
	IDHash    string
	UserID    string
	CSRF      string
	MFAPassed bool
	CreatedAt int64
	ExpiresAt int64
	LastSeen  int64
	IP        string
	UserAgent string
}

// CreateUserSession stores a new login session.
func (s *Store) CreateUserSession(ctx context.Context, us *UserSession) error {
	_, err := s.exec(ctx, `INSERT INTO user_sessions (id_hash, user_id, csrf, mfa_passed, created_at, expires_at, last_seen, ip, user_agent)
		VALUES (?,?,?,?,?,?,?,?,?)`, us.IDHash, us.UserID, us.CSRF, boolInt(us.MFAPassed), us.CreatedAt, us.ExpiresAt, us.LastSeen, us.IP, truncate(us.UserAgent, 255))
	return err
}

// UserSessionByHash loads a session by token hash.
func (s *Store) UserSessionByHash(ctx context.Context, h string) (*UserSession, error) {
	var us UserSession
	var mfa int
	err := s.queryRow(ctx, `SELECT id_hash, user_id, csrf, mfa_passed, created_at, expires_at, last_seen, ip, user_agent
		FROM user_sessions WHERE id_hash=?`, h).Scan(&us.IDHash, &us.UserID, &us.CSRF, &mfa, &us.CreatedAt, &us.ExpiresAt, &us.LastSeen, &us.IP, &us.UserAgent)
	if err != nil {
		return nil, mapErr(err)
	}
	us.MFAPassed = mfa == 1
	return &us, nil
}

// TouchUserSession updates last_seen and the MFA flag.
func (s *Store) TouchUserSession(ctx context.Context, h string, lastSeen int64, mfa bool) error {
	_, err := s.exec(ctx, `UPDATE user_sessions SET last_seen=?, mfa_passed=? WHERE id_hash=?`, lastSeen, boolInt(mfa), h)
	return err
}

// DeleteUserSession logs a session out.
func (s *Store) DeleteUserSession(ctx context.Context, h string) error {
	_, err := s.exec(ctx, `DELETE FROM user_sessions WHERE id_hash=?`, h)
	return err
}

// DeleteUserSessionsForUser revokes every session of a user.
func (s *Store) DeleteUserSessionsForUser(ctx context.Context, userID string) error {
	_, err := s.exec(ctx, `DELETE FROM user_sessions WHERE user_id=?`, userID)
	return err
}

// PurgeExpiredSessions removes expired login sessions.
func (s *Store) PurgeExpiredSessions(ctx context.Context, now, idleBefore int64) (int64, error) {
	res, err := s.exec(ctx, `DELETE FROM user_sessions WHERE expires_at < ? OR last_seen < ?`, now, idleBefore)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CountActiveUserSessions counts login sessions.
func (s *Store) CountActiveUserSessions(ctx context.Context, now int64) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM user_sessions WHERE expires_at > ?`, now).Scan(&n)
	return n, err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// Avoid cutting a UTF-8 sequence in half.
	for n > 0 && (s[n]&0xC0) == 0x80 {
		n--
	}
	return s[:n]
}

package store

import (
	"context"
	"strings"
)

// User is an operator account (admin, presenter or analyst).
type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	PasswordHash string `json:"-"`
	TOTPSecret   string `json:"-"`
	TOTPLast     int64  `json:"-"`
	MFAEnabled   bool   `json:"mfa_enabled"`
	OIDCSubject  string `json:"oidc_subject,omitempty"`
	Disabled     bool   `json:"disabled"`
	FailedLogins int    `json:"-"`
	LockedUntil  int64  `json:"-"`
	CreatedAt    int64  `json:"created_at"`
	LastLogin    int64  `json:"last_login"`
	// UITheme is the colour theme the user chose for the application
	// itself (not for presentations): "system", "light", "dark" or the
	// name of a theme in internal/theme. Empty: the organisation default
	// (branding.app_theme).
	UITheme string `json:"ui_theme"`
	// TOTPAlgo is the HMAC algorithm of the user's authenticator, found at
	// enrolment ("SHA1", "SHA256" or "SHA512"). Empty means SHA1: accounts
	// enrolled before migration 25.
	TOTPAlgo string `json:"-"`
	// TourDone is when the user finished or skipped the welcome tour
	// (Unix ms); 0 shows the tour on their next visit to the dashboard.
	TourDone int64 `json:"tour_done"`
}

// uiThemeMigration (migration 22) stores each user's appearance choice.
var uiThemeMigration = []string{
	`ALTER TABLE users ADD COLUMN ui_theme {KEY} NOT NULL DEFAULT ''`,
}

// totpAlgoMigration (migration 25) stores the algorithm each user's
// authenticator app computes codes with.
var totpAlgoMigration = []string{
	`ALTER TABLE users ADD COLUMN totp_algo {KEY} NOT NULL DEFAULT ''`,
}

// tourMigration (migration 27) records when each user finished or skipped
// the welcome tour. Accounts that have signed in before the upgrade are
// not new to Plenum, so they count as done. It also indexes the audit log
// by actor for the sign-in history (signins.go).
var tourMigration = []string{
	`ALTER TABLE users ADD COLUMN tour_done {BIGINT} NOT NULL DEFAULT 0`,
	`UPDATE users SET tour_done=last_login WHERE last_login>0`,
	signInIndex,
}

const userCols = `id,email,name,role,password_hash,totp_secret,totp_last,mfa_enabled,oidc_subject,disabled,failed_logins,locked_until,created_at,last_login,ui_theme,totp_algo,tour_done`

func scanUser(sc interface{ Scan(...any) error }) (*User, error) {
	var u User
	var mfa, dis int
	err := sc.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash, &u.TOTPSecret, &u.TOTPLast, &mfa, &u.OIDCSubject, &dis, &u.FailedLogins, &u.LockedUntil, &u.CreatedAt, &u.LastLogin, &u.UITheme, &u.TOTPAlgo, &u.TourDone)
	if err != nil {
		return nil, notFound(err)
	}
	u.MFAEnabled, u.Disabled = mfa == 1, dis == 1
	return &u, nil
}

// NormalizeEmail lower-cases and trims an e-mail address.
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// CreateUser inserts u. ID and CreatedAt must be set by the caller or are
// filled in.
func (s *Store) CreateUser(ctx context.Context, u *User) error {
	if u.CreatedAt == 0 {
		u.CreatedAt = s.ms()
	}
	u.Email = NormalizeEmail(u.Email)
	_, err := s.exec(ctx, `INSERT INTO users (`+userCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, u.Email, u.Name, u.Role, u.PasswordHash, u.TOTPSecret, u.TOTPLast, b2i(u.MFAEnabled), u.OIDCSubject, b2i(u.Disabled), u.FailedLogins, u.LockedUntil, u.CreatedAt, u.LastLogin, u.UITheme, u.TOTPAlgo, u.TourDone)
	return s.conflict(err)
}

// UpdateUser writes all mutable fields of u except the appearance choice
// (SetUITheme) and the welcome tour (SetTourDone).
func (s *Store) UpdateUser(ctx context.Context, u *User) error {
	u.Email = NormalizeEmail(u.Email)
	res, err := s.exec(ctx, `UPDATE users SET email=?,name=?,role=?,password_hash=?,totp_secret=?,totp_last=?,totp_algo=?,mfa_enabled=?,oidc_subject=?,disabled=?,failed_logins=?,locked_until=?,last_login=? WHERE id=?`,
		u.Email, u.Name, u.Role, u.PasswordHash, u.TOTPSecret, u.TOTPLast, u.TOTPAlgo, b2i(u.MFAEnabled), u.OIDCSubject, b2i(u.Disabled), u.FailedLogins, u.LockedUntil, u.LastLogin, u.ID)
	if err != nil {
		return s.conflict(err)
	}
	return affected(res, nil)
}

// SetUITheme stores a user's appearance choice (validated by the caller).
// Only this column changes, so it never races with logins or admin edits.
// Setting the same value again is not an error (MySQL counts no changed
// rows then).
func (s *Store) SetUITheme(ctx context.Context, id, theme string) error {
	_, err := s.exec(ctx, `UPDATE users SET ui_theme=? WHERE id=?`, theme, id)
	return err
}

// SetTourDone records when the user finished or skipped the welcome tour;
// 0 shows it again. Only this column changes, like SetUITheme.
func (s *Store) SetTourDone(ctx context.Context, id string, at int64) error {
	_, err := s.exec(ctx, `UPDATE users SET tour_done=? WHERE id=?`, at, id)
	return err
}

// GetUser loads a user by id.
func (s *Store) GetUser(ctx context.Context, id string) (*User, error) {
	return scanUser(s.queryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=?`, id))
}

// GetUserByEmail loads a user by e-mail (case-insensitive).
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	return scanUser(s.queryRow(ctx, `SELECT `+userCols+` FROM users WHERE email=?`, NormalizeEmail(email)))
}

// GetUserByOIDC loads a user by OIDC "iss|sub" subject key.
func (s *Store) GetUserByOIDC(ctx context.Context, subject string) (*User, error) {
	if subject == "" {
		return nil, ErrNotFound
	}
	return scanUser(s.queryRow(ctx, `SELECT `+userCols+` FROM users WHERE oidc_subject=?`, subject))
}

// ListUsers returns all users ordered by e-mail.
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

// CountUsers returns the number of users.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// CountAdmins returns the number of enabled administrators.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM users WHERE role='admin' AND disabled=0`).Scan(&n)
	return n, err
}

// DeleteUser removes a user and their sessions.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	if _, err := s.exec(ctx, `DELETE FROM auth_sessions WHERE user_id=?`, id); err != nil {
		return err
	}
	if err := s.deleteUserFolders(ctx, id); err != nil {
		return err
	}
	if err := s.deleteUserLinks(ctx, id); err != nil {
		return err
	}
	if err := s.deleteUserSCIM(ctx, id); err != nil {
		return err
	}
	if err := s.deleteUserOrg(ctx, id); err != nil {
		return err
	}
	if err := s.deleteUserLTI(ctx, id); err != nil {
		return err
	}
	if err := s.forgetCompliance(ctx, id); err != nil {
		return err
	}
	if err := s.forgetCatalogueOwner(ctx, id); err != nil {
		return err
	}
	if err := s.deleteUserResultShares(ctx, id); err != nil {
		return err
	}
	if err := s.forgetVersionAuthor(ctx, id); err != nil {
		return err
	}
	if err := s.DeleteUserOAuthStates(ctx, id); err != nil {
		return err
	}
	return affected(s.exec(ctx, `DELETE FROM users WHERE id=?`, id))
}

// Session is an authenticated operator session. The ID stored is a hash of
// the cookie value; the raw token never touches the database.
type Session struct {
	ID        string
	UserID    string
	CreatedAt int64
	ExpiresAt int64
	MFAOK     bool
	CSRF      string
	UserAgent string
}

// CreateSession stores a new session.
func (s *Store) CreateSession(ctx context.Context, se *Session) error {
	_, err := s.exec(ctx, `INSERT INTO auth_sessions (id,user_id,created_at,expires_at,mfa_ok,csrf,user_agent) VALUES (?,?,?,?,?,?,?)`,
		se.ID, se.UserID, se.CreatedAt, se.ExpiresAt, b2i(se.MFAOK), se.CSRF, se.UserAgent)
	return s.conflict(err)
}

// GetSession loads an unexpired session.
func (s *Store) GetSession(ctx context.Context, id string) (*Session, error) {
	var se Session
	var mfa int
	err := s.queryRow(ctx, `SELECT id,user_id,created_at,expires_at,mfa_ok,csrf,user_agent FROM auth_sessions WHERE id=? AND expires_at>?`, id, s.ms()).
		Scan(&se.ID, &se.UserID, &se.CreatedAt, &se.ExpiresAt, &mfa, &se.CSRF, &se.UserAgent)
	if err != nil {
		return nil, notFound(err)
	}
	se.MFAOK = mfa == 1
	return &se, nil
}

// MarkSessionMFA records that the session passed MFA.
func (s *Store) MarkSessionMFA(ctx context.Context, id string) error {
	return affected(s.exec(ctx, `UPDATE auth_sessions SET mfa_ok=1 WHERE id=?`, id))
}

// DeleteSession removes one session (logout).
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.exec(ctx, `DELETE FROM auth_sessions WHERE id=?`, id)
	return err
}

// DeleteUserSessions removes all sessions of a user.
func (s *Store) DeleteUserSessions(ctx context.Context, userID string) error {
	_, err := s.exec(ctx, `DELETE FROM auth_sessions WHERE user_id=?`, userID)
	return err
}

// PurgeExpiredSessions deletes expired sessions and returns how many.
func (s *Store) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	res, err := s.exec(ctx, `DELETE FROM auth_sessions WHERE expires_at<=?`, s.ms())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CountSessions returns the number of live operator sessions.
func (s *Store) CountSessions(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM auth_sessions WHERE expires_at>?`, s.ms()).Scan(&n)
	return n, err
}

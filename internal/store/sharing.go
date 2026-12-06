package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/rom/plenum/internal/model"
)

// cohostCapsMigration (migration 30) adds the co-host capabilities of a
// grant: capability names joined by commas (see auth.Caps), "" for every
// other role.
var cohostCapsMigration = []string{
	`ALTER TABLE presentation_access ADD COLUMN caps {KEY} NOT NULL DEFAULT ''`,
}

// Grant gives one operator a share role on one presentation.
type Grant struct {
	PresentationID string `json:"presentation_id"`
	UserID         string `json:"user_id"`
	Role           string `json:"role"`
	// Caps are the co-host capabilities in their stored form (role
	// co-host only); the API lists them (see the server).
	Caps      string `json:"-"`
	CreatedAt int64  `json:"created_at"`
	GrantedBy string `json:"granted_by"`
	// Joined from users for display.
	Email    string `json:"email"`
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
}

// MaxGrantsPerPresentation bounds the access list of one presentation.
const MaxGrantsPerPresentation = 200

// PutGrant inserts a grant or changes the role (and co-host
// capabilities) of an existing one. It reports the previous role (""
// when the grant is new).
func (s *Store) PutGrant(ctx context.Context, g *Grant) (previous string, err error) {
	previous, err = s.GetGrantRole(ctx, g.PresentationID, g.UserID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	if previous != "" {
		_, err = s.exec(ctx, `UPDATE presentation_access SET role=?, caps=?, granted_by=? WHERE presentation_id=? AND user_id=?`,
			g.Role, g.Caps, g.GrantedBy, g.PresentationID, g.UserID)
		return previous, err
	}
	if g.CreatedAt == 0 {
		g.CreatedAt = s.ms()
	}
	_, err = s.exec(ctx, `INSERT INTO presentation_access (presentation_id,user_id,role,caps,created_at,granted_by) VALUES (?,?,?,?,?,?)`,
		g.PresentationID, g.UserID, g.Role, g.Caps, g.CreatedAt, g.GrantedBy)
	return "", s.conflict(err)
}

// GetGrantRole returns the share role of userID on a presentation, or
// ErrNotFound.
func (s *Store) GetGrantRole(ctx context.Context, presentationID, userID string) (string, error) {
	role, _, err := s.GetGrant(ctx, presentationID, userID)
	return role, err
}

// GetGrant returns the share role of userID on a presentation and its
// co-host capabilities (stored form), or ErrNotFound.
func (s *Store) GetGrant(ctx context.Context, presentationID, userID string) (role, caps string, err error) {
	err = s.queryRow(ctx, `SELECT role,caps FROM presentation_access WHERE presentation_id=? AND user_id=?`, presentationID, userID).Scan(&role, &caps)
	return role, caps, notFound(err)
}

// ListGrants returns the access list of a presentation, ordered by e-mail.
func (s *Store) ListGrants(ctx context.Context, presentationID string) ([]Grant, error) {
	rows, err := s.query(ctx, `SELECT a.presentation_id,a.user_id,a.role,a.caps,a.created_at,a.granted_by,u.email,u.name,u.disabled
		FROM presentation_access a JOIN users u ON u.id=a.user_id WHERE a.presentation_id=? ORDER BY u.email`, presentationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Grant{}
	for rows.Next() {
		var g Grant
		var dis int
		if err := rows.Scan(&g.PresentationID, &g.UserID, &g.Role, &g.Caps, &g.CreatedAt, &g.GrantedBy, &g.Email, &g.Name, &dis); err != nil {
			return nil, err
		}
		g.Disabled = dis == 1
		out = append(out, g)
	}
	return out, rows.Err()
}

// CountGrants returns the number of grants on a presentation.
func (s *Store) CountGrants(ctx context.Context, presentationID string) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM presentation_access WHERE presentation_id=?`, presentationID).Scan(&n)
	return n, err
}

// DeleteGrant revokes one grant.
func (s *Store) DeleteGrant(ctx context.Context, presentationID, userID string) error {
	return affected(s.exec(ctx, `DELETE FROM presentation_access WHERE presentation_id=? AND user_id=?`, presentationID, userID))
}

// DeleteGrants removes the whole access list of a presentation.
func (s *Store) DeleteGrants(ctx context.Context, presentationID string) error {
	_, err := s.exec(ctx, `DELETE FROM presentation_access WHERE presentation_id=?`, presentationID)
	return err
}

// deleteUserLinks removes a deleted user's grants and one-time tokens.
func (s *Store) deleteUserLinks(ctx context.Context, userID string) error {
	if _, err := s.exec(ctx, `DELETE FROM presentation_access WHERE user_id=?`, userID); err != nil {
		return err
	}
	_, err := s.exec(ctx, `DELETE FROM user_tokens WHERE user_id=?`, userID)
	return err
}

// SharedPresentation is a presentation someone else owns that is shared
// with the caller.
type SharedPresentation struct {
	*model.Presentation
	Access     string
	OwnerEmail string
	OwnerName  string
}

// ListSharedWith lists the presentations shared with userID, newest first.
func (s *Store) ListSharedWith(ctx context.Context, userID string) ([]SharedPresentation, error) {
	cols := "p." + strings.ReplaceAll(presCols, ",", ",p.")
	rows, err := s.query(ctx, `SELECT `+cols+`,a.role,COALESCE(u.email,''),COALESCE(u.name,'')
		FROM presentation_access a JOIN presentations p ON p.id=a.presentation_id LEFT JOIN users u ON u.id=p.owner_id
		WHERE a.user_id=? AND p.owner_id<>?`+notTrashedP+` ORDER BY p.updated_at DESC, p.id`, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SharedPresentation{}
	for rows.Next() {
		var sp SharedPresentation
		var role, email, name string
		p, err := scanPres(scanAppend{rows, []any{&role, &email, &name}})
		if err != nil {
			return nil, err
		}
		sp.Presentation, sp.Access, sp.OwnerEmail, sp.OwnerName = p, role, email, name
		out = append(out, sp)
	}
	return out, rows.Err()
}

// scanAppend lets scanPres read a row that has extra trailing columns.
type scanAppend struct {
	sc    interface{ Scan(...any) error }
	extra []any
}

func (s scanAppend) Scan(dst ...any) error { return s.sc.Scan(append(dst, s.extra...)...) }

// UserMatch is what the colleague picker may learn about an account.
type UserMatch struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// SearchUsers finds enabled accounts for the share dialog, excluding
// excludeID. With exact set only a full e-mail address matches; otherwise
// the e-mail address, the name or a later word of the name must start with q. At most limit results
// are returned.
func (s *Store) SearchUsers(ctx context.Context, q string, exact bool, excludeID string, limit int) ([]UserMatch, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	var rows *sql.Rows
	var err error
	if exact {
		rows, err = s.query(ctx, `SELECT id,email,name FROM users WHERE email=? AND disabled=0 AND id<>? ORDER BY email LIMIT ?`, q, excludeID, limit)
	} else {
		// The address or the name starts with q, or a later word of the
		// name does ("svens" finds Anna Svensson).
		pat := likeEscape(q) + "%"
		rows, err = s.query(ctx, `SELECT id,email,name FROM users WHERE (email LIKE ? ESCAPE '!' OR LOWER(name) LIKE ? ESCAPE '!' OR LOWER(name) LIKE ? ESCAPE '!') AND disabled=0 AND id<>? ORDER BY email LIMIT ?`,
			pat, pat, "% "+pat, excludeID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserMatch{}
	for rows.Next() {
		var m UserMatch
		if err := rows.Scan(&m.ID, &m.Email, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// likeEscape escapes LIKE wildcards with "!" (portable across SQLite,
// PostgreSQL and MySQL when used with ESCAPE '!').
func likeEscape(s string) string {
	r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return r.Replace(s)
}

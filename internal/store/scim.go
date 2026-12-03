package store

// SAML login state (outstanding AuthnRequest IDs, the assertion replay
// cache) and SCIM provisioning data (per-user SCIM attributes, groups and
// memberships).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// samlSCIMMigration adds the SAML and SCIM tables.
var samlSCIMMigration = []string{
	`CREATE TABLE saml_requests (
		id {KEY} PRIMARY KEY,
		created_at {BIGINT} NOT NULL,
		expires_at {BIGINT} NOT NULL,
		used_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE TABLE saml_assertions (
		id {KEY} PRIMARY KEY,
		expires_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE TABLE scim_users (
		user_id {KEY} PRIMARY KEY,
		external_id {EMAIL} NOT NULL,
		user_name {EMAIL} NOT NULL,
		user_name_key {KEY} NOT NULL,
		given_name {TEXT} NOT NULL,
		family_name {TEXT} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX scim_users_user_name ON scim_users (user_name_key)`,
	`CREATE TABLE scim_groups (
		id {KEY} PRIMARY KEY,
		display_name {TEXT} NOT NULL,
		name_key {KEY} NOT NULL,
		external_id {EMAIL} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX scim_groups_name ON scim_groups (name_key)`,
	`CREATE TABLE scim_group_members (
		group_id {KEY} NOT NULL,
		user_id {KEY} NOT NULL,
		PRIMARY KEY (group_id, user_id)
	){TABLEOPTS}`,
	`CREATE INDEX scim_group_members_user ON scim_group_members (user_id)`,
}

// caseKey hashes a case-folded string for fixed-width unique indexes.
func caseKey(v string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(v))))
	return hex.EncodeToString(sum[:])
}

// ---- SAML ----

// CreateSAMLRequest records an outstanding AuthnRequest ID.
func (s *Store) CreateSAMLRequest(ctx context.Context, id string, expiresAt int64) error {
	_, err := s.exec(ctx, `INSERT INTO saml_requests (id,created_at,expires_at,used_at) VALUES (?,?,?,0)`, id, s.ms(), expiresAt)
	return s.conflict(err)
}

// ConsumeSAMLRequest marks a request ID used. It succeeds once, and only
// while the request is unexpired at now; otherwise ErrNotFound.
func (s *Store) ConsumeSAMLRequest(ctx context.Context, id string, now int64) error {
	return affected(s.exec(ctx, `UPDATE saml_requests SET used_at=? WHERE id=? AND used_at=0 AND expires_at>?`, now, id, now))
}

// RecordSAMLAssertion adds an assertion to the replay cache. A second
// call with the same issuer and ID returns ErrConflict.
func (s *Store) RecordSAMLAssertion(ctx context.Context, issuer, id string, expiresAt int64) error {
	sum := sha256.Sum256([]byte(issuer + "\x00" + id))
	_, err := s.exec(ctx, `INSERT INTO saml_assertions (id,expires_at) VALUES (?,?)`, hex.EncodeToString(sum[:]), expiresAt)
	return s.conflict(err)
}

// PurgeSAML removes expired request IDs and replay-cache entries.
func (s *Store) PurgeSAML(ctx context.Context, now int64) (int64, error) {
	r1, err := s.exec(ctx, `DELETE FROM saml_requests WHERE expires_at<=?`, now)
	if err != nil {
		return 0, err
	}
	r2, err := s.exec(ctx, `DELETE FROM saml_assertions WHERE expires_at<=?`, now)
	if err != nil {
		return 0, err
	}
	a, _ := r1.RowsAffected()
	b, _ := r2.RowsAffected()
	return a + b, nil
}

// ---- SCIM users ----

// SCIMUser holds the SCIM attributes Plenum's users table has no column
// for. A user without a row is presented with userName = e-mail.
type SCIMUser struct {
	UserID     string
	ExternalID string
	UserName   string
	GivenName  string
	FamilyName string
	CreatedAt  int64
	UpdatedAt  int64
}

const scimUserCols = `user_id,external_id,user_name,given_name,family_name,created_at,updated_at`

func scanSCIMUser(sc interface{ Scan(...any) error }) (*SCIMUser, error) {
	var u SCIMUser
	if err := sc.Scan(&u.UserID, &u.ExternalID, &u.UserName, &u.GivenName, &u.FamilyName, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

// GetSCIMUser loads the SCIM attributes of a user.
func (s *Store) GetSCIMUser(ctx context.Context, userID string) (*SCIMUser, error) {
	return scanSCIMUser(s.queryRow(ctx, `SELECT `+scimUserCols+` FROM scim_users WHERE user_id=?`, userID))
}

// GetSCIMUserByUserName finds SCIM attributes by userName (case-insensitive).
func (s *Store) GetSCIMUserByUserName(ctx context.Context, userName string) (*SCIMUser, error) {
	return scanSCIMUser(s.queryRow(ctx, `SELECT `+scimUserCols+` FROM scim_users WHERE user_name_key=?`, caseKey(userName)))
}

// ListSCIMUsers returns all SCIM attribute rows keyed by user ID.
func (s *Store) ListSCIMUsers(ctx context.Context) (map[string]*SCIMUser, error) {
	rows, err := s.query(ctx, `SELECT `+scimUserCols+` FROM scim_users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*SCIMUser{}
	for rows.Next() {
		u, err := scanSCIMUser(rows)
		if err != nil {
			return nil, err
		}
		out[u.UserID] = u
	}
	return out, rows.Err()
}

// PutSCIMUser inserts or replaces a user's SCIM attributes. A userName
// already used by another user returns ErrConflict.
func (s *Store) PutSCIMUser(ctx context.Context, u *SCIMUser) error {
	now := s.ms()
	if u.CreatedAt == 0 {
		u.CreatedAt = now
	}
	u.UpdatedAt = now
	// Not an upsert: MySQL's ON DUPLICATE KEY UPDATE also fires on the
	// user_name_key index, silently overwriting another user's row instead of
	// reporting the clash.
	key := caseKey(u.UserName)
	if _, err := s.exec(ctx, `UPDATE scim_users SET external_id=?, user_name=?, user_name_key=?, given_name=?, family_name=?, updated_at=? WHERE user_id=?`,
		u.ExternalID, u.UserName, key, u.GivenName, u.FamilyName, u.UpdatedAt, u.UserID); err != nil {
		return s.conflict(err)
	}
	var n int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM scim_users WHERE user_id=?`, u.UserID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := s.exec(ctx, `INSERT INTO scim_users (user_id, external_id, user_name, user_name_key, given_name, family_name, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?)`,
		u.UserID, u.ExternalID, u.UserName, key, u.GivenName, u.FamilyName, u.CreatedAt, u.UpdatedAt)
	return s.conflict(err)
}

// deleteUserSCIM removes a deleted user's SCIM attributes and memberships.
func (s *Store) deleteUserSCIM(ctx context.Context, userID string) error {
	if _, err := s.exec(ctx, `DELETE FROM scim_group_members WHERE user_id=?`, userID); err != nil {
		return err
	}
	_, err := s.exec(ctx, `DELETE FROM scim_users WHERE user_id=?`, userID)
	return err
}

// ---- groups ----

// SCIMGroup is a provisioned group of users.
type SCIMGroup struct {
	ID          string
	DisplayName string
	ExternalID  string
	CreatedAt   int64
	UpdatedAt   int64
	// Members are user IDs, sorted. Filled by GetSCIMGroup and ListSCIMGroups.
	Members []string
}

// SCIMGroupDirectory is the group storage SCIM provisioning uses. It is an
// interface so the SCIM layer can later be pointed at a richer group model
// (delegated administration) without changing the protocol code.
type SCIMGroupDirectory interface {
	CreateSCIMGroup(ctx context.Context, g *SCIMGroup) error
	GetSCIMGroup(ctx context.Context, id string) (*SCIMGroup, error)
	ListSCIMGroups(ctx context.Context) ([]*SCIMGroup, error)
	// UpdateSCIMGroup writes the name and external ID and, when members is
	// non-nil, replaces the membership.
	UpdateSCIMGroup(ctx context.Context, g *SCIMGroup, members []string) error
	DeleteSCIMGroup(ctx context.Context, id string) error
	AddSCIMGroupMembers(ctx context.Context, id string, userIDs []string) error
	RemoveSCIMGroupMembers(ctx context.Context, id string, userIDs []string) error
	// UserSCIMGroups lists the groups a user belongs to (without members).
	UserSCIMGroups(ctx context.Context, userID string) ([]*SCIMGroup, error)
}

var _ SCIMGroupDirectory = (*Store)(nil)

const scimGroupCols = `id,display_name,external_id,created_at,updated_at`

func scanSCIMGroup(sc interface{ Scan(...any) error }) (*SCIMGroup, error) {
	var g SCIMGroup
	if err := sc.Scan(&g.ID, &g.DisplayName, &g.ExternalID, &g.CreatedAt, &g.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	return &g, nil
}

// CreateSCIMGroup inserts a group and its members (g.Members).
func (s *Store) CreateSCIMGroup(ctx context.Context, g *SCIMGroup) error {
	now := s.ms()
	g.CreatedAt, g.UpdatedAt = now, now
	if _, err := s.exec(ctx, `INSERT INTO scim_groups (id,display_name,name_key,external_id,created_at,updated_at) VALUES (?,?,?,?,?,?)`,
		g.ID, g.DisplayName, caseKey(g.DisplayName), g.ExternalID, g.CreatedAt, g.UpdatedAt); err != nil {
		return s.conflict(err)
	}
	return s.AddSCIMGroupMembers(ctx, g.ID, g.Members)
}

func (s *Store) scimGroupMembers(ctx context.Context) (map[string][]string, error) {
	rows, err := s.query(ctx, `SELECT m.group_id, m.user_id FROM scim_group_members m JOIN users u ON u.id=m.user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var g, u string
		if err := rows.Scan(&g, &u); err != nil {
			return nil, err
		}
		out[g] = append(out[g], u)
	}
	for _, m := range out {
		sort.Strings(m)
	}
	return out, rows.Err()
}

// GetSCIMGroup loads a group with its members.
func (s *Store) GetSCIMGroup(ctx context.Context, id string) (*SCIMGroup, error) {
	g, err := scanSCIMGroup(s.queryRow(ctx, `SELECT `+scimGroupCols+` FROM scim_groups WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	rows, err := s.query(ctx, `SELECT m.user_id FROM scim_group_members m JOIN users u ON u.id=m.user_id WHERE m.group_id=? ORDER BY m.user_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	g.Members = []string{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		g.Members = append(g.Members, u)
	}
	return g, rows.Err()
}

// ListSCIMGroups returns all groups with members, ordered by creation.
func (s *Store) ListSCIMGroups(ctx context.Context) ([]*SCIMGroup, error) {
	members, err := s.scimGroupMembers(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.query(ctx, `SELECT `+scimGroupCols+` FROM scim_groups ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SCIMGroup
	for rows.Next() {
		g, err := scanSCIMGroup(rows)
		if err != nil {
			return nil, err
		}
		g.Members = members[g.ID]
		if g.Members == nil {
			g.Members = []string{}
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// UpdateSCIMGroup writes a group's attributes and optionally its members.
func (s *Store) UpdateSCIMGroup(ctx context.Context, g *SCIMGroup, members []string) error {
	g.UpdatedAt = s.ms()
	res, err := s.exec(ctx, `UPDATE scim_groups SET display_name=?,name_key=?,external_id=?,updated_at=? WHERE id=?`,
		g.DisplayName, caseKey(g.DisplayName), g.ExternalID, g.UpdatedAt, g.ID)
	if err := affected(res, s.conflict(err)); err != nil {
		return err
	}
	if members == nil {
		return nil
	}
	if _, err := s.exec(ctx, `DELETE FROM scim_group_members WHERE group_id=?`, g.ID); err != nil {
		return err
	}
	return s.AddSCIMGroupMembers(ctx, g.ID, members)
}

// DeleteSCIMGroup removes a group and its memberships.
func (s *Store) DeleteSCIMGroup(ctx context.Context, id string) error {
	if _, err := s.exec(ctx, `DELETE FROM scim_group_members WHERE group_id=?`, id); err != nil {
		return err
	}
	return affected(s.exec(ctx, `DELETE FROM scim_groups WHERE id=?`, id))
}

// AddSCIMGroupMembers adds users to a group (existing memberships are kept).
func (s *Store) AddSCIMGroupMembers(ctx context.Context, id string, userIDs []string) error {
	q := s.d.insertIgnore("scim_group_members", []string{"group_id", "user_id"})
	for _, u := range userIDs {
		if _, err := s.exec(ctx, q, id, u); err != nil {
			return err
		}
	}
	if len(userIDs) > 0 {
		_, err := s.exec(ctx, `UPDATE scim_groups SET updated_at=? WHERE id=?`, s.ms(), id)
		return err
	}
	return nil
}

// RemoveSCIMGroupMembers removes users from a group.
func (s *Store) RemoveSCIMGroupMembers(ctx context.Context, id string, userIDs []string) error {
	for _, u := range userIDs {
		if _, err := s.exec(ctx, `DELETE FROM scim_group_members WHERE group_id=? AND user_id=?`, id, u); err != nil {
			return err
		}
	}
	if len(userIDs) > 0 {
		_, err := s.exec(ctx, `UPDATE scim_groups SET updated_at=? WHERE id=?`, s.ms(), id)
		return err
	}
	return nil
}

// UserSCIMGroups lists the groups a user is a member of.
func (s *Store) UserSCIMGroups(ctx context.Context, userID string) ([]*SCIMGroup, error) {
	rows, err := s.query(ctx, `SELECT g.id,g.display_name,g.external_id,g.created_at,g.updated_at FROM scim_groups g
		JOIN scim_group_members m ON m.group_id=g.id WHERE m.user_id=? ORDER BY g.display_name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SCIMGroup
	for rows.Next() {
		g, err := scanSCIMGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

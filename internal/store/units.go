package store

// Organisational units, groups, unit admin assignments, group grants on
// presentations and participant sign-in records (exam mode).
//
// A user's home unit lives in its own table (user_units) rather than as a
// column of users, so the users table and its scan code stay untouched.
// Presentations have no unit column: they belong to their owner's unit.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// unitsMigration adds units, groups and participant SSO records.
var unitsMigration = []string{
	`CREATE TABLE org_units (
		id {KEY} PRIMARY KEY,
		parent_id {KEY} NOT NULL,
		name {TEXT} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX org_units_parent ON org_units (parent_id)`,
	`CREATE TABLE user_units (
		user_id {KEY} PRIMARY KEY,
		unit_id {KEY} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX user_units_unit ON user_units (unit_id)`,
	`CREATE TABLE unit_admins (
		user_id {KEY} NOT NULL,
		unit_id {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		granted_by {KEY} NOT NULL,
		PRIMARY KEY (user_id, unit_id)
	){TABLEOPTS}`,
	`CREATE INDEX unit_admins_unit ON unit_admins (unit_id)`,
	`CREATE TABLE operator_groups (
		id {KEY} PRIMARY KEY,
		unit_id {KEY} NOT NULL,
		name {TEXT} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX operator_groups_unit ON operator_groups (unit_id)`,
	`CREATE TABLE group_members (
		group_id {KEY} NOT NULL,
		user_id {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		PRIMARY KEY (group_id, user_id)
	){TABLEOPTS}`,
	`CREATE INDEX group_members_user ON group_members (user_id)`,
	`CREATE TABLE presentation_group_access (
		presentation_id {KEY} NOT NULL,
		group_id {KEY} NOT NULL,
		role {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		granted_by {KEY} NOT NULL,
		PRIMARY KEY (presentation_id, group_id)
	){TABLEOPTS}`,
	`CREATE INDEX presentation_group_access_group ON presentation_group_access (group_id)`,
	`CREATE TABLE participant_sso (
		presentation_id {KEY} NOT NULL,
		participant_id {KEY} NOT NULL,
		allowed {BOOL} NOT NULL,
		created_at {BIGINT} NOT NULL,
		PRIMARY KEY (presentation_id, participant_id)
	){TABLEOPTS}`,
	`CREATE INDEX participant_sso_created ON participant_sso (created_at)`,
}

// Limits of the organisation model.
const (
	MaxUnits                      = 2000
	MaxGroups                     = 5000
	MaxGroupMembers               = 5000
	MaxGroupGrantsPerPresentation = 50
	MaxUnitAdmins                 = 2000
)

// ---- units ----

// Unit is an organisational unit (a school, a department, …).
type Unit struct {
	ID        string `json:"id"`
	ParentID  string `json:"parent_id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
}

// CreateUnit inserts u.
func (s *Store) CreateUnit(ctx context.Context, u *Unit) error {
	if u.CreatedAt == 0 {
		u.CreatedAt = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO org_units (id,parent_id,name,created_at) VALUES (?,?,?,?)`, u.ID, u.ParentID, u.Name, u.CreatedAt)
	return s.conflict(err)
}

// UpdateUnit changes the name and parent of a unit.
func (s *Store) UpdateUnit(ctx context.Context, u *Unit) error {
	return affected(s.exec(ctx, `UPDATE org_units SET name=?, parent_id=? WHERE id=?`, u.Name, u.ParentID, u.ID))
}

// ListUnits returns every unit ordered by name.
func (s *Store) ListUnits(ctx context.Context) ([]Unit, error) {
	rows, err := s.query(ctx, `SELECT id,parent_id,name,created_at FROM org_units ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Unit{}
	for rows.Next() {
		var u Unit
		if err := rows.Scan(&u.ID, &u.ParentID, &u.Name, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ErrNotEmpty is returned when deleting a unit that still has sub-units,
// members, groups or unit admins.
var ErrNotEmpty = errors.New("not empty")

// DeleteUnit removes an empty unit.
func (s *Store) DeleteUnit(ctx context.Context, id string) error {
	for _, q := range []string{
		`SELECT COUNT(*) FROM org_units WHERE parent_id=?`,
		`SELECT COUNT(*) FROM user_units WHERE unit_id=?`,
		`SELECT COUNT(*) FROM operator_groups WHERE unit_id=?`,
		`SELECT COUNT(*) FROM unit_admins WHERE unit_id=?`,
	} {
		var n int
		if err := s.queryRow(ctx, q, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrNotEmpty
		}
	}
	return affected(s.exec(ctx, `DELETE FROM org_units WHERE id=?`, id))
}

// CountUnits returns the number of units.
func (s *Store) CountUnits(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM org_units`).Scan(&n)
	return n, err
}

// ---- home units ----

// SetUserUnit sets a user's home unit ("" removes it).
func (s *Store) SetUserUnit(ctx context.Context, userID, unitID string) error {
	if _, err := s.exec(ctx, `DELETE FROM user_units WHERE user_id=?`, userID); err != nil {
		return err
	}
	if unitID == "" {
		return nil
	}
	_, err := s.exec(ctx, `INSERT INTO user_units (user_id,unit_id) VALUES (?,?)`, userID, unitID)
	return s.conflict(err)
}

// UserUnit returns a user's home unit ("" when none).
func (s *Store) UserUnit(ctx context.Context, userID string) (string, error) {
	var u string
	err := s.queryRow(ctx, `SELECT unit_id FROM user_units WHERE user_id=?`, userID).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return u, err
}

// UserUnits maps every user with a home unit to it.
func (s *Store) UserUnits(ctx context.Context) (map[string]string, error) {
	rows, err := s.query(ctx, `SELECT user_id,unit_id FROM user_units`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var u, unit string
		if err := rows.Scan(&u, &unit); err != nil {
			return nil, err
		}
		out[u] = unit
	}
	return out, rows.Err()
}

// ---- unit admins ----

// UnitAdmin assigns delegated administration of a unit to a user.
type UnitAdmin struct {
	UserID    string `json:"user_id"`
	UnitID    string `json:"unit_id"`
	CreatedAt int64  `json:"created_at"`
	GrantedBy string `json:"granted_by"`
	// Joined from users for display.
	Email string `json:"email"`
	Name  string `json:"name"`
}

// AddUnitAdmin inserts an assignment (ErrConflict if it exists).
func (s *Store) AddUnitAdmin(ctx context.Context, a *UnitAdmin) error {
	if a.CreatedAt == 0 {
		a.CreatedAt = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO unit_admins (user_id,unit_id,created_at,granted_by) VALUES (?,?,?,?)`, a.UserID, a.UnitID, a.CreatedAt, a.GrantedBy)
	return s.conflict(err)
}

// RemoveUnitAdmin deletes an assignment.
func (s *Store) RemoveUnitAdmin(ctx context.Context, userID, unitID string) error {
	return affected(s.exec(ctx, `DELETE FROM unit_admins WHERE user_id=? AND unit_id=?`, userID, unitID))
}

// ListUnitAdmins returns every assignment ordered by unit and e-mail.
func (s *Store) ListUnitAdmins(ctx context.Context) ([]UnitAdmin, error) {
	rows, err := s.query(ctx, `SELECT a.user_id,a.unit_id,a.created_at,a.granted_by,COALESCE(u.email,''),COALESCE(u.name,'')
		FROM unit_admins a LEFT JOIN users u ON u.id=a.user_id ORDER BY a.unit_id, u.email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnitAdmin{}
	for rows.Next() {
		var a UnitAdmin
		if err := rows.Scan(&a.UserID, &a.UnitID, &a.CreatedAt, &a.GrantedBy, &a.Email, &a.Name); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AdminUnitsOf returns the units a user administers.
func (s *Store) AdminUnitsOf(ctx context.Context, userID string) ([]string, error) {
	return s.strings(ctx, `SELECT unit_id FROM unit_admins WHERE user_id=? ORDER BY unit_id`, userID)
}

func (s *Store) strings(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) count(ctx context.Context, q string, args ...any) (int, error) {
	var n int
	err := s.queryRow(ctx, q, args...).Scan(&n)
	return n, err
}

// CountUnitAdmins returns the number of assignments.
func (s *Store) CountUnitAdmins(ctx context.Context) (int, error) {
	return s.count(ctx, `SELECT COUNT(*) FROM unit_admins`)
}

// ---- groups ----

// Group is a named set of operators, within a unit or global (UnitID "").
type Group struct {
	ID        string `json:"id"`
	UnitID    string `json:"unit_id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	Members   int    `json:"members"`
}

// GroupMember is a user in a group.
type GroupMember struct {
	UserID   string `json:"user_id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
}

// GroupDirectory is the group storage that access decisions and the admin
// API use. The SQL store implements it; a directory fed by SCIM could
// implement it too (see docs/ARCHITECTURE.md).
type GroupDirectory interface {
	GetGroup(ctx context.Context, id string) (*Group, error)
	ListGroups(ctx context.Context) ([]Group, error)
	GroupsOfUser(ctx context.Context, userID string) ([]string, error)
	ListGroupMembers(ctx context.Context, groupID string) ([]GroupMember, error)
}

var _ GroupDirectory = (*Store)(nil)

// CreateGroup inserts g.
func (s *Store) CreateGroup(ctx context.Context, g *Group) error {
	if g.CreatedAt == 0 {
		g.CreatedAt = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO operator_groups (id,unit_id,name,created_at) VALUES (?,?,?,?)`, g.ID, g.UnitID, g.Name, g.CreatedAt)
	return s.conflict(err)
}

// UpdateGroup changes a group's name and unit.
func (s *Store) UpdateGroup(ctx context.Context, g *Group) error {
	return affected(s.exec(ctx, `UPDATE operator_groups SET name=?, unit_id=? WHERE id=?`, g.Name, g.UnitID, g.ID))
}

const groupCols = `g.id,g.unit_id,g.name,g.created_at,(SELECT COUNT(*) FROM group_members m WHERE m.group_id=g.id)`

func scanGroup(sc interface{ Scan(...any) error }) (*Group, error) {
	var g Group
	if err := sc.Scan(&g.ID, &g.UnitID, &g.Name, &g.CreatedAt, &g.Members); err != nil {
		return nil, notFound(err)
	}
	return &g, nil
}

// GetGroup loads a group.
func (s *Store) GetGroup(ctx context.Context, id string) (*Group, error) {
	return scanGroup(s.queryRow(ctx, `SELECT `+groupCols+` FROM operator_groups g WHERE g.id=?`, id))
}

// ListGroups returns every group ordered by name.
func (s *Store) ListGroups(ctx context.Context) ([]Group, error) {
	rows, err := s.query(ctx, `SELECT `+groupCols+` FROM operator_groups g ORDER BY g.name, g.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// CountGroups returns the number of groups.
func (s *Store) CountGroups(ctx context.Context) (int, error) {
	return s.count(ctx, `SELECT COUNT(*) FROM operator_groups`)
}

// DeleteGroup removes a group, its members and its grants.
func (s *Store) DeleteGroup(ctx context.Context, id string) error {
	if _, err := s.exec(ctx, `DELETE FROM group_members WHERE group_id=?`, id); err != nil {
		return err
	}
	if _, err := s.exec(ctx, `DELETE FROM presentation_group_access WHERE group_id=?`, id); err != nil {
		return err
	}
	return affected(s.exec(ctx, `DELETE FROM operator_groups WHERE id=?`, id))
}

// AddGroupMember adds a user to a group (idempotent).
func (s *Store) AddGroupMember(ctx context.Context, groupID, userID string) error {
	_, err := s.exec(ctx, s.d.insertIgnore("group_members", []string{"group_id", "user_id", "created_at"}), groupID, userID, s.ms())
	return err
}

// RemoveGroupMember removes a user from a group.
func (s *Store) RemoveGroupMember(ctx context.Context, groupID, userID string) error {
	return affected(s.exec(ctx, `DELETE FROM group_members WHERE group_id=? AND user_id=?`, groupID, userID))
}

// ListGroupMembers returns a group's members ordered by e-mail.
func (s *Store) ListGroupMembers(ctx context.Context, groupID string) ([]GroupMember, error) {
	rows, err := s.query(ctx, `SELECT m.user_id,u.email,u.name,u.disabled FROM group_members m JOIN users u ON u.id=m.user_id
		WHERE m.group_id=? ORDER BY u.email`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GroupMember{}
	for rows.Next() {
		var m GroupMember
		var dis int
		if err := rows.Scan(&m.UserID, &m.Email, &m.Name, &dis); err != nil {
			return nil, err
		}
		m.Disabled = dis == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

// GroupsOfUser returns the ids of the groups a user belongs to.
func (s *Store) GroupsOfUser(ctx context.Context, userID string) ([]string, error) {
	return s.strings(ctx, `SELECT group_id FROM group_members WHERE user_id=? ORDER BY group_id`, userID)
}

// SearchGroups finds groups whose name contains q (case-insensitive), at
// most limit.
func (s *Store) SearchGroups(ctx context.Context, q string, limit int) ([]Group, error) {
	pat := "%" + likeEscape(strings.ToLower(strings.TrimSpace(q))) + "%"
	rows, err := s.query(ctx, `SELECT `+groupCols+` FROM operator_groups g WHERE LOWER(g.name) LIKE ? ESCAPE '!' ORDER BY g.name, g.id LIMIT ?`, pat, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// ---- group grants ----

// GroupGrant gives every member of a group a share role on a presentation.
type GroupGrant struct {
	PresentationID string `json:"presentation_id"`
	GroupID        string `json:"group_id"`
	Role           string `json:"role"`
	CreatedAt      int64  `json:"created_at"`
	GrantedBy      string `json:"granted_by"`
	// Joined for display.
	Name    string `json:"name"`
	UnitID  string `json:"unit_id"`
	Members int    `json:"members"`
}

// PutGroupGrant inserts or updates a group grant and reports the previous
// role ("" when new).
func (s *Store) PutGroupGrant(ctx context.Context, g *GroupGrant) (string, error) {
	var prev string
	err := s.queryRow(ctx, `SELECT role FROM presentation_group_access WHERE presentation_id=? AND group_id=?`, g.PresentationID, g.GroupID).Scan(&prev)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if prev != "" {
		_, err = s.exec(ctx, `UPDATE presentation_group_access SET role=?, granted_by=? WHERE presentation_id=? AND group_id=?`, g.Role, g.GrantedBy, g.PresentationID, g.GroupID)
		return prev, err
	}
	if g.CreatedAt == 0 {
		g.CreatedAt = s.ms()
	}
	_, err = s.exec(ctx, `INSERT INTO presentation_group_access (presentation_id,group_id,role,created_at,granted_by) VALUES (?,?,?,?,?)`,
		g.PresentationID, g.GroupID, g.Role, g.CreatedAt, g.GrantedBy)
	return "", s.conflict(err)
}

// GetGroupGrantRole returns a group's role on a presentation or ErrNotFound.
func (s *Store) GetGroupGrantRole(ctx context.Context, presentationID, groupID string) (string, error) {
	var role string
	err := s.queryRow(ctx, `SELECT role FROM presentation_group_access WHERE presentation_id=? AND group_id=?`, presentationID, groupID).Scan(&role)
	return role, notFound(err)
}

// DeleteGroupGrant revokes a group grant.
func (s *Store) DeleteGroupGrant(ctx context.Context, presentationID, groupID string) error {
	return affected(s.exec(ctx, `DELETE FROM presentation_group_access WHERE presentation_id=? AND group_id=?`, presentationID, groupID))
}

// DeleteGroupGrants removes every group grant of a presentation.
func (s *Store) DeleteGroupGrants(ctx context.Context, presentationID string) error {
	_, err := s.exec(ctx, `DELETE FROM presentation_group_access WHERE presentation_id=?`, presentationID)
	return err
}

// CountGroupGrants returns the number of group grants on a presentation.
func (s *Store) CountGroupGrants(ctx context.Context, presentationID string) (int, error) {
	return s.count(ctx, `SELECT COUNT(*) FROM presentation_group_access WHERE presentation_id=?`, presentationID)
}

// ListGroupGrants returns a presentation's group grants ordered by name.
func (s *Store) ListGroupGrants(ctx context.Context, presentationID string) ([]GroupGrant, error) {
	rows, err := s.query(ctx, `SELECT a.presentation_id,a.group_id,a.role,a.created_at,a.granted_by,g.name,g.unit_id,
		(SELECT COUNT(*) FROM group_members m WHERE m.group_id=g.id)
		FROM presentation_group_access a JOIN operator_groups g ON g.id=a.group_id WHERE a.presentation_id=? ORDER BY g.name, g.id`, presentationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GroupGrant{}
	for rows.Next() {
		var g GroupGrant
		if err := rows.Scan(&g.PresentationID, &g.GroupID, &g.Role, &g.CreatedAt, &g.GrantedBy, &g.Name, &g.UnitID, &g.Members); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GroupGrantRoles returns the roles the groups of userID have on a
// presentation.
func (s *Store) GroupGrantRoles(ctx context.Context, presentationID, userID string) ([]string, error) {
	return s.strings(ctx, `SELECT a.role FROM presentation_group_access a JOIN group_members m ON m.group_id=a.group_id
		WHERE a.presentation_id=? AND m.user_id=?`, presentationID, userID)
}

// ListSharedViaGroups lists presentations shared with userID through their
// groups (one row per presentation and group; the caller merges).
func (s *Store) ListSharedViaGroups(ctx context.Context, userID string) ([]SharedPresentation, error) {
	cols := "p." + strings.ReplaceAll(presCols, ",", ",p.")
	rows, err := s.query(ctx, `SELECT `+cols+`,a.role,COALESCE(u.email,''),COALESCE(u.name,'')
		FROM presentation_group_access a JOIN group_members m ON m.group_id=a.group_id
		JOIN presentations p ON p.id=a.presentation_id LEFT JOIN users u ON u.id=p.owner_id
		WHERE m.user_id=? AND p.owner_id<>? ORDER BY p.updated_at DESC, p.id`, userID, userID)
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

// ListPresentationsByOwners lists the presentations of the given owners,
// newest first (used for a unit admin's read-only view).
func (s *Store) ListPresentationsByOwners(ctx context.Context, owners []string) ([]SharedPresentation, error) {
	out := []SharedPresentation{}
	if len(owners) == 0 {
		return out, nil
	}
	cols := "p." + strings.ReplaceAll(presCols, ",", ",p.")
	args := make([]any, len(owners))
	for i, o := range owners {
		args[i] = o
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(owners)), ",")
	rows, err := s.query(ctx, `SELECT `+cols+`,COALESCE(u.email,''),COALESCE(u.name,'')
		FROM presentations p LEFT JOIN users u ON u.id=p.owner_id WHERE p.owner_id IN (`+ph+`) ORDER BY p.updated_at DESC, p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sp SharedPresentation
		var email, name string
		p, err := scanPres(scanAppend{rows, []any{&email, &name}})
		if err != nil {
			return nil, err
		}
		sp.Presentation, sp.OwnerEmail, sp.OwnerName = p, email, name
		out = append(out, sp)
	}
	return out, rows.Err()
}

// deleteUserOrg removes a deleted user's unit, memberships and assignments.
func (s *Store) deleteUserOrg(ctx context.Context, userID string) error {
	for _, q := range []string{
		`DELETE FROM user_units WHERE user_id=?`,
		`DELETE FROM group_members WHERE user_id=?`,
		`DELETE FROM unit_admins WHERE user_id=?`,
	} {
		if _, err := s.exec(ctx, q, userID); err != nil {
			return err
		}
	}
	return nil
}

// ---- participant sign-in (exam mode) ----

// RecordParticipantSSO stores that a pseudonymous participant signed in to
// a presentation and whether the access policy admitted them. Nothing
// else about the person is stored.
func (s *Store) RecordParticipantSSO(ctx context.Context, presentationID, participantID string, allowed bool) error {
	_, err := s.exec(ctx, s.d.upsert("participant_sso", []string{"presentation_id", "participant_id", "allowed", "created_at"},
		[]string{"presentation_id", "participant_id"}, []string{"allowed", "created_at"}), presentationID, participantID, b2i(allowed), s.ms())
	return err
}

// ParticipantSSO is a stored participant sign-in record.
type ParticipantSSO struct {
	ParticipantID string `json:"participant_id"`
	Allowed       bool   `json:"allowed"`
	CreatedAt     int64  `json:"created_at"`
}

// ListParticipantSSO returns the sign-in records of a presentation.
func (s *Store) ListParticipantSSO(ctx context.Context, presentationID string) ([]ParticipantSSO, error) {
	rows, err := s.query(ctx, `SELECT participant_id,allowed,created_at FROM participant_sso WHERE presentation_id=? ORDER BY created_at, participant_id`, presentationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ParticipantSSO{}
	for rows.Next() {
		var r ParticipantSSO
		var ok int
		if err := rows.Scan(&r.ParticipantID, &ok, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Allowed = ok == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

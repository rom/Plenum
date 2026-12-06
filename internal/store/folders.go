package store

// Dashboard organisation: personal folders and presentation tags.
//
// Folders are flat and belong to one user. Which folder a presentation is
// filed in is stored per user (presentation_folders), so when presentations
// can be shared later every user keeps their own filing. Tags belong to the
// presentation itself and are visible to everyone who can see it.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"

	"github.com/rom/plenum/internal/model"
)

// foldersMigration adds the folder and tag tables (schema version 2).
var foldersMigration = []string{
	`CREATE TABLE folders (
		id {KEY} PRIMARY KEY,
		owner_id {KEY} NOT NULL,
		name {TEXT} NOT NULL,
		name_key {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX folders_owner_name ON folders (owner_id, name_key)`,
	`CREATE TABLE presentation_folders (
		user_id {KEY} NOT NULL,
		presentation_id {KEY} NOT NULL,
		folder_id {KEY} NOT NULL,
		PRIMARY KEY (user_id, presentation_id)
	){TABLEOPTS}`,
	`CREATE INDEX presentation_folders_folder ON presentation_folders (folder_id)`,
	`CREATE INDEX presentation_folders_pres ON presentation_folders (presentation_id)`,
	`CREATE TABLE presentation_tags (
		presentation_id {KEY} NOT NULL,
		tag {KEY} NOT NULL,
		PRIMARY KEY (presentation_id, tag)
	){TABLEOPTS}`,
}

// folderColorMigration (migration 27) adds the colour of a folder: a
// name from the theme package's folder palette, or "" for none.
var folderColorMigration = []string{
	`ALTER TABLE folders ADD COLUMN color {KEY} NOT NULL DEFAULT ''`,
}

// Folder is a user's folder on the dashboard. Count is the number of
// presentations the user filed in it; Color is a palette name or "".
type Folder struct {
	ID        string `json:"id"`
	OwnerID   string `json:"owner_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	CreatedAt int64  `json:"created_at"`
	Count     int    `json:"count"`
}

// folderKey hashes the case-folded name so the unique index has a fixed
// width on every database.
func folderKey(name string) string {
	sum := sha256.Sum256([]byte(model.FolderKey(name)))
	return hex.EncodeToString(sum[:])
}

// ListFolders returns a user's folders sorted by name, with counts.
func (s *Store) ListFolders(ctx context.Context, owner string) ([]Folder, error) {
	rows, err := s.query(ctx, `SELECT id,owner_id,name,color,created_at FROM folders WHERE owner_id=?`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Folder{}
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.OwnerID, &f.Name, &f.Color, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	counts := map[string]int{}
	crows, err := s.query(ctx, `SELECT folder_id, COUNT(*) FROM presentation_folders WHERE user_id=? GROUP BY folder_id`, owner)
	if err != nil {
		return nil, err
	}
	defer crows.Close()
	for crows.Next() {
		var id string
		var n int
		if err := crows.Scan(&id, &n); err != nil {
			return nil, err
		}
		counts[id] = n
	}
	if err := crows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Count = counts[out[i].ID]
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := model.FolderKey(out[i].Name), model.FolderKey(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetFolder loads one folder.
func (s *Store) GetFolder(ctx context.Context, id string) (*Folder, error) {
	var f Folder
	err := s.queryRow(ctx, `SELECT id,owner_id,name,color,created_at FROM folders WHERE id=?`, id).Scan(&f.ID, &f.OwnerID, &f.Name, &f.Color, &f.CreatedAt)
	if err != nil {
		return nil, notFound(err)
	}
	return &f, nil
}

// CountFolders returns how many folders a user has.
func (s *Store) CountFolders(ctx context.Context, owner string) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM folders WHERE owner_id=?`, owner).Scan(&n)
	return n, err
}

// CreateFolder stores a folder. A name already used by the owner (ignoring
// case) is ErrConflict.
func (s *Store) CreateFolder(ctx context.Context, f *Folder) error {
	f.CreatedAt = s.ms()
	_, err := s.exec(ctx, `INSERT INTO folders (id,owner_id,name,name_key,color,created_at) VALUES (?,?,?,?,?,?)`,
		f.ID, f.OwnerID, f.Name, folderKey(f.Name), f.Color, f.CreatedAt)
	return s.conflict(err)
}

// RenameFolder changes a folder's name (ErrConflict if the owner already
// has a folder of that name).
func (s *Store) RenameFolder(ctx context.Context, id, name string) error {
	res, err := s.exec(ctx, `UPDATE folders SET name=?, name_key=? WHERE id=?`, name, folderKey(name), id)
	if err != nil {
		return s.conflict(err)
	}
	return affected(res, nil)
}

// UpdateFolder stores a folder's name and colour (ErrConflict if the owner
// already has another folder of that name).
func (s *Store) UpdateFolder(ctx context.Context, f *Folder) error {
	res, err := s.exec(ctx, `UPDATE folders SET name=?, name_key=?, color=? WHERE id=?`, f.Name, folderKey(f.Name), f.Color, f.ID)
	if err != nil {
		return s.conflict(err)
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	// MySQL reports changed rows only: an unchanged row still exists.
	_, err = s.GetFolder(ctx, f.ID)
	return err
}

// DeleteFolder removes a folder; its presentations become unfiled.
func (s *Store) DeleteFolder(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM presentation_folders WHERE folder_id=?`), id); err != nil {
		return err
	}
	if err := affected(tx.ExecContext(ctx, s.d.rebind(`DELETE FROM folders WHERE id=?`), id)); err != nil {
		return err
	}
	return tx.Commit()
}

// SetPresentationFolder files a presentation in one of the user's folders;
// an empty folderID unfiles it. The caller checks that the folder belongs
// to the user and that the user may see the presentation.
func (s *Store) SetPresentationFolder(ctx context.Context, userID, presID, folderID string) error {
	if folderID == "" {
		_, err := s.exec(ctx, `DELETE FROM presentation_folders WHERE user_id=? AND presentation_id=?`, userID, presID)
		return err
	}
	_, err := s.exec(ctx, s.d.upsert("presentation_folders", []string{"user_id", "presentation_id", "folder_id"},
		[]string{"user_id", "presentation_id"}, []string{"folder_id"}), userID, presID, folderID)
	return err
}

// PresentationFolders maps presentation id to folder id for one user.
func (s *Store) PresentationFolders(ctx context.Context, userID string) (map[string]string, error) {
	rows, err := s.query(ctx, `SELECT presentation_id, folder_id FROM presentation_folders WHERE user_id=?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var p, f string
		if err := rows.Scan(&p, &f); err != nil {
			return nil, err
		}
		out[p] = f
	}
	return out, rows.Err()
}

// SetTags replaces the tags of a presentation (already normalised).
func (s *Store) SetTags(ctx context.Context, presID string, tags []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM presentation_tags WHERE presentation_id=?`), presID); err != nil {
		return err
	}
	for _, t := range tags {
		if _, err := tx.ExecContext(ctx, s.d.rebind(`INSERT INTO presentation_tags (presentation_id, tag) VALUES (?,?)`), presID, t); err != nil {
			return s.conflict(err)
		}
	}
	return tx.Commit()
}

// Tags maps presentation id to its sorted tags. A non-empty owner limits
// the result to that owner's presentations.
func (s *Store) Tags(ctx context.Context, owner string) (map[string][]string, error) {
	q := `SELECT t.presentation_id, t.tag FROM presentation_tags t`
	var args []any
	if owner != "" {
		q += ` JOIN presentations p ON p.id = t.presentation_id WHERE p.owner_id=?`
		args = append(args, owner)
	}
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var p, t string
		if err := rows.Scan(&p, &t); err != nil {
			return nil, err
		}
		out[p] = append(out[p], t)
	}
	for _, v := range out {
		sort.Strings(v)
	}
	return out, rows.Err()
}

// PresentationTags returns the sorted tags of one presentation.
func (s *Store) PresentationTags(ctx context.Context, presID string) ([]string, error) {
	rows, err := s.query(ctx, `SELECT tag FROM presentation_tags WHERE presentation_id=? ORDER BY tag`, presID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// deleteOrganisation removes a presentation's tags and filings.
func (s *Store) deleteOrganisation(ctx context.Context, presID string) error {
	if _, err := s.exec(ctx, `DELETE FROM presentation_tags WHERE presentation_id=?`, presID); err != nil {
		return err
	}
	_, err := s.exec(ctx, `DELETE FROM presentation_folders WHERE presentation_id=?`, presID)
	return err
}

// deleteUserFolders removes a user's folders and filings.
func (s *Store) deleteUserFolders(ctx context.Context, userID string) error {
	if _, err := s.exec(ctx, `DELETE FROM presentation_folders WHERE user_id=?`, userID); err != nil {
		return err
	}
	_, err := s.exec(ctx, `DELETE FROM folders WHERE owner_id=?`, userID)
	return err
}

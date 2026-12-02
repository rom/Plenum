package store

import (
	"context"
	"encoding/json"
)

// Presentation is a deck of slides owned by a user.
type Presentation struct {
	ID         string          `json:"id"`
	OwnerID    string          `json:"owner_id"`
	OwnerEmail string          `json:"owner_email,omitempty"`
	Title      string          `json:"title"`
	ThemeID    string          `json:"theme_id"`
	Settings   json.RawMessage `json:"settings"`
	CreatedAt  int64           `json:"created_at"`
	UpdatedAt  int64           `json:"updated_at"`
	SlideCount int             `json:"slide_count"`
	Slides     []*Slide        `json:"slides,omitempty"`
}

// Slide is one question or content page. Config is type-specific JSON that
// is validated by package slides before it is stored.
type Slide struct {
	ID             string          `json:"id"`
	PresentationID string          `json:"presentation_id"`
	Position       int             `json:"position"`
	Type           string          `json:"type"`
	Config         json.RawMessage `json:"config"`
	CreatedAt      int64           `json:"created_at"`
	UpdatedAt      int64           `json:"updated_at"`
}

// Theme holds branding (colours, fonts, backgrounds, frames, layout).
type Theme struct {
	ID        string          `json:"id"`
	OwnerID   string          `json:"owner_id"`
	Name      string          `json:"name"`
	Config    json.RawMessage `json:"config"`
	Builtin   bool            `json:"builtin"`
	CreatedAt int64           `json:"created_at"`
	UpdatedAt int64           `json:"updated_at"`
}

// Asset is an uploaded image or font.
type Asset struct {
	ID        string `json:"id"`
	OwnerID   string `json:"owner_id"`
	Kind      string `json:"kind"`
	Filename  string `json:"filename"`
	MIME      string `json:"mime"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	CreatedAt int64  `json:"created_at"`
	URL       string `json:"url"`
}

// CreatePresentation inserts a presentation (without slides).
func (s *Store) CreatePresentation(ctx context.Context, p *Presentation) error {
	if p.ID == "" {
		p.ID = NewID()
	}
	if len(p.Settings) == 0 {
		p.Settings = json.RawMessage(`{}`)
	}
	now := Now()
	p.CreatedAt, p.UpdatedAt = now, now
	_, err := s.exec(ctx, `INSERT INTO presentations (id, owner_id, title, theme_id, settings, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		p.ID, p.OwnerID, p.Title, p.ThemeID, string(p.Settings), now, now)
	return err
}

// UpdatePresentation saves title, theme and settings.
func (s *Store) UpdatePresentation(ctx context.Context, p *Presentation) error {
	p.UpdatedAt = Now()
	res, err := s.exec(ctx, `UPDATE presentations SET title=?, theme_id=?, settings=?, updated_at=? WHERE id=?`,
		p.Title, p.ThemeID, string(p.Settings), p.UpdatedAt, p.ID)
	if err != nil {
		return err
	}
	return mustAffect(res)
}

// TouchPresentation bumps updated_at.
func (s *Store) TouchPresentation(ctx context.Context, id string) {
	_, _ = s.exec(ctx, `UPDATE presentations SET updated_at=? WHERE id=?`, Now(), id)
}

// PresentationByID loads one presentation (without slides).
func (s *Store) PresentationByID(ctx context.Context, id string) (*Presentation, error) {
	var p Presentation
	var settings string
	err := s.queryRow(ctx, `SELECT p.id, p.owner_id, COALESCE(u.email,''), p.title, p.theme_id, p.settings, p.created_at, p.updated_at,
		(SELECT COUNT(*) FROM slides s WHERE s.presentation_id=p.id)
		FROM presentations p LEFT JOIN users u ON u.id=p.owner_id WHERE p.id=?`, id).
		Scan(&p.ID, &p.OwnerID, &p.OwnerEmail, &p.Title, &p.ThemeID, &settings, &p.CreatedAt, &p.UpdatedAt, &p.SlideCount)
	if err != nil {
		return nil, mapErr(err)
	}
	p.Settings = json.RawMessage(settings)
	return &p, nil
}

// ListPresentations lists presentations; an empty ownerID lists all (admin).
func (s *Store) ListPresentations(ctx context.Context, ownerID string) ([]*Presentation, error) {
	q := `SELECT p.id, p.owner_id, COALESCE(u.email,''), p.title, p.theme_id, p.settings, p.created_at, p.updated_at,
		(SELECT COUNT(*) FROM slides s WHERE s.presentation_id=p.id)
		FROM presentations p LEFT JOIN users u ON u.id=p.owner_id`
	var args []any
	if ownerID != "" {
		q += ` WHERE p.owner_id=?`
		args = append(args, ownerID)
	}
	q += ` ORDER BY p.updated_at DESC`
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Presentation{}
	for rows.Next() {
		var p Presentation
		var settings string
		if err := rows.Scan(&p.ID, &p.OwnerID, &p.OwnerEmail, &p.Title, &p.ThemeID, &settings, &p.CreatedAt, &p.UpdatedAt, &p.SlideCount); err != nil {
			return nil, err
		}
		p.Settings = json.RawMessage(settings)
		out = append(out, &p)
	}
	return out, rows.Err()
}

// DeletePresentation deletes a presentation and its slides/sessions.
func (s *Store) DeletePresentation(ctx context.Context, id string) error {
	// Explicit child deletes keep behaviour identical when FK cascades are off.
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM question_votes WHERE question_id IN (SELECT id FROM questions WHERE session_id IN (SELECT id FROM live_sessions WHERE presentation_id=?))`,
		`DELETE FROM questions WHERE session_id IN (SELECT id FROM live_sessions WHERE presentation_id=?)`,
		`DELETE FROM responses WHERE session_id IN (SELECT id FROM live_sessions WHERE presentation_id=?)`,
		`DELETE FROM participants WHERE session_id IN (SELECT id FROM live_sessions WHERE presentation_id=?)`,
		`DELETE FROM live_sessions WHERE presentation_id=?`,
		`DELETE FROM slides WHERE presentation_id=?`,
	} {
		if _, err := tx.ExecContext(ctx, s.q(q), id); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, s.q(`DELETE FROM presentations WHERE id=?`), id)
	if err != nil {
		return err
	}
	if err := mustAffect(res); err != nil {
		return err
	}
	return tx.Commit()
}

const slideCols = `id, presentation_id, position, type, config, created_at, updated_at`

func scanSlide(r scanner) (*Slide, error) {
	var sl Slide
	var cfg string
	if err := r.Scan(&sl.ID, &sl.PresentationID, &sl.Position, &sl.Type, &cfg, &sl.CreatedAt, &sl.UpdatedAt); err != nil {
		return nil, mapErr(err)
	}
	sl.Config = json.RawMessage(cfg)
	return &sl, nil
}

// Slides returns the ordered slides of a presentation.
func (s *Store) Slides(ctx context.Context, presentationID string) ([]*Slide, error) {
	rows, err := s.query(ctx, `SELECT `+slideCols+` FROM slides WHERE presentation_id=? ORDER BY position, created_at`, presentationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Slide{}
	for rows.Next() {
		sl, err := scanSlide(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}

// SlideByID loads a slide.
func (s *Store) SlideByID(ctx context.Context, id string) (*Slide, error) {
	return scanSlide(s.queryRow(ctx, `SELECT `+slideCols+` FROM slides WHERE id=?`, id))
}

// CreateSlide appends a slide at the given position (or at the end if < 0).
func (s *Store) CreateSlide(ctx context.Context, sl *Slide) error {
	if sl.ID == "" {
		sl.ID = NewID()
	}
	if sl.Position < 0 {
		var max int
		if err := s.queryRow(ctx, `SELECT COALESCE(MAX(position),-1) FROM slides WHERE presentation_id=?`, sl.PresentationID).Scan(&max); err != nil {
			return err
		}
		sl.Position = max + 1
	} else {
		if _, err := s.exec(ctx, `UPDATE slides SET position=position+1 WHERE presentation_id=? AND position>=?`, sl.PresentationID, sl.Position); err != nil {
			return err
		}
	}
	now := Now()
	sl.CreatedAt, sl.UpdatedAt = now, now
	_, err := s.exec(ctx, `INSERT INTO slides (`+slideCols+`) VALUES (?,?,?,?,?,?,?)`,
		sl.ID, sl.PresentationID, sl.Position, sl.Type, string(sl.Config), now, now)
	if err == nil {
		s.TouchPresentation(ctx, sl.PresentationID)
	}
	return err
}

// UpdateSlide saves type and config.
func (s *Store) UpdateSlide(ctx context.Context, sl *Slide) error {
	sl.UpdatedAt = Now()
	res, err := s.exec(ctx, `UPDATE slides SET type=?, config=?, updated_at=? WHERE id=?`, sl.Type, string(sl.Config), sl.UpdatedAt, sl.ID)
	if err != nil {
		return err
	}
	s.TouchPresentation(ctx, sl.PresentationID)
	return mustAffect(res)
}

// DeleteSlide removes a slide and compacts positions.
func (s *Store) DeleteSlide(ctx context.Context, sl *Slide) error {
	if _, err := s.exec(ctx, `DELETE FROM slides WHERE id=?`, sl.ID); err != nil {
		return err
	}
	_, err := s.exec(ctx, `UPDATE slides SET position=position-1 WHERE presentation_id=? AND position>?`, sl.PresentationID, sl.Position)
	s.TouchPresentation(ctx, sl.PresentationID)
	return err
}

// ReorderSlides sets positions to match the given ordered id list.
func (s *Store) ReorderSlides(ctx context.Context, presentationID string, ids []string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE slides SET position=? WHERE id=? AND presentation_id=?`), i, id, presentationID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.TouchPresentation(ctx, presentationID)
	return nil
}

// CountPresentations returns the number of presentations.
func (s *Store) CountPresentations(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM presentations`).Scan(&n)
	return n, err
}

// --- themes ---

// CreateTheme inserts a theme.
func (s *Store) CreateTheme(ctx context.Context, t *Theme) error {
	if t.ID == "" {
		t.ID = NewID()
	}
	now := Now()
	t.CreatedAt, t.UpdatedAt = now, now
	_, err := s.exec(ctx, `INSERT INTO themes (id, owner_id, name, config, created_at, updated_at) VALUES (?,?,?,?,?,?)`,
		t.ID, t.OwnerID, t.Name, string(t.Config), now, now)
	return err
}

// UpdateTheme saves a theme.
func (s *Store) UpdateTheme(ctx context.Context, t *Theme) error {
	t.UpdatedAt = Now()
	res, err := s.exec(ctx, `UPDATE themes SET name=?, config=?, updated_at=? WHERE id=?`, t.Name, string(t.Config), t.UpdatedAt, t.ID)
	if err != nil {
		return err
	}
	return mustAffect(res)
}

// ThemeByID loads a theme.
func (s *Store) ThemeByID(ctx context.Context, id string) (*Theme, error) {
	var t Theme
	var cfg string
	err := s.queryRow(ctx, `SELECT id, owner_id, name, config, created_at, updated_at FROM themes WHERE id=?`, id).
		Scan(&t.ID, &t.OwnerID, &t.Name, &cfg, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	t.Config = json.RawMessage(cfg)
	return &t, nil
}

// ListThemes lists themes visible to an owner (their own + shared ones with empty owner).
func (s *Store) ListThemes(ctx context.Context, ownerID string) ([]*Theme, error) {
	rows, err := s.query(ctx, `SELECT id, owner_id, name, config, created_at, updated_at FROM themes WHERE owner_id=? OR owner_id='' ORDER BY name`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Theme{}
	for rows.Next() {
		var t Theme
		var cfg string
		if err := rows.Scan(&t.ID, &t.OwnerID, &t.Name, &cfg, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.Config = json.RawMessage(cfg)
		out = append(out, &t)
	}
	return out, rows.Err()
}

// DeleteTheme removes a theme.
func (s *Store) DeleteTheme(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM themes WHERE id=?`, id)
	if err != nil {
		return err
	}
	return mustAffect(res)
}

// --- assets ---

// CreateAsset records an uploaded file.
func (s *Store) CreateAsset(ctx context.Context, a *Asset) error {
	if a.ID == "" {
		a.ID = NewID()
	}
	a.CreatedAt = Now()
	_, err := s.exec(ctx, `INSERT INTO assets (id, owner_id, kind, filename, mime, size, sha256, created_at) VALUES (?,?,?,?,?,?,?,?)`,
		a.ID, a.OwnerID, a.Kind, a.Filename, a.MIME, a.Size, a.SHA256, a.CreatedAt)
	return err
}

// AssetByID loads an asset.
func (s *Store) AssetByID(ctx context.Context, id string) (*Asset, error) {
	var a Asset
	err := s.queryRow(ctx, `SELECT id, owner_id, kind, filename, mime, size, sha256, created_at FROM assets WHERE id=?`, id).
		Scan(&a.ID, &a.OwnerID, &a.Kind, &a.Filename, &a.MIME, &a.Size, &a.SHA256, &a.CreatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	return &a, nil
}

// ListAssets lists a user's uploads.
func (s *Store) ListAssets(ctx context.Context, ownerID string) ([]*Asset, error) {
	rows, err := s.query(ctx, `SELECT id, owner_id, kind, filename, mime, size, sha256, created_at FROM assets WHERE owner_id=? ORDER BY created_at DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Asset{}
	for rows.Next() {
		var a Asset
		if err := rows.Scan(&a.ID, &a.OwnerID, &a.Kind, &a.Filename, &a.MIME, &a.Size, &a.SHA256, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &a)
	}
	return out, rows.Err()
}

// DeleteAsset removes an asset row.
func (s *Store) DeleteAsset(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM assets WHERE id=?`, id)
	if err != nil {
		return err
	}
	return mustAffect(res)
}

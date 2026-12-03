package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/rom/plenum/internal/model"
)

// MaxOrgTemplates bounds the organisation template gallery.
const MaxOrgTemplates = 500

// OrgTemplate is a presentation published to the organisation's template
// gallery. It is a snapshot: later edits of the source presentation do not
// change it, and it never contains participant data.
type OrgTemplate struct {
	ID            string `json:"id"`
	SourceID      string `json:"source_id"`
	PublisherID   string `json:"publisher_id"`
	PublisherName string `json:"publisher_name"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Category      string `json:"category"`
	Language      string `json:"language"`
	Featured      bool   `json:"featured"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
	// Presentation is the snapshot (title, settings and slides only).
	Presentation *model.Presentation `json:"-"`
}

type templateDoc struct {
	Title    string         `json:"title"`
	Settings model.Settings `json:"settings"`
	Slides   []model.Slide  `json:"slides"`
}

const tplCols = `t.id,t.source_id,t.publisher_id,COALESCE(u.name,''),t.title,t.description,t.category,t.language,t.doc,t.featured,t.created_at,t.updated_at`

func scanTemplate(sc interface{ Scan(...any) error }) (*OrgTemplate, error) {
	var t OrgTemplate
	var doc string
	var featured int
	if err := sc.Scan(&t.ID, &t.SourceID, &t.PublisherID, &t.PublisherName, &t.Title, &t.Description, &t.Category,
		&t.Language, &doc, &featured, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	var d templateDoc
	if err := json.Unmarshal([]byte(doc), &d); err != nil {
		return nil, fmt.Errorf("store: corrupt template %s: %w", t.ID, err)
	}
	if d.Slides == nil {
		d.Slides = []model.Slide{}
	}
	t.Featured = featured == 1
	t.Presentation = &model.Presentation{Title: d.Title, Settings: d.Settings, Slides: d.Slides}
	return &t, nil
}

// CreateOrgTemplate stores a new gallery template. t.ID must be set.
func (s *Store) CreateOrgTemplate(ctx context.Context, t *OrgTemplate) error {
	now := s.ms()
	t.CreatedAt, t.UpdatedAt = now, now
	p := t.Presentation
	doc := mustJSON(templateDoc{Title: p.Title, Settings: p.Settings, Slides: p.Slides})
	_, err := s.exec(ctx, `INSERT INTO org_templates (id,source_id,publisher_id,title,description,category,language,doc,featured,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, t.ID, t.SourceID, t.PublisherID, t.Title, t.Description, t.Category, t.Language,
		doc, b2i(t.Featured), t.CreatedAt, t.UpdatedAt)
	return err
}

// GetOrgTemplate loads one gallery template.
func (s *Store) GetOrgTemplate(ctx context.Context, id string) (*OrgTemplate, error) {
	return scanTemplate(s.queryRow(ctx, `SELECT `+tplCols+` FROM org_templates t LEFT JOIN users u ON u.id=t.publisher_id WHERE t.id=?`, id))
}

// ListOrgTemplates lists the gallery, featured templates first, then the
// newest.
func (s *Store) ListOrgTemplates(ctx context.Context) ([]*OrgTemplate, error) {
	rows, err := s.query(ctx, `SELECT `+tplCols+` FROM org_templates t LEFT JOIN users u ON u.id=t.publisher_id
		ORDER BY t.featured DESC, t.created_at DESC, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*OrgTemplate{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CountOrgTemplates returns the size of the gallery.
func (s *Store) CountOrgTemplates(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM org_templates`).Scan(&n)
	return n, err
}

// SetOrgTemplateFeatured features or unfeatures a template.
func (s *Store) SetOrgTemplateFeatured(ctx context.Context, id string, featured bool) error {
	return affected(s.exec(ctx, `UPDATE org_templates SET featured=?,updated_at=? WHERE id=?`, b2i(featured), s.ms(), id))
}

// DeleteOrgTemplate removes a template from the gallery.
func (s *Store) DeleteOrgTemplate(ctx context.Context, id string) error {
	return affected(s.exec(ctx, `DELETE FROM org_templates WHERE id=?`, id))
}

// MediaExists reports whether an uploaded image exists (without loading
// its bytes).
func (s *Store) MediaExists(ctx context.Context, id string) (bool, error) {
	var n int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM media WHERE id=?`, id).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

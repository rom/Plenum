package store

import (
	"context"
	"database/sql"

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
	// Tags are the catalogue item's tags.
	Tags      []string `json:"tags"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
	// Presentation is the snapshot (title, settings and slides only).
	Presentation *model.Presentation `json:"-"`
}

// The gallery is a view of the content catalogue: approved, not retired
// organisation-scope items of kind template (see catalogue.go). This file
// keeps the gallery's original store API.

const tplWhere = ` WHERE i.kind='template' AND i.scope='org' AND i.approved_version>0 AND i.status<>'retired'`

const tplFrom = ` FROM catalogue_items i LEFT JOIN users u ON u.id=i.owner_id
	LEFT JOIN catalogue_versions v ON v.item_id=i.id AND v.version=i.approved_version`

func scanTemplate(sc interface{ Scan(...any) error }) (*OrgTemplate, error) {
	var doc sql.NullString
	it, err := scanCatalogueItem(sc, &doc)
	if err != nil {
		return nil, err
	}
	d, err := decodeCatalogueDoc(it.ID, doc.String)
	if err != nil {
		return nil, err
	}
	return &OrgTemplate{ID: it.ID, SourceID: it.SourceID, PublisherID: it.OwnerID, PublisherName: it.OwnerName, Title: it.Title,
		Description: it.Description, Category: it.Category, Language: it.Language, Featured: it.Featured, Tags: it.Tags, CreatedAt: it.CreatedAt,
		UpdatedAt: it.UpdatedAt, Presentation: &model.Presentation{Title: d.Title, Settings: d.Settings, Slides: d.Slides}}, nil
}

// CreateOrgTemplate stores a new gallery template: an approved
// organisation-scope catalogue item. t.ID must be set.
func (s *Store) CreateOrgTemplate(ctx context.Context, t *OrgTemplate) error {
	p := t.Presentation
	it := &CatalogueItem{ID: t.ID, Kind: model.KindTemplate, Scope: model.ScopeOrg, OwnerID: t.PublisherID, Status: model.StatusApproved,
		Title: t.Title, Description: t.Description, Category: t.Category, Language: t.Language, Featured: t.Featured, SourceID: t.SourceID}
	if err := s.CreateCatalogueItem(ctx, it, &CatalogueDoc{Title: p.Title, Settings: p.Settings, Slides: p.Slides}, t.PublisherID); err != nil {
		return err
	}
	t.CreatedAt, t.UpdatedAt = it.CreatedAt, it.UpdatedAt
	return nil
}

// GetOrgTemplate loads one gallery template (its approved version).
func (s *Store) GetOrgTemplate(ctx context.Context, id string) (*OrgTemplate, error) {
	return scanTemplate(s.queryRow(ctx, `SELECT `+catItemCols+`,v.doc`+tplFrom+tplWhere+` AND i.id=?`, id))
}

// ListOrgTemplates lists the gallery, featured templates first, then the
// newest.
func (s *Store) ListOrgTemplates(ctx context.Context) ([]*OrgTemplate, error) {
	rows, err := s.query(ctx, `SELECT `+catItemCols+`,v.doc`+tplFrom+tplWhere+` ORDER BY i.featured DESC, i.created_at DESC, i.id`)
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
	return s.count(ctx, `SELECT COUNT(*) FROM catalogue_items i`+tplWhere)
}

// SetOrgTemplateFeatured features or unfeatures a template.
func (s *Store) SetOrgTemplateFeatured(ctx context.Context, id string, featured bool) error {
	return affected(s.exec(ctx, `UPDATE catalogue_items SET featured=?,updated_at=? WHERE id=? AND kind='template' AND scope='org'`,
		b2i(featured), s.ms(), id))
}

// DeleteOrgTemplate removes a template from the gallery (and the
// catalogue).
func (s *Store) DeleteOrgTemplate(ctx context.Context, id string) error {
	if _, err := s.GetOrgTemplate(ctx, id); err != nil {
		return err
	}
	return s.DeleteCatalogueItem(ctx, id)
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

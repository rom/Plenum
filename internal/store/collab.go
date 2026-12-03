package store

import (
	"context"
	"errors"

	"github.com/rom/plenum/internal/model"
)

// collabMigration adds the revision counter used for optimistic
// concurrency between editors, and the organisation template gallery.
var collabMigration = []string{
	`ALTER TABLE presentations ADD COLUMN revision {BIGINT} NOT NULL DEFAULT 0`,
	`CREATE TABLE org_templates (
		id {KEY} PRIMARY KEY,
		source_id {KEY} NOT NULL,
		publisher_id {KEY} NOT NULL,
		title {TEXT} NOT NULL,
		description {TEXT} NOT NULL,
		category {KEY} NOT NULL,
		language {KEY} NOT NULL,
		doc {DOC} NOT NULL,
		featured {BOOL} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX org_templates_created ON org_templates (created_at)`,
}

// UpdatePresentationRev writes p (title, settings, slides, collaboration
// stamps, owner and archived flag) only if the stored revision still is
// base, and sets the revision to base+1. A concurrent writer that got there
// first makes it fail with ErrStale; a missing presentation with
// ErrNotFound.
func (s *Store) UpdatePresentationRev(ctx context.Context, p *model.Presentation, base int64) error {
	now := s.ms()
	if now <= p.UpdatedAt {
		now = p.UpdatedAt + 1
	}
	doc := mustJSON(presDoc{Settings: p.Settings, Slides: p.Slides, Collab: p.Collab})
	res, err := s.exec(ctx, `UPDATE presentations SET title=?,doc=?,owner_id=?,archived=?,updated_at=?,revision=? WHERE id=? AND revision=?`,
		p.Title, doc, p.OwnerID, b2i(p.Archived), now, base+1, p.ID, base)
	if err := affected(res, err); err != nil {
		if errors.Is(err, ErrNotFound) {
			if _, gerr := s.GetPresentation(ctx, p.ID); gerr == nil {
				return ErrStale
			}
		}
		return err
	}
	p.UpdatedAt, p.Revision = now, base+1
	return nil
}

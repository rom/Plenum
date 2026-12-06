package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rom/plenum/internal/model"
)

// Version history of presentations (migration 29). A version is a full
// copy of the document (title, settings and slides) at one moment:
// automatic ones are taken while people edit (at most one per interval),
// when a session starts, on import, before a restore and when the deck is
// published as a template; named ones are saved on purpose and are never
// pruned automatically. Versions go with the presentation: the trash keeps
// them, a hard delete removes them.
var versionsMigration = []string{
	`CREATE TABLE presentation_versions (
		id {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		seq {BIGINT} NOT NULL,
		kind {KEY} NOT NULL,
		reason {KEY} NOT NULL,
		name {TEXT} NOT NULL,
		author_id {KEY} NOT NULL,
		revision {BIGINT} NOT NULL,
		title {TEXT} NOT NULL,
		slides {INT} NOT NULL,
		size {BIGINT} NOT NULL,
		summary {TEXT} NOT NULL,
		doc {DOC} NOT NULL,
		saved_at {BIGINT} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX presentation_versions_seq ON presentation_versions (presentation_id, seq)`,
	`CREATE INDEX presentation_versions_author ON presentation_versions (author_id)`,
}

// Kinds of versions.
const (
	VersionAuto  = "auto"
	VersionNamed = "named"
)

// Reasons an automatic version was taken (named versions use
// VersionManual).
const (
	ReasonEdit          = "edit"
	ReasonSession       = "session"
	ReasonImport        = "import"
	ReasonBeforeRestore = "before_restore"
	ReasonTemplate      = "template"
	ReasonManual        = "manual"
)

// ErrVersionLimit means a named version cannot be added (or an automatic
// one named) because the presentation already has as many named versions,
// or as many bytes of them, as allowed.
var ErrVersionLimit = errors.New("too many named versions")

// Version is one stored version of a presentation. Doc is only filled by
// GetVersion and VersionDocs.
type Version struct {
	ID             string `json:"id"`
	PresentationID string `json:"presentation_id"`
	// Seq numbers the versions of one presentation (1, 2, ...).
	Seq      int64  `json:"seq"`
	Kind     string `json:"kind"`
	Reason   string `json:"reason"`
	Name     string `json:"name"`
	AuthorID string `json:"author_id"`
	// AuthorName and AuthorEmail come from the user account (empty when
	// the account was deleted).
	AuthorName  string `json:"-"`
	AuthorEmail string `json:"-"`
	Revision    int64  `json:"revision"`
	Title       string `json:"title"`
	Slides      int    `json:"slides"`
	Size        int64  `json:"size"`
	// Summary is the change summary against the version before it, as
	// JSON (see collab.DiffSummary).
	Summary json.RawMessage `json:"summary"`
	// SavedAt is when the copied state was saved; CreatedAt when the copy
	// was taken.
	SavedAt   int64               `json:"saved_at"`
	CreatedAt int64               `json:"created_at"`
	Doc       *model.Presentation `json:"-"`
}

// VersionLimits bounds the versions of one presentation. Zero means no
// limit.
type VersionLimits struct {
	// MaxAuto automatic versions are kept; older ones are pruned.
	MaxAuto int
	// MaxNamed named versions may exist; more are refused.
	MaxNamed int
	// MaxBytes bounds the stored documents of all versions together:
	// automatic ones are pruned oldest first to stay under it, and a
	// named version that would not fit next to the other named ones is
	// refused.
	MaxBytes int64
}

type versionDoc struct {
	Title    string         `json:"title"`
	Settings model.Settings `json:"settings"`
	Slides   []model.Slide  `json:"slides"`
}

// VersionDocJSON is the stored form of p's document (also its size).
func VersionDocJSON(p *model.Presentation) string {
	return mustJSON(versionDoc{Title: p.Title, Settings: p.Settings, Slides: p.Slides})
}

const versionCols = `v.id,v.presentation_id,v.seq,v.kind,v.reason,v.name,v.author_id,COALESCE(u.name,''),COALESCE(u.email,''),
	v.revision,v.title,v.slides,v.size,v.summary,v.saved_at,v.created_at`

const versionFrom = ` FROM presentation_versions v LEFT JOIN users u ON u.id=v.author_id`

func scanVersion(sc interface{ Scan(...any) error }, withDoc bool) (*Version, error) {
	var v Version
	var sum, doc string
	dst := []any{&v.ID, &v.PresentationID, &v.Seq, &v.Kind, &v.Reason, &v.Name, &v.AuthorID, &v.AuthorName, &v.AuthorEmail,
		&v.Revision, &v.Title, &v.Slides, &v.Size, &sum, &v.SavedAt, &v.CreatedAt}
	if withDoc {
		dst = append(dst, &doc)
	}
	if err := sc.Scan(dst...); err != nil {
		return nil, notFound(err)
	}
	if json.Valid([]byte(sum)) {
		v.Summary = json.RawMessage(sum)
	} else {
		v.Summary = json.RawMessage("{}")
	}
	if withDoc {
		var d versionDoc
		if err := json.Unmarshal([]byte(doc), &d); err != nil {
			return nil, fmt.Errorf("store: corrupt version %s: %w", v.ID, err)
		}
		if d.Slides == nil {
			d.Slides = []model.Slide{}
		}
		v.Doc = &model.Presentation{ID: v.PresentationID, Title: d.Title, Settings: d.Settings, Slides: d.Slides}
	}
	return &v, nil
}

func scanVersions(rows *sql.Rows, withDoc bool) ([]Version, error) {
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		v, err := scanVersion(rows, withDoc)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

// AddVersion stores v with the document of p and prunes automatic
// versions beyond the limits (never v itself). v.ID, Kind, Reason, Name,
// AuthorID, Summary and SavedAt are the caller's; Seq, Revision, Title,
// Slides, Size and CreatedAt are filled in.
func (s *Store) AddVersion(ctx context.Context, v *Version, p *model.Presentation, lim VersionLimits) error {
	doc := VersionDocJSON(p)
	v.PresentationID, v.Revision, v.Title, v.Slides, v.Size = p.ID, p.Revision, p.Title, len(p.Slides), int64(len(doc))
	v.CreatedAt = s.ms()
	if v.SavedAt == 0 {
		v.SavedAt = v.CreatedAt
	}
	if len(v.Summary) == 0 {
		v.Summary = json.RawMessage("{}")
	}
	if v.Kind == VersionNamed {
		if err := s.namedRoom(ctx, v.PresentationID, v.Size, lim); err != nil {
			return err
		}
	}
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		var seq int64
		if err = s.queryRow(ctx, `SELECT COALESCE(MAX(seq),0) FROM presentation_versions WHERE presentation_id=?`, v.PresentationID).Scan(&seq); err != nil {
			return err
		}
		v.Seq = seq + 1
		_, err = s.exec(ctx, `INSERT INTO presentation_versions (id,presentation_id,seq,kind,reason,name,author_id,revision,title,slides,size,
			summary,doc,saved_at,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			v.ID, v.PresentationID, v.Seq, v.Kind, v.Reason, v.Name, v.AuthorID, v.Revision, v.Title, v.Slides, v.Size,
			string(v.Summary), doc, v.SavedAt, v.CreatedAt)
		if err == nil || !s.d.isUniqueViolation(err) {
			break
		}
	}
	if err != nil {
		return s.conflict(err)
	}
	return s.pruneVersions(ctx, v.PresentationID, v.ID, lim)
}

// namedRoom checks that one more named version of size bytes fits.
func (s *Store) namedRoom(ctx context.Context, presID string, size int64, lim VersionLimits) error {
	var n, bytes int64
	if err := s.queryRow(ctx, `SELECT COUNT(*),COALESCE(SUM(size),0) FROM presentation_versions WHERE presentation_id=? AND kind=?`,
		presID, VersionNamed).Scan(&n, &bytes); err != nil {
		return err
	}
	if (lim.MaxNamed > 0 && n >= int64(lim.MaxNamed)) || (lim.MaxBytes > 0 && bytes+size > lim.MaxBytes) {
		return ErrVersionLimit
	}
	return nil
}

// pruneVersions deletes the oldest automatic versions (except keep) while
// there are more than allowed or all versions together are too large.
func (s *Store) pruneVersions(ctx context.Context, presID, keep string, lim VersionLimits) error {
	rows, err := s.query(ctx, `SELECT id,kind,size FROM presentation_versions WHERE presentation_id=? ORDER BY seq`, presID)
	if err != nil {
		return err
	}
	type entry struct {
		id   string
		size int64
	}
	var autos []entry
	var total int64
	for rows.Next() {
		var e entry
		var kind string
		if err := rows.Scan(&e.id, &kind, &e.size); err != nil {
			rows.Close()
			return err
		}
		total += e.size
		if kind == VersionAuto && e.id != keep {
			autos = append(autos, e)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	keptAuto := len(autos)
	if keep != "" {
		var kind string
		if err := s.queryRow(ctx, `SELECT kind FROM presentation_versions WHERE id=?`, keep).Scan(&kind); err == nil && kind == VersionAuto {
			keptAuto++
		}
	}
	for _, e := range autos {
		overCount := lim.MaxAuto > 0 && keptAuto > lim.MaxAuto
		overBytes := lim.MaxBytes > 0 && total > lim.MaxBytes
		if !overCount && !overBytes {
			break
		}
		if _, err := s.exec(ctx, `DELETE FROM presentation_versions WHERE id=?`, e.id); err != nil {
			return err
		}
		keptAuto--
		total -= e.size
	}
	return nil
}

// LatestVersion returns the newest version of a presentation (without
// its document), or ErrNotFound when it has none.
func (s *Store) LatestVersion(ctx context.Context, presID string) (*Version, error) {
	return scanVersion(s.queryRow(ctx, `SELECT `+versionCols+versionFrom+` WHERE v.presentation_id=? ORDER BY v.seq DESC LIMIT 1`, presID), false)
}

// ListVersions lists the versions of a presentation, newest first, without
// their documents.
func (s *Store) ListVersions(ctx context.Context, presID string) ([]Version, error) {
	rows, err := s.query(ctx, `SELECT `+versionCols+versionFrom+` WHERE v.presentation_id=? ORDER BY v.seq DESC`, presID)
	if err != nil {
		return nil, err
	}
	return scanVersions(rows, false)
}

// VersionDocs lists the versions of a presentation with their documents,
// oldest first.
func (s *Store) VersionDocs(ctx context.Context, presID string) ([]Version, error) {
	rows, err := s.query(ctx, `SELECT `+versionCols+`,v.doc`+versionFrom+` WHERE v.presentation_id=? ORDER BY v.seq`, presID)
	if err != nil {
		return nil, err
	}
	return scanVersions(rows, true)
}

// GetVersion loads one version of a presentation with its document.
func (s *Store) GetVersion(ctx context.Context, presID, id string) (*Version, error) {
	return scanVersion(s.queryRow(ctx, `SELECT `+versionCols+`,v.doc`+versionFrom+` WHERE v.presentation_id=? AND v.id=?`, presID, id), true)
}

// PreviousVersion returns the version before seq (with its document), or
// ErrNotFound.
func (s *Store) PreviousVersion(ctx context.Context, presID string, seq int64) (*Version, error) {
	return scanVersion(s.queryRow(ctx, `SELECT `+versionCols+`,v.doc`+versionFrom+` WHERE v.presentation_id=? AND v.seq<?
		ORDER BY v.seq DESC LIMIT 1`, presID, seq), true)
}

// NameVersion gives a version a name. An automatic version becomes a named
// one (kept until deleted), which needs room under the limits.
func (s *Store) NameVersion(ctx context.Context, presID, id, name string, lim VersionLimits) error {
	v, err := s.GetVersion(ctx, presID, id)
	if err != nil {
		return err
	}
	if v.Kind != VersionNamed {
		if err := s.namedRoom(ctx, presID, v.Size, lim); err != nil {
			return err
		}
	}
	_, err = s.exec(ctx, `UPDATE presentation_versions SET name=?,kind=? WHERE presentation_id=? AND id=?`, name, VersionNamed, presID, id)
	return err
}

// DeleteVersion removes one version of a presentation.
func (s *Store) DeleteVersion(ctx context.Context, presID, id string) error {
	return affected(s.exec(ctx, `DELETE FROM presentation_versions WHERE presentation_id=? AND id=?`, presID, id))
}

// deleteVersions removes every version of a presentation (hard delete).
func (s *Store) deleteVersions(ctx context.Context, presID string) error {
	_, err := s.exec(ctx, `DELETE FROM presentation_versions WHERE presentation_id=?`, presID)
	return err
}

// forgetVersionAuthor removes a deleted user from the versions they made;
// the versions stay with their presentations.
func (s *Store) forgetVersionAuthor(ctx context.Context, userID string) error {
	_, err := s.exec(ctx, `UPDATE presentation_versions SET author_id=? WHERE author_id=?`, "", userID)
	return err
}

// VersionSlide is one version as seen by one slide: the slide's content in
// that version (nil when the version does not have it), its index and the
// id of the slide before it ("" when it is the first).
type VersionSlide struct {
	Version
	Slide *model.Slide
	Index int
	After string
}

// VersionSlides lists the versions of a presentation oldest first, each
// with the slide slideID as it was in that version. Documents are read one
// at a time and only that slide is decoded.
func (s *Store) VersionSlides(ctx context.Context, presID, slideID string) ([]VersionSlide, error) {
	rows, err := s.query(ctx, `SELECT `+versionCols+`,v.doc`+versionFrom+` WHERE v.presentation_id=? ORDER BY v.seq`, presID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VersionSlide{}
	for rows.Next() {
		var vs VersionSlide
		var sum, doc string
		if err := rows.Scan(&vs.ID, &vs.PresentationID, &vs.Seq, &vs.Kind, &vs.Reason, &vs.Name, &vs.AuthorID, &vs.AuthorName,
			&vs.AuthorEmail, &vs.Revision, &vs.Title, &vs.Slides, &vs.Size, &sum, &vs.SavedAt, &vs.CreatedAt, &doc); err != nil {
			return nil, err
		}
		vs.Summary = json.RawMessage("{}")
		if json.Valid([]byte(sum)) {
			vs.Summary = json.RawMessage(sum)
		}
		var d struct {
			Slides []json.RawMessage `json:"slides"`
		}
		if err := json.Unmarshal([]byte(doc), &d); err != nil {
			return nil, fmt.Errorf("store: corrupt version %s: %w", vs.ID, err)
		}
		vs.Index = -1
		prev := ""
		for i, raw := range d.Slides {
			var head struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &head); err != nil {
				return nil, fmt.Errorf("store: corrupt version %s: %w", vs.ID, err)
			}
			if head.ID == slideID {
				var sl model.Slide
				if err := json.Unmarshal(raw, &sl); err != nil {
					return nil, fmt.Errorf("store: corrupt version %s: %w", vs.ID, err)
				}
				vs.Slide, vs.Index, vs.After = &sl, i, prev
				break
			}
			prev = head.ID
		}
		out = append(out, vs)
	}
	return out, rows.Err()
}

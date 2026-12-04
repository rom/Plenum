package store

// Content catalogue: reusable questions, slides, quiz sets and templates
// with versions, a review status, provenance of their use in
// presentations, the per-session random draws and a few runtime settings.
//
// Items carry the descriptive metadata (title, tags, topic, learning
// objective, difficulty, scope); their content (the slides) is versioned
// in catalogue_versions. The organisation template gallery is the set of
// approved organisation-scope items of kind "template" (see gallery.go);
// migration 12 moved the old org_templates rows here.
//
// Search is portable and indexed: every item's words are folded to
// [a-z0-9] terms in catalogue_terms (indexed by term), and a query word
// matches terms with that prefix through a range condition
// (term >= w AND term < next(w)), which a B-tree index serves in SQLite,
// PostgreSQL and MySQL alike. No personal data is stored here: usage rows
// name presentations and slides, and statistics are computed on demand
// from the stored results (see internal/catalogue).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// catalogueMigration adds the catalogue and moves the template gallery
// into it.
var catalogueMigration = []string{
	`CREATE TABLE catalogue_items (
		id {KEY} PRIMARY KEY,
		kind {KEY} NOT NULL,
		scope {KEY} NOT NULL,
		unit_id {KEY} NOT NULL,
		owner_id {KEY} NOT NULL,
		status {KEY} NOT NULL,
		version {INT} NOT NULL,
		approved_version {INT} NOT NULL,
		title {TEXT} NOT NULL,
		description {TEXT} NOT NULL,
		slide_type {KEY} NOT NULL,
		quiz_kind {KEY} NOT NULL,
		language {KEY} NOT NULL,
		category {KEY} NOT NULL,
		topic {KEY} NOT NULL,
		objective {TEXT} NOT NULL,
		difficulty {INT} NOT NULL,
		tags {TEXT} NOT NULL,
		featured {BOOL} NOT NULL,
		uses {INT} NOT NULL,
		slides {INT} NOT NULL,
		source_id {KEY} NOT NULL,
		index_v {INT} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX catalogue_items_scope ON catalogue_items (scope, unit_id)`,
	`CREATE INDEX catalogue_items_owner ON catalogue_items (owner_id)`,
	`CREATE INDEX catalogue_items_kind ON catalogue_items (kind, status)`,
	`CREATE INDEX catalogue_items_updated ON catalogue_items (updated_at)`,
	`CREATE INDEX catalogue_items_uses ON catalogue_items (uses)`,
	`CREATE TABLE catalogue_versions (
		item_id {KEY} NOT NULL,
		version {INT} NOT NULL,
		status {KEY} NOT NULL,
		doc {DOC} NOT NULL,
		note {TEXT} NOT NULL,
		created_by {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		reviewed_by {KEY} NOT NULL,
		reviewed_at {BIGINT} NOT NULL,
		PRIMARY KEY (item_id, version)
	){TABLEOPTS}`,
	`CREATE TABLE catalogue_terms (
		item_id {KEY} NOT NULL,
		term {KEY} NOT NULL,
		weight {INT} NOT NULL,
		PRIMARY KEY (item_id, term)
	){TABLEOPTS}`,
	`CREATE INDEX catalogue_terms_term ON catalogue_terms (term, item_id)`,
	`CREATE TABLE catalogue_usage (
		presentation_id {KEY} NOT NULL,
		slide_id {KEY} NOT NULL,
		item_id {KEY} NOT NULL,
		version {INT} NOT NULL,
		created_at {BIGINT} NOT NULL,
		PRIMARY KEY (presentation_id, slide_id)
	){TABLEOPTS}`,
	`CREATE INDEX catalogue_usage_item ON catalogue_usage (item_id, created_at)`,
	`CREATE TABLE catalogue_draws (
		id {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		run_id {KEY} NOT NULL,
		items {DOC} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX catalogue_draws_pres ON catalogue_draws (presentation_id, created_at)`,
	`CREATE TABLE app_settings (
		name {KEY} PRIMARY KEY,
		value {TEXT} NOT NULL,
		updated_by {KEY} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`INSERT INTO catalogue_items (id,kind,scope,unit_id,owner_id,status,version,approved_version,title,description,
		slide_type,quiz_kind,language,category,topic,objective,difficulty,tags,featured,uses,slides,source_id,index_v,created_at,updated_at)
		SELECT id,'template','org','',publisher_id,'approved',1,1,title,description,'','',language,category,'','',0,'[]',featured,0,0,
		source_id,0,created_at,updated_at FROM org_templates`,
	`INSERT INTO catalogue_versions (item_id,version,status,doc,note,created_by,created_at,reviewed_by,reviewed_at)
		SELECT id,1,'approved',doc,'',publisher_id,created_at,publisher_id,created_at FROM org_templates`,
	`DROP TABLE org_templates`,
}

// catalogueIndexVersion is bumped when the term extraction changes; items
// indexed with an older version are re-indexed at startup.
const catalogueIndexVersion = 1

// Limits of the catalogue.
const (
	MaxCatalogueItems     = 50000 // in total
	MaxPersonalItems      = 2000  // personal items per owner
	MaxCatalogueTerms     = 300   // search terms per item
	MaxCatalogueTermBytes = 32
	MaxCataloguePage      = 50
	MaxCatalogueOffset    = 10000
	MaxSearchWords        = 8
	MaxUsageForStats      = 200 // presentations a statistic is computed over
	MaxDrawsKept          = 200 // draw records kept per presentation
)

// CatalogueDoc is the versioned content of an item: the slides and, for
// templates, the title and settings of the presentation.
type CatalogueDoc struct {
	Title    string         `json:"title"`
	Settings model.Settings `json:"settings"`
	Slides   []model.Slide  `json:"slides"`
}

// CatalogueItem is the catalogue record of an item.
type CatalogueItem struct {
	ID              string   `json:"id"`
	Kind            string   `json:"kind"`
	Scope           string   `json:"scope"`
	UnitID          string   `json:"unit_id"`
	OwnerID         string   `json:"owner_id"`
	OwnerName       string   `json:"owner_name"`
	Status          string   `json:"status"`
	Version         int      `json:"version"`
	ApprovedVersion int      `json:"approved_version"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	SlideType       string   `json:"slide_type"`
	QuizKind        string   `json:"quiz_kind"`
	Language        string   `json:"language"`
	Category        string   `json:"category"`
	Topic           string   `json:"topic"`
	Objective       string   `json:"objective"`
	Difficulty      int      `json:"difficulty"`
	Tags            []string `json:"tags"`
	Featured        bool     `json:"featured"`
	Uses            int      `json:"uses"`
	Slides          int      `json:"slides"`
	SourceID        string   `json:"-"`
	CreatedAt       int64    `json:"created_at"`
	UpdatedAt       int64    `json:"updated_at"`
	// TranslationGroup links items that are the same content in different
	// languages ("" for none; see catalogue_translations.go).
	TranslationGroup string `json:"translation_group,omitempty"`
}

// CatalogueVersion is one version of an item's content.
type CatalogueVersion struct {
	ItemID     string        `json:"-"`
	Version    int           `json:"version"`
	Status     string        `json:"status"`
	Note       string        `json:"note"`
	CreatedBy  string        `json:"created_by"`
	CreatedAt  int64         `json:"created_at"`
	ReviewedBy string        `json:"reviewed_by"`
	ReviewedAt int64         `json:"reviewed_at"`
	Doc        *CatalogueDoc `json:"-"`
}

const catItemCols = `i.id,i.kind,i.scope,i.unit_id,i.owner_id,COALESCE(u.name,''),i.status,i.version,i.approved_version,i.title,
	i.description,i.slide_type,i.quiz_kind,i.language,i.category,i.topic,i.objective,i.difficulty,i.tags,i.featured,i.uses,
	i.slides,i.source_id,i.created_at,i.updated_at,i.translation_group`

const catItemFrom = ` FROM catalogue_items i LEFT JOIN users u ON u.id=i.owner_id`

func scanCatalogueItem(sc interface{ Scan(...any) error }, extra ...any) (*CatalogueItem, error) {
	var it CatalogueItem
	var tags string
	var featured int
	dst := []any{&it.ID, &it.Kind, &it.Scope, &it.UnitID, &it.OwnerID, &it.OwnerName, &it.Status, &it.Version,
		&it.ApprovedVersion, &it.Title, &it.Description, &it.SlideType, &it.QuizKind, &it.Language, &it.Category, &it.Topic,
		&it.Objective, &it.Difficulty, &tags, &featured, &it.Uses, &it.Slides, &it.SourceID, &it.CreatedAt, &it.UpdatedAt, &it.TranslationGroup}
	if err := sc.Scan(append(dst, extra...)...); err != nil {
		return nil, notFound(err)
	}
	it.Featured = featured == 1
	if err := json.Unmarshal([]byte(tags), &it.Tags); err != nil || it.Tags == nil {
		it.Tags = []string{}
	}
	return &it, nil
}

func decodeCatalogueDoc(item string, doc string) (*CatalogueDoc, error) {
	var d CatalogueDoc
	if err := json.Unmarshal([]byte(doc), &d); err != nil {
		return nil, fmt.Errorf("store: corrupt catalogue item %s: %w", item, err)
	}
	if d.Slides == nil {
		d.Slides = []model.Slide{}
	}
	return &d, nil
}

func tagsJSON(tags []string) string {
	if tags == nil {
		tags = []string{}
	}
	return mustJSON(tags)
}

// describeDoc fills the derived columns of an item from its content.
func describeDoc(it *CatalogueItem, d *CatalogueDoc) {
	it.Slides = len(d.Slides)
	it.SlideType, it.QuizKind = "", ""
	if it.Kind == model.KindTemplate || len(d.Slides) == 0 {
		return
	}
	first := d.Slides[0]
	it.SlideType = string(first.Type)
	if first.Type == model.Quiz {
		it.QuizKind = first.QuizKind
		if it.QuizKind == "" {
			it.QuizKind = "choice"
		}
	}
	if it.Kind == model.KindQuiz {
		it.SlideType, it.QuizKind = string(model.Quiz), ""
	}
}

// CreateCatalogueItem stores a new item with its first version (status
// it.Status, draft by default). it.ID must be set.
func (s *Store) CreateCatalogueItem(ctx context.Context, it *CatalogueItem, d *CatalogueDoc, by string) error {
	now := s.ms()
	if it.CreatedAt == 0 {
		it.CreatedAt = now
	}
	it.UpdatedAt = now
	if it.Status == "" {
		it.Status = model.StatusDraft
	}
	it.Version = 1
	if it.Status == model.StatusApproved {
		it.ApprovedVersion = 1
	}
	describeDoc(it, d)
	if it.Tags == nil {
		it.Tags = []string{}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.d.rebind(`INSERT INTO catalogue_items (id,kind,scope,unit_id,owner_id,status,version,
		approved_version,title,description,slide_type,quiz_kind,language,category,topic,objective,difficulty,tags,featured,uses,
		slides,source_id,index_v,created_at,updated_at,translation_group) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`),
		it.ID, it.Kind, it.Scope, it.UnitID, it.OwnerID, it.Status, it.Version, it.ApprovedVersion, it.Title, it.Description,
		it.SlideType, it.QuizKind, it.Language, it.Category, it.Topic, it.Objective, it.Difficulty, tagsJSON(it.Tags),
		b2i(it.Featured), it.Uses, it.Slides, it.SourceID, catalogueIndexVersion, it.CreatedAt, it.UpdatedAt, it.TranslationGroup); err != nil {
		return s.conflict(err)
	}
	reviewedBy, reviewedAt := "", int64(0)
	if it.Status == model.StatusApproved {
		reviewedBy, reviewedAt = by, now
	}
	if _, err := tx.ExecContext(ctx, s.d.rebind(`INSERT INTO catalogue_versions (item_id,version,status,doc,note,created_by,
		created_at,reviewed_by,reviewed_at) VALUES (?,?,?,?,?,?,?,?,?)`), it.ID, 1, it.Status, mustJSON(d), "", by, now,
		reviewedBy, reviewedAt); err != nil {
		return err
	}
	if err := s.writeTerms(ctx, tx, it, d); err != nil {
		return err
	}
	return tx.Commit()
}

// GetCatalogueItem loads an item record.
func (s *Store) GetCatalogueItem(ctx context.Context, id string) (*CatalogueItem, error) {
	return scanCatalogueItem(s.queryRow(ctx, `SELECT `+catItemCols+catItemFrom+` WHERE i.id=?`, id))
}

// GetCatalogueVersion loads one version including its content.
func (s *Store) GetCatalogueVersion(ctx context.Context, id string, version int) (*CatalogueVersion, error) {
	var v CatalogueVersion
	var doc string
	err := s.queryRow(ctx, `SELECT item_id,version,status,doc,note,created_by,created_at,reviewed_by,reviewed_at
		FROM catalogue_versions WHERE item_id=? AND version=?`, id, version).Scan(&v.ItemID, &v.Version, &v.Status, &doc,
		&v.Note, &v.CreatedBy, &v.CreatedAt, &v.ReviewedBy, &v.ReviewedAt)
	if err != nil {
		return nil, notFound(err)
	}
	if v.Doc, err = decodeCatalogueDoc(id, doc); err != nil {
		return nil, err
	}
	return &v, nil
}

// ListCatalogueVersions lists the versions of an item, newest first,
// without their content.
func (s *Store) ListCatalogueVersions(ctx context.Context, id string) ([]CatalogueVersion, error) {
	rows, err := s.query(ctx, `SELECT item_id,version,status,note,created_by,created_at,reviewed_by,reviewed_at
		FROM catalogue_versions WHERE item_id=? ORDER BY version DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CatalogueVersion{}
	for rows.Next() {
		var v CatalogueVersion
		if err := rows.Scan(&v.ItemID, &v.Version, &v.Status, &v.Note, &v.CreatedBy, &v.CreatedAt, &v.ReviewedBy, &v.ReviewedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveCatalogueContent stores new content for an item. A latest version
// that is a draft or in review is replaced in place (and becomes a draft
// again); an approved or retired latest version is kept and a new draft
// version is added. It returns the version written.
func (s *Store) SaveCatalogueContent(ctx context.Context, it *CatalogueItem, d *CatalogueDoc, by string) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var latest int
	var status string
	if err := tx.QueryRowContext(ctx, s.d.rebind(`SELECT version,status FROM catalogue_items WHERE id=?`), it.ID).Scan(&latest, &status); err != nil {
		return 0, notFound(err)
	}
	now := s.ms()
	v := latest
	if status == model.StatusDraft || status == model.StatusReview {
		if _, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE catalogue_versions SET doc=?,status=?,note=?,created_by=?,created_at=?
			WHERE item_id=? AND version=?`), mustJSON(d), model.StatusDraft, "", by, now, it.ID, v); err != nil {
			return 0, err
		}
	} else {
		if latest >= model.MaxItemVersions {
			return 0, fmt.Errorf("%w: too many versions", ErrConflict)
		}
		v = latest + 1
		if _, err := tx.ExecContext(ctx, s.d.rebind(`INSERT INTO catalogue_versions (item_id,version,status,doc,note,created_by,
			created_at,reviewed_by,reviewed_at) VALUES (?,?,?,?,?,?,?,?,?)`), it.ID, v, model.StatusDraft, mustJSON(d), "", by, now, "", 0); err != nil {
			return 0, s.conflict(err)
		}
	}
	describeDoc(it, d)
	it.Version, it.Status, it.UpdatedAt = v, model.StatusDraft, now
	if _, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE catalogue_items SET version=?,status=?,slide_type=?,quiz_kind=?,slides=?,updated_at=?
		WHERE id=?`), v, it.Status, it.SlideType, it.QuizKind, it.Slides, now, it.ID); err != nil {
		return 0, err
	}
	if err := s.writeTerms(ctx, tx, it, d); err != nil {
		return 0, err
	}
	return v, tx.Commit()
}

// UpdateCatalogueMeta stores the descriptive metadata and scope of an
// item and re-indexes it.
func (s *Store) UpdateCatalogueMeta(ctx context.Context, it *CatalogueItem) error {
	cur, err := s.GetCatalogueVersion(ctx, it.ID, it.Version)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	it.UpdatedAt = s.ms()
	res, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE catalogue_items SET scope=?,unit_id=?,owner_id=?,title=?,description=?,language=?,
		category=?,topic=?,objective=?,difficulty=?,tags=?,featured=?,updated_at=? WHERE id=?`), it.Scope, it.UnitID, it.OwnerID,
		it.Title, it.Description, it.Language, it.Category, it.Topic, it.Objective, it.Difficulty, tagsJSON(it.Tags),
		b2i(it.Featured), it.UpdatedAt, it.ID)
	if err := affected(res, err); err != nil {
		return err
	}
	if err := s.writeTerms(ctx, tx, it, cur.Doc); err != nil {
		return err
	}
	return tx.Commit()
}

// ErrStatus is returned when a status change does not apply to the
// version's current status.
var ErrStatus = fmt.Errorf("%w: the item's status changed", ErrConflict)

// SetCatalogueStatus moves a version from one of the statuses in from to
// status to, recording the reviewer and note for reviews. Approving makes
// it the item's approved version; retiring applies to the item.
func (s *Store) SetCatalogueStatus(ctx context.Context, id string, version int, from []string, to, by, note string) error {
	if len(from) == 0 {
		return ErrStatus
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.ms()
	ph := strings.TrimSuffix(strings.Repeat("?,", len(from)), ",")
	args := []any{to, note}
	q := `UPDATE catalogue_versions SET status=?,note=?`
	if to == model.StatusApproved || (to == model.StatusDraft && contains(from, model.StatusReview)) {
		q += `,reviewed_by=?,reviewed_at=?`
		args = append(args, by, now)
	}
	q += ` WHERE item_id=? AND version=? AND status IN (` + ph + `)`
	args = append(args, id, version)
	for _, f := range from {
		args = append(args, f)
	}
	res, err := tx.ExecContext(ctx, s.d.rebind(q), args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrStatus
	}
	// The item's status mirrors its latest version.
	if _, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE catalogue_items SET status=?,updated_at=? WHERE id=? AND version=?`),
		to, now, id, version); err != nil {
		return err
	}
	if to == model.StatusApproved {
		if _, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE catalogue_items SET approved_version=? WHERE id=? AND approved_version<?`),
			version, id, version); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteCatalogueItem removes an item, its versions, terms and usage.
func (s *Store) DeleteCatalogueItem(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range []string{"catalogue_versions", "catalogue_terms", "catalogue_usage"} {
		if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM `+t+` WHERE item_id=?`), id); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM catalogue_items WHERE id=?`), id)
	if err := affected(res, err); err != nil {
		return err
	}
	return tx.Commit()
}

// CountCatalogueItems counts all items, or the personal items of owner.
func (s *Store) CountCatalogueItems(ctx context.Context, owner string) (int, error) {
	if owner == "" {
		return s.count(ctx, `SELECT COUNT(*) FROM catalogue_items`)
	}
	return s.count(ctx, `SELECT COUNT(*) FROM catalogue_items WHERE owner_id=? AND scope='personal'`, owner)
}

// ---- search terms ----

// CatalogueTerms folds text into search terms: lower case, diacritics
// removed, [a-z0-9] kept and any other letter or digit spelled as "q"
// and its hexadecimal code point, so that byte order and the collation
// order of every supported database agree on the terms.
func CatalogueTerms(text string) []string {
	var out []string
	for _, w := range strings.Fields(textutil.AnswerKey(text)) {
		if t := termOf(w); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func termOf(w string) string {
	var b strings.Builder
	for _, r := range w {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteString("q" + strconv.FormatInt(int64(r), 16))
		}
		if b.Len() >= MaxCatalogueTermBytes {
			break
		}
	}
	t := b.String()
	if len(t) > MaxCatalogueTermBytes {
		t = t[:MaxCatalogueTermBytes]
	}
	return t
}

// TagTerm is the exact-match term of a tag.
func TagTerm(tag string) string {
	t := "#" + strings.Join(CatalogueTerms(tag), " ")
	if len(t) > 64 {
		t = t[:64]
	}
	return t
}

// termUpper is the smallest string greater than every term starting with
// w ("" when there is none).
func termUpper(w string) string {
	b := []byte(w)
	for len(b) > 0 {
		c := b[len(b)-1]
		switch {
		case c == 'z':
			b = b[:len(b)-1]
			continue
		case c == '9':
			b[len(b)-1] = 'a'
		default:
			b[len(b)-1] = c + 1
		}
		return string(b)
	}
	return ""
}

// docText is the searchable text of an item's content.
func docText(d *CatalogueDoc) string {
	var b strings.Builder
	add := func(s string) {
		if s != "" {
			b.WriteString(s)
			b.WriteByte('\n')
		}
	}
	for _, sl := range d.Slides {
		add(sl.Title)
		add(sl.Body)
		add(sl.Explanation)
		add(sl.Cloze)
		for _, o := range sl.Options {
			add(o.Label)
			add(o.Match)
		}
		for _, o := range sl.Categories {
			add(o.Label)
		}
		for _, a := range sl.Accepted {
			add(a)
		}
		if b.Len() > 64<<10 {
			break
		}
	}
	return b.String()
}

// itemTerms builds the weighted terms of an item: 3 for its title, 2 for
// tags, topic and objective, 1 for the content.
func itemTerms(it *CatalogueItem, d *CatalogueDoc) map[string]int {
	out := map[string]int{}
	put := func(t string, w int) {
		if _, ok := out[t]; t == "" || (!ok && len(out) >= MaxCatalogueTerms) {
			return
		}
		if out[t] < w {
			out[t] = w
		}
	}
	for _, t := range CatalogueTerms(it.Title) {
		put(t, 3)
	}
	for _, tag := range it.Tags {
		put(TagTerm(tag), 2)
		for _, t := range CatalogueTerms(tag) {
			put(t, 2)
		}
	}
	for _, t := range CatalogueTerms(it.Topic + " " + it.Objective) {
		put(t, 2)
	}
	if d != nil {
		for _, t := range CatalogueTerms(it.Description + "\n" + docText(d)) {
			put(t, 1)
		}
	}
	return out
}

func (s *Store) writeTerms(ctx context.Context, tx *sql.Tx, it *CatalogueItem, d *CatalogueDoc) error {
	if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM catalogue_terms WHERE item_id=?`), it.ID); err != nil {
		return err
	}
	terms := itemTerms(it, d)
	keys := make([]string, 0, len(terms))
	for t := range terms {
		keys = append(keys, t)
	}
	sort.Strings(keys)
	for i := 0; i < len(keys); i += 100 {
		chunk := keys[i:min(i+100, len(keys))]
		q := `INSERT INTO catalogue_terms (item_id,term,weight) VALUES ` + strings.TrimSuffix(strings.Repeat("(?,?,?),", len(chunk)), ",")
		args := make([]any, 0, 3*len(chunk))
		for _, t := range chunk {
			args = append(args, it.ID, t, terms[t])
		}
		if _, err := tx.ExecContext(ctx, s.d.rebind(q), args...); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE catalogue_items SET index_v=? WHERE id=?`), catalogueIndexVersion, it.ID)
	return err
}

// reindexCatalogue indexes items stored by an older version (and the
// templates moved by the migration). It runs at startup.
func (s *Store) reindexCatalogue(ctx context.Context) error {
	for {
		rows, err := s.query(ctx, `SELECT `+catItemCols+catItemFrom+` WHERE i.index_v<>? ORDER BY i.id LIMIT 100`, catalogueIndexVersion)
		if err != nil {
			return err
		}
		var batch []*CatalogueItem
		for rows.Next() {
			it, err := scanCatalogueItem(rows)
			if err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, it := range batch {
			v, err := s.GetCatalogueVersion(ctx, it.ID, it.Version)
			var d *CatalogueDoc
			if err == nil {
				d = v.Doc
			} else {
				d = &CatalogueDoc{}
			}
			describeDoc(it, d)
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE catalogue_items SET slide_type=?,quiz_kind=?,slides=? WHERE id=?`),
				it.SlideType, it.QuizKind, it.Slides, it.ID); err != nil {
				tx.Rollback()
				return err
			}
			if err := s.writeTerms(ctx, tx, it, d); err != nil {
				tx.Rollback()
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
		}
	}
}

// ---- search ----

// CatalogueQuery is a catalogue search: free text, filters, sort order,
// page, and what the viewer may see (computed by the server from the
// access rules in internal/auth/catalogue.go).
type CatalogueQuery struct {
	Text       string
	Kind       string
	SlideType  string
	QuizKind   string // a quiz kind, "choice" for the classic quiz
	Language   string
	Topic      string
	Objective  string
	Difficulty int
	Tags       []string
	Status     string // "approved" means: has an approved version, not retired
	Owner      string
	Scope      string
	UnitID     string
	Featured   bool
	Sort       string // "relevance" (default with text), "recent" (default), "used", "title"
	Limit      int
	Offset     int

	Viewer      string
	ReadUnits   []string // the viewer's home unit and its ancestors
	ManageUnits []string // units the viewer administers (with sub-units)
	AllUnits    bool     // global administrators
	PublishOrg  bool
	ManageOrg   bool
	Reviewer    bool
}

func inList(col string, ids []string, args *[]any) string {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	for _, id := range ids {
		*args = append(*args, id)
	}
	return col + ` IN (` + ph + `)`
}

// visibility renders the access rules as SQL.
func (q *CatalogueQuery) visibility(args *[]any) string {
	readable := `(i.approved_version>0 AND i.status<>'retired')`
	parts := []string{`(i.scope='personal' AND i.owner_id=?)`}
	*args = append(*args, q.Viewer)
	org := `(i.scope='org' AND (` + readable
	if q.ManageOrg {
		org += ` OR 1=1`
	} else if q.PublishOrg {
		org += ` OR i.owner_id=?`
		*args = append(*args, q.Viewer)
	}
	parts = append(parts, org+`))`)
	switch {
	case q.AllUnits:
		parts = append(parts, `i.scope='unit'`)
	default:
		var unit []string
		if len(q.ManageUnits) > 0 {
			unit = append(unit, inList(`i.unit_id`, q.ManageUnits, args))
		}
		if len(q.ReadUnits) > 0 {
			unit = append(unit, `(`+inList(`i.unit_id`, q.ReadUnits, args)+` AND `+readable+`)`)
		}
		if len(unit) > 0 {
			parts = append(parts, `(i.scope='unit' AND (`+strings.Join(unit, ` OR `)+`))`)
		}
	}
	if q.Reviewer {
		parts = append(parts, `i.status='review'`)
	}
	return `(` + strings.Join(parts, ` OR `) + `)`
}

// SearchWords returns the folded words of a search text (at most
// MaxSearchWords).
func SearchWords(text string) []string {
	ws := CatalogueTerms(text)
	if len(ws) > MaxSearchWords {
		ws = ws[:MaxSearchWords]
	}
	return ws
}

func termRange(w string, args *[]any) string {
	*args = append(*args, w)
	if hi := termUpper(w); hi != "" {
		*args = append(*args, hi)
		return `t.term>=? AND t.term<?`
	}
	return `t.term>=?`
}

// SearchCatalogue returns one page of matching items and the total.
func (s *Store) SearchCatalogue(ctx context.Context, q CatalogueQuery) ([]*CatalogueItem, int, error) {
	var where []string
	var wargs []any
	where = append(where, q.visibility(&wargs))
	eq := func(col, v string) {
		if v != "" {
			where = append(where, col+`=?`)
			wargs = append(wargs, v)
		}
	}
	eq("i.kind", q.Kind)
	eq("i.slide_type", q.SlideType)
	eq("i.quiz_kind", q.QuizKind)
	eq("i.language", q.Language)
	eq("i.topic", q.Topic)
	eq("i.objective", q.Objective)
	eq("i.owner_id", q.Owner)
	eq("i.scope", q.Scope)
	eq("i.unit_id", q.UnitID)
	if q.Difficulty > 0 {
		where = append(where, `i.difficulty=?`)
		wargs = append(wargs, q.Difficulty)
	}
	if q.Featured {
		where = append(where, `i.featured=1`)
	}
	switch q.Status {
	case "":
	case model.StatusApproved:
		where = append(where, `i.approved_version>0 AND i.status<>'retired'`)
	default:
		eq("i.status", q.Status)
	}
	for _, tag := range q.Tags {
		where = append(where, `i.id IN (SELECT t.item_id FROM catalogue_terms t WHERE t.term=?)`)
		wargs = append(wargs, TagTerm(tag))
	}
	words := SearchWords(q.Text)
	for _, w := range words {
		where = append(where, `i.id IN (SELECT t.item_id FROM catalogue_terms t WHERE `+termRange(w, &wargs)+`)`)
	}
	cond := ` WHERE ` + strings.Join(where, ` AND `)

	var total int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM catalogue_items i`+cond, wargs...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sortBy := q.Sort
	if sortBy == "" || (sortBy == "relevance" && len(words) == 0) {
		sortBy = "recent"
		if len(words) > 0 {
			sortBy = "relevance"
		}
	}
	var sargs []any
	rel := `0`
	if len(words) > 0 {
		var parts []string
		for _, w := range words {
			parts = append(parts, `(SELECT COALESCE(MAX(t.weight),0) FROM catalogue_terms t WHERE t.item_id=i.id AND `+termRange(w, &sargs)+`)`)
		}
		rel = strings.Join(parts, `+`)
	}
	order := map[string]string{
		"relevance": `rel DESC, i.uses DESC, i.updated_at DESC, i.id`,
		"recent":    `i.updated_at DESC, i.id`,
		"used":      `i.uses DESC, i.updated_at DESC, i.id`,
		"title":     `i.title, i.id`,
		"featured":  `i.featured DESC, i.created_at DESC, i.id`,
	}[sortBy]
	if order == "" {
		order = `i.updated_at DESC, i.id`
	}
	limit, offset := q.Limit, q.Offset
	if limit <= 0 || limit > MaxCataloguePage {
		limit = MaxCataloguePage
	}
	if offset < 0 || offset > MaxCatalogueOffset {
		offset = 0
	}
	args := append(append(sargs, wargs...), limit, offset)
	rows, err := s.query(ctx, `SELECT `+catItemCols+`, `+rel+` AS rel`+catItemFrom+cond+` ORDER BY `+order+` LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []*CatalogueItem{}
	for rows.Next() {
		var r int
		it, err := scanCatalogueItem(rows, &r)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, it)
	}
	return out, total, rows.Err()
}

// CatalogueFacets counts the items the viewer can see by kind, slide type
// and language, so filters offer only values that find something.
type CatalogueFacets struct {
	Kinds      map[string]int `json:"kinds"`
	SlideTypes map[string]int `json:"slide_types"`
	Languages  map[string]int `json:"languages"`
}

// Facets returns the facet counts over everything q's viewer may see
// (the other filters of q are ignored).
func (s *Store) Facets(ctx context.Context, q CatalogueQuery) (*CatalogueFacets, error) {
	var args []any
	cond := ` WHERE ` + q.visibility(&args)
	f := &CatalogueFacets{Kinds: map[string]int{}, SlideTypes: map[string]int{}, Languages: map[string]int{}}
	rows, err := s.query(ctx, `SELECT i.kind, i.slide_type, i.language, COUNT(*) FROM catalogue_items i`+cond+
		` GROUP BY i.kind, i.slide_type, i.language`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, st, lang string
		var n int
		if err := rows.Scan(&kind, &st, &lang, &n); err != nil {
			return nil, err
		}
		f.Kinds[kind] += n
		if st != "" {
			f.SlideTypes[st] += n
		}
		if lang != "" {
			f.Languages[lang] += n
		}
	}
	return f, rows.Err()
}

// ---- usage (provenance) ----

// CatalogueUse records that a slide of a presentation was inserted from
// an item version.
type CatalogueUse struct {
	PresentationID string `json:"presentation_id"`
	SlideID        string `json:"slide_id"`
	ItemID         string `json:"item_id"`
	Version        int    `json:"version"`
	CreatedAt      int64  `json:"created_at"`
}

// RecordCatalogueUse stores uses (replacing earlier ones of the same
// slides) and counts one use per item and presentation.
func (s *Store) RecordCatalogueUse(ctx context.Context, uses []CatalogueUse) error {
	counted := map[string]bool{}
	for _, u := range uses {
		u.CreatedAt = s.ms()
		var had int
		if err := s.queryRow(ctx, `SELECT COUNT(*) FROM catalogue_usage WHERE presentation_id=? AND item_id=?`, u.PresentationID, u.ItemID).Scan(&had); err != nil {
			return err
		}
		if _, err := s.exec(ctx, s.d.upsert("catalogue_usage", []string{"presentation_id", "slide_id", "item_id", "version", "created_at"},
			[]string{"presentation_id", "slide_id"}, []string{"item_id", "version", "created_at"}),
			u.PresentationID, u.SlideID, u.ItemID, u.Version, u.CreatedAt); err != nil {
			return err
		}
		if had == 0 && !counted[u.PresentationID+"/"+u.ItemID] {
			counted[u.PresentationID+"/"+u.ItemID] = true
			if _, err := s.exec(ctx, `UPDATE catalogue_items SET uses=uses+1 WHERE id=?`, u.ItemID); err != nil {
				return err
			}
		}
	}
	return nil
}

// ListCatalogueUse lists the most recent uses of an item (at most limit).
func (s *Store) ListCatalogueUse(ctx context.Context, item string, limit int) ([]CatalogueUse, error) {
	rows, err := s.query(ctx, `SELECT presentation_id,slide_id,item_id,version,created_at FROM catalogue_usage WHERE item_id=?
		ORDER BY created_at DESC, presentation_id, slide_id LIMIT ?`, item, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CatalogueUse{}
	for rows.Next() {
		var u CatalogueUse
		if err := rows.Scan(&u.PresentationID, &u.SlideID, &u.ItemID, &u.Version, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// forgetCatalogueUse removes the usage rows and draws of a deleted
// presentation.
func (s *Store) forgetCatalogueUse(ctx context.Context, presentationID string) error {
	for _, t := range []string{"catalogue_usage", "catalogue_draws"} {
		if _, err := s.exec(ctx, `DELETE FROM `+t+` WHERE presentation_id=?`, presentationID); err != nil {
			return err
		}
	}
	return nil
}

// forgetCatalogueOwner removes the personal items of a deleted account.
// Shared items stay (like published templates) and show no owner name.
func (s *Store) forgetCatalogueOwner(ctx context.Context, userID string) error {
	ids, err := s.strings(ctx, `SELECT id FROM catalogue_items WHERE owner_id=? AND scope='personal'`, userID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.DeleteCatalogueItem(ctx, id); err != nil && err != ErrNotFound {
			return err
		}
	}
	return nil
}

// ---- random draws ----

// DrawnItem is one question of a recorded draw.
type DrawnItem struct {
	ItemID  string `json:"item_id"`
	Version int    `json:"version"`
	Index   int    `json:"index"`
	SlideID string `json:"slide_id"`
	Title   string `json:"title"`
}

// CatalogueDraw is the recorded set of questions drawn for a session.
type CatalogueDraw struct {
	ID             string      `json:"id"`
	PresentationID string      `json:"-"`
	RunID          string      `json:"run_id"`
	Items          []DrawnItem `json:"items"`
	CreatedAt      int64       `json:"created_at"`
}

// RecordDraw stores a draw and keeps the newest MaxDrawsKept per
// presentation.
func (s *Store) RecordDraw(ctx context.Context, d *CatalogueDraw) error {
	if d.ID == "" {
		d.ID = model.NewID()
	}
	d.CreatedAt = s.ms()
	if _, err := s.exec(ctx, `INSERT INTO catalogue_draws (id,presentation_id,run_id,items,created_at) VALUES (?,?,?,?,?)`,
		d.ID, d.PresentationID, d.RunID, mustJSON(d.Items), d.CreatedAt); err != nil {
		return err
	}
	ids, err := s.strings(ctx, `SELECT id FROM catalogue_draws WHERE presentation_id=? ORDER BY created_at DESC, id DESC`, d.PresentationID)
	if err != nil {
		return err
	}
	for _, id := range ids[min(len(ids), MaxDrawsKept):] {
		if _, err := s.exec(ctx, `DELETE FROM catalogue_draws WHERE id=?`, id); err != nil {
			return err
		}
	}
	return nil
}

// ListDraws returns the draws of a presentation, newest first.
func (s *Store) ListDraws(ctx context.Context, presentationID string) ([]CatalogueDraw, error) {
	rows, err := s.query(ctx, `SELECT id,presentation_id,run_id,items,created_at FROM catalogue_draws WHERE presentation_id=?
		ORDER BY created_at DESC, id DESC`, presentationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CatalogueDraw{}
	for rows.Next() {
		var d CatalogueDraw
		var items string
		if err := rows.Scan(&d.ID, &d.PresentationID, &d.RunID, &items, &d.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(items), &d.Items); err != nil {
			return nil, fmt.Errorf("store: corrupt draw %s: %w", d.ID, err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ---- runtime settings ----

// Setting names.
const (
	// SettingCatalogueStarter records that the starter content was added
	// (or skipped because the catalogue already had items).
	SettingCatalogueStarter = "catalogue.starter"
)

// GetSetting returns a runtime setting ("" when unset).
func (s *Store) GetSetting(ctx context.Context, name string) (string, error) {
	var v string
	err := s.queryRow(ctx, `SELECT value FROM app_settings WHERE name=?`, name).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// ClaimSetting stores a runtime setting only if it is not set yet and
// reports whether this call set it. Nodes that race for the same name see
// exactly one winner (the primary key decides), so it guards one-off work
// such as seeding the starter catalogue.
func (s *Store) ClaimSetting(ctx context.Context, name, value, by string) (bool, error) {
	_, err := s.exec(ctx, `INSERT INTO app_settings (name,value,updated_by,updated_at) VALUES (?,?,?,?)`, name, value, by, s.ms())
	if err != nil {
		if s.d.isUniqueViolation(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// PutSetting stores a runtime setting.
func (s *Store) PutSetting(ctx context.Context, name, value, by string) error {
	_, err := s.exec(ctx, s.d.upsert("app_settings", []string{"name", "value", "updated_by", "updated_at"}, []string{"name"},
		[]string{"value", "updated_by", "updated_at"}), name, value, by, s.ms())
	return err
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

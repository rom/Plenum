package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"

	"github.com/rom/plenum/internal/model"
)

type presDoc struct {
	Settings model.Settings    `json:"settings"`
	Slides   []model.Slide     `json:"slides"`
	Collab   *model.CollabMeta `json:"collab,omitempty"`
}

// NewCode returns a random numeric join code of length n that does not start
// with zero (so it survives spreadsheet and phone keypad entry).
func NewCode(n int) string {
	b := make([]byte, n)
	for i := range b {
		lo := int64(0)
		if i == 0 {
			lo = 1
		}
		v, err := rand.Int(rand.Reader, big.NewInt(10-lo))
		if err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		b[i] = byte('0' + lo + v.Int64())
	}
	return string(b)
}

const presCols = `id,owner_id,title,code,doc,created_at,updated_at,archived,revision`

func scanPres(sc interface{ Scan(...any) error }) (*model.Presentation, error) {
	var p model.Presentation
	var doc string
	var arch int
	if err := sc.Scan(&p.ID, &p.OwnerID, &p.Title, &p.Code, &doc, &p.CreatedAt, &p.UpdatedAt, &arch, &p.Revision); err != nil {
		return nil, notFound(err)
	}
	var d presDoc
	if err := json.Unmarshal([]byte(doc), &d); err != nil {
		return nil, fmt.Errorf("store: corrupt presentation %s: %w", p.ID, err)
	}
	p.Settings, p.Slides, p.Archived, p.Collab = d.Settings, d.Slides, arch == 1, d.Collab
	if p.Slides == nil {
		p.Slides = []model.Slide{}
	}
	return &p, nil
}

// CreatePresentation stores p, assigning a unique join code of codeLen
// digits. p.ID must be set.
func (s *Store) CreatePresentation(ctx context.Context, p *model.Presentation, codeLen int) error {
	now := s.ms()
	p.CreatedAt, p.UpdatedAt = now, now
	// A new presentation starts at revision 1 with no edit history.
	p.Revision, p.Collab = 1, nil
	doc := mustJSON(presDoc{Settings: p.Settings, Slides: p.Slides})
	var err error
	for attempt := 0; attempt < 20; attempt++ {
		p.Code = NewCode(codeLen)
		if s.codeHeld(ctx, p.Code) {
			// Recently given up by another presentation (quarantine).
			err = ErrCodeTaken
			continue
		}
		_, err = s.exec(ctx, `INSERT INTO presentations (`+presCols+`) VALUES (?,?,?,?,?,?,?,?,?)`,
			p.ID, p.OwnerID, p.Title, p.Code, doc, p.CreatedAt, p.UpdatedAt, b2i(p.Archived), p.Revision)
		if err == nil {
			return nil
		}
		if !s.d.isUniqueViolation(err) {
			return err
		}
		// Retry only if the collision is on the code, not the id.
		if _, gerr := s.GetPresentation(ctx, p.ID); gerr == nil {
			return fmt.Errorf("%w: presentation id exists", ErrConflict)
		}
	}
	return fmt.Errorf("store: could not allocate join code: %w", err)
}

// GetPresentation loads a presentation by id.
func (s *Store) GetPresentation(ctx context.Context, id string) (*model.Presentation, error) {
	return scanPres(s.queryRow(ctx, `SELECT `+presCols+` FROM presentations WHERE id=?`+notTrashed, id))
}

// GetPresentationByCode loads a presentation by join code.
func (s *Store) GetPresentationByCode(ctx context.Context, code string) (*model.Presentation, error) {
	return scanPres(s.queryRow(ctx, `SELECT `+presCols+` FROM presentations WHERE code=?`+notTrashed, code))
}

// ListPresentations lists presentations, newest first. An empty owner lists
// all presentations.
func (s *Store) ListPresentations(ctx context.Context, owner string) ([]*model.Presentation, error) {
	q := `SELECT ` + presCols + ` FROM presentations WHERE 1=1` + notTrashed
	var args []any
	if owner != "" {
		q += ` AND owner_id=?`
		args = append(args, owner)
	}
	rows, err := s.query(ctx, q+` ORDER BY updated_at DESC, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*model.Presentation{}
	for rows.Next() {
		p, err := scanPres(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ErrStale indicates an optimistic concurrency failure.
var ErrStale = errors.New("presentation was modified by someone else")

// UpdatePresentation writes title, settings, slides, owner and archived
// flag, and bumps the revision. If expectUpdated is non-zero the write only
// succeeds when the stored updated_at matches (optimistic locking). For
// revision-based locking use UpdatePresentationRev.
func (s *Store) UpdatePresentation(ctx context.Context, p *model.Presentation, expectUpdated int64) error {
	now := s.ms()
	if now <= p.UpdatedAt {
		now = p.UpdatedAt + 1
	}
	doc := mustJSON(presDoc{Settings: p.Settings, Slides: p.Slides, Collab: p.Collab})
	q := `UPDATE presentations SET title=?,doc=?,owner_id=?,archived=?,updated_at=?,revision=revision+1 WHERE id=?`
	args := []any{p.Title, doc, p.OwnerID, b2i(p.Archived), now, p.ID}
	if expectUpdated != 0 {
		q += ` AND updated_at=?`
		args = append(args, expectUpdated)
	}
	res, err := s.exec(ctx, q, args...)
	if err := affected(res, err); err != nil {
		if errors.Is(err, ErrNotFound) && expectUpdated != 0 {
			if _, gerr := s.GetPresentation(ctx, p.ID); gerr == nil {
				return ErrStale
			}
		}
		return err
	}
	p.UpdatedAt = now
	if err := s.queryRow(ctx, `SELECT revision FROM presentations WHERE id=?`, p.ID).Scan(&p.Revision); err != nil {
		return notFound(err)
	}
	return nil
}

// DeletePresentation removes a presentation and all associated data.
func (s *Store) DeletePresentation(ctx context.Context, id string) error {
	if err := s.DeleteResults(ctx, id); err != nil {
		return err
	}
	if _, err := s.exec(ctx, `DELETE FROM live_state WHERE presentation_id=?`, id); err != nil {
		return err
	}
	// Q&A labels are part of the presentation's setup, not its results:
	// they survive "erase results" and go with the presentation.
	if _, err := s.exec(ctx, `DELETE FROM qa_labels WHERE presentation_id=?`, id); err != nil {
		return err
	}
	if err := s.deleteOrganisation(ctx, id); err != nil {
		return err
	}
	if err := s.DeleteGrants(ctx, id); err != nil {
		return err
	}
	if err := s.DeleteGroupGrants(ctx, id); err != nil {
		return err
	}
	if err := s.forgetCompliance(ctx, id); err != nil {
		return err
	}
	if err := s.forgetCatalogueUse(ctx, id); err != nil {
		return err
	}
	if err := s.deleteReportDefinitions(ctx, id); err != nil {
		return err
	}
	if err := s.deleteResultShares(ctx, id); err != nil {
		return err
	}
	if err := s.deleteJoinLink(ctx, id); err != nil {
		return err
	}
	if err := s.deleteSchedule(ctx, id); err != nil {
		return err
	}
	if err := s.deleteVersions(ctx, id); err != nil {
		return err
	}
	return affected(s.exec(ctx, `DELETE FROM presentations WHERE id=?`, id))
}

// DeleteResults removes all participant data of a presentation (responses,
// text entries, Q&A, participants, countdown starts) and its session history — used for
// "erase results" and GDPR. Frozen result sharing snapshots are copies of
// that data and are erased in the same transaction.
func (s *Store) DeleteResults(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, t := range []string{"responses", "answer_keys", "countdown_starts", "text_entries", "qa_votes", "qa_replies", "qa_question_labels", "qa_questions", "participants", "presentation_sessions", "participant_sso", "lti_learners"} {
		if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM `+t+` WHERE presentation_id=?`), id); err != nil {
			tx.Rollback()
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, s.d.rebind(eraseSnapshotsSQL+` AND presentation_id=?`), "", s.ms(), id); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// SaveLiveState stores the serialized live state of a presentation.
func (s *Store) SaveLiveState(ctx context.Context, id string, state []byte) error {
	_, err := s.exec(ctx, s.d.upsert("live_state", []string{"presentation_id", "state", "updated_at"}, []string{"presentation_id"}, []string{"state", "updated_at"}),
		id, string(state), s.ms())
	return err
}

// LoadLiveState returns the stored live state or ErrNotFound.
func (s *Store) LoadLiveState(ctx context.Context, id string) ([]byte, error) {
	var st string
	if err := s.queryRow(ctx, `SELECT state FROM live_state WHERE presentation_id=?`, id).Scan(&st); err != nil {
		return nil, notFound(err)
	}
	return []byte(st), nil
}

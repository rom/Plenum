package server

// Random questions from the content catalogue: when a session (run) of a
// presentation with settings.draw starts, the server draws the questions,
// puts them into the presentation (see catalogue.ApplyDraw) and records
// the drawn set with the session, so results and exports of every session
// refer to the questions that were actually asked.

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/catalogue"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// maxDrawPool bounds the candidate items read for a filtered draw.
const maxDrawPool = 500

// errNothingToDraw is returned when no catalogue question matches.
var errNothingToDraw = &model.ValidationError{Field: "settings.draw", Message: "no catalogue questions match the draw settings"}

// drawCandidates lists the questions a draw may pick for the caller.
func (s *Server) drawCandidates(ctx context.Context, c *catalogueCtx, d *model.Draw, n int) ([]catalogue.Candidate, error) {
	approvedOnly := s.approvedOnly(ctx)
	if d.Source != "" {
		it, err := s.store.GetCatalogueItem(ctx, d.Source)
		if errors.Is(err, store.ErrNotFound) {
			return nil, errNothingToDraw
		}
		if err != nil {
			return nil, err
		}
		v := c.usableVersion(it, approvedOnly)
		if v == 0 || !auth.CanUseCatalogue(c.actor, c.ref(it), approvedOnly) {
			return nil, errNothingToDraw
		}
		ver, err := s.store.GetCatalogueVersion(ctx, it.ID, v)
		if err != nil {
			return nil, err
		}
		var out []catalogue.Candidate
		for i, sl := range ver.Doc.Slides {
			if sl.Type.Interactive() && (!d.QuizOnly || sl.Type == model.Quiz) {
				out = append(out, catalogue.Candidate{ItemID: it.ID, Version: v, Index: i, Slide: sl})
			}
		}
		return catalogue.Sample(out, n, rand.IntN), nil
	}
	q := store.CatalogueQuery{Kind: model.KindQuestion, Tags: d.Tags, Difficulty: d.Difficulty, Limit: store.MaxCataloguePage,
		Viewer: c.user.ID, ReadUnits: c.actor.HomePath, ManageUnits: c.manageUnits(), AllUnits: c.actor.Global(),
		PublishOrg: c.actor.PublishOrg, ManageOrg: c.actor.ManageOrg, Reviewer: c.actor.Reviewer, Sort: "recent"}
	if d.QuizOnly {
		q.SlideType = string(model.Quiz)
	}
	if approvedOnly {
		q.Status = model.StatusApproved
	}
	var pool []*store.CatalogueItem
	for len(pool) < maxDrawPool {
		page, _, err := s.store.SearchCatalogue(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, it := range page {
			if c.usableVersion(it, approvedOnly) > 0 && auth.CanUseCatalogue(c.actor, c.ref(it), approvedOnly) {
				pool = append(pool, it)
			}
		}
		if len(page) < q.Limit {
			break
		}
		q.Offset += q.Limit
	}
	// Sample the items first, then read only their content.
	idx := make([]catalogue.Candidate, len(pool))
	for i := range pool {
		idx[i] = catalogue.Candidate{Index: i}
	}
	var out []catalogue.Candidate
	for _, x := range catalogue.Sample(idx, n, rand.IntN) {
		it := pool[x.Index]
		v := c.usableVersion(it, approvedOnly)
		ver, err := s.store.GetCatalogueVersion(ctx, it.ID, v)
		if err != nil {
			return nil, err
		}
		if len(ver.Doc.Slides) > 0 {
			out = append(out, catalogue.Candidate{ItemID: it.ID, Version: v, Slide: ver.Doc.Slides[0]})
		}
	}
	return out, nil
}

// drawQuestions draws the questions for run runID of presentation pid,
// saves them into the presentation and records the draw. It does nothing
// for presentations without an enabled draw.
func (s *Server) drawQuestions(ctx context.Context, pid, runID string, u *store.User) (*store.CatalogueDraw, *model.Presentation, error) {
	defer s.collab.LockSave(pid)()
	cur, err := s.store.GetPresentation(ctx, pid)
	if err != nil {
		return nil, nil, err
	}
	d := cur.Settings.Draw
	if d == nil || !d.Enabled {
		return nil, cur, nil
	}
	c, err := s.catalogueCtx(ctx, u)
	if err != nil {
		return nil, nil, err
	}
	drawn, err := s.drawCandidates(ctx, c, d, d.Count)
	if err != nil {
		return nil, nil, err
	}
	if len(drawn) == 0 {
		return nil, nil, errNothingToDraw
	}
	next := collab.Clone(cur)
	if err := catalogue.ApplyDraw(next, drawn); err != nil {
		return nil, nil, err
	}
	collab.PruneBranches(next)
	if err := model.Normalize(next); err != nil {
		return nil, nil, err
	}
	if _, err := s.commitPres(ctx, cur, next, u); err != nil {
		return nil, nil, err
	}
	rec := &store.CatalogueDraw{PresentationID: pid, RunID: runID, Items: []store.DrawnItem{}}
	uses := make([]store.CatalogueUse, 0, len(drawn))
	for _, x := range drawn {
		id := model.DrawnSlideID(x.ItemID, x.Index)
		rec.Items = append(rec.Items, store.DrawnItem{ItemID: x.ItemID, Version: x.Version, Index: x.Index, SlideID: id, Title: x.Slide.Title})
		uses = append(uses, store.CatalogueUse{PresentationID: pid, SlideID: id, ItemID: x.ItemID, Version: x.Version})
	}
	if err := s.store.RecordDraw(ctx, rec); err != nil {
		return nil, nil, err
	}
	if err := s.store.RecordCatalogueUse(ctx, uses); err != nil {
		return nil, nil, err
	}
	return rec, next, nil
}

// drawForRun is called when a new session starts; failures are logged
// and audited but never block the presenter. The draw uses what the
// person starting the session may use from the catalogue, or the owner's
// view when the session was started from a phone remote.
func (s *Server) drawForRun(ctx context.Context, r *http.Request, p *model.Presentation, runID string) {
	var u *store.User
	if pr := principalFrom(ctx); pr != nil {
		u = pr.user
	} else if owner, err := s.store.GetUser(ctx, p.OwnerID); err == nil {
		u = owner
	} else {
		s.log.Warn("catalogue draw failed", "presentation", p.ID, "err", err)
		return
	}
	rec, _, err := s.drawQuestions(ctx, p.ID, runID, u)
	if err != nil {
		s.log.Warn("catalogue draw failed", "presentation", p.ID, "err", err)
		s.audit(ctx, r, "", "catalogue.draw", "presentation", p.ID, "failure", map[string]any{"session": runID})
		return
	}
	if rec != nil {
		s.audit(ctx, r, "", "catalogue.draw", "presentation", p.ID, "success", map[string]any{"session": runID, "questions": len(rec.Items)})
	}
}

// handleDraw draws the questions now (for the current session, if one is
// open), for presenters who want to see or change the draw before going
// live.
func (s *Server) handleDraw(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	ctx := r.Context()
	if p.Settings.Draw == nil || !p.Settings.Draw.Enabled {
		s.fail(w, r, &model.ValidationError{Field: "settings.draw", Message: "turn on random questions first"})
		return
	}
	runMu.Lock()
	runID := ""
	if list, err := s.store.ListRunSessions(ctx, p.ID); err == nil && len(list) > 0 && !list[len(list)-1].Closed {
		runID = list[len(list)-1].ID
	}
	rec, next, err := s.drawQuestions(ctx, p.ID, runID, principalFrom(ctx).user)
	runMu.Unlock()
	if err == nil && rec == nil {
		err = &model.ValidationError{Field: "settings.draw", Message: "turn on random questions first"}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, r, "", "catalogue.draw", "presentation", p.ID, "success", map[string]any{"session": runID, "questions": len(rec.Items)})
	writeJSON(w, http.StatusOK, map[string]any{"draw": rec, "presentation": next})
}

// handleListDraws lists the recorded draws of a presentation.
func (s *Server) handleListDraws(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	list, err := s.store.ListDraws(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draws": list})
}

package server

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Version history of presentations (see store/versions.go). Everybody who
// may read a presentation may list, view and compare its versions (they
// hold nothing the current document did not show them); saving, naming,
// deleting and restoring need the right to edit it.

// MaxVersionName bounds the name of a named version.
const MaxVersionName = 120

func (s *Server) versionLimits() store.VersionLimits {
	v := s.cfg().Versions
	return store.VersionLimits{MaxAuto: v.MaxAuto, MaxNamed: v.MaxNamed, MaxBytes: v.MaxBytes}
}

// lastEditor is the user whose save last changed p (by its collaboration
// stamps), or "" when p carries none.
func lastEditor(p *model.Presentation) string {
	c := p.Collab
	if c == nil {
		return ""
	}
	best := c.Settings
	if c.Order.Rev > best.Rev {
		best = c.Order
	}
	for _, st := range c.Slides {
		if st.Rev > best.Rev || (st.Rev == best.Rev && best.By == "") {
			best = st
		}
	}
	return best.By
}

// storeVersion saves p as a new version with its change summary against
// the newest version before it.
func (s *Server) storeVersion(ctx context.Context, p *model.Presentation, kind, reason, name, author string) (*store.Version, error) {
	v := &store.Version{ID: model.NewID(), Kind: kind, Reason: reason, Name: name, AuthorID: author, SavedAt: p.UpdatedAt}
	if prev, err := s.store.PreviousVersion(ctx, p.ID, math.MaxInt64); err == nil {
		sum, _ := json.Marshal(collab.Compare(prev.Doc, p).Summary)
		v.Summary = sum
	}
	if err := s.store.AddVersion(ctx, v, p, s.versionLimits()); err != nil {
		return nil, err
	}
	return v, nil
}

// snapshotVersion keeps the current state of p as an automatic version
// for reason, unless versions are off or the newest version already holds
// this revision.
func (s *Server) snapshotVersion(ctx context.Context, p *model.Presentation, reason, by string) error {
	if !s.cfg().Versions.Enabled {
		return nil
	}
	latest, err := s.store.LatestVersion(ctx, p.ID)
	if err == nil && latest.Revision == p.Revision {
		return nil
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	_, err = s.storeVersion(ctx, p, store.VersionAuto, reason, "", by)
	return err
}

// snapshotQuietly is snapshotVersion for occasions that must not fail
// because of the history (session start, import, publishing).
func (s *Server) snapshotQuietly(ctx context.Context, p *model.Presentation, reason, by string) {
	if err := s.snapshotVersion(context.WithoutCancel(ctx), p, reason, by); err != nil {
		s.log.Error("version snapshot failed", "presentation", p.ID, "reason", reason, "err", err)
	}
}

// versionBeforeEdit runs after a save replaced cur: when the newest
// version is older than the interval (or there is none), the state before
// the save (cur) becomes an automatic version. So a burst of editing keeps
// at most one version per interval, and the state before every burst that
// starts after a quiet interval is kept.
func (s *Server) versionBeforeEdit(ctx context.Context, cur *model.Presentation, by string) {
	cfg := s.cfg().Versions
	if !cfg.Enabled {
		return
	}
	ctx = context.WithoutCancel(ctx)
	latest, err := s.store.LatestVersion(ctx, cur.ID)
	switch {
	case err == nil:
		if latest.Revision >= cur.Revision || s.now().UnixMilli()-latest.CreatedAt < cfg.AutoInterval.Milliseconds() {
			return
		}
	case !errors.Is(err, store.ErrNotFound):
		s.log.Error("version lookup failed", "presentation", cur.ID, "err", err)
		return
	}
	author := lastEditor(cur)
	if author == "" {
		author = by
	}
	if _, err := s.storeVersion(ctx, cur, store.VersionAuto, store.ReasonEdit, "", author); err != nil {
		s.log.Error("automatic version failed", "presentation", cur.ID, "err", err)
	}
}

// presVersionView is a version as the API shows it.
type presVersionView struct {
	store.Version
	Author string `json:"author"`
}

func viewPresVersion(v store.Version) presVersionView {
	name := strings.TrimSpace(v.AuthorName)
	if name == "" {
		if i := strings.IndexByte(v.AuthorEmail, '@'); i > 0 {
			name = v.AuthorEmail[:i]
		} else {
			name = v.AuthorEmail
		}
	}
	return presVersionView{Version: v, Author: textutil.Line(name, 80)}
}

// loadVersion loads the version named in the path of a presentation the
// caller may perform a on.
func (s *Server) loadVersion(w http.ResponseWriter, r *http.Request, a auth.Action) (*model.Presentation, *store.Version, bool) {
	p, ok := s.loadPres(w, r, a)
	if !ok {
		return nil, nil, false
	}
	vid := r.PathValue("vid")
	if !model.ValidID(vid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, nil, false
	}
	v, err := s.store.GetVersion(r.Context(), p.ID, vid)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	return p, v, true
}

func (s *Server) handleListVersions(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	list, err := s.store.ListVersions(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]presVersionView, 0, len(list))
	for _, v := range list {
		out = append(out, viewPresVersion(v))
	}
	cfg := s.cfg().Versions
	writeJSON(w, http.StatusOK, map[string]any{"versions": out, "revision": p.Revision,
		"limits": map[string]any{"enabled": cfg.Enabled, "max_auto": cfg.MaxAuto, "max_named": cfg.MaxNamed}})
}

func (s *Server) handleGetVersion(w http.ResponseWriter, r *http.Request) {
	_, v, ok := s.loadVersion(w, r, auth.ActRead)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": viewPresVersion(*v), "presentation": v.Doc})
}

// versionName validates the name of a named version.
func versionName(in string) (string, error) {
	name := textutil.Line(in, MaxVersionName)
	if name == "" {
		return "", &model.ValidationError{Field: "name", Message: "give the version a name"}
	}
	return name, nil
}

func (s *Server) writeVersionLimit(w http.ResponseWriter) {
	writeErr(w, http.StatusConflict, "limit", "this presentation has as many named versions as allowed; delete some first")
}

// handleCreateVersion saves the current state as a named version.
func (s *Server) handleCreateVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	name, err := versionName(in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.cfg().Versions.Enabled {
		writeErr(w, http.StatusConflict, "disabled", "version history is turned off")
		return
	}
	if s.cfg().Versions.MaxNamed == 0 {
		s.writeVersionLimit(w)
		return
	}
	u := principalFrom(r.Context()).user
	defer s.collab.LockSave(p.ID)()
	if p, err = s.store.GetPresentation(r.Context(), p.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	v, err := s.storeVersion(r.Context(), p, store.VersionNamed, store.ReasonManual, name, u.ID)
	if errors.Is(err, store.ErrVersionLimit) {
		s.writeVersionLimit(w)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v.AuthorName, v.AuthorEmail = u.Name, u.Email
	s.audit(r.Context(), r, "", "presentation.version.create", "presentation", p.ID, "success",
		map[string]any{"version": v.ID, "seq": v.Seq, "revision": v.Revision})
	writeJSON(w, http.StatusCreated, viewPresVersion(*v))
}

// handleRenameVersion names a version; an automatic one becomes a named
// one (kept until deleted).
func (s *Server) handleRenameVersion(w http.ResponseWriter, r *http.Request) {
	p, v, ok := s.loadVersion(w, r, auth.ActWrite)
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	name, err := versionName(in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if v.Kind != store.VersionNamed && s.cfg().Versions.MaxNamed == 0 {
		s.writeVersionLimit(w)
		return
	}
	err = s.store.NameVersion(r.Context(), p.ID, v.ID, name, s.versionLimits())
	if errors.Is(err, store.ErrVersionLimit) {
		s.writeVersionLimit(w)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "presentation.version.rename", "presentation", p.ID, "success",
		map[string]any{"version": v.ID, "seq": v.Seq, "was": v.Kind})
	v.Name, v.Kind = name, store.VersionNamed
	writeJSON(w, http.StatusOK, viewPresVersion(*v))
}

// handleDeleteVersion deletes a named version. Automatic versions are
// pruned by the server, not deleted one by one.
func (s *Server) handleDeleteVersion(w http.ResponseWriter, r *http.Request) {
	p, v, ok := s.loadVersion(w, r, auth.ActWrite)
	if !ok {
		return
	}
	if v.Kind != store.VersionNamed {
		writeErr(w, http.StatusConflict, "automatic", "automatic versions are removed by the server")
		return
	}
	if err := s.store.DeleteVersion(r.Context(), p.ID, v.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "presentation.version.delete", "presentation", p.ID, "success",
		map[string]any{"version": v.ID, "seq": v.Seq})
	w.WriteHeader(http.StatusNoContent)
}

// handleCompareVersion compares a version with the current document
// (default) or with another version (?with=<id>): what changed from the
// version to the other one.
func (s *Server) handleCompareVersion(w http.ResponseWriter, r *http.Request) {
	p, v, ok := s.loadVersion(w, r, auth.ActRead)
	if !ok {
		return
	}
	other := p
	if with := r.URL.Query().Get("with"); with != "" && with != "current" {
		if !model.ValidID(with) {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		o, err := s.store.GetVersion(r.Context(), p.ID, with)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		other = o.Doc
	}
	writeJSON(w, http.StatusOK, collab.Compare(v.Doc, other))
}

// sessionActive reports whether a live session of id runs on this node.
func (s *Server) sessionActive(id string) bool {
	sess := s.live.Loaded(id)
	return sess != nil && sess.State().Active
}

// handleRestoreVersion replaces the document with a version. The current
// state is kept as a version first, so a restore can itself be undone.
// "revision" makes it conditional like a save (409 "stale"); while a
// session is running it is refused (409 "live") unless "while_live" is
// set: the audience would see the slides change.
func (s *Server) handleRestoreVersion(w http.ResponseWriter, r *http.Request) {
	p, v, ok := s.loadVersion(w, r, auth.ActWrite)
	if !ok {
		return
	}
	var in struct {
		Revision  int64 `json:"revision"`
		WhileLive bool  `json:"while_live"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	u := principalFrom(r.Context()).user
	defer s.collab.LockSave(p.ID)()
	cur, err := s.store.GetPresentation(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Revision > 0 && in.Revision != cur.Revision {
		writeStale(w, cur)
		return
	}
	if s.sessionActive(cur.ID) && !in.WhileLive {
		writeErr(w, http.StatusConflict, "live", "the presentation is live; restoring changes what the audience sees")
		return
	}
	next := collab.Clone(cur)
	next.Title, next.Settings, next.Slides = v.Doc.Title, v.Doc.Settings, v.Doc.Slides
	if err := model.Normalize(next); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.checkVideoPolicy(next, cur); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.checkChain(r.Context(), u, next, cur); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.snapshotVersion(r.Context(), cur, store.ReasonBeforeRestore, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	if _, err := s.commitPres(r.Context(), cur, next, u); err != nil {
		if errors.Is(err, store.ErrStale) {
			if latest, gerr := s.store.GetPresentation(r.Context(), cur.ID); gerr == nil {
				writeStale(w, latest)
				return
			}
		}
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "presentation.version.restore", "presentation", cur.ID, "success",
		map[string]any{"version": v.ID, "seq": v.Seq, "revision": next.Revision, "live": s.sessionActive(cur.ID)})
	writeJSON(w, http.StatusOK, map[string]any{"presentation": next, "version": viewPresVersion(*v)})
}

// slideChange is one version in the history of a slide.
type slideChange struct {
	Version presVersionView `json:"version"`
	// Kind is added (first seen, or back after a removal), changed or
	// removed.
	Kind string `json:"kind"`
	// Slide is the slide in that version; for "removed" its last content
	// before the removal.
	Slide *model.Slide `json:"slide"`
	// Position is 1-based (for "removed": where it was), After the id of
	// the slide before it ("" when first).
	Position int    `json:"position"`
	After    string `json:"after"`
}

// slideHistory turns the versions of one slide (oldest first) into the
// versions where it appeared, changed or disappeared, newest first.
func slideHistory(list []store.VersionSlide) []slideChange {
	out := []slideChange{}
	var prev *store.VersionSlide
	for i := range list {
		vs := &list[i]
		var ch *slideChange
		switch {
		case vs.Slide != nil && (prev == nil || prev.Slide == nil):
			ch = &slideChange{Kind: collab.DiffAdded, Slide: vs.Slide, Position: vs.Index + 1, After: vs.After}
		case vs.Slide != nil && string(collab.SlideJSON(vs.Slide)) != string(collab.SlideJSON(prev.Slide)):
			ch = &slideChange{Kind: collab.DiffChanged, Slide: vs.Slide, Position: vs.Index + 1, After: vs.After}
		case vs.Slide == nil && prev != nil && prev.Slide != nil:
			ch = &slideChange{Kind: collab.DiffRemoved, Slide: prev.Slide, Position: prev.Index + 1, After: prev.After}
		}
		if ch != nil {
			ch.Version = viewPresVersion(vs.Version)
			out = append(out, *ch)
		}
		prev = vs
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// handleSlideHistory lists the versions in which one slide was added,
// changed or removed, with its content in each, so the editor can show
// and restore a single slide (also one deleted since).
func (s *Server) handleSlideHistory(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	sid := r.PathValue("sid")
	if !model.ValidID(sid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	list, err := s.store.VersionSlides(r.Context(), p.ID, sid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	_, idx := p.SlideByID(sid)
	writeJSON(w, http.StatusOK, map[string]any{"slide_id": sid, "current": idx >= 0, "changes": slideHistory(list)})
}

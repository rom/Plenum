package server

// Dashboard organisation: personal folders, presentation tags, filtering.
//
// Folders are flat and private to their owner; filing a presentation is
// stored per user (anyone who may read a presentation can file it in their
// own folders). Tags belong to the presentation and need write access.
// Administrators see every presentation with scope=all but only ever their
// own folders.

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
	"github.com/rom/plenum/internal/theme"
)

// loadFolder loads one of the caller's folders; other users' folders are
// reported as not found.
func (s *Server) loadFolder(w http.ResponseWriter, r *http.Request) (*store.Folder, bool) {
	id := r.PathValue("fid")
	if !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, false
	}
	f, err := s.store.GetFolder(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if f.OwnerID != principalFrom(r.Context()).user.ID {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, false
	}
	return f, true
}

func (s *Server) handleListFolders(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListFolders(r.Context(), principalFrom(r.Context()).user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type folderInput struct {
	Name  string  `json:"name"`
	Color *string `json:"color"`
}

// folderColor checks the colour of a folder input: a name from the
// palette or "" for none (absent keeps cur).
func folderColor(in *string, cur string) (string, error) {
	if in == nil {
		return cur, nil
	}
	if !theme.ValidFolderColor(*in) {
		return "", &model.ValidationError{Field: "color", Message: "unknown folder colour"}
	}
	return *in, nil
}

func (s *Server) handleCreateFolder(w http.ResponseWriter, r *http.Request) {
	var in folderInput
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	name, err := model.NormalizeFolderName(in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	color, err := folderColor(in.Color, "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u := principalFrom(r.Context()).user
	n, err := s.store.CountFolders(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if n >= model.MaxFolders {
		writeErr(w, http.StatusConflict, "limit", "you have reached the maximum number of folders")
		return
	}
	f := &store.Folder{ID: model.NewID(), OwnerID: u.ID, Name: name, Color: color}
	if err := s.store.CreateFolder(r.Context(), f); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "folder.create", "folder", f.ID, "success", nil)
	writeJSON(w, http.StatusCreated, f)
}

func (s *Server) handleRenameFolder(w http.ResponseWriter, r *http.Request) {
	f, ok := s.loadFolder(w, r)
	if !ok {
		return
	}
	var in folderInput
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	name, err := model.NormalizeFolderName(in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if f.Color, err = folderColor(in.Color, f.Color); err != nil {
		s.fail(w, r, err)
		return
	}
	f.Name = name
	if err := s.store.UpdateFolder(r.Context(), f); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "folder.rename", "folder", f.ID, "success", map[string]any{"color": f.Color})
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) handleDeleteFolder(w http.ResponseWriter, r *http.Request) {
	f, ok := s.loadFolder(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteFolder(r.Context(), f.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "folder.delete", "folder", f.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// handleMovePresentation files a presentation in one of the caller's
// folders ("" unfiles it).
func (s *Server) handleMovePresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	var in struct {
		FolderID string `json:"folder_id"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	u := principalFrom(r.Context()).user
	if in.FolderID != "" {
		// Unknown, malformed and foreign folders look the same.
		if !model.ValidID(in.FolderID) {
			s.fail(w, r, &model.ValidationError{Field: "folder_id", Message: "unknown folder"})
			return
		}
		f, err := s.store.GetFolder(r.Context(), in.FolderID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && f.OwnerID != u.ID) {
			s.fail(w, r, &model.ValidationError{Field: "folder_id", Message: "unknown folder"})
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if err := s.store.SetPresentationFolder(r.Context(), u.ID, p.ID, in.FolderID); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"folder_id": in.FolderID})
}

func (s *Server) handleSetTags(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	var in struct {
		Tags []string `json:"tags"`
	}
	if err := decode(w, r, 8192, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	tags, err := model.NormalizeTags(in.Tags)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.SetTags(r.Context(), p.ID, tags); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "presentation.tags", "presentation", p.ID, "success", map[string]any{"tags": len(tags)})
	writeJSON(w, http.StatusOK, map[string][]string{"tags": tags})
}

// tagCount is one tag in the dashboard's filter list.
type tagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// handleListTags lists the tags of the presentations the caller sees (with
// scope=all for roles that may read any presentation).
func (s *Server) handleListTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.store.Tags(r.Context(), listOwner(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	counts := map[string]int{}
	for _, ts := range tags {
		for _, t := range ts {
			counts[t]++
		}
	}
	out := make([]tagCount, 0, len(counts))
	for t, n := range counts {
		out = append(out, tagCount{Tag: t, Count: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tag < out[j].Tag })
	writeJSON(w, http.StatusOK, out)
}

// listOwner returns the owner filter for list endpoints: the caller, or
// everyone for scope=all when the role may read any presentation.
func listOwner(r *http.Request) string {
	u := principalFrom(r.Context()).user
	if auth.Can(u.Role, auth.PermPresentationReadAny) && r.URL.Query().Get("scope") == "all" {
		return ""
	}
	return u.ID
}

// listFilter is the dashboard filter from the query string.
type listFilter struct {
	folder string // folder id, "none" for unfiled, "" for all
	tag    string
	query  string
}

func parseListFilter(r *http.Request) (listFilter, error) {
	q := r.URL.Query()
	f := listFilter{folder: q.Get("folder"), query: strings.ToLower(textutil.Line(q.Get("q"), model.MaxPresTitle))}
	if f.folder != "" && f.folder != "none" && !model.ValidID(f.folder) {
		return f, &model.ValidationError{Field: "folder", Message: "invalid folder"}
	}
	if raw := q.Get("tag"); raw != "" {
		t, err := model.NormalizeTag(raw)
		if err != nil {
			return f, err
		}
		f.tag = t
	}
	return f, nil
}

func (f listFilter) match(p *presSummary) bool {
	switch {
	case f.folder == "none" && p.FolderID != "":
		return false
	case f.folder != "" && f.folder != "none" && p.FolderID != f.folder:
		return false
	}
	if f.tag != "" {
		found := false
		for _, t := range p.Tags {
			if t == f.tag {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if f.query != "" {
		code := strings.ReplaceAll(f.query, " ", "")
		if !strings.Contains(strings.ToLower(p.Title), f.query) && (code == "" || !strings.Contains(p.Code, code)) {
			match := false
			for _, t := range p.Tags {
				if strings.Contains(t, f.query) {
					match = true
					break
				}
			}
			if !match {
				return false
			}
		}
	}
	return true
}

// organise adds the caller's folder and the tags to each summary and
// applies the filter.
func (s *Server) organise(ctx context.Context, userID, owner string, list []presSummary, f listFilter) ([]presSummary, error) {
	folders, err := s.store.PresentationFolders(ctx, userID)
	if err != nil {
		return nil, err
	}
	tags, err := s.store.Tags(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := list[:0]
	for _, p := range list {
		p.FolderID = folders[p.ID]
		p.Tags = tags[p.ID]
		if p.Tags == nil {
			p.Tags = []string{}
		}
		if f.match(&p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// copyOrganisation gives a duplicate the original's tags and the caller's
// folder.
func (s *Server) copyOrganisation(ctx context.Context, userID, from, to string) error {
	tags, err := s.store.PresentationTags(ctx, from)
	if err != nil {
		return err
	}
	if len(tags) > 0 {
		if err := s.store.SetTags(ctx, to, tags); err != nil {
			return err
		}
	}
	folders, err := s.store.PresentationFolders(ctx, userID)
	if err != nil {
		return err
	}
	if fid := folders[from]; fid != "" {
		return s.store.SetPresentationFolder(ctx, userID, to, fid)
	}
	return nil
}

package server

// Sharing presentations with groups. A group grant gives every member the
// share role, capped per member by their global role (auth.Allowed), so
// unlike personal grants a group grant is not refused when some members
// are analysts: they simply get what their role allows.

import (
	"context"
	"errors"
	"net/http"
	"sort"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// MaxGroupSearchResults bounds the group picker.
const MaxGroupSearchResults = 10

// groupShareRoles returns the strongest role the groups of userID have on
// presentationID ("" if none).
func (s *Server) groupShareRole(ctx context.Context, presentationID, userID string) (string, error) {
	roles, err := s.store.GroupGrantRoles(ctx, presentationID, userID)
	if err != nil {
		return "", err
	}
	return auth.StrongestShare(roles...), nil
}

// handleGroupSearch suggests groups for the share dialog: names containing
// q (at least 2 characters), at most 10, rate-limited like the user search.
func (s *Server) handleGroupSearch(w http.ResponseWriter, r *http.Request) {
	me := principalFrom(r.Context()).user
	if s.d().lim.search != nil && !s.d().lim.search.Allow(me.ID) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests, wait a moment")
		return
	}
	q := textutil.Line(r.URL.Query().Get("q"), MaxOrgName)
	if len([]rune(q)) < 2 {
		writeJSON(w, http.StatusOK, []store.Group{})
		return
	}
	list, err := s.store.SearchGroups(r.Context(), q, MaxGroupSearchResults)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGrantGroupAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShare)
	if !ok {
		return
	}
	var in struct {
		GroupID string `json:"group_id"`
		Role    string `json:"role"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !auth.ValidGroupShareRole(in.Role) {
		s.fail(w, r, &model.ValidationError{Field: "role", Message: "role must be viewer, moderator, editor or co-owner (co-hosts are chosen per person)"})
		return
	}
	if !model.ValidID(in.GroupID) {
		writeErr(w, http.StatusNotFound, "no_group", "unknown group")
		return
	}
	g, err := s.groups.GetGroup(r.Context(), in.GroupID)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "no_group", "unknown group")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if n, err := s.store.CountGroupGrants(r.Context(), p.ID); err != nil {
		s.fail(w, r, err)
		return
	} else if n >= store.MaxGroupGrantsPerPresentation {
		writeErr(w, http.StatusConflict, "limit", "this presentation is shared with too many groups")
		return
	}
	me := principalFrom(r.Context()).user
	prev, err := s.store.PutGroupGrant(r.Context(), &store.GroupGrant{PresentationID: p.ID, GroupID: g.ID, Role: in.Role, GrantedBy: me.ID})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	status, action := http.StatusCreated, "share.group_grant"
	if prev != "" {
		status, action = http.StatusOK, "share.group_update"
	}
	s.audit(r.Context(), r, "", action, "presentation", p.ID, "success",
		map[string]any{"group_id": g.ID, "group": g.Name, "role": in.Role, "before": prev})
	writeJSON(w, status, store.GroupGrant{PresentationID: p.ID, GroupID: g.ID, Role: in.Role, Name: g.Name, UnitID: g.UnitID, Members: g.Members})
}

func (s *Server) handleUpdateGroupAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShare)
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	gid := r.PathValue("gid")
	if !model.ValidID(gid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if !auth.ValidGroupShareRole(in.Role) {
		s.fail(w, r, &model.ValidationError{Field: "role", Message: "role must be viewer, moderator, editor or co-owner (co-hosts are chosen per person)"})
		return
	}
	before, err := s.store.GetGroupGrantRole(r.Context(), p.ID, gid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if _, err := s.store.PutGroupGrant(r.Context(), &store.GroupGrant{PresentationID: p.ID, GroupID: gid, Role: in.Role, GrantedBy: principalFrom(r.Context()).user.ID}); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "share.group_update", "presentation", p.ID, "success", map[string]any{"group_id": gid, "role": in.Role, "before": before})
	writeJSON(w, http.StatusOK, map[string]any{"group_id": gid, "role": in.Role})
}

func (s *Server) handleRevokeGroupAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShare)
	if !ok {
		return
	}
	gid := r.PathValue("gid")
	if !model.ValidID(gid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	before, err := s.store.GetGroupGrantRole(r.Context(), p.ID, gid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.DeleteGroupGrant(r.Context(), p.ID, gid); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "share.group_revoke", "presentation", p.ID, "success", map[string]any{"group_id": gid, "role": before})
	w.WriteHeader(http.StatusNoContent)
}

// mergeShared adds presentations reached through groups to the personal
// "shared with me" list, keeping the strongest role per presentation.
func mergeShared(personal, viaGroups []store.SharedPresentation) []store.SharedPresentation {
	idx := map[string]int{}
	out := make([]store.SharedPresentation, 0, len(personal)+len(viaGroups))
	for _, sp := range append(personal, viaGroups...) {
		if i, ok := idx[sp.ID]; ok {
			out[i].Access = auth.StrongestShare(out[i].Access, sp.Access)
			continue
		}
		idx[sp.ID] = len(out)
		out = append(out, sp)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

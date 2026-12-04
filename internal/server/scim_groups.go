package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/scim"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

type scimGroupOut struct {
	Schemas     []string  `json:"schemas"`
	ID          string    `json:"id"`
	ExternalID  string    `json:"externalId,omitempty"`
	DisplayName string    `json:"displayName"`
	Members     []scimRef `json:"members"`
	Meta        scimMeta  `json:"meta"`
}

type scimMemberIn struct {
	Value string `json:"value"`
}

type scimGroupIn struct {
	DisplayName *string        `json:"displayName"`
	ExternalID  *string        `json:"externalId"`
	Members     []scimMemberIn `json:"members"`
}

func (s *Server) scimGroupResource(g *store.SCIMGroup, users map[string]*store.User) map[string]any {
	out := scimGroupOut{Schemas: []string{scim.SchemaGroup}, ID: g.ID, ExternalID: g.ExternalID, DisplayName: g.DisplayName,
		Members: []scimRef{}, Meta: newMeta("Group", s.scimBase()+"/Groups/"+g.ID, g.CreatedAt, g.UpdatedAt)}
	for _, m := range g.Members {
		ref := scimRef{Value: m, Ref: s.scimBase() + "/Users/" + m, Type: "User"}
		if u := users[m]; u != nil {
			ref.Display = u.Email
		}
		out.Members = append(out.Members, ref)
	}
	return toMap(out)
}

func (s *Server) scimGroups(w http.ResponseWriter, r *http.Request, segs []string, actor string) {
	ctx := r.Context()
	if len(segs) == 1 {
		switch r.Method {
		case http.MethodGet:
			snap, err := s.scimLoad(ctx)
			if err != nil {
				s.scimFail(w, r, err)
				return
			}
			res := make([]map[string]any, 0, len(snap.groups))
			for _, g := range snap.groups {
				res = append(res, s.scimGroupResource(g, snap.byID))
			}
			s.scimList(w, r, res)
		case http.MethodPost:
			s.scimCreateGroup(w, r, actor)
		default:
			scimErr(w, http.StatusMethodNotAllowed, "", "method not allowed")
		}
		return
	}
	g, err := s.d().scim.groups.GetSCIMGroup(ctx, segs[1])
	if err != nil {
		s.scimFail(w, r, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.scimWriteGroup(w, r, http.StatusOK, g)
	case http.MethodPut:
		var in scimGroupIn
		if err := decodeSCIM(w, r, &in); err != nil {
			s.scimFail(w, r, err)
			return
		}
		if in.DisplayName == nil {
			s.scimFail(w, r, badValue("displayName is required"))
			return
		}
		next := &groupModel{name: *in.DisplayName, members: map[string]bool{}}
		if in.ExternalID != nil {
			next.externalID = *in.ExternalID
		}
		for _, m := range in.Members {
			next.members[m.Value] = true
		}
		s.scimSaveGroup(w, r, g, next, actor)
	case http.MethodPatch:
		ops, err := readPatch(w, r)
		if err == nil {
			ops, err = expandOps(ops)
		}
		if err != nil {
			s.scimFail(w, r, err)
			return
		}
		next := modelOfGroup(g)
		for _, op := range ops {
			if err := s.patchGroup(ctx, next, op); err != nil {
				s.scimFail(w, r, err)
				return
			}
		}
		s.scimSaveGroup(w, r, g, next, actor)
	case http.MethodDelete:
		if err := s.d().scim.groups.DeleteSCIMGroup(ctx, g.ID); err != nil {
			s.scimFail(w, r, err)
			return
		}
		s.audit(ctx, r, actor, "scim.group.delete", "group", g.ID, "success", map[string]any{"name": g.DisplayName, "members": len(g.Members)})
		s.scimRecomputeRoles(ctx, r, g.Members, actor)
		w.WriteHeader(http.StatusNoContent)
	default:
		scimErr(w, http.StatusMethodNotAllowed, "", "method not allowed")
	}
}

func (s *Server) scimWriteGroup(w http.ResponseWriter, r *http.Request, status int, g *store.SCIMGroup) {
	users := map[string]*store.User{}
	for _, m := range g.Members {
		if u, err := s.store.GetUser(r.Context(), m); err == nil {
			users[m] = u
		}
	}
	if status == http.StatusCreated {
		w.Header().Set("Location", s.scimBase()+"/Groups/"+g.ID)
	}
	writeSCIM(w, status, project(r, s.scimGroupResource(g, users)))
}

type groupModel struct {
	name, externalID string
	members          map[string]bool
}

func modelOfGroup(g *store.SCIMGroup) *groupModel {
	m := &groupModel{name: g.DisplayName, externalID: g.ExternalID, members: map[string]bool{}}
	for _, id := range g.Members {
		m.members[id] = true
	}
	return m
}

func (m *groupModel) list() []string {
	out := make([]string, 0, len(m.members))
	for id := range m.members {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func memberValues(raw json.RawMessage) ([]string, error) {
	var in []scimMemberIn
	if err := json.Unmarshal(raw, &in); err != nil {
		var one scimMemberIn
		if json.Unmarshal(raw, &one) != nil {
			return nil, badValue("members must be an array of {\"value\": id}")
		}
		in = []scimMemberIn{one}
	}
	out := make([]string, 0, len(in))
	for _, x := range in {
		if x.Value == "" {
			return nil, badValue("member value is required")
		}
		out = append(out, x.Value)
	}
	return out, nil
}

func (s *Server) patchGroup(ctx context.Context, m *groupModel, op scimOp) error {
	p, err := parsePatchPath(op.Path)
	if err != nil {
		return err
	}
	remove := op.Op == "remove"
	switch p.Attr {
	case "displayname":
		if remove {
			return scim.NewError(http.StatusBadRequest, "mutability", "displayName is required")
		}
		v, err := stringValue(op.Value, 256)
		if err != nil {
			return err
		}
		m.name = v
	case "externalid":
		if remove {
			m.externalID = ""
			return nil
		}
		v, err := stringValue(op.Value, 320)
		if err != nil {
			return err
		}
		m.externalID = v
	case "members":
		switch {
		case remove && p.Filter != nil:
			for id := range m.members {
				if p.Filter.Match(map[string]any{"value": id}) {
					delete(m.members, id)
				}
			}
		case remove && len(op.Value) > 0 && string(op.Value) != "null":
			ids, err := memberValues(op.Value)
			if err != nil {
				return err
			}
			for _, id := range ids {
				delete(m.members, id)
			}
		case remove:
			m.members = map[string]bool{}
		default:
			if p.Filter != nil {
				return scim.NewError(http.StatusBadRequest, "invalidPath", "add/replace on members takes no filter")
			}
			ids, err := memberValues(op.Value)
			if err != nil {
				return err
			}
			if op.Op == "replace" {
				m.members = map[string]bool{}
			}
			for _, id := range ids {
				m.members[id] = true
			}
		}
	case "id", "meta", "schemas":
		return scim.NewError(http.StatusBadRequest, "mutability", p.Attr+" is read-only")
	default:
		return scim.NewError(http.StatusBadRequest, "invalidPath", "unknown attribute "+p.Attr)
	}
	return nil
}

func (s *Server) checkMembers(ctx context.Context, ids []string) error {
	if len(ids) > 100000 {
		return badValue("too many members")
	}
	for _, id := range ids {
		if _, err := s.store.GetUser(ctx, id); err != nil {
			return badValue("unknown member " + textutil.Line(id, 64))
		}
	}
	return nil
}

func (s *Server) scimCreateGroup(w http.ResponseWriter, r *http.Request, actor string) {
	ctx := r.Context()
	var in scimGroupIn
	if err := decodeSCIM(w, r, &in); err != nil {
		s.scimFail(w, r, err)
		return
	}
	if in.DisplayName == nil || strings.TrimSpace(*in.DisplayName) == "" || len(*in.DisplayName) > 256 {
		s.scimFail(w, r, badValue("displayName is required (at most 256 characters)"))
		return
	}
	g := &store.SCIMGroup{ID: model.NewID(), DisplayName: textutil.Line(*in.DisplayName, 256)}
	if in.ExternalID != nil {
		g.ExternalID = textutil.Line(*in.ExternalID, 320)
	}
	seen := map[string]bool{}
	for _, m := range in.Members {
		if !seen[m.Value] {
			seen[m.Value] = true
			g.Members = append(g.Members, m.Value)
		}
	}
	if err := s.checkMembers(ctx, g.Members); err != nil {
		s.scimFail(w, r, err)
		return
	}
	if err := s.d().scim.groups.CreateSCIMGroup(ctx, g); err != nil {
		s.scimFail(w, r, err)
		return
	}
	s.audit(ctx, r, actor, "scim.group.create", "group", g.ID, "success", map[string]any{"name": g.DisplayName, "members": len(g.Members)})
	s.scimRecomputeRoles(ctx, r, g.Members, actor)
	created, err := s.d().scim.groups.GetSCIMGroup(ctx, g.ID)
	if err != nil {
		s.scimFail(w, r, err)
		return
	}
	s.scimWriteGroup(w, r, http.StatusCreated, created)
}

func (s *Server) scimSaveGroup(w http.ResponseWriter, r *http.Request, g *store.SCIMGroup, next *groupModel, actor string) {
	ctx := r.Context()
	next.name = strings.TrimSpace(next.name)
	if next.name == "" || len(next.name) > 256 || len(next.externalID) > 320 {
		s.scimFail(w, r, badValue("displayName is required (at most 256 characters)"))
		return
	}
	before := map[string]bool{}
	for _, id := range g.Members {
		before[id] = true
	}
	var added, removed []string
	for id := range next.members {
		if !before[id] {
			added = append(added, id)
		}
	}
	for id := range before {
		if !next.members[id] {
			removed = append(removed, id)
		}
	}
	if err := s.checkMembers(ctx, added); err != nil {
		s.scimFail(w, r, err)
		return
	}
	oldName := g.DisplayName
	g.DisplayName, g.ExternalID = textutil.Line(next.name, 256), textutil.Line(next.externalID, 320)
	if err := s.d().scim.groups.UpdateSCIMGroup(ctx, g, next.list()); err != nil {
		s.scimFail(w, r, err)
		return
	}
	sort.Strings(added)
	sort.Strings(removed)
	s.audit(ctx, r, actor, "scim.group.update", "group", g.ID, "success",
		map[string]any{"name": g.DisplayName, "renamed_from": oldName, "added": added, "removed": removed})
	affected := append(added, removed...)
	if oldName != g.DisplayName {
		affected = next.list()
		affected = append(affected, removed...)
	}
	s.scimRecomputeRoles(ctx, r, affected, actor)
	updated, err := s.d().scim.groups.GetSCIMGroup(ctx, g.ID)
	if err != nil {
		s.scimFail(w, r, err)
		return
	}
	s.scimWriteGroup(w, r, http.StatusOK, updated)
}

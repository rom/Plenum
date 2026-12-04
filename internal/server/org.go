package server

// Organisational units, groups and delegated (per-unit) administration.
// Every decision is made by the functions in internal/auth/scope.go; the
// handlers here only gather unit paths and translate "out of scope" into
// 404, exactly like presentations the caller may not see.

import (
	"context"
	"errors"
	"net/http"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

const actorKey ctxKey = 101

// MaxOrgName bounds unit and group names (runes).
const MaxOrgName = 120

// unitTree is an in-memory view of all units for path computations.
type unitTree struct {
	byID map[string]store.Unit
	list []store.Unit
}

func (s *Server) loadUnits(ctx context.Context) (*unitTree, error) {
	list, err := s.store.ListUnits(ctx)
	if err != nil {
		return nil, err
	}
	t := &unitTree{byID: make(map[string]store.Unit, len(list)), list: list}
	for _, u := range list {
		t.byID[u.ID] = u
	}
	return t, nil
}

// path returns the ids from the root to id (nil when id is unknown or
// empty). A corrupt parent chain is cut off rather than looped over.
func (t *unitTree) path(id string) []string {
	var rev []string
	for i := 0; id != "" && i <= 2*auth.MaxUnitDepth; i++ {
		u, ok := t.byID[id]
		if !ok {
			break
		}
		rev = append(rev, u.ID)
		id = u.ParentID
	}
	out := make([]string, len(rev))
	for i, v := range rev {
		out[len(rev)-1-i] = v
	}
	return out
}

// height is the number of levels of the subtree rooted at id (1 for a
// leaf).
func (t *unitTree) height(id string) int {
	h := 1
	for _, u := range t.list {
		if u.ParentID == id && u.ID != id {
			if c := 1 + t.height(u.ID); c > h {
				h = c
			}
		}
	}
	return h
}

// actorFor describes u as an administrator.
func (s *Server) actorFor(ctx context.Context, u *store.User) (auth.Actor, error) {
	a := auth.Actor{UserID: u.ID, Role: u.Role}
	units, err := s.store.AdminUnitsOf(ctx, u.ID)
	a.AdminUnits = units
	return a, err
}

func actorFrom(ctx context.Context) auth.Actor {
	a, _ := ctx.Value(actorKey).(auth.Actor)
	return a
}

// requireUserAdmin admits global admins and unit admins; handlers then
// check the scope of every object.
func (s *Server) requireUserAdmin(h http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(authFull, func(w http.ResponseWriter, r *http.Request) {
		p := principalFrom(r.Context())
		a, err := s.actorFor(r.Context(), p.user)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !a.Administers() {
			s.audit(r.Context(), r, "", "access.denied", "permission", string(auth.PermUsersManageUnit), "denied", nil)
			writeErr(w, http.StatusForbidden, "forbidden", "you do not have permission to do this")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), actorKey, a)))
	})
}

// permissionsFor lists u's permissions, plus users.manage.unit for unit
// admins (so the UI can offer the scoped administration pages).
func (s *Server) permissionsFor(ctx context.Context, u *store.User) []auth.Permission {
	perms := s.d().rbac.Permissions(u.Role)
	if s.d().rbac.Can(u.Role, auth.PermUsersManage) {
		return perms
	}
	if units, err := s.store.AdminUnitsOf(ctx, u.ID); err == nil && len(units) > 0 {
		perms = append(perms, auth.PermUsersManageUnit)
	}
	return perms
}

// userTarget describes u for the account decisions.
func (s *Server) userTarget(ctx context.Context, t *unitTree, u *store.User) (auth.UserTarget, error) {
	tg := auth.UserTarget{ID: u.ID, Role: u.Role}
	unit, err := s.store.UserUnit(ctx, u.ID)
	if err != nil {
		return tg, err
	}
	tg.UnitPath = t.path(unit)
	admins, err := s.store.AdminUnitsOf(ctx, u.ID)
	if err != nil {
		return tg, err
	}
	for _, a := range admins {
		tg.AdminPaths = append(tg.AdminPaths, t.path(a))
	}
	return tg, nil
}

// scopedUser loads the account in the {id} path value and checks that the
// caller may perform act on it: out of scope answers 404 (as if it did not
// exist), in scope but not permitted answers 403.
func (s *Server) scopedUser(w http.ResponseWriter, r *http.Request, act auth.UserAction) (*store.User, bool) {
	id := r.PathValue("id")
	if !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, false
	}
	u, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	a := actorFrom(r.Context())
	if a.Global() {
		return u, true
	}
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	tg, err := s.userTarget(r.Context(), t, u)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if !auth.CanAdminUser(a, tg) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, false
	}
	if !auth.AllowedUserAction(a, tg, act) {
		s.audit(r.Context(), r, "", "access.denied", "user", u.ID, "denied", map[string]any{"action": act.String()})
		writeErr(w, http.StatusForbidden, "forbidden", "you do not have permission to do this")
		return nil, false
	}
	return u, true
}

// adminUser is a user as the administration API lists it.
type adminUser struct {
	*store.User
	UnitID     string   `json:"unit_id"`
	AdminUnits []string `json:"admin_units"`
}

// scopedUsers lists the accounts the caller may manage, with their units.
func (s *Server) scopedUsers(ctx context.Context, a auth.Actor) ([]adminUser, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	homes, err := s.store.UserUnits(ctx)
	if err != nil {
		return nil, err
	}
	assigns, err := s.store.ListUnitAdmins(ctx)
	if err != nil {
		return nil, err
	}
	t, err := s.loadUnits(ctx)
	if err != nil {
		return nil, err
	}
	admins := map[string][]string{}
	for _, as := range assigns {
		admins[as.UserID] = append(admins[as.UserID], as.UnitID)
	}
	out := []adminUser{}
	for _, u := range users {
		tg := auth.UserTarget{ID: u.ID, Role: u.Role, UnitPath: t.path(homes[u.ID])}
		for _, au := range admins[u.ID] {
			tg.AdminPaths = append(tg.AdminPaths, t.path(au))
		}
		if !auth.CanAdminUser(a, tg) {
			continue
		}
		au := admins[u.ID]
		if au == nil {
			au = []string{}
		}
		out = append(out, adminUser{User: u, UnitID: homes[u.ID], AdminUnits: au})
	}
	return out, nil
}

// checkUnitForUser validates a home unit an actor wants to give an account
// ("" = none, global admins only).
func (s *Server) checkUnitForUser(ctx context.Context, a auth.Actor, unitID string) error {
	if unitID == "" {
		if a.Global() {
			return nil
		}
		return &model.ValidationError{Field: "unit_id", Message: "choose one of your units"}
	}
	t, err := s.loadUnits(ctx)
	if err != nil {
		return err
	}
	p := t.path(unitID)
	if len(p) == 0 || !a.InScope(p) {
		return &model.ValidationError{Field: "unit_id", Message: "unknown unit"}
	}
	return nil
}

// ---- scope ----

type unitView struct {
	store.Unit
	Depth int  `json:"depth"`
	Users int  `json:"users"`
	Admin bool `json:"admin"` // the caller administers this unit (or an ancestor)
}

// handleListUnits returns the units the caller can see: all for global
// admins, the subtrees they administer for unit admins.
func (s *Server) handleListUnits(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r.Context())
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	homes, err := s.store.UserUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	counts := map[string]int{}
	for _, u := range homes {
		counts[u]++
	}
	out := []unitView{}
	for _, u := range t.list {
		p := t.path(u.ID)
		if !a.InScope(p) {
			continue
		}
		v := unitView{Unit: u, Depth: len(p), Users: counts[u.ID], Admin: true}
		if !a.Global() && !a.InScope(t.path(u.ParentID)) {
			v.ParentID = "" // the top of the caller's scope is their root
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"units": out, "global": a.Global(), "admin_units": nonNil(a.AdminUnits),
		"roles": auth.AssignableRoles(a), "max_depth": auth.MaxUnitDepth})
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

type unitInput struct {
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
}

func (s *Server) validUnitInput(ctx context.Context, t *unitTree, id string, in *unitInput) error {
	in.Name = textutil.Line(in.Name, MaxOrgName)
	if in.Name == "" {
		return &model.ValidationError{Field: "name", Message: "is required"}
	}
	if in.ParentID == "" {
		return nil
	}
	pp := t.path(in.ParentID)
	if len(pp) == 0 {
		return &model.ValidationError{Field: "parent_id", Message: "unknown unit"}
	}
	for _, x := range pp {
		if x == id {
			return &model.ValidationError{Field: "parent_id", Message: "a unit cannot be moved below itself"}
		}
	}
	h := 1
	if id != "" {
		h = t.height(id)
	}
	if len(pp)+h > auth.MaxUnitDepth {
		return &model.ValidationError{Field: "parent_id", Message: "units can be nested at most 5 levels deep"}
	}
	return nil
}

func (s *Server) handleCreateUnit(w http.ResponseWriter, r *http.Request) {
	if !auth.CanManageUnits(actorFrom(r.Context())) {
		writeErr(w, http.StatusForbidden, "forbidden", "only administrators can change units")
		return
	}
	var in unitInput
	if err := decode(w, r, 2048, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(t.list) >= store.MaxUnits {
		writeErr(w, http.StatusConflict, "limit", "too many units")
		return
	}
	if err := s.validUnitInput(r.Context(), t, "", &in); err != nil {
		s.fail(w, r, err)
		return
	}
	u := &store.Unit{ID: model.NewID(), ParentID: in.ParentID, Name: in.Name}
	if err := s.store.CreateUnit(r.Context(), u); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "unit.create", "unit", u.ID, "success", map[string]any{"name": u.Name, "parent_id": u.ParentID})
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleUpdateUnit(w http.ResponseWriter, r *http.Request) {
	if !auth.CanManageUnits(actorFrom(r.Context())) {
		writeErr(w, http.StatusForbidden, "forbidden", "only administrators can change units")
		return
	}
	var in unitInput
	if err := decode(w, r, 2048, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, ok := t.byID[r.PathValue("uid")]
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.validUnitInput(r.Context(), t, u.ID, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	before := map[string]any{"name": u.Name, "parent_id": u.ParentID}
	u.Name, u.ParentID = in.Name, in.ParentID
	if err := s.store.UpdateUnit(r.Context(), &u); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "unit.update", "unit", u.ID, "success", map[string]any{"before": before, "name": u.Name, "parent_id": u.ParentID})
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleDeleteUnit(w http.ResponseWriter, r *http.Request) {
	if !auth.CanManageUnits(actorFrom(r.Context())) {
		writeErr(w, http.StatusForbidden, "forbidden", "only administrators can change units")
		return
	}
	id := r.PathValue("uid")
	if !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	err := s.store.DeleteUnit(r.Context(), id)
	if errors.Is(err, store.ErrNotEmpty) {
		writeErr(w, http.StatusConflict, "not_empty", "move or remove its sub-units, members, groups and unit admins first")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "unit.delete", "unit", id, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// handleSetUserUnit moves an account to a home unit. Unit admins can only
// move accounts within their scope.
func (s *Server) handleSetUserUnit(w http.ResponseWriter, r *http.Request) {
	u, ok := s.scopedUser(w, r, auth.UserSetUnit)
	if !ok {
		return
	}
	var in struct {
		UnitID string `json:"unit_id"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.checkUnitForUser(r.Context(), actorFrom(r.Context()), in.UnitID); err != nil {
		s.fail(w, r, err)
		return
	}
	before, err := s.store.UserUnit(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.SetUserUnit(r.Context(), u.ID, in.UnitID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "user.unit", "user", u.ID, "success", map[string]any{"before": before, "unit_id": in.UnitID})
	writeJSON(w, http.StatusOK, adminUser{User: u, UnitID: in.UnitID, AdminUnits: []string{}})
}

// ---- unit admins ----

func (s *Server) handleListUnitAdmins(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r.Context())
	list, err := s.store.ListUnitAdmins(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []store.UnitAdmin{}
	for _, ua := range list {
		if a.InScope(t.path(ua.UnitID)) {
			out = append(out, ua)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAddUnitAdmin(w http.ResponseWriter, r *http.Request) {
	if !auth.CanManageUnits(actorFrom(r.Context())) {
		writeErr(w, http.StatusForbidden, "forbidden", "only administrators can assign unit admins")
		return
	}
	var in struct {
		UnitID string `json:"unit_id"`
		Email  string `json:"email"`
	}
	if err := decode(w, r, 2048, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if _, ok := t.byID[in.UnitID]; !ok {
		s.fail(w, r, &model.ValidationError{Field: "unit_id", Message: "unknown unit"})
		return
	}
	target, err := s.store.GetUserByEmail(r.Context(), store.NormalizeEmail(textutil.Line(in.Email, 320)))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "no_user", "nobody with that e-mail address can sign in here")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if target.Role == auth.RoleAdmin {
		writeErr(w, http.StatusConflict, "already_admin", "administrators already manage every unit")
		return
	}
	if n, err := s.store.CountUnitAdmins(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	} else if n >= store.MaxUnitAdmins {
		writeErr(w, http.StatusConflict, "limit", "too many unit admins")
		return
	}
	ua := &store.UnitAdmin{UserID: target.ID, UnitID: in.UnitID, GrantedBy: principalFrom(r.Context()).user.ID, Email: target.Email, Name: target.Name}
	if err := s.store.AddUnitAdmin(r.Context(), ua); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "unit.admin_grant", "unit", in.UnitID, "success", map[string]any{"user_id": target.ID, "email": target.Email})
	writeJSON(w, http.StatusCreated, ua)
}

func (s *Server) handleRemoveUnitAdmin(w http.ResponseWriter, r *http.Request) {
	if !auth.CanManageUnits(actorFrom(r.Context())) {
		writeErr(w, http.StatusForbidden, "forbidden", "only administrators can assign unit admins")
		return
	}
	unit, user := r.PathValue("uid"), r.PathValue("user")
	if !model.ValidID(unit) || !model.ValidID(user) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.store.RemoveUnitAdmin(r.Context(), user, unit); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "unit.admin_revoke", "unit", unit, "success", map[string]any{"user_id": user})
	w.WriteHeader(http.StatusNoContent)
}

// ---- groups ----

// scopedGroup loads the group in {gid} and checks the caller may manage it
// (404 otherwise).
func (s *Server) scopedGroup(w http.ResponseWriter, r *http.Request) (*store.Group, *unitTree, bool) {
	id := r.PathValue("gid")
	if !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, nil, false
	}
	g, err := s.groups.GetGroup(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	if !auth.CanManageGroupsIn(actorFrom(r.Context()), t.path(g.UnitID)) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, nil, false
	}
	return g, t, true
}

func (s *Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r.Context())
	list, err := s.groups.ListGroups(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []store.Group{}
	for _, g := range list {
		if auth.CanManageGroupsIn(a, t.path(g.UnitID)) {
			out = append(out, g)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type groupInput struct {
	Name   string `json:"name"`
	UnitID string `json:"unit_id"`
}

func (s *Server) groupInput(w http.ResponseWriter, r *http.Request) (*groupInput, bool) {
	var in groupInput
	if err := decode(w, r, 2048, &in); err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	in.Name = textutil.Line(in.Name, MaxOrgName)
	if in.Name == "" {
		s.fail(w, r, &model.ValidationError{Field: "name", Message: "is required"})
		return nil, false
	}
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	p := t.path(in.UnitID)
	if in.UnitID != "" && len(p) == 0 || !auth.CanManageGroupsIn(actorFrom(r.Context()), p) {
		s.fail(w, r, &model.ValidationError{Field: "unit_id", Message: "choose one of your units"})
		return nil, false
	}
	return &in, true
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	in, ok := s.groupInput(w, r)
	if !ok {
		return
	}
	if n, err := s.store.CountGroups(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	} else if n >= store.MaxGroups {
		writeErr(w, http.StatusConflict, "limit", "too many groups")
		return
	}
	g := &store.Group{ID: model.NewID(), UnitID: in.UnitID, Name: in.Name}
	if err := s.store.CreateGroup(r.Context(), g); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "group.create", "group", g.ID, "success", map[string]any{"name": g.Name, "unit_id": g.UnitID})
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) handleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	g, _, ok := s.scopedGroup(w, r)
	if !ok {
		return
	}
	in, ok := s.groupInput(w, r)
	if !ok {
		return
	}
	before := map[string]any{"name": g.Name, "unit_id": g.UnitID}
	g.Name, g.UnitID = in.Name, in.UnitID
	if err := s.store.UpdateGroup(r.Context(), g); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "group.update", "group", g.ID, "success", map[string]any{"before": before, "name": g.Name, "unit_id": g.UnitID})
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	g, _, ok := s.scopedGroup(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteGroup(r.Context(), g.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "group.delete", "group", g.ID, "success", map[string]any{"name": g.Name})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListGroupMembers(w http.ResponseWriter, r *http.Request) {
	g, _, ok := s.scopedGroup(w, r)
	if !ok {
		return
	}
	list, err := s.groups.ListGroupMembers(r.Context(), g.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// memberInScope checks a would-be member: unit admins can only add
// accounts whose home unit is in their scope.
func (s *Server) memberInScope(ctx context.Context, t *unitTree, a auth.Actor, u *store.User) (bool, error) {
	if a.Global() {
		return true, nil
	}
	unit, err := s.store.UserUnit(ctx, u.ID)
	if err != nil {
		return false, err
	}
	p := t.path(unit)
	return len(p) > 0 && a.InScope(p), nil
}

func (s *Server) handleAddGroupMember(w http.ResponseWriter, r *http.Request) {
	g, t, ok := s.scopedGroup(w, r)
	if !ok {
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	u, err := s.store.GetUserByEmail(r.Context(), store.NormalizeEmail(textutil.Line(in.Email, 320)))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	if u != nil {
		if ok, err := s.memberInScope(r.Context(), t, actorFrom(r.Context()), u); err != nil {
			s.fail(w, r, err)
			return
		} else if !ok {
			u = nil
		}
	}
	if u == nil {
		writeErr(w, http.StatusNotFound, "no_user", "nobody with that e-mail address can sign in here")
		return
	}
	if g.Members >= store.MaxGroupMembers {
		writeErr(w, http.StatusConflict, "limit", "this group is full")
		return
	}
	if err := s.store.AddGroupMember(r.Context(), g.ID, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "group.member_add", "group", g.ID, "success", map[string]any{"user_id": u.ID, "email": u.Email})
	writeJSON(w, http.StatusCreated, store.GroupMember{UserID: u.ID, Email: u.Email, Name: u.Name, Disabled: u.Disabled})
}

func (s *Server) handleRemoveGroupMember(w http.ResponseWriter, r *http.Request) {
	g, _, ok := s.scopedGroup(w, r)
	if !ok {
		return
	}
	uid := r.PathValue("user")
	if !model.ValidID(uid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.store.RemoveGroupMember(r.Context(), g.ID, uid); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "group.member_remove", "group", g.ID, "success", map[string]any{"user_id": uid})
	w.WriteHeader(http.StatusNoContent)
}

// ---- presentations in scope ----

// MaxScopedPresentations bounds the unit presentation list.
const MaxScopedPresentations = 500

// handleUnitPresentations lists presentations owned in the caller's scope
// (optionally one unit and its sub-units): read-only access for unit
// admins.
func (s *Server) handleUnitPresentations(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r.Context())
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	filter := r.URL.Query().Get("unit")
	if filter != "" && (!model.ValidID(filter) || !a.InScope(t.path(filter))) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	homes, err := s.store.UserUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var owners []string
	for uid, unit := range homes {
		p := t.path(unit)
		if len(p) == 0 || !a.InScope(p) {
			continue
		}
		if filter != "" && !contains(p, filter) {
			continue
		}
		owners = append(owners, uid)
	}
	list, err := s.store.ListPresentationsByOwners(r.Context(), owners)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]presSummary, 0, len(list))
	for _, sp := range list {
		if len(out) >= MaxScopedPresentations {
			break
		}
		p := sp.Presentation
		out = append(out, presSummary{ID: p.ID, Title: p.Title, Code: p.Code, OwnerID: p.OwnerID, Slides: len(p.Slides),
			Theme: p.Settings.Theme, UpdatedAt: p.UpdatedAt, CreatedAt: p.CreatedAt, Archived: p.Archived,
			Access: "unit", OwnerEmail: sp.OwnerEmail, OwnerName: sp.OwnerName, Tags: []string{}})
	}
	writeJSON(w, http.StatusOK, out)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// unitScopeFor reports whether user u administers the home unit of
// ownerID (directly or through an ancestor).
func (s *Server) unitScopeFor(ctx context.Context, u *store.User, ownerID string) (bool, error) {
	units, err := s.store.AdminUnitsOf(ctx, u.ID)
	if err != nil || len(units) == 0 {
		return false, err
	}
	home, err := s.store.UserUnit(ctx, ownerID)
	if err != nil || home == "" {
		return false, err
	}
	t, err := s.loadUnits(ctx)
	if err != nil {
		return false, err
	}
	a := auth.Actor{UserID: u.ID, Role: u.Role, AdminUnits: units}
	if a.Global() {
		return false, nil // global roles are decided by their permissions
	}
	return a.InScope(t.path(home)), nil
}

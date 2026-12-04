package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/scim"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

type scimName struct {
	Formatted  string `json:"formatted,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
}

type scimUserOut struct {
	Schemas     []string  `json:"schemas"`
	ID          string    `json:"id"`
	ExternalID  string    `json:"externalId,omitempty"`
	UserName    string    `json:"userName"`
	Name        scimName  `json:"name"`
	DisplayName string    `json:"displayName,omitempty"`
	Active      bool      `json:"active"`
	Emails      []scimRef `json:"emails"`
	Groups      []scimRef `json:"groups"`
	Roles       []scimRef `json:"roles"`
	Meta        scimMeta  `json:"meta"`
}

type scimEmailIn struct {
	Value   string   `json:"value"`
	Type    string   `json:"type"`
	Primary flexBool `json:"primary"`
}

type scimUserIn struct {
	ExternalID  *string         `json:"externalId"`
	UserName    *string         `json:"userName"`
	Name        *scimName       `json:"name"`
	DisplayName *string         `json:"displayName"`
	Active      json.RawMessage `json:"active"`
	Emails      []scimEmailIn   `json:"emails"`
}

// userModel is the editable SCIM view of a user.
type userModel struct {
	userName, externalID, given, family, display, email string
	active                                              bool
}

// Attributes of the core User schema Plenum accepts but does not store.
var scimIgnoredUserAttrs = map[string]bool{
	"nickname": true, "profileurl": true, "title": true, "usertype": true, "preferredlanguage": true,
	"locale": true, "timezone": true, "phonenumbers": true, "ims": true, "photos": true, "addresses": true,
	"entitlements": true, "x509certificates": true, "password": true,
}

func (s *Server) scimUserResource(u *store.User, su *store.SCIMUser, groups []*store.SCIMGroup) map[string]any {
	out := scimUserOut{Schemas: []string{scim.SchemaUser}, ID: u.ID, UserName: u.Email, DisplayName: u.Name,
		Name: scimName{Formatted: u.Name}, Active: !u.Disabled,
		Emails: []scimRef{{Value: u.Email, Type: "work", Primary: true}}, Groups: []scimRef{},
		Roles: []scimRef{{Value: u.Role, Primary: true}}}
	updated := u.CreatedAt
	if su != nil {
		out.UserName, out.ExternalID = su.UserName, su.ExternalID
		out.Name.GivenName, out.Name.FamilyName = su.GivenName, su.FamilyName
		updated = su.UpdatedAt
	}
	for _, g := range groups {
		out.Groups = append(out.Groups, scimRef{Value: g.ID, Display: g.DisplayName, Ref: s.scimBase() + "/Groups/" + g.ID, Type: "direct"})
	}
	out.Meta = newMeta("User", s.scimBase()+"/Users/"+u.ID, u.CreatedAt, updated)
	return toMap(out)
}

// scimSnapshot loads everything needed to render users and groups.
type scimSnapshot struct {
	users      []*store.User
	byID       map[string]*store.User
	scimUsers  map[string]*store.SCIMUser
	groups     []*store.SCIMGroup
	userGroups map[string][]*store.SCIMGroup
}

func (s *Server) scimLoad(ctx context.Context) (*scimSnapshot, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	su, err := s.store.ListSCIMUsers(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := s.d().scim.groups.ListSCIMGroups(ctx)
	if err != nil {
		return nil, err
	}
	snap := &scimSnapshot{users: users, byID: map[string]*store.User{}, scimUsers: su, groups: groups, userGroups: map[string][]*store.SCIMGroup{}}
	for _, u := range users {
		snap.byID[u.ID] = u
	}
	for _, g := range groups {
		for _, m := range g.Members {
			snap.userGroups[m] = append(snap.userGroups[m], g)
		}
	}
	return snap, nil
}

func (s *Server) scimUsers(w http.ResponseWriter, r *http.Request, segs []string, actor string) {
	ctx := r.Context()
	if len(segs) == 1 {
		switch r.Method {
		case http.MethodGet:
			snap, err := s.scimLoad(ctx)
			if err != nil {
				s.scimFail(w, r, err)
				return
			}
			res := make([]map[string]any, 0, len(snap.users))
			for _, u := range snap.users {
				res = append(res, s.scimUserResource(u, snap.scimUsers[u.ID], snap.userGroups[u.ID]))
			}
			s.scimList(w, r, res)
		case http.MethodPost:
			s.scimCreateUser(w, r, actor)
		default:
			scimErr(w, http.StatusMethodNotAllowed, "", "method not allowed")
		}
		return
	}
	u, err := s.store.GetUser(ctx, segs[1])
	if err != nil {
		s.scimFail(w, r, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.scimWriteUser(w, r, http.StatusOK, u)
	case http.MethodPut:
		var in scimUserIn
		if err := decodeSCIM(w, r, &in); err != nil {
			s.scimFail(w, r, err)
			return
		}
		m, su := s.userModelOf(ctx, u)
		if err := m.applyFull(&in, false); err != nil {
			s.scimFail(w, r, err)
			return
		}
		s.scimSaveUser(w, r, u, su, m, actor)
	case http.MethodPatch:
		ops, err := readPatch(w, r)
		if err == nil {
			ops, err = expandOps(ops)
		}
		if err != nil {
			s.scimFail(w, r, err)
			return
		}
		m, su := s.userModelOf(ctx, u)
		for _, op := range ops {
			if err := m.patch(op); err != nil {
				s.scimFail(w, r, err)
				return
			}
		}
		s.scimSaveUser(w, r, u, su, m, actor)
	case http.MethodDelete:
		s.scimDeleteUser(w, r, u, actor)
	default:
		scimErr(w, http.StatusMethodNotAllowed, "", "method not allowed")
	}
}

func (s *Server) scimWriteUser(w http.ResponseWriter, r *http.Request, status int, u *store.User) {
	su, err := s.store.GetSCIMUser(r.Context(), u.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.scimFail(w, r, err)
		return
	}
	groups, err := s.d().scim.groups.UserSCIMGroups(r.Context(), u.ID)
	if err != nil {
		s.scimFail(w, r, err)
		return
	}
	if status == http.StatusCreated {
		w.Header().Set("Location", s.scimBase()+"/Users/"+u.ID)
	}
	writeSCIM(w, status, project(r, s.scimUserResource(u, su, groups)))
}

func (s *Server) userModelOf(ctx context.Context, u *store.User) (*userModel, *store.SCIMUser) {
	m := &userModel{userName: u.Email, display: u.Name, email: u.Email, active: !u.Disabled}
	su, err := s.store.GetSCIMUser(ctx, u.ID)
	if err != nil {
		return m, nil
	}
	m.userName, m.externalID, m.given, m.family = su.UserName, su.ExternalID, su.GivenName, su.FamilyName
	return m, su
}

func pickEmail(emails []scimEmailIn) string {
	for _, e := range emails {
		if e.Primary {
			return e.Value
		}
	}
	for _, e := range emails {
		if strings.EqualFold(e.Type, "work") {
			return e.Value
		}
	}
	if len(emails) > 0 {
		return emails[0].Value
	}
	return ""
}

// applyFull applies a POST/PUT body. userName is required; omitted
// optional attributes are cleared (externalId, name parts) or kept (e-mail,
// active).
func (m *userModel) applyFull(in *scimUserIn, create bool) error {
	if in.UserName == nil || strings.TrimSpace(*in.UserName) == "" {
		return badValue("userName is required")
	}
	m.userName = strings.TrimSpace(*in.UserName)
	m.externalID = ""
	if in.ExternalID != nil {
		m.externalID = strings.TrimSpace(*in.ExternalID)
	}
	m.given, m.family = "", ""
	if in.Name != nil {
		m.given, m.family = in.Name.GivenName, in.Name.FamilyName
		if in.Name.Formatted != "" {
			m.display = in.Name.Formatted
		}
	}
	if in.DisplayName != nil && *in.DisplayName != "" {
		m.display = *in.DisplayName
	}
	if e := pickEmail(in.Emails); e != "" {
		m.email = e
	} else if create {
		m.email = m.userName
	}
	if len(in.Active) > 0 {
		b, err := boolValue(in.Active)
		if err != nil {
			return err
		}
		m.active = b
	} else if create {
		m.active = true
	}
	return nil
}

// patch applies one PATCH operation (path already set).
func (m *userModel) patch(op scimOp) error {
	p, err := parsePatchPath(op.Path)
	if err != nil {
		return err
	}
	if p.URN != "" {
		return nil // extension attributes (enterprise user etc.) are not stored
	}
	remove := op.Op == "remove"
	str := func() (string, error) { return stringValue(op.Value, 1024) }
	switch p.Attr {
	case "username":
		if remove {
			return scim.NewError(http.StatusBadRequest, "mutability", "userName is required")
		}
		v, err := str()
		if err != nil || v == "" {
			return badValue("userName must be a non-empty string")
		}
		m.userName = v
	case "externalid":
		if remove {
			m.externalID = ""
			return nil
		}
		v, err := str()
		if err != nil {
			return err
		}
		m.externalID = v
	case "displayname":
		if remove {
			m.display = ""
			return nil
		}
		v, err := str()
		if err != nil {
			return err
		}
		m.display = v
	case "active":
		if remove {
			return nil
		}
		b, err := boolValue(op.Value)
		if err != nil {
			return err
		}
		m.active = b
	case "name":
		return m.patchName(p, op, remove)
	case "emails":
		if remove {
			return nil // an account always keeps one e-mail address
		}
		if p.Filter != nil || p.Sub != "" {
			v, err := str()
			if err != nil {
				var e scimEmailIn
				if json.Unmarshal(op.Value, &e) != nil {
					return badValue("expected an e-mail address")
				}
				v = e.Value
			}
			m.email = v
			return nil
		}
		var list []scimEmailIn
		if err := json.Unmarshal(op.Value, &list); err != nil {
			return badValue("emails must be an array")
		}
		if e := pickEmail(list); e != "" {
			m.email = e
		}
	case "id", "meta", "groups", "roles", "schemas":
		return scim.NewError(http.StatusBadRequest, "mutability", p.Attr+" is read-only")
	default:
		if !scimIgnoredUserAttrs[p.Attr] {
			return scim.NewError(http.StatusBadRequest, "invalidPath", "unknown attribute "+p.Attr)
		}
	}
	return nil
}

func (m *userModel) patchName(p *scim.Path, op scimOp, remove bool) error {
	if p.Sub == "" {
		if remove {
			m.given, m.family = "", ""
			return nil
		}
		var n scimName
		if err := json.Unmarshal(op.Value, &n); err != nil {
			return badValue("name must be an object")
		}
		if op.Op == "replace" {
			m.given, m.family = n.GivenName, n.FamilyName
		} else {
			m.given, m.family = firstNonEmpty(n.GivenName, m.given), firstNonEmpty(n.FamilyName, m.family)
		}
		if n.Formatted != "" {
			m.display = n.Formatted
		}
		return nil
	}
	v := ""
	if !remove {
		var err error
		if v, err = stringValue(op.Value, 1024); err != nil {
			return err
		}
	}
	switch p.Sub {
	case "givenname":
		m.given = v
	case "familyname":
		m.family = v
	case "formatted":
		m.display = v
	case "middlename", "honorificprefix", "honorificsuffix":
	default:
		return scim.NewError(http.StatusBadRequest, "invalidPath", "unknown attribute name."+p.Sub)
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// displayName derives Plenum's single name field.
func (m *userModel) displayName() string {
	if m.display != "" {
		return m.display
	}
	if n := strings.TrimSpace(m.given + " " + m.family); n != "" {
		return n
	}
	return m.userName
}

// validate checks the model and the uniqueness of userName for u (nil on
// create).
func (s *Server) validateUserModel(ctx context.Context, m *userModel, userID string) error {
	m.email = store.NormalizeEmail(m.email)
	if !validEmail(m.email) {
		return badValue("a valid work e-mail address (or an e-mail userName) is required")
	}
	if len(m.userName) > 320 || len(m.externalID) > 320 {
		return badValue("userName and externalId are limited to 320 characters")
	}
	if other, err := s.store.GetSCIMUserByUserName(ctx, m.userName); err == nil && other.UserID != userID {
		return scim.NewError(http.StatusConflict, "uniqueness", "userName is already taken")
	}
	if other, err := s.store.GetUserByEmail(ctx, m.userName); err == nil && other.ID != userID {
		if _, err := s.store.GetSCIMUser(ctx, other.ID); errors.Is(err, store.ErrNotFound) {
			return scim.NewError(http.StatusConflict, "uniqueness", "userName is the e-mail address of another account")
		}
	}
	return nil
}

func (s *Server) scimCreateUser(w http.ResponseWriter, r *http.Request, actor string) {
	ctx := r.Context()
	var in scimUserIn
	if err := decodeSCIM(w, r, &in); err != nil {
		s.scimFail(w, r, err)
		return
	}
	m := &userModel{}
	if err := m.applyFull(&in, true); err != nil {
		s.scimFail(w, r, err)
		return
	}
	if err := s.validateUserModel(ctx, m, ""); err != nil {
		s.scimFail(w, r, err)
		return
	}
	u := &store.User{ID: model.NewID(), Email: m.email, Name: textutil.Line(m.displayName(), 120), Role: s.cfg().SCIM.DefaultRole, Disabled: !m.active}
	if err := s.store.CreateUser(ctx, u); err != nil {
		s.scimFail(w, r, err)
		return
	}
	su := &store.SCIMUser{UserID: u.ID, ExternalID: m.externalID, UserName: m.userName,
		GivenName: textutil.Line(m.given, 120), FamilyName: textutil.Line(m.family, 120)}
	if err := s.store.PutSCIMUser(ctx, su); err != nil {
		_ = s.store.DeleteUser(ctx, u.ID)
		s.scimFail(w, r, err)
		return
	}
	s.audit(ctx, r, actor, "scim.user.create", "user", u.ID, "success",
		map[string]any{"email": u.Email, "user_name": su.UserName, "role": u.Role, "active": m.active})
	s.scimWriteUser(w, r, http.StatusCreated, u)
}

// lastAdminGuard refuses to disable or delete the last enabled admin.
func (s *Server) lastAdminGuard(ctx context.Context, u *store.User) error {
	if u.Role != auth.RoleAdmin || u.Disabled {
		return nil
	}
	if n, err := s.store.CountAdmins(ctx); err != nil || n <= 1 {
		return scim.NewError(http.StatusBadRequest, "mutability", "at least one administrator must remain")
	}
	return nil
}

func (s *Server) scimSaveUser(w http.ResponseWriter, r *http.Request, u *store.User, su *store.SCIMUser, m *userModel, actor string) {
	ctx := r.Context()
	if err := s.validateUserModel(ctx, m, u.ID); err != nil {
		s.scimFail(w, r, err)
		return
	}
	deactivating := !m.active && !u.Disabled
	if deactivating {
		if err := s.lastAdminGuard(ctx, u); err != nil {
			s.scimFail(w, r, err)
			return
		}
	}
	before := map[string]any{"email": u.Email, "active": !u.Disabled}
	u.Email, u.Name, u.Disabled = m.email, textutil.Line(m.displayName(), 120), !m.active
	if err := s.store.UpdateUser(ctx, u); err != nil {
		s.scimFail(w, r, err)
		return
	}
	if su == nil {
		su = &store.SCIMUser{UserID: u.ID}
	}
	su.ExternalID, su.UserName = m.externalID, m.userName
	su.GivenName, su.FamilyName = textutil.Line(m.given, 120), textutil.Line(m.family, 120)
	if err := s.store.PutSCIMUser(ctx, su); err != nil {
		s.scimFail(w, r, err)
		return
	}
	if u.Disabled {
		// Deactivated accounts lose every session at once.
		_ = s.store.DeleteUserSessions(ctx, u.ID)
		_ = s.store.DeleteUserTokens(ctx, u.ID, "")
	}
	action := "scim.user.update"
	if deactivating {
		action = "scim.user.deactivate"
	}
	s.audit(ctx, r, actor, action, "user", u.ID, "success",
		map[string]any{"before": before, "email": u.Email, "user_name": su.UserName, "active": m.active})
	s.scimWriteUser(w, r, http.StatusOK, u)
}

func (s *Server) scimDeleteUser(w http.ResponseWriter, r *http.Request, u *store.User, actor string) {
	ctx := r.Context()
	if err := s.lastAdminGuard(ctx, u); err != nil {
		s.scimFail(w, r, err)
		return
	}
	if s.cfg().SCIM.DeleteMode == "delete" {
		if err := s.store.DeleteUser(ctx, u.ID); err != nil {
			s.scimFail(w, r, err)
			return
		}
		s.audit(ctx, r, actor, "scim.user.delete", "user", u.ID, "success", map[string]any{"email": u.Email})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !u.Disabled {
		u.Disabled = true
		if err := s.store.UpdateUser(ctx, u); err != nil {
			s.scimFail(w, r, err)
			return
		}
	}
	_ = s.store.DeleteUserSessions(ctx, u.ID)
	_ = s.store.DeleteUserTokens(ctx, u.ID, "")
	s.audit(ctx, r, actor, "scim.user.deactivate", "user", u.ID, "success", map[string]any{"email": u.Email, "via": "delete"})
	w.WriteHeader(http.StatusNoContent)
}

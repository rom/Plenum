package server

// SCIM 2.0 provisioning endpoint (/scim/v2/). Authentication is a static
// bearer token from the configuration; no cookies, no CSRF token. Every
// change is audited with the actor "scim:<token name>".

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/scim"
	"github.com/rom/plenum/internal/store"
)

const scimMaxBody = 1 << 20

type scimToken struct {
	name string
	hash [32]byte
}

type scimState struct {
	tokens []scimToken
	lim    *ratelimit.Limiter // per token
	fails  *ratelimit.Limiter // failed authentications per client address
	groups store.SCIMGroupDirectory
}

func (s *Server) initSCIM(d *dynamic) {
	c := d.cfg.SCIM
	if !c.Enabled {
		return
	}
	st := &scimState{groups: s.scimGroupDir(),
		lim:   s.rl.New("scim", c.RequestsPerMinute, int(c.RequestsPerMinute/4)+10, 1024),
		fails: s.rl.New("scim_auth_fail", 10, 10, 100000)}
	for _, t := range c.Tokens {
		st.tokens = append(st.tokens, scimToken{name: t.Name, hash: sha256.Sum256([]byte(t.Token))})
	}
	d.scim = st
}

// SetSCIMGroupDirectory points SCIM group storage elsewhere (for example a
// richer group model); nil keeps the built-in tables.
func (s *Server) SetSCIMGroupDirectory(g store.SCIMGroupDirectory) {
	if g == nil {
		return
	}
	s.scimDir.Store(&g)
	if sc := s.d().scim; sc != nil {
		sc.groups = g
	}
}

func (s *Server) scimGroupDir() store.SCIMGroupDirectory {
	if g := s.scimDir.Load(); g != nil {
		return *g
	}
	return s.store
}

func (s *Server) scimBase() string { return s.publicPath("/scim/v2") }

// authenticate compares the bearer token with every configured token in
// constant time (hashes are compared so lengths do not leak).
func (st *scimState) authenticate(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	const p = "bearer "
	if len(h) <= len(p) || !strings.EqualFold(h[:len(p)], p) {
		return "", false
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(h[len(p):])))
	name := ""
	for _, t := range st.tokens {
		if subtle.ConstantTimeCompare(sum[:], t.hash[:]) == 1 {
			name = t.name
		}
	}
	return name, name != ""
}

func writeSCIM(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", scim.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func scimErr(w http.ResponseWriter, status int, typ, detail string) {
	writeSCIM(w, status, scim.NewError(status, typ, detail).Document())
}

func (s *Server) scimFail(w http.ResponseWriter, r *http.Request, err error) {
	var se *scim.Error
	var ve *model.ValidationError
	switch {
	case errors.As(err, &se):
		scimErr(w, se.Status, se.Type, se.Detail)
	case errors.As(err, &ve):
		scimErr(w, http.StatusBadRequest, "invalidValue", ve.Message)
	case errors.Is(err, store.ErrNotFound):
		scimErr(w, http.StatusNotFound, "", "resource not found")
	case errors.Is(err, store.ErrConflict):
		scimErr(w, http.StatusConflict, "uniqueness", "a resource with this userName, e-mail or displayName already exists")
	default:
		s.log.Error("scim request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		scimErr(w, http.StatusInternalServerError, "", "internal error")
	}
}

func badValue(detail string) error {
	return scim.NewError(http.StatusBadRequest, "invalidValue", detail)
}

// decodeSCIM reads one JSON object (unknown attributes are allowed, as
// SCIM clients send attributes Plenum does not store).
func decodeSCIM(w http.ResponseWriter, r *http.Request, v any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || (mt != scim.ContentType && mt != "application/json") {
			return scim.NewError(http.StatusUnsupportedMediaType, "invalidSyntax", "content type must be application/scim+json")
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, scimMaxBody))
	if err != nil {
		return scim.NewError(http.StatusRequestEntityTooLarge, "tooLarge", "request body too large")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(v); err != nil {
		return scim.NewError(http.StatusBadRequest, "invalidSyntax", "malformed JSON")
	}
	if dec.More() {
		return scim.NewError(http.StatusBadRequest, "invalidSyntax", "trailing data after JSON")
	}
	return nil
}

// handleSCIM authenticates, rate-limits and routes /scim/v2/ requests.
func (s *Server) handleSCIM(w http.ResponseWriter, r *http.Request) {
	if s.d().scim == nil {
		scimErr(w, http.StatusNotFound, "", "SCIM provisioning is not enabled")
		return
	}
	ip := s.clientIP(r)
	if s.d().scim.fails.Exhausted(ip) {
		w.Header().Set("Retry-After", "60")
		scimErr(w, http.StatusTooManyRequests, "", "too many failed authentications")
		return
	}
	name, ok := s.d().scim.authenticate(r)
	if !ok {
		if s.d().scim.fails.Allow(ip) {
			s.audit(r.Context(), r, "scim", "scim.auth", "scim", "", "failure", nil)
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="scim"`)
		scimErr(w, http.StatusUnauthorized, "", "a valid bearer token is required")
		return
	}
	if !s.d().scim.lim.Allow(name) {
		w.Header().Set("Retry-After", "5")
		scimErr(w, http.StatusTooManyRequests, "", "too many requests")
		return
	}
	actor := "scim:" + name
	segs := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/scim/v2"), "/"), "/")
	m := r.Method
	switch {
	case len(segs) == 1 && segs[0] == "ServiceProviderConfig" && m == http.MethodGet:
		writeSCIM(w, http.StatusOK, scim.ServiceProviderConfig(s.scimBase()))
	case segs[0] == "ResourceTypes" && m == http.MethodGet:
		s.scimDiscovery(w, r, segs, scim.ResourceTypes(s.scimBase()))
	case segs[0] == "Schemas" && m == http.MethodGet:
		s.scimDiscovery(w, r, segs, scim.Schemas(s.scimBase()))
	case segs[0] == "Bulk" || segs[0] == "Me" || segs[len(segs)-1] == ".search":
		scimErr(w, http.StatusNotImplemented, "", "not supported")
	case segs[0] == "Users" && len(segs) <= 2:
		s.scimUsers(w, r, segs, actor)
	case segs[0] == "Groups" && len(segs) <= 2:
		s.scimGroups(w, r, segs, actor)
	case segs[0] == "ServiceProviderConfig" || segs[0] == "ResourceTypes" || segs[0] == "Schemas":
		scimErr(w, http.StatusMethodNotAllowed, "", "method not allowed")
	default:
		scimErr(w, http.StatusNotFound, "", "unknown endpoint")
	}
}

func (s *Server) scimDiscovery(w http.ResponseWriter, r *http.Request, segs []string, items []map[string]any) {
	if len(segs) == 1 {
		anys := make([]any, len(items))
		for i, it := range items {
			anys[i] = it
		}
		writeSCIM(w, http.StatusOK, listResponse(anys, len(anys), 1))
		return
	}
	for _, it := range items {
		if len(segs) == 2 && strings.EqualFold(it["id"].(string), segs[1]) {
			writeSCIM(w, http.StatusOK, it)
			return
		}
	}
	scimErr(w, http.StatusNotFound, "", "unknown resource")
}

func listResponse(page []any, total, start int) map[string]any {
	if page == nil {
		page = []any{}
	}
	return map[string]any{"schemas": []string{scim.SchemaListResponse}, "totalResults": total,
		"startIndex": start, "itemsPerPage": len(page), "Resources": page}
}

// toMap converts a typed resource into the generic JSON form used for
// filtering and attribute projection.
func toMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// project applies ?attributes= / ?excludedAttributes= (top-level names;
// id and schemas are always returned).
func project(r *http.Request, m map[string]any) map[string]any {
	q := r.URL.Query()
	split := func(v string) map[string]bool {
		out := map[string]bool{}
		for _, a := range strings.Split(v, ",") {
			a = strings.ToLower(strings.TrimSpace(a))
			if i := strings.LastIndexByte(a, ':'); i >= 0 && strings.HasPrefix(a, "urn:") {
				a = a[i+1:]
			}
			if i := strings.IndexByte(a, '.'); i >= 0 {
				a = a[:i]
			}
			if a != "" {
				out[a] = true
			}
		}
		return out
	}
	if v := q.Get("attributes"); v != "" {
		keep := split(v)
		for k := range m {
			lk := strings.ToLower(k)
			if !keep[lk] && lk != "id" && lk != "schemas" {
				delete(m, k)
			}
		}
	} else if v := q.Get("excludedAttributes"); v != "" {
		drop := split(v)
		for k := range m {
			lk := strings.ToLower(k)
			if drop[lk] && lk != "id" && lk != "schemas" {
				delete(m, k)
			}
		}
	}
	return m
}

// scimList filters, paginates and projects resources.
func (s *Server) scimList(w http.ResponseWriter, r *http.Request, resources []map[string]any) {
	q := r.URL.Query()
	if f := q.Get("filter"); f != "" {
		e, err := scim.ParseFilter(f)
		if err != nil {
			scimErr(w, http.StatusBadRequest, "invalidFilter", err.Error())
			return
		}
		kept := resources[:0]
		for _, res := range resources {
			if e.Match(res) {
				kept = append(kept, res)
			}
		}
		resources = kept
	}
	start := 1
	if v := q.Get("startIndex"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			scimErr(w, http.StatusBadRequest, "invalidValue", "startIndex must be an integer")
			return
		}
		if n > 1 {
			start = n
		}
	}
	count := scim.MaxResults
	if v := q.Get("count"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			scimErr(w, http.StatusBadRequest, "invalidValue", "count must be an integer")
			return
		}
		count = min(max(n, 0), scim.MaxResults)
	}
	total := len(resources)
	var page []any
	for i := start - 1; i < total && len(page) < count; i++ {
		page = append(page, project(r, resources[i]))
	}
	writeSCIM(w, http.StatusOK, listResponse(page, total, start))
}

// ---- shared types ----

type scimMeta struct {
	ResourceType string `json:"resourceType"`
	Created      string `json:"created"`
	LastModified string `json:"lastModified"`
	Location     string `json:"location"`
	Version      string `json:"version"`
}

func newMeta(typ, loc string, created, updated int64) scimMeta {
	if updated < created {
		updated = created
	}
	f := func(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }
	return scimMeta{ResourceType: typ, Created: f(created), LastModified: f(updated), Location: loc,
		Version: `W/"` + strconv.FormatInt(updated, 10) + `"`}
}

type scimRef struct {
	Value   string `json:"value"`
	Display string `json:"display,omitempty"`
	Ref     string `json:"$ref,omitempty"`
	Type    string `json:"type,omitempty"`
	Primary bool   `json:"primary,omitempty"`
}

// flexBool accepts true/false and the strings "True"/"False" (Entra ID
// sends both).
type flexBool bool

func (b *flexBool) UnmarshalJSON(d []byte) error {
	v, err := boolValue(d)
	*b = flexBool(v)
	return err
}

func boolValue(raw json.RawMessage) (bool, error) {
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b, nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
	}
	return false, badValue("expected a boolean")
}

func stringValue(raw json.RawMessage, max int) (string, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", badValue("expected a string")
	}
	if len(s) > max {
		return "", badValue("value too long")
	}
	return strings.TrimSpace(s), nil
}

type scimOp struct {
	Op    string          `json:"op"`
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value"`
}

type scimPatch struct {
	Schemas    []string `json:"schemas"`
	Operations []scimOp `json:"Operations"`
}

// readPatch decodes a PatchOp request and normalises op names.
func readPatch(w http.ResponseWriter, r *http.Request) ([]scimOp, error) {
	var p scimPatch
	if err := decodeSCIM(w, r, &p); err != nil {
		return nil, err
	}
	if len(p.Operations) == 0 || len(p.Operations) > 1000 {
		return nil, scim.NewError(http.StatusBadRequest, "invalidSyntax", "Operations must hold 1 to 1000 operations")
	}
	for i := range p.Operations {
		op := strings.ToLower(p.Operations[i].Op)
		switch op {
		case "add", "replace", "remove":
		default:
			return nil, scim.NewError(http.StatusBadRequest, "invalidSyntax", "op must be add, replace or remove")
		}
		p.Operations[i].Op = op
		if op != "remove" && len(p.Operations[i].Value) == 0 {
			return nil, scim.NewError(http.StatusBadRequest, "invalidValue", op+" needs a value")
		}
	}
	return p.Operations, nil
}

// expandOps turns path-less operations into one operation per attribute
// of their value object (sorted for determinism).
func expandOps(ops []scimOp) ([]scimOp, error) {
	var out []scimOp
	for _, op := range ops {
		if op.Path != "" {
			out = append(out, op)
			continue
		}
		if op.Op == "remove" {
			return nil, scim.NewError(http.StatusBadRequest, "noTarget", "remove needs a path")
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(op.Value, &obj); err != nil {
			return nil, badValue("an operation without path needs an object value")
		}
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if strings.EqualFold(k, "schemas") {
				continue
			}
			out = append(out, scimOp{Op: op.Op, Path: k, Value: obj[k]})
		}
	}
	return out, nil
}

func parsePatchPath(p string) (*scim.Path, error) {
	pp, err := scim.ParsePath(p)
	if err != nil {
		return nil, scim.NewError(http.StatusBadRequest, "invalidPath", err.Error())
	}
	return pp, nil
}

// scimRecomputeRoles applies scim.group_role_mapping to users after their
// memberships changed: the most privileged mapped group wins, otherwise
// scim.default_role. The last enabled administrator is never demoted.
func (s *Server) scimRecomputeRoles(ctx context.Context, r *http.Request, userIDs []string, actor string) {
	mapping := s.cfg().SCIM.GroupRoleMapping
	if len(mapping) == 0 {
		return
	}
	rank := map[string]int{auth.RoleAnalyst: 1, auth.RolePresenter: 2, auth.RoleAdmin: 3}
	seen := map[string]bool{}
	for _, id := range userIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		u, err := s.store.GetUser(ctx, id)
		if err != nil {
			continue
		}
		groups, err := s.d().scim.groups.UserSCIMGroups(ctx, id)
		if err != nil {
			s.log.Error("scim role recompute failed", "err", err)
			continue
		}
		role, best := s.cfg().SCIM.DefaultRole, 0
		for _, g := range groups {
			for name, mr := range mapping {
				if strings.EqualFold(name, g.DisplayName) && rank[mr] > best {
					role, best = mr, rank[mr]
				}
			}
		}
		if role == u.Role {
			continue
		}
		if u.Role == auth.RoleAdmin && !u.Disabled {
			if n, err := s.store.CountAdmins(ctx); err != nil || n <= 1 {
				s.log.Warn("scim: not demoting the last administrator", "user", u.ID)
				continue
			}
		}
		before := u.Role
		u.Role = role
		if err := s.store.UpdateUser(ctx, u); err != nil {
			s.log.Error("scim role update failed", "err", err)
			continue
		}
		s.audit(ctx, r, actor, "scim.user.role", "user", u.ID, "success", map[string]any{"before": before, "role": role})
	}
}

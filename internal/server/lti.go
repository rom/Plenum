package server

// LMS integration: Plenum as an LTI 1.3 tool (LTI Advantage).
//
// This file holds the wiring, the tool's keys and JWKS, the content
// security policy of the LTI views and the administrators' platform
// registration API. The launch flow is in lti_launch.go, grade passback
// and rosters in lti_grades.go and dynamic registration in
// lti_register.go. The protocol itself is in internal/lti.
//
// Endpoints outside /api are what platforms call: /lti/login (OIDC login
// initiation), /lti/launch (the id_token form post), /lti/jwks and
// /.well-known/jwks.json (the tool's public keys) and /lti/register
// (dynamic registration). The views the browser then shows are part of
// the web app under /embed/lti, which may be framed by the registered
// platforms only.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/lti"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// ltiState is the LTI wiring (nil when lti.enabled is false).
type ltiState struct {
	master []byte
	// signer signs login state cookies, launch tickets and context
	// tokens; subject hashes LMS user ids (instructor account links).
	signer, subject *auth.Signer
	http            *http.Client
	services        *lti.Services
	lim             *ratelimit.Limiter // nil when rate limiting is off

	mu      sync.Mutex
	keysets map[string]*lti.KeySet // by platform id + JWKS URL
	key     *lti.ToolKey
	keyAt   time.Time

	// csp is the policy of the LTI views, rebuilt when registrations
	// change (frame-ancestors and form-action list the platforms).
	csp atomic.Pointer[string]
}

// keyCacheTTL is how long a node uses its cached active key before
// re-reading the key table (to notice a rotation on another node).
const keyCacheTTL = time.Minute

func (s *Server) initLTI(d *dynamic) {
	if !d.cfg.LTI.Enabled {
		return
	}
	l := &ltiState{master: s.secret, signer: auth.NewSigner(s.secret, "lti"), subject: auth.NewSigner(s.secret, "lti-subject"),
		http: &http.Client{Timeout: 15 * time.Second}, keysets: map[string]*lti.KeySet{}}
	if s.ltiHTTP != nil {
		l.http = s.ltiHTTP
	}
	l.services = &lti.Services{HTTP: l.http, Key: s.ltiActiveKey, Now: func() time.Time { return s.now() }}
	if d.cfg.RateLimit.Enabled {
		rate := d.cfg.LTI.LaunchesPerMinutePerIP
		l.lim = s.rl.New("lti", rate, int(rate/4)+5, 100000)
	}
	d.lti = l
}

// SetLTIHTTPClient replaces the client used to reach platforms (tests).
func (s *Server) SetLTIHTTPClient(c *http.Client) {
	s.ltiHTTP = c
	if l := s.d().lti; l != nil {
		l.http = c
		l.services.HTTP = c
		l.mu.Lock()
		l.keysets = map[string]*lti.KeySet{}
		l.mu.Unlock()
	}
}

// ltiEnabled answers 404 when LTI is off.
func (s *Server) ltiEnabled(w http.ResponseWriter) bool {
	if s.d().lti == nil {
		writeErr(w, http.StatusNotFound, "disabled", "the LMS integration (LTI) is not enabled")
		return false
	}
	return true
}

// ltiLimit applies the per-IP rate limit of the platform-facing endpoints.
func (s *Server) ltiLimit(w http.ResponseWriter, r *http.Request) bool {
	if s.d().lti.lim != nil && !s.d().lti.lim.Allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
		return false
	}
	return true
}

// ---- tool keys ----

// ltiActiveKey returns the newest active tool key, creating the first one
// when there is none.
func (s *Server) ltiActiveKey(ctx context.Context) (*lti.ToolKey, error) {
	l := s.d().lti
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.key != nil && s.now().Sub(l.keyAt) < keyCacheTTL {
		return l.key, nil
	}
	keys, err := s.store.ListLTIKeys(ctx)
	if err != nil {
		return nil, err
	}
	unreadable := false
	for _, k := range keys {
		if k.Status == store.LTIKeyActive {
			tk, err := lti.OpenKey(l.master, k.KID, k.Sealed)
			if err != nil {
				// Sealed under another master secret (the secret was
				// replaced): replace the key instead of failing every launch.
				s.log.Warn("lti: tool key cannot be opened, creating a new one", "kid", k.KID, "err", err)
				unreadable = true
				continue
			}
			l.key, l.keyAt = tk, s.now()
			return tk, nil
		}
	}
	tk, err := s.newLTIKey(ctx)
	if err != nil {
		return nil, err
	}
	if unreadable {
		if err := s.store.RetireLTIKeys(ctx, tk.KID, s.now().UnixMilli()); err != nil {
			return nil, err
		}
	}
	l.key, l.keyAt = tk, s.now()
	return tk, nil
}

func (s *Server) newLTIKey(ctx context.Context) (*lti.ToolKey, error) {
	tk, err := lti.GenerateKey()
	if err != nil {
		return nil, err
	}
	sealed, err := tk.Seal(s.d().lti.master)
	if err != nil {
		return nil, err
	}
	pub, err := tk.PublicJSON()
	if err != nil {
		return nil, err
	}
	if err := s.store.PutLTIKey(ctx, &store.LTIKey{KID: tk.KID, Sealed: sealed, PublicJWK: pub, Status: store.LTIKeyActive,
		CreatedAt: s.now().UnixMilli()}); err != nil {
		return nil, err
	}
	return tk, nil
}

// publishedKeys are the keys in the JWKS: active ones, and retiring ones
// within lti.key_overlap of their retirement.
func (s *Server) publishedKeys(ctx context.Context) ([]store.LTIKey, error) {
	keys, err := s.store.ListLTIKeys(ctx)
	if err != nil {
		return nil, err
	}
	cut := s.now().Add(-s.cfg().LTI.KeyOverlap).UnixMilli()
	out := []store.LTIKey{}
	for _, k := range keys {
		if k.Status == store.LTIKeyActive || k.RetiredAt >= cut {
			out = append(out, k)
		}
	}
	return out, nil
}

// handleLTIJWKS serves the tool's public keys (/lti/jwks and
// /.well-known/jwks.json).
func (s *Server) handleLTIJWKS(w http.ResponseWriter, r *http.Request) {
	if s.d().lti == nil {
		http.NotFound(w, r)
		return
	}
	if _, err := s.ltiActiveKey(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	keys, err := s.publishedKeys(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pubs := make([]string, len(keys))
	for i, k := range keys {
		pubs[i] = k.PublicJWK
	}
	body, err := lti.JWKS(pubs)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "public, max-age=300")
	// Platforms fetch the key set server-side; browsers of other origins
	// may read it too (it is public).
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	_, _ = w.Write(body)
}

// handleLTIRotateKey creates a new active key; the previous one stays
// published for lti.key_overlap.
func (s *Server) handleLTIRotateKey(w http.ResponseWriter, r *http.Request) {
	if !s.ltiEnabled(w) {
		return
	}
	tk, err := s.newLTIKey(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.RetireLTIKeys(r.Context(), tk.KID, s.now().UnixMilli()); err != nil {
		s.fail(w, r, err)
		return
	}
	s.d().lti.mu.Lock()
	s.d().lti.key, s.d().lti.keyAt = tk, s.now()
	s.d().lti.mu.Unlock()
	s.audit(r.Context(), r, "", "lti.key_rotate", "lti_key", tk.KID, "success", nil)
	s.handleLTITool(w, r)
}

// ---- views: content security policy ----

// ltiOrigins are the origins that may frame the LTI views and receive
// their form posts: each enabled platform's frame origins, issuer and
// authorization endpoint origins.
func (s *Server) ltiOrigins(ctx context.Context) []string {
	list, err := s.store.ListLTIPlatforms(ctx)
	if err != nil {
		s.log.Error("lti: listing platforms failed", "err", err)
		return nil
	}
	var out []string
	add := func(o string) {
		if o != "" && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	for _, p := range list {
		if !p.Enabled {
			continue
		}
		for _, o := range p.FrameOrigins {
			add(o)
		}
		add(lti.Origin(p.Issuer))
		add(lti.Origin(p.AuthURL))
	}
	slices.Sort(out)
	return out
}

// refreshLTICSP rebuilds the policy of the LTI views.
func (s *Server) refreshLTICSP(ctx context.Context) { s.refreshLTICSPFor(ctx, s.d()) }

// refreshLTICSPFor computes the LTI views' policy for a (new) dynamic
// state; d.lti must not be nil.
func (s *Server) refreshLTICSPFor(ctx context.Context, d *dynamic) {
	origins := s.ltiOrigins(ctx)
	anc := []string{"'self'"}
	if d.cfg.Integrations.Embed.Enabled {
		anc = append(anc, d.cfg.Integrations.FrameAncestors...)
	}
	anc = append(anc, origins...)
	csp := deriveCSP(d.csp, anc, nil)
	csp = strings.Replace(csp, "form-action 'self'", strings.Join(append([]string{"form-action 'self'"}, origins...), " "), 1)
	d.lti.csp.Store(&csp)
}

// embedCSP is the policy of the frameable views (/embed/...): the
// integrations' frame ancestors, plus the LMS platforms when LTI is on.
// Every other route keeps server.frame_ancestors ('none' by default).
func (s *Server) embedCSP() string {
	if s.d().lti != nil {
		if p := s.d().lti.csp.Load(); p != nil {
			return *p
		}
	}
	if s.cfg().Integrations.Embed.Enabled {
		return s.d().integ.cspEmbed
	}
	return ""
}

// ---- administration: platform registrations ----

type ltiPlatformInput struct {
	Name             string   `json:"name"`
	Issuer           string   `json:"issuer"`
	ClientID         string   `json:"client_id"`
	Deployments      []string `json:"deployments"`
	AuthURL          string   `json:"auth_url"`
	JWKSURL          string   `json:"jwks_url"`
	TokenURL         string   `json:"token_url"`
	TokenAudience    string   `json:"token_audience"`
	UnitID           string   `json:"unit_id"`
	FrameOrigins     []string `json:"frame_origins"`
	StorePII         bool     `json:"store_pii"`
	LinkByEmail      bool     `json:"link_by_email"`
	NRPS             bool     `json:"nrps"`
	InstructorAccess string   `json:"instructor_access"`
	Enabled          *bool    `json:"enabled"`
}

// Limits of a registration.
const (
	maxLTIDeployments  = 50
	maxLTIFrameOrigins = 20
)

var originRe = regexp.MustCompile(`^https://[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+(:[0-9]{1,5})?$`)

func ltiVerr(field, msg string) error { return &model.ValidationError{Field: field, Message: msg} }

// ltiURL validates a platform URL: absolute, https (http only with
// lti.allow_insecure_urls), no credentials or fragment.
func (s *Server) ltiURL(field, raw string, required bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if required {
			return "", ltiVerr(field, "is required")
		}
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || len(raw) > 2000 {
		return "", ltiVerr(field, "must be an absolute URL")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && s.cfg().LTI.AllowInsecureURLs) {
		return "", ltiVerr(field, "must use https")
	}
	return raw, nil
}

func (s *Server) ltiPlatformFrom(ctx context.Context, in ltiPlatformInput, p *store.LTIPlatform) error {
	var err error
	if p.Name = textutil.Line(in.Name, 120); p.Name == "" {
		return ltiVerr("name", "is required")
	}
	if p.Issuer, err = s.ltiURL("issuer", in.Issuer, true); err != nil {
		return err
	}
	if len(p.Issuer) > 300 {
		return ltiVerr("issuer", "is too long")
	}
	p.ClientID = strings.TrimSpace(in.ClientID)
	if p.ClientID == "" || len(p.ClientID) > 255 || textutil.Line(p.ClientID, 255) != p.ClientID {
		return ltiVerr("client_id", "is required (at most 255 characters)")
	}
	p.Deployments = nil
	for _, d := range in.Deployments {
		d = strings.TrimSpace(d)
		if d == "" || slices.Contains(p.Deployments, d) {
			continue
		}
		if len(d) > 255 || textutil.Line(d, 255) != d {
			return ltiVerr("deployments", "a deployment id has at most 255 characters")
		}
		p.Deployments = append(p.Deployments, d)
	}
	if len(p.Deployments) == 0 || len(p.Deployments) > maxLTIDeployments {
		return ltiVerr("deployments", "give 1 to 50 deployment ids")
	}
	if p.AuthURL, err = s.ltiURL("auth_url", in.AuthURL, true); err != nil {
		return err
	}
	if p.JWKSURL, err = s.ltiURL("jwks_url", in.JWKSURL, true); err != nil {
		return err
	}
	if p.TokenURL, err = s.ltiURL("token_url", in.TokenURL, false); err != nil {
		return err
	}
	if p.TokenAudience = strings.TrimSpace(in.TokenAudience); len(p.TokenAudience) > 2000 {
		return ltiVerr("token_audience", "is too long")
	}
	p.UnitID = strings.TrimSpace(in.UnitID)
	if err := s.ltiCheckUnit(ctx, p.UnitID); err != nil {
		return err
	}
	p.FrameOrigins = []string{}
	for _, o := range in.FrameOrigins {
		o = strings.ToLower(strings.TrimRight(strings.TrimSpace(o), "/"))
		if o == "" || slices.Contains(p.FrameOrigins, o) {
			continue
		}
		if !originRe.MatchString(o) && !(s.cfg().LTI.AllowInsecureURLs && strings.HasPrefix(o, "http://") && lti.Origin(o) == o) {
			return ltiVerr("frame_origins", "an origin is https://host or https://host:port")
		}
		p.FrameOrigins = append(p.FrameOrigins, o)
	}
	if len(p.FrameOrigins) > maxLTIFrameOrigins {
		return ltiVerr("frame_origins", "at most 20 origins")
	}
	switch in.InstructorAccess {
	case "":
		p.InstructorAccess = store.LTIAccessEditor
	case store.LTIAccessNone, store.LTIAccessViewer, store.LTIAccessEditor:
		p.InstructorAccess = in.InstructorAccess
	default:
		return ltiVerr("instructor_access", "must be none, viewer or editor")
	}
	p.StorePII, p.LinkByEmail, p.NRPS = in.StorePII, in.LinkByEmail, in.NRPS
	if in.Enabled != nil {
		p.Enabled = *in.Enabled
	}
	return nil
}

// ltiCheckUnit accepts "" or an existing unit.
func (s *Server) ltiCheckUnit(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	units, err := s.store.ListUnits(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(units, func(u store.Unit) bool { return u.ID == id }) {
		return ltiVerr("unit_id", "unknown unit")
	}
	return nil
}

// ltiPlatformView is a registration as the admin view shows it.
type ltiPlatformView struct {
	store.LTIPlatform
	// EffectiveOrigins may frame the LTI views (frame origins, issuer and
	// authorization endpoint origins).
	EffectiveOrigins []string `json:"effective_origins"`
}

func ltiView(p store.LTIPlatform) ltiPlatformView {
	v := ltiPlatformView{LTIPlatform: p, EffectiveOrigins: append([]string{}, p.FrameOrigins...)}
	for _, o := range []string{lti.Origin(p.Issuer), lti.Origin(p.AuthURL)} {
		if o != "" && !slices.Contains(v.EffectiveOrigins, o) {
			v.EffectiveOrigins = append(v.EffectiveOrigins, o)
		}
	}
	return v
}

func (s *Server) handleLTIListPlatforms(w http.ResponseWriter, r *http.Request) {
	if !s.ltiEnabled(w) {
		return
	}
	list, err := s.store.ListLTIPlatforms(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]ltiPlatformView, len(list))
	for i, p := range list {
		out[i] = ltiView(p)
	}
	writeJSON(w, http.StatusOK, out)
}

// ltiAuditDetail is what the audit log keeps of a registration change.
func ltiAuditDetail(p *store.LTIPlatform) map[string]any {
	return map[string]any{"name": p.Name, "issuer": p.Issuer, "client_id": p.ClientID, "deployments": len(p.Deployments),
		"unit": p.UnitID, "store_pii": p.StorePII, "link_by_email": p.LinkByEmail, "nrps": p.NRPS,
		"instructor_access": p.InstructorAccess, "enabled": p.Enabled}
}

func (s *Server) handleLTICreatePlatform(w http.ResponseWriter, r *http.Request) {
	if !s.ltiEnabled(w) {
		return
	}
	var in ltiPlatformInput
	if err := decode(w, r, 16<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	p := &store.LTIPlatform{ID: model.NewID(), Enabled: true, CreatedBy: principalFrom(r.Context()).user.ID}
	if err := s.ltiPlatformFrom(r.Context(), in, p); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.CreateLTIPlatform(r.Context(), p); err != nil {
		s.fail(w, r, err)
		return
	}
	s.refreshLTICSP(r.Context())
	s.audit(r.Context(), r, "", "lti.platform_create", "lti_platform", p.ID, "success", ltiAuditDetail(p))
	writeJSON(w, http.StatusCreated, ltiView(*p))
}

func (s *Server) handleLTIUpdatePlatform(w http.ResponseWriter, r *http.Request) {
	if !s.ltiEnabled(w) {
		return
	}
	p, err := s.store.GetLTIPlatform(r.Context(), r.PathValue("pid"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in ltiPlatformInput
	if err := decode(w, r, 16<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.ltiPlatformFrom(r.Context(), in, p); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.UpdateLTIPlatform(r.Context(), p); err != nil {
		s.fail(w, r, err)
		return
	}
	s.forgetLTIPlatform(p.ID)
	s.refreshLTICSP(r.Context())
	s.audit(r.Context(), r, "", "lti.platform_update", "lti_platform", p.ID, "success", ltiAuditDetail(p))
	writeJSON(w, http.StatusOK, ltiView(*p))
}

func (s *Server) handleLTIDeletePlatform(w http.ResponseWriter, r *http.Request) {
	if !s.ltiEnabled(w) {
		return
	}
	id := r.PathValue("pid")
	p, err := s.store.GetLTIPlatform(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.DeleteLTIPlatform(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.forgetLTIPlatform(id)
	s.refreshLTICSP(r.Context())
	s.audit(r.Context(), r, "", "lti.platform_delete", "lti_platform", id, "success", map[string]any{"name": p.Name, "issuer": p.Issuer})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) forgetLTIPlatform(id string) {
	s.d().lti.mu.Lock()
	for k := range s.d().lti.keysets {
		if strings.HasPrefix(k, id+" ") {
			delete(s.d().lti.keysets, k)
		}
	}
	s.d().lti.mu.Unlock()
	s.d().lti.services.Forget(id)
}

// ltiToolInfo are the values an administrator pastes into the LMS.
type ltiToolInfo struct {
	Enabled       bool           `json:"enabled"`
	PublicURL     string         `json:"public_url"`
	HTTPS         bool           `json:"https"`
	Domain        string         `json:"domain"`
	LoginURL      string         `json:"login_url"`
	LaunchURL     string         `json:"launch_url"`
	RedirectURIs  []string       `json:"redirect_uris"`
	DeepLinkURL   string         `json:"deep_link_url"`
	JWKSURL       string         `json:"jwks_url"`
	JWKSWellKnown string         `json:"jwks_well_known"`
	RegisterURL   string         `json:"register_url"`
	Keys          []store.LTIKey `json:"keys"`
	// ToolConfiguration is the IMS dynamic registration client metadata
	// (also what Plenum sends during dynamic registration).
	ToolConfiguration map[string]any `json:"tool_configuration"`
	// CanvasConfiguration is a Canvas developer key ("Paste JSON").
	CanvasConfiguration map[string]any `json:"canvas_configuration"`
}

func (s *Server) ltiToolInfo(ctx context.Context) (ltiToolInfo, error) {
	host := ""
	if s.publicURL != nil {
		host = s.publicURL.Hostname()
	}
	info := ltiToolInfo{Enabled: true, PublicURL: strings.TrimRight(s.cfg().Server.PublicURL, "/"),
		HTTPS: s.publicURL != nil && s.publicURL.Scheme == "https", Domain: host,
		LoginURL: s.publicPath("/lti/login"), LaunchURL: s.publicPath("/lti/launch"), DeepLinkURL: s.publicPath("/lti/launch"),
		JWKSURL: s.publicPath("/lti/jwks"), JWKSWellKnown: s.publicPath("/.well-known/jwks.json"),
		RegisterURL: s.publicPath("/lti/register")}
	info.RedirectURIs = []string{info.LaunchURL}
	if _, err := s.ltiActiveKey(ctx); err != nil {
		return info, err
	}
	keys, err := s.publishedKeys(ctx)
	if err != nil {
		return info, err
	}
	info.Keys = keys
	info.ToolConfiguration = s.ltiClientMetadata()
	name := s.cfg().Branding.ProductName
	info.CanvasConfiguration = map[string]any{
		"title": name, "description": name + " live polls and quizzes", "oidc_initiation_url": info.LoginURL,
		"target_link_uri": info.LaunchURL, "public_jwk_url": info.JWKSURL, "scopes": ltiScopes(),
		"extensions": []any{map[string]any{"platform": "canvas.instructure.com", "privacy_level": "anonymous", "domain": host,
			"settings": map[string]any{"placements": []any{
				map[string]any{"placement": "link_selection", "message_type": lti.MsgDeepLinking, "target_link_uri": info.LaunchURL},
				map[string]any{"placement": "assignment_selection", "message_type": lti.MsgDeepLinking, "target_link_uri": info.LaunchURL},
			}}}},
		"custom_fields": map[string]string{},
	}
	return info, nil
}

func ltiScopes() []string {
	return []string{lti.ScopeLineItem, lti.ScopeLineItemReadOnly, lti.ScopeResultReadOnly, lti.ScopeScore, lti.ScopeNRPS}
}

// ltiClientMetadata is the OpenID client registration of the tool with
// the LTI tool configuration (IMS LTI Dynamic Registration).
func (s *Server) ltiClientMetadata() map[string]any {
	host := ""
	if s.publicURL != nil {
		host = s.publicURL.Hostname()
	}
	name := s.cfg().Branding.ProductName
	launch := s.publicPath("/lti/launch")
	return map[string]any{
		"application_type": "web", "response_types": []string{"id_token"}, "grant_types": []string{"implicit", "client_credentials"},
		"initiate_login_uri": s.publicPath("/lti/login"), "redirect_uris": []string{launch}, "client_name": name,
		"jwks_uri": s.publicPath("/lti/jwks"), "token_endpoint_auth_method": "private_key_jwt",
		"scope": strings.Join(ltiScopes(), " "),
		"https://purl.imsglobal.org/spec/lti-tool-configuration": map[string]any{
			"domain": host, "target_link_uri": launch, "claims": []string{"iss", "sub"},
			"messages": []any{
				map[string]any{"type": lti.MsgResourceLink, "target_link_uri": launch},
				map[string]any{"type": lti.MsgDeepLinking, "target_link_uri": launch, "label": name,
					"placements": []string{"ContentArea", "link_selection", "assignment_selection"}},
			},
		},
	}
}

func (s *Server) handleLTITool(w http.ResponseWriter, r *http.Request) {
	if s.d().lti == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	info, err := s.ltiToolInfo(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// ---- signed tickets ----

// ltiTicket is the signed payload of the launch ticket, context token,
// sign-in hand-off, relogin link and registration link. Tickets with a
// one-time id (I) are recorded in lti_once when used.
type ltiTicket struct {
	K    string `json:"k"`             // kind
	R    string `json:"r,omitempty"`   // launch role
	I    string `json:"i,omitempty"`   // one-time id
	E    int64  `json:"e"`             // expiry (Unix seconds)
	P    string `json:"p,omitempty"`   // platform id
	U    string `json:"u,omitempty"`   // user id (instructor)
	Pres string `json:"pr,omitempty"`  // presentation id
	Pid  string `json:"pid,omitempty"` // participant id (learner)
	L    string `json:"l,omitempty"`   // link id
	S    string `json:"s,omitempty"`   // login state id (relogin)
	Unit string `json:"un,omitempty"`  // registration unit
	DL   *ltiDL `json:"dl,omitempty"`  // deep linking request
}

// ltiDL is what a deep linking request carries to its response.
type ltiDL struct {
	ReturnURL  string `json:"r"`
	Data       string `json:"d,omitempty"`
	Deployment string `json:"dep"`
	LineItem   bool   `json:"li,omitempty"`
}

// Ticket kinds and lifetimes.
const (
	ltiKindLaunch   = "launch"
	ltiKindContext  = "ctx"
	ltiKindHandoff  = "handoff"
	ltiKindRelogin  = "relogin"
	ltiKindRegister = "register"
	ltiLaunchTTL    = 5 * time.Minute
	ltiContextTTL   = 2 * time.Hour
	ltiHandoffTTL   = 2 * time.Minute
	ltiRegisterTTL  = 24 * time.Hour
)

func (s *Server) ltiSeal(t ltiTicket, ttl time.Duration) string {
	t.E = s.now().Add(ttl).Unix()
	b, _ := json.Marshal(t)
	return s.d().lti.signer.Sign(base64.RawURLEncoding.EncodeToString(b))
}

var errLTITicket = errors.New("lti: invalid or expired ticket")

// ltiOpen verifies a ticket of a kind; with once, its one-time id is
// recorded so it cannot be used again.
func (s *Server) ltiOpen(ctx context.Context, raw, kind string, once bool) (*ltiTicket, error) {
	payload, err := s.d().lti.signer.Verify(raw)
	if err != nil {
		return nil, errLTITicket
	}
	b, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil, errLTITicket
	}
	var t ltiTicket
	if json.Unmarshal(b, &t) != nil || t.K != kind || s.now().Unix() > t.E {
		return nil, errLTITicket
	}
	if once {
		if t.I == "" {
			return nil, errLTITicket
		}
		if err := s.store.UseLTIOnce(ctx, "t:"+t.I, (t.E+60)*1000); err != nil {
			return nil, errLTITicket
		}
	}
	return &t, nil
}

// onceID hashes a value into an lti_once key.
func onceID(prefix, v string) string {
	sum := sha256.Sum256([]byte(v))
	return prefix + base64.RawURLEncoding.EncodeToString(sum[:])[:40]
}

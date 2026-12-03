package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/store"
)

const (
	samlCookie     = "plenum_saml"
	samlCookiePath = "/api/v1/auth/saml"
	samlRequestTTL = 10 * time.Minute
)

// initSSO sets up the SAML service provider and SCIM provisioning.
func (s *Server) initSSO(d Deps) {
	s.samlSigner = auth.NewSigner(d.Secret, "saml-state")
	if c := s.cfg.Auth.SAML; c.Enabled {
		sp, err := auth.NewSAML(c, s.cfg.SAMLEntityID(), s.cfg.SAMLACSURL())
		if err != nil {
			s.ssoErr = err
			s.log.Error("saml setup failed", "err", err)
		} else {
			s.saml = sp
		}
	}
	s.initSCIM()
}

// SSOError reports a SAML setup failure (unreadable SP key or metadata
// file) so startup can stop instead of running without the login method.
func (s *Server) SSOError() error { return s.ssoErr }

// runSAMLRefresh re-reads IdP metadata until ctx ends (the first fetch of
// a metadata URL happens immediately).
func (s *Server) runSAMLRefresh(ctx context.Context) {
	if s.saml == nil {
		return
	}
	if s.cfg.Auth.SAML.IDPMetadataURL != "" {
		s.refreshSAML(ctx)
	}
	t := time.NewTicker(s.cfg.Auth.SAML.MetadataRefresh)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.refreshSAML(ctx)
		}
	}
}

func (s *Server) refreshSAML(ctx context.Context) {
	if err := s.saml.Refresh(ctx, s.now()); err != nil {
		s.log.Error("saml metadata refresh failed (keeping the previous metadata)", "err", err)
	}
}

// purgeSSO drops expired SAML request IDs and replay-cache entries.
func (s *Server) purgeSSO(ctx context.Context) {
	if _, err := s.store.PurgeSAML(ctx, s.now().UnixMilli()); err != nil {
		s.log.Error("purging saml state failed", "err", err)
	}
}

func (s *Server) handleSAMLMetadata(w http.ResponseWriter, r *http.Request) {
	if s.saml == nil {
		writeErr(w, http.StatusNotFound, "disabled", "SAML single sign-on is not configured")
		return
	}
	b, err := s.saml.SPMetadata()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/samlmetadata+xml")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(b)
}

// handleSAMLStart issues an AuthnRequest (HTTP-Redirect binding). The
// request ID is stored server-side (single use) and, with a random
// RelayState, bound to the browser in a signed cookie.
func (s *Server) handleSAMLStart(w http.ResponseWriter, r *http.Request) {
	if s.saml == nil {
		writeErr(w, http.StatusNotFound, "disabled", "SAML single sign-on is not configured")
		return
	}
	now := s.now()
	id, relay := auth.NewSAMLRequestID(), auth.RandomToken(16)
	u, err := s.saml.AuthnRequestURL(r.Context(), id, relay, now)
	if err == nil {
		err = s.store.CreateSAMLRequest(r.Context(), id, now.Add(samlRequestTTL).UnixMilli())
	}
	if err != nil {
		s.log.Error("saml start failed", "err", err)
		http.Redirect(w, r, "/login?error=sso_unavailable", http.StatusFound)
		return
	}
	payload := strings.Join([]string{id, relay, strconv.FormatInt(now.Add(samlRequestTTL).Unix(), 10)}, "~")
	// The IdP posts back cross-site, so the cookie must be SameSite=None,
	// which browsers only accept with Secure (localhost counts as secure).
	http.SetCookie(w, &http.Cookie{Name: samlCookie, Value: s.samlSigner.Sign(payload), Path: samlCookiePath,
		MaxAge: int(samlRequestTTL / time.Second), HttpOnly: true, Secure: true, SameSite: http.SameSiteNoneMode})
	http.Redirect(w, r, u, http.StatusFound)
}

// handleSAMLACS consumes the HTTP-POST response. It is exempt from the
// CSRF token check (the IdP posts it); instead the RelayState must match
// the signed cookie and InResponseTo a stored, unused request ID.
func (s *Server) handleSAMLACS(w http.ResponseWriter, r *http.Request) {
	if s.saml == nil {
		writeErr(w, http.StatusNotFound, "disabled", "SAML single sign-on is not configured")
		return
	}
	fail := func(reason string, err error) {
		s.log.Warn("saml login failed", "reason", reason, "err", err)
		s.audit(r.Context(), r, "", "auth.login", "user", "", "failure", map[string]any{"method": "saml", "reason": reason})
		http.Redirect(w, r, "/login?error="+reason, http.StatusSeeOther)
	}
	if s.lim.login != nil && !s.lim.login.Allow("saml:"+s.clientIP(r)) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many attempts, wait a moment")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: samlCookie, Value: "", Path: samlCookiePath, MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteNoneMode})
	r.Body = http.MaxBytesReader(w, r.Body, auth.MaxSAMLResponseBytes+16<<10)
	if err := r.ParseForm(); err != nil {
		fail("sso_failed", err)
		return
	}
	c, err := r.Cookie(samlCookie)
	if err != nil {
		fail("sso_state", err)
		return
	}
	payload, err := s.samlSigner.Verify(c.Value)
	if err != nil {
		fail("sso_state", err)
		return
	}
	parts := strings.Split(payload, "~")
	if len(parts) != 3 || subtle.ConstantTimeCompare([]byte(parts[1]), []byte(r.PostForm.Get("RelayState"))) != 1 {
		fail("sso_state", errors.New("relay state mismatch"))
		return
	}
	now := s.now()
	if exp, err := strconv.ParseInt(parts[2], 10, 64); err != nil || now.Unix() > exp {
		fail("sso_expired", errors.New("login request expired"))
		return
	}
	reqID := parts[0]
	if err := s.store.ConsumeSAMLRequest(r.Context(), reqID, now.UnixMilli()); err != nil {
		fail("sso_state", errors.New("unknown or already used request"))
		return
	}
	a, err := s.saml.ParseResponse(r.Context(), r.PostForm.Get("SAMLResponse"), reqID, now)
	if err != nil {
		if errors.Is(err, auth.ErrSAMLUnavailable) {
			fail("sso_unavailable", err)
			return
		}
		fail("sso_failed", err)
		return
	}
	exp := a.Expires.Add(s.cfg.Auth.SAML.ClockSkew)
	if err := s.store.RecordSAMLAssertion(r.Context(), a.Issuer, a.ID, exp.UnixMilli()); err != nil {
		fail("sso_replay", err)
		return
	}
	id, err := s.saml.Identity(a)
	if err != nil {
		fail("sso_account", err)
		return
	}
	u, err := s.upsertSSOUser(r.Context(), id, s.cfg.Auth.SAML.LinkByEmail)
	if err != nil {
		fail("sso_account", err)
		return
	}
	if u.Disabled {
		fail("sso_disabled", errors.New("account disabled"))
		return
	}
	if _, err := s.startSession(w, r, u, id.MFA); err != nil {
		fail("sso_failed", err)
		return
	}
	s.audit(r.Context(), r, u.Email, "auth.login", "user", u.ID, "success",
		map[string]any{"method": "saml", "mfa": id.MFA, "authn_context": a.AuthnContext})
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

// ssoRole decides the role an SSO login gives an existing user. When SCIM
// group role mapping is configured, SCIM is authoritative for the users it
// provisioned and the login keeps their role.
func (s *Server) ssoRole(ctx context.Context, u *store.User, loginRole string) string {
	if s.cfg.SCIM.Enabled && len(s.cfg.SCIM.GroupRoleMapping) > 0 {
		if _, err := s.store.GetSCIMUser(ctx, u.ID); err == nil {
			return u.Role
		}
	}
	return loginRole
}

// ssoStatus is the SAML/SCIM part of the admin overview.
func (s *Server) ssoStatus() map[string]any {
	out := map[string]any{"saml": map[string]any{"enabled": s.cfg.Auth.SAML.Enabled}, "scim": map[string]any{"enabled": s.cfg.SCIM.Enabled}}
	if s.saml != nil {
		idp, refreshed, lastErr := s.saml.Status()
		m := map[string]any{"enabled": true, "name": s.saml.Name(), "entity_id": s.saml.EntityID(), "acs_url": s.saml.ACSURL(),
			"metadata_url": s.publicPath("/api/v1/auth/saml/metadata"), "idp_entity_id": idp, "last_error": lastErr}
		if !refreshed.IsZero() {
			m["metadata_refreshed"] = refreshed.UnixMilli()
		}
		out["saml"] = m
	} else if s.ssoErr != nil {
		out["saml"] = map[string]any{"enabled": true, "last_error": s.ssoErr.Error()}
	}
	if s.scim != nil {
		names := make([]string, 0, len(s.scim.tokens))
		for _, t := range s.scim.tokens {
			names = append(names, t.name)
		}
		out["scim"] = map[string]any{"enabled": true, "base_url": s.scimBase(), "tokens": names,
			"delete_mode": s.cfg.SCIM.DeleteMode, "group_role_mapping": len(s.cfg.SCIM.GroupRoleMapping) > 0}
	}
	return out
}

func (s *Server) publicPath(p string) string {
	return strings.TrimRight(s.cfg.Server.PublicURL, "/") + p
}

func (s *Server) samlName() string {
	if s.saml == nil {
		return ""
	}
	return s.saml.Name()
}

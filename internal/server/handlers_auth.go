package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/version"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	checks := map[string]string{"database": "ok"}
	status := http.StatusOK
	if err := s.store.Ping(ctx); err != nil {
		checks["database"] = "unavailable"
		status = http.StatusServiceUnavailable
	}
	if !s.ready.Load() {
		checks["server"] = "shutting down"
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]any{"status": map[bool]string{true: "ready", false: "not ready"}[status == http.StatusOK], "checks": checks})
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	b := s.cfg.Branding
	writeJSON(w, http.StatusOK, map[string]any{
		"product_name":  b.ProductName,
		"primary_color": b.PrimaryColor,
		"accent_color":  b.AccentColor,
		"logo_url":      b.LogoURL,
		"join_host":     s.joinHost(r),
		"support_url":   b.SupportURL,
		"footer_text":   b.FooterText,
		"local_login":   s.cfg.Auth.LocalLogin,
		"oidc":          s.cfg.Auth.OIDC.Enabled,
		"oidc_name":     s.cfg.Auth.OIDC.DisplayName,
		"languages":     []string{"en", "sv", "nb", "da", "fi"},
		"version":       version.Version,
		"code_length":   s.cfg.Live.CodeLength,
		"max_text":      s.cfg.Live.MaxTextLength,
	})
}

// joinHost is what the audience types/scans; configurable for custom domains.
func (s *Server) joinHost(r *http.Request) string {
	if h := s.cfg.Branding.JoinHost; h != "" {
		return h
	}
	if p := s.cfg.Server.PublicURL; p != "" {
		if u, err := url.Parse(p); err == nil {
			return u.Host
		}
	}
	return r.Host
}

func (s *Server) setSessionCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: s.cfg.Auth.CookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cfg.SecureCookies(), SameSite: http.SameSiteLaxMode,
	})
}

// startSession creates a login session and sets the cookie.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u *store.User, mfaPassed bool) (*store.UserSession, error) {
	tok := auth.RandomToken(32)
	now := store.Now()
	us := &store.UserSession{
		IDHash: auth.HashToken(tok), UserID: u.ID, CSRF: auth.RandomToken(24), MFAPassed: mfaPassed,
		CreatedAt: now, ExpiresAt: now + s.cfg.Auth.SessionTTL.Milliseconds(), LastSeen: now,
		IP: s.clientIP(r), UserAgent: r.UserAgent(),
	}
	if err := s.store.CreateUserSession(r.Context(), us); err != nil {
		return nil, err
	}
	s.setSessionCookie(w, tok, int(s.cfg.Auth.SessionTTL.Seconds()))
	return us, nil
}

type meResponse struct {
	User          *store.User       `json:"user"`
	Permissions   []auth.Permission `json:"permissions"`
	CSRF          string            `json:"csrf"`
	MFARequired   bool              `json:"mfa_required"`
	MFAEnrollment bool              `json:"mfa_enrollment_required"`
}

func (s *Server) me(p *Principal) meResponse {
	need := s.needsMFA(p)
	return meResponse{User: p.User, Permissions: auth.PermissionsOf(p.User.Role), CSRF: p.Session.CSRF,
		MFARequired: need && p.User.TOTPEnabled, MFAEnrollment: need && !p.User.TOTPEnabled}
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if p == nil {
		writeErrorCode(w, http.StatusUnauthorized, "unauthenticated", "not logged in")
		return
	}
	writeJSON(w, http.StatusOK, s.me(p))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Auth.LocalLogin {
		writeError(w, http.StatusForbidden, "password login is disabled; use single sign-on")
		return
	}
	ip := s.clientIP(r)
	if !s.loginLimiter.allow("ip:" + ip) {
		s.audit(r, "auth.login", "user", "", "denied", map[string]any{"reason": "rate_limited"})
		writeError(w, http.StatusTooManyRequests, "too many login attempts, try again later")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := s.decode(w, r, &req); err != nil {
		s.badRequest(w, err)
		return
	}
	if len(req.Email) > 255 || len(req.Password) > 1024 {
		writeError(w, http.StatusBadRequest, "invalid credentials")
		return
	}
	email := store.NormalizeEmail(req.Email)
	if !s.loginLimiter.allow("acct:" + email) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts, try again later")
		return
	}
	u, err := s.store.UserByEmail(r.Context(), email)
	now := store.Now()
	fail := func(reason string) {
		s.audit(r, "auth.login", "user", email, "failure", map[string]any{"reason": reason})
		// Uniform message: never reveal whether the account exists.
		writeError(w, http.StatusUnauthorized, "invalid email or password")
	}
	if err != nil {
		auth.VerifyPassword("", req.Password)
		fail("unknown_user")
		return
	}
	if u.LockedUntil > now {
		auth.VerifyPassword("", req.Password)
		fail("locked")
		return
	}
	if u.Disabled || !auth.VerifyPassword(u.PasswordHash, req.Password) {
		u.FailedLogins++
		if s.cfg.Auth.LockoutThreshold > 0 && u.FailedLogins >= s.cfg.Auth.LockoutThreshold {
			u.LockedUntil = now + s.cfg.Auth.LockoutDuration.Milliseconds()
			u.FailedLogins = 0
			s.audit(r, "auth.lockout", "user", u.ID, "success", nil)
		}
		_ = s.store.UpdateUser(r.Context(), u)
		fail(map[bool]string{true: "disabled", false: "bad_password"}[u.Disabled])
		return
	}
	u.FailedLogins, u.LockedUntil, u.LastLoginAt = 0, 0, now
	_ = s.store.UpdateUser(r.Context(), u)
	us, err := s.startSession(w, r, u, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	p := &Principal{User: u, Session: us}
	if !s.needsMFA(p) {
		us.MFAPassed = true
		_ = s.store.TouchUserSession(r.Context(), us.IDHash, now, true)
	}
	s.audit(r, "auth.login", "user", u.ID, "success", map[string]any{"method": "password", "mfa_pending": !us.MFAPassed})
	writeJSON(w, http.StatusOK, s.me(p))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	_ = s.store.DeleteUserSession(r.Context(), p.Session.IDHash)
	s.setSessionCookie(w, "", -1)
	s.audit(r, "auth.logout", "user", p.User.ID, "success", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// lastTOTPStep remembers the last accepted step per user to block replay.
func (s *Server) acceptTOTP(u *store.User, code string) bool {
	secret, err := s.sealer.Open(u.TOTPSecret)
	if err != nil {
		return false
	}
	step, ok := auth.VerifyTOTP(secret, code, time.Now())
	if !ok {
		return false
	}
	s.totpMu.Lock()
	defer s.totpMu.Unlock()
	if s.totpSeen == nil {
		s.totpSeen = map[string]int64{}
	}
	if s.totpSeen[u.ID] >= step {
		return false
	}
	s.totpSeen[u.ID] = step
	return true
}

func (s *Server) handleMFAVerify(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if !s.loginLimiter.allow("mfa:" + p.User.ID) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	var req struct {
		Code         string `json:"code"`
		RecoveryCode string `json:"recovery_code"`
	}
	if err := s.decode(w, r, &req); err != nil {
		s.badRequest(w, err)
		return
	}
	if !p.User.TOTPEnabled {
		writeError(w, http.StatusBadRequest, "MFA is not enabled for this account")
		return
	}
	ok := false
	method := "totp"
	if req.RecoveryCode != "" {
		method = "recovery_code"
		if rest, used := auth.ConsumeRecoveryCode(p.User.RecoveryCodes, req.RecoveryCode); used {
			p.User.RecoveryCodes = rest
			ok = s.store.UpdateUser(r.Context(), p.User) == nil
		}
	} else {
		ok = s.acceptTOTP(p.User, req.Code)
	}
	if !ok {
		s.audit(r, "auth.mfa", "user", p.User.ID, "failure", map[string]any{"method": method})
		writeError(w, http.StatusUnauthorized, "invalid code")
		return
	}
	p.Session.MFAPassed = true
	_ = s.store.TouchUserSession(r.Context(), p.Session.IDHash, store.Now(), true)
	s.audit(r, "auth.mfa", "user", p.User.ID, "success", map[string]any{"method": method})
	writeJSON(w, http.StatusOK, s.me(p))
}

func (s *Server) handleMFASetup(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if p.User.TOTPEnabled {
		writeError(w, http.StatusConflict, "MFA already enabled")
		return
	}
	if !p.Session.MFAPassed && !s.needsMFA(p) {
		writeError(w, http.StatusForbidden, "session not fully authenticated")
		return
	}
	secret := auth.NewTOTPSecret()
	sealed, err := s.sealer.Seal(secret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create secret")
		return
	}
	p.User.TOTPSecret = sealed
	if err := s.store.UpdateUser(r.Context(), p.User); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save secret")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "uri": auth.TOTPURI(s.cfg.Auth.MFA.Issuer, p.User.Email, secret)})
}

func (s *Server) handleMFAEnable(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	var req struct {
		Code string `json:"code"`
	}
	if err := s.decode(w, r, &req); err != nil {
		s.badRequest(w, err)
		return
	}
	if p.User.TOTPEnabled || p.User.TOTPSecret == "" {
		writeError(w, http.StatusConflict, "start MFA setup first")
		return
	}
	if !s.loginLimiter.allow("mfa:" + p.User.ID) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	if !s.acceptTOTP(p.User, req.Code) {
		writeError(w, http.StatusUnauthorized, "invalid code — check the time on your phone")
		return
	}
	codes, hashes := auth.NewRecoveryCodes(s.cfg.Auth.MFA.RecoveryCodes)
	p.User.TOTPEnabled, p.User.RecoveryCodes = true, hashes
	if err := s.store.UpdateUser(r.Context(), p.User); err != nil {
		writeError(w, http.StatusInternalServerError, "could not enable MFA")
		return
	}
	p.Session.MFAPassed = true
	_ = s.store.TouchUserSession(r.Context(), p.Session.IDHash, store.Now(), true)
	s.audit(r, "auth.mfa_enabled", "user", p.User.ID, "success", nil)
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes, "me": s.me(p)})
}

func (s *Server) handleMFADisable(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := s.decode(w, r, &req); err != nil {
		s.badRequest(w, err)
		return
	}
	for _, role := range s.cfg.Auth.MFA.RequiredRoles {
		if role == p.User.Role {
			writeError(w, http.StatusForbidden, "MFA is mandatory for your role")
			return
		}
	}
	if !p.User.TOTPEnabled || !auth.VerifyPassword(p.User.PasswordHash, req.Password) || !s.acceptTOTP(p.User, req.Code) {
		s.audit(r, "auth.mfa_disabled", "user", p.User.ID, "failure", nil)
		writeError(w, http.StatusUnauthorized, "invalid password or code")
		return
	}
	p.User.TOTPEnabled, p.User.TOTPSecret, p.User.RecoveryCodes = false, "", ""
	if err := s.store.UpdateUser(r.Context(), p.User); err != nil {
		writeError(w, http.StatusInternalServerError, "could not disable MFA")
		return
	}
	s.audit(r, "auth.mfa_disabled", "user", p.User.ID, "success", nil)
	writeJSON(w, http.StatusOK, s.me(p))
}

func (s *Server) handlePasswordChange(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := s.decode(w, r, &req); err != nil {
		s.badRequest(w, err)
		return
	}
	if !s.loginLimiter.allow("pw:" + p.User.ID) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	if p.User.PasswordHash != "" && !auth.VerifyPassword(p.User.PasswordHash, req.Current) {
		s.audit(r, "auth.password_change", "user", p.User.ID, "failure", nil)
		writeError(w, http.StatusUnauthorized, "current password is wrong")
		return
	}
	if err := auth.CheckPasswordPolicy(req.New, s.cfg.Auth.PasswordMinLength); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h, err := auth.HashPassword(req.New)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not hash password")
		return
	}
	p.User.PasswordHash = h
	if err := s.store.UpdateUser(r.Context(), p.User); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save password")
		return
	}
	// Revoke all other sessions; keep the current one.
	_ = s.store.DeleteUserSessionsForUser(r.Context(), p.User.ID)
	us, err := s.startSession(w, r, p.User, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not refresh session")
		return
	}
	s.audit(r, "auth.password_change", "user", p.User.ID, "success", nil)
	writeJSON(w, http.StatusOK, s.me(&Principal{User: p.User, Session: us}))
}

// --- OIDC ---

const oidcCookie = "plenum_oidc"

func (s *Server) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Auth.OIDC.Enabled {
		writeError(w, http.StatusNotFound, "single sign-on is not configured")
		return
	}
	if !s.loginLimiter.allow("ip:" + s.clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	prov, err := s.oidcProvider(r.Context())
	if err != nil {
		s.log.Error("oidc unavailable", "err", err)
		writeError(w, http.StatusServiceUnavailable, "identity provider unavailable, try again later")
		return
	}
	state, nonce, verifier := auth.RandomToken(24), auth.RandomToken(24), auth.RandomToken(48)
	http.SetCookie(w, &http.Cookie{
		Name: oidcCookie, Value: state + "." + nonce + "." + verifier, Path: "/api/v1/auth/oidc/", MaxAge: 600,
		HttpOnly: true, Secure: s.cfg.SecureCookies(), SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, prov.AuthURL(state, nonce, verifier), http.StatusFound)
}

func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	fail := func(reason string, err error) {
		s.log.Warn("oidc login failed", "reason", reason, "err", err)
		s.audit(r, "auth.login", "user", "", "failure", map[string]any{"method": "oidc", "reason": reason})
		http.Redirect(w, r, "/login?error=sso", http.StatusFound)
	}
	if !s.cfg.Auth.OIDC.Enabled {
		writeError(w, http.StatusNotFound, "single sign-on is not configured")
		return
	}
	c, err := r.Cookie(oidcCookie)
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Value: "", Path: "/api/v1/auth/oidc/", MaxAge: -1})
	if err != nil {
		fail("missing_state", err)
		return
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 3 || r.URL.Query().Get("state") != parts[0] || parts[0] == "" {
		fail("state_mismatch", nil)
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		fail("idp_error", errors.New(e))
		return
	}
	prov, err := s.oidcProvider(r.Context())
	if err != nil {
		fail("provider_unavailable", err)
		return
	}
	id, err := prov.Exchange(r.Context(), r.URL.Query().Get("code"), parts[1], parts[2])
	if err != nil {
		fail("exchange", err)
		return
	}
	u, err := s.store.UserByOIDC(r.Context(), id.Issuer, id.Subject)
	if errors.Is(err, store.ErrNotFound) {
		// Link to an existing local account only if the IdP verified the email.
		if existing, e2 := s.store.UserByEmail(r.Context(), id.Email); e2 == nil {
			if !id.Verified {
				fail("unverified_email_link", nil)
				return
			}
			existing.OIDCIssuer, existing.OIDCSubject = id.Issuer, id.Subject
			u, err = existing, s.store.UpdateUser(r.Context(), existing)
		} else if s.cfg.Auth.OIDC.AutoProvision {
			u = &store.User{Email: id.Email, Name: id.Name, Role: prov.MapRole(id.Groups, s.cfg.Auth.DefaultRole), OIDCIssuer: id.Issuer, OIDCSubject: id.Subject}
			err = s.store.CreateUser(r.Context(), u)
			if err == nil {
				s.audit(r, "user.provisioned", "user", u.ID, "success", map[string]any{"role": u.Role})
			}
		} else {
			fail("not_provisioned", nil)
			return
		}
	}
	if err != nil {
		fail("user_lookup", err)
		return
	}
	if u.Disabled {
		fail("disabled", nil)
		return
	}
	if len(s.cfg.Auth.OIDC.RoleMapping) > 0 {
		if role := prov.MapRole(id.Groups, ""); role != "" && role != u.Role {
			s.audit(r, "user.role_sync", "user", u.ID, "success", map[string]any{"from": u.Role, "to": role})
			u.Role = role
		}
	}
	u.LastLoginAt = store.Now()
	_ = s.store.UpdateUser(r.Context(), u)
	mfa := id.MFA && s.cfg.Auth.MFA.TrustIdPMFA
	us, err := s.startSession(w, r, u, mfa)
	if err != nil {
		fail("session", err)
		return
	}
	if p := (&Principal{User: u, Session: us}); !mfa && !s.needsMFA(p) {
		_ = s.store.TouchUserSession(r.Context(), us.IDHash, store.Now(), true)
	}
	s.audit(r, "auth.login", "user", u.ID, "success", map[string]any{"method": "oidc", "idp_mfa": id.MFA})
	http.Redirect(w, r, "/app", http.StatusFound)
}

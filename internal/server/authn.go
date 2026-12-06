package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/qrcode"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

const (
	sessionCookie = "plenum_session"
	oidcCookie    = "plenum_oidc"
	maxFailed     = 5
	lockDuration  = 15 * time.Minute
)

type ctxKey int

const principalKey ctxKey = 1

// principal is the authenticated operator of a request.
type principal struct {
	user    *store.User
	session *store.Session
	token   string
}

func principalFrom(ctx context.Context) *principal {
	p, _ := ctx.Value(principalKey).(*principal)
	return p
}

// audit records an event; failures are logged but never block the request.
func (s *Server) audit(ctx context.Context, r *http.Request, actorOverride, action, targetType, targetID, outcome string, detail map[string]any) {
	e := &store.AuditEvent{ID: model.NewID(), Action: action, TargetType: targetType, TargetID: targetID, Outcome: outcome}
	if p := principalFrom(ctx); p != nil {
		e.ActorID, e.Actor = p.user.ID, p.user.Email
	}
	if actorOverride != "" {
		e.Actor = actorOverride
	}
	if r != nil {
		e.IP = s.clientIP(r)
	}
	if detail != nil {
		b, _ := json.Marshal(detail)
		e.Detail = string(b)
	}
	if err := s.store.AppendAudit(context.WithoutCancel(ctx), e); err != nil {
		s.log.Error("audit write failed", "action", action, "err", err)
	}
	s.log.Info("audit", "action", action, "actor", e.Actor, "target", targetID, "outcome", outcome)
}

func (s *Server) mfaRequired(u *store.User) bool {
	return u.MFAEnabled || s.cfg().RequiresMFA(u.Role)
}

// loadPrincipal resolves the session cookie.
func (s *Server) loadPrincipal(r *http.Request) (*principal, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" || len(c.Value) > 128 {
		return nil, store.ErrNotFound
	}
	se, err := s.store.GetSession(r.Context(), auth.HashToken(c.Value))
	if err != nil {
		return nil, err
	}
	u, err := s.store.GetUser(r.Context(), se.UserID)
	if err != nil {
		return nil, err
	}
	if u.Disabled {
		return nil, store.ErrNotFound
	}
	return &principal{user: u, session: se, token: c.Value}, nil
}

// authMode controls what a handler requires.
type authMode int

const (
	authFull   authMode = iota // logged in, MFA satisfied, CSRF checked
	authPreMFA                 // logged in, MFA may be pending (MFA endpoints)
)

// requireAuth wraps operator endpoints.
func (s *Server) requireAuth(mode authMode, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := s.loadPrincipal(r)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "unauthenticated", "please sign in")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !s.sameOrigin(r) || r.Header.Get("X-CSRF-Token") != p.session.CSRF {
				writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
				return
			}
		}
		if mode == authFull && s.mfaRequired(p.user) && !p.session.MFAOK {
			writeErr(w, http.StatusForbidden, "mfa_required", "multi-factor authentication required")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
	}
}

// requirePerm wraps requireAuth with a role permission check.
func (s *Server) requirePerm(perm auth.Permission, h http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(authFull, func(w http.ResponseWriter, r *http.Request) {
		p := principalFrom(r.Context())
		if !s.d().rbac.Can(p.user.Role, perm) {
			s.audit(r.Context(), r, "", "access.denied", "permission", string(perm), "denied", nil)
			writeErr(w, http.StatusForbidden, "forbidden", "you do not have permission to do this")
			return
		}
		h(w, r)
	})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: s.cfg().Auth.CookieSecure, SameSite: http.SameSiteStrictMode})
}

// startSession creates a session for u and sets the cookie.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u *store.User, mfaOK bool) (*store.Session, error) {
	token := auth.RandomToken(32)
	now := s.now()
	se := &store.Session{ID: auth.HashToken(token), UserID: u.ID, CreatedAt: now.UnixMilli(),
		ExpiresAt: now.Add(s.cfg().Auth.SessionTTL).UnixMilli(), MFAOK: mfaOK, CSRF: auth.RandomToken(24),
		UserAgent: textutil.Line(r.UserAgent(), 200)}
	if err := s.store.CreateSession(r.Context(), se); err != nil {
		return nil, err
	}
	s.setSessionCookie(w, token, now.Add(s.cfg().Auth.SessionTTL))
	u.LastLogin = now.UnixMilli()
	u.FailedLogins, u.LockedUntil = 0, 0
	if err := s.store.UpdateUser(r.Context(), u); err != nil {
		return nil, err
	}
	return se, nil
}

type meResponse struct {
	User          *store.User       `json:"user"`
	Permissions   []auth.Permission `json:"permissions"`
	CSRF          string            `json:"csrf"`
	MFARequired   bool              `json:"mfa_required"`
	MFAPending    bool              `json:"mfa_pending"`
	MFAEnrollment bool              `json:"mfa_enrollment"`
	// SignedInAt is when this session signed in (Unix ms); FreshSignIn
	// says whether that was recent enough for the "last signed in" notice.
	SignedInAt  int64 `json:"signed_in_at"`
	FreshSignIn bool  `json:"fresh_sign_in"`
}

func (s *Server) me(p *principal) meResponse {
	req := s.mfaRequired(p.user)
	return meResponse{User: p.user, Permissions: s.permissionsFor(context.Background(), p.user), CSRF: p.session.CSRF,
		MFARequired: req, MFAPending: req && !p.session.MFAOK, MFAEnrollment: req && !p.user.MFAEnabled,
		SignedInAt: p.session.CreatedAt, FreshSignIn: s.now().UnixMilli()-p.session.CreatedAt < freshSignIn.Milliseconds()}
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.me(principalFrom(r.Context())))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg().Auth.LocalEnabled {
		writeErr(w, http.StatusNotFound, "disabled", "password login is disabled")
		return
	}
	ip := s.clientIP(r)
	if s.d().lim.login != nil && !s.d().lim.login.Allow(ip) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many attempts, wait a moment")
		return
	}
	if !s.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	email := store.NormalizeEmail(textutil.Line(in.Email, 320))
	u, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	now := s.now()
	hash := ""
	if u != nil {
		hash = u.PasswordHash
	}
	ok := auth.VerifyPassword(hash, in.Password) // always runs (timing)
	if u == nil || u.Disabled || !ok || u.LockedUntil > now.UnixMilli() {
		if u != nil && !u.Disabled && u.LockedUntil <= now.UnixMilli() && !ok {
			u.FailedLogins++
			if u.FailedLogins >= maxFailed {
				u.LockedUntil = now.Add(lockDuration).UnixMilli()
				u.FailedLogins = 0
				s.audit(r.Context(), r, email, "auth.lockout", "user", u.ID, "locked", nil)
			}
			_ = s.store.UpdateUser(r.Context(), u)
		}
		s.audit(r.Context(), r, email, "auth.login", "user", "", "failure", nil)
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "wrong e-mail or password")
		return
	}
	se, err := s.startSession(w, r, u, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.auditSignIn(r, u, se, map[string]any{"method": "password"})
	writeJSON(w, http.StatusOK, s.me(&principal{user: u, session: se}))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	_ = s.store.DeleteSession(r.Context(), p.session.ID)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg().Auth.CookieSecure, SameSite: http.SameSiteStrictMode})
	s.audit(r.Context(), r, "", "auth.logout", "user", p.user.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// handleMFAVerify completes login with a TOTP code.
func (s *Server) handleMFAVerify(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	if s.d().lim.login != nil && !s.d().lim.login.Allow("mfa:"+p.user.ID) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many attempts, wait a moment")
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !p.user.MFAEnabled {
		writeErr(w, http.StatusBadRequest, "mfa_not_enrolled", "set up an authenticator first")
		return
	}
	step, ok := auth.VerifyTOTPWith(p.user.TOTPAlgo, p.user.TOTPSecret, in.Code, s.now(), p.user.TOTPLast)
	if !ok {
		s.audit(r.Context(), r, "", "auth.mfa", "user", p.user.ID, "failure", nil)
		writeErr(w, http.StatusUnauthorized, "invalid_code", "that code did not work")
		return
	}
	p.user.TOTPLast = step
	if err := s.store.UpdateUser(r.Context(), p.user); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.MarkSessionMFA(r.Context(), p.session.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	p.session.MFAOK = true
	s.audit(r.Context(), r, "", "auth.mfa", "user", p.user.ID, "success", nil)
	writeJSON(w, http.StatusOK, s.me(p))
}

// handleMFASetup generates a new (not yet active) TOTP secret.
func (s *Server) handleMFASetup(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	if p.user.MFAEnabled && !p.session.MFAOK {
		writeErr(w, http.StatusForbidden, "mfa_required", "verify your current authenticator first")
		return
	}
	secret := auth.NewTOTPSecret()
	p.user.TOTPSecret = secret
	p.user.MFAEnabled = false
	p.user.TOTPLast, p.user.TOTPAlgo = 0, ""
	if err := s.store.UpdateUser(r.Context(), p.user); err != nil {
		s.fail(w, r, err)
		return
	}
	uri := auth.TOTPURI(s.cfg().Auth.MFAIssuer, p.user.Email, secret)
	svg, err := qrcode.SVG(uri, "", "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "auth.mfa_setup", "user", p.user.ID, "started", nil)
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "uri": uri, "qr_svg": string(svg)})
}

// handleMFAEnable activates the pending secret after verifying a code.
func (s *Server) handleMFAEnable(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	var in struct {
		Code string `json:"code"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if p.user.TOTPSecret == "" || p.user.MFAEnabled {
		writeErr(w, http.StatusBadRequest, "mfa_setup_required", "start the setup first")
		return
	}
	// Apps differ in the algorithm they use whatever the QR code asks for
	// (FreeOTP 2.x uses SHA256), so accept any and keep the one that matched.
	alg, step, ok := auth.DetectTOTP(p.user.TOTPSecret, in.Code, s.now())
	if !ok {
		writeErr(w, http.StatusUnauthorized, "invalid_code", "that code did not work")
		return
	}
	p.user.MFAEnabled, p.user.TOTPLast, p.user.TOTPAlgo = true, step, alg
	if err := s.store.UpdateUser(r.Context(), p.user); err != nil {
		s.fail(w, r, err)
		return
	}
	_ = s.store.MarkSessionMFA(r.Context(), p.session.ID)
	p.session.MFAOK = true
	s.audit(r.Context(), r, "", "auth.mfa_enable", "user", p.user.ID, "success", map[string]any{"algorithm": alg})
	writeJSON(w, http.StatusOK, s.me(p))
}

// handleMFADisable turns MFA off (not allowed when policy requires it).
func (s *Server) handleMFADisable(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if s.cfg().RequiresMFA(p.user.Role) {
		writeErr(w, http.StatusForbidden, "mfa_policy", "your role requires multi-factor authentication")
		return
	}
	if p.user.PasswordHash != "" && !auth.VerifyPassword(p.user.PasswordHash, in.Password) {
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "wrong password")
		return
	}
	p.user.MFAEnabled, p.user.TOTPSecret, p.user.TOTPLast, p.user.TOTPAlgo = false, "", 0, ""
	if err := s.store.UpdateUser(r.Context(), p.user); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "auth.mfa_disable", "user", p.user.ID, "success", nil)
	writeJSON(w, http.StatusOK, s.me(p))
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decode(w, r, 2048, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if p.user.PasswordHash != "" && !auth.VerifyPassword(p.user.PasswordHash, in.Current) {
		s.audit(r.Context(), r, "", "auth.password_change", "user", p.user.ID, "failure", nil)
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "wrong current password")
		return
	}
	if err := auth.CheckPolicy(in.New, s.cfg().Auth.PasswordMinLength); err != nil {
		s.fail(w, r, err)
		return
	}
	h, err := auth.HashPassword(in.New)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p.user.PasswordHash = h
	if err := s.store.UpdateUser(r.Context(), p.user); err != nil {
		s.fail(w, r, err)
		return
	}
	// Invalidate all other sessions, keep the current one.
	_ = s.store.DeleteUserSessions(r.Context(), p.user.ID)
	_ = s.store.CreateSession(r.Context(), p.session)
	s.audit(r.Context(), r, "", "auth.password_change", "user", p.user.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// handleAppearance stores the signed-in user's appearance: the colour theme
// of the application itself ("system", "light", "dark", "contrast" or any
// other theme name), or "" for the organisation default
// (branding.app_theme). Presentations keep their own theme.
func (s *Server) handleAppearance(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	var in struct {
		Theme string `json:"theme"`
	}
	if err := decode(w, r, 512, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Theme != "" && !config.ValidAppTheme(in.Theme) {
		writeErr(w, http.StatusBadRequest, "invalid_theme", "unknown theme")
		return
	}
	if err := s.store.SetUITheme(r.Context(), p.user.ID, in.Theme); err != nil {
		s.fail(w, r, err)
		return
	}
	p.user.UITheme = in.Theme
	writeJSON(w, http.StatusOK, map[string]string{"ui_theme": in.Theme, "app_theme": s.cfg().Branding.AppTheme})
}

// handleTour records that the signed-in user finished or skipped the
// welcome tour ({"done": true}), or asks for it again ({"done": false},
// Account → "Show the welcome tour again"). Only their own account.
func (s *Server) handleTour(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	var in struct {
		Done *bool `json:"done"`
	}
	if err := decode(w, r, 256, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Done == nil {
		writeErr(w, http.StatusBadRequest, "invalid", "done is required")
		return
	}
	var at int64
	if *in.Done {
		at = s.now().UnixMilli()
	}
	if err := s.store.SetTourDone(r.Context(), p.user.ID, at); err != nil {
		s.fail(w, r, err)
		return
	}
	p.user.TourDone = at
	writeJSON(w, http.StatusOK, map[string]int64{"tour_done": at})
}

// OIDC flow: start sets a signed, short-lived cookie with state, nonce and
// PKCE verifier; callback validates it.
func (s *Server) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	if s.d().oidc == nil {
		writeErr(w, http.StatusNotFound, "disabled", "single sign-on is not configured")
		return
	}
	state, nonce, verifier := auth.RandomToken(16), auth.RandomToken(16), auth.RandomToken(32)
	exp := s.now().Add(10 * time.Minute).Unix()
	// The return path is bound to this login attempt in the signed cookie;
	// nothing from the IdP's response can change it.
	payload := strings.Join([]string{state, nonce, verifier, itoa(exp), startReturn(r)}, "~")
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Value: s.oidcSigner.Sign(payload), Path: "/api/v1/auth/oidc",
		MaxAge: 600, HttpOnly: true, Secure: s.cfg().Auth.CookieSecure, SameSite: http.SameSiteLaxMode})
	u, err := s.d().oidc.AuthURL(r.Context(), state, nonce, verifier)
	if err != nil {
		s.log.Error("oidc start failed", "err", err)
		http.Redirect(w, r, loginErrorURL("sso_unavailable", safeReturnPath(r.URL.Query().Get("next"))), http.StatusFound)
		return
	}
	http.Redirect(w, r, u, http.StatusFound)
}

func itoa(v int64) string { b, _ := json.Marshal(v); return string(b) }

func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	if s.d().oidc == nil {
		writeErr(w, http.StatusNotFound, "disabled", "single sign-on is not configured")
		return
	}
	if s.participantSSOCallback(w, r) {
		return // a participant sign-in (exam mode), see participant_sso.go
	}
	next := defaultReturn // from the verified state cookie only
	fail := func(reason string, err error) {
		s.log.Warn("oidc login failed", "reason", reason, "err", err)
		s.audit(r.Context(), r, "", "auth.login", "user", "", "failure", map[string]any{"method": "oidc", "reason": reason})
		http.Redirect(w, r, loginErrorURL(reason, next), http.StatusFound)
	}
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Value: "", Path: "/api/v1/auth/oidc", MaxAge: -1, HttpOnly: true, Secure: s.cfg().Auth.CookieSecure, SameSite: http.SameSiteLaxMode})
	c, err := r.Cookie(oidcCookie)
	if err != nil {
		fail("sso_state", err)
		return
	}
	payload, err := s.oidcSigner.Verify(c.Value)
	if err != nil {
		fail("sso_state", err)
		return
	}
	parts := strings.Split(payload, "~")
	if len(parts) != 5 || parts[0] != r.URL.Query().Get("state") {
		fail("sso_state", errors.New("state mismatch"))
		return
	}
	next = stateReturn(parts[4])
	var exp int64
	if json.Unmarshal([]byte(parts[3]), &exp) != nil || s.now().Unix() > exp {
		fail("sso_expired", errors.New("state expired"))
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		fail("sso_denied", errors.New(textutil.Line(e, 100)))
		return
	}
	id, err := s.d().oidc.Exchange(r.Context(), r.URL.Query().Get("code"), parts[2], parts[1])
	if err != nil {
		fail("sso_failed", err)
		return
	}
	u, err := s.upsertOIDCUser(r.Context(), id)
	if err != nil {
		fail("sso_account", err)
		return
	}
	if u.Disabled {
		fail("sso_disabled", errors.New("account disabled"))
		return
	}
	se, err := s.startSession(w, r, u, id.MFA)
	if err != nil {
		fail("sso_failed", err)
		return
	}
	s.auditSignIn(r, u, se, map[string]any{"method": "oidc", "mfa": id.MFA})
	http.Redirect(w, r, next, http.StatusFound)
}

// upsertOIDCUser links an identity to a user (by subject, then e-mail) and
// applies the role from the IdP on every login.
func (s *Server) upsertOIDCUser(ctx context.Context, id *auth.Identity) (*store.User, error) {
	return s.upsertSSOUser(ctx, id, s.cfg().Auth.OIDC.LinkByEmail)
}

// upsertSSOUser is shared by OIDC and SAML logins.
func (s *Server) upsertSSOUser(ctx context.Context, id *auth.Identity, linkByEmail bool) (*store.User, error) {
	u, err := s.store.GetUserByOIDC(ctx, id.Subject)
	if errors.Is(err, store.ErrNotFound) {
		u, err = s.store.GetUserByEmail(ctx, id.Email)
		if errors.Is(err, store.ErrNotFound) {
			u = &store.User{ID: model.NewID(), Email: id.Email, Name: textutil.Line(id.Name, 120), Role: id.Role, OIDCSubject: id.Subject}
			return u, s.store.CreateUser(ctx, u)
		}
		if err != nil {
			return nil, err
		}
		if !linkByEmail {
			return nil, errors.New("an account with this e-mail exists and linking by e-mail is disabled")
		}
		if u.OIDCSubject != "" && u.OIDCSubject != id.Subject {
			return nil, errors.New("e-mail is linked to another identity")
		}
	} else if err != nil {
		return nil, err
	}
	u.OIDCSubject, u.Role = id.Subject, s.ssoRole(ctx, u, id.Role)
	if id.Name != "" {
		u.Name = textutil.Line(id.Name, 120)
	}
	return u, s.store.UpdateUser(ctx, u)
}

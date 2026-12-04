package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/mail"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// mailState is the e-mail side of the server: an outbox around the
// configured sender, plus background work that must not delay responses.
type mailState struct {
	enabled  atomic.Bool // a real sender is configured
	injected bool        // the sender came from Deps (tests): never replaced
	outbox   *mail.Outbox
	slots    chan struct{} // bounds background jobs
	pending  sync.WaitGroup
}

// initMail picks the sender: the injected one (tests), SMTP when
// configured, or a logging no-op.
func (s *Server) initMail(d Deps) {
	m := &s.mailer
	var sender mail.Sender
	if d.Mailer != nil {
		sender, m.injected = d.Mailer, true
		m.enabled.Store(true)
	} else {
		var ok bool
		sender, ok = s.mailSender(s.cfg().Mail)
		m.enabled.Store(ok)
	}
	m.outbox = mail.NewOutbox(sender, s.log, 64, mailTimeout(s.cfg().Mail))
	m.slots = make(chan struct{}, 16)
	// Addresses get at most 3 reset e-mails per 15 minutes, whatever the
	// rate_limit settings, so the feature cannot be used to flood a mailbox.
	s.forgotAddr = s.rl.New("forgot_addr", 0.2, 3, 100000)
}

// mailSender builds the sender for mail settings and reports whether it
// really sends.
func (s *Server) mailSender(c config.Mail) (mail.Sender, bool) {
	if !c.Enabled() {
		return mail.LogSender{Log: s.log}, false
	}
	smtp, err := mail.NewSMTP(mail.SMTPConfig{Host: c.Host, Port: c.Port, Username: c.Username, Password: c.Password,
		From: c.From, Security: c.Security, Timeout: c.Timeout})
	if err != nil {
		s.log.Error("mail disabled: invalid SMTP settings", "err", err)
		return mail.LogSender{Log: s.log}, false
	}
	return smtp, true
}

func mailTimeout(c config.Mail) time.Duration {
	if c.Timeout <= 0 {
		return 15 * time.Second
	}
	return c.Timeout
}

// applyMail switches to new mail settings (admin settings).
func (s *Server) applyMail(c config.Mail) {
	if s.mailer.injected {
		return
	}
	sender, ok := s.mailSender(c)
	s.mailer.outbox.SetSender(sender, mailTimeout(c))
	s.mailer.enabled.Store(ok)
}

// FlushMail waits for background e-mail work and deliveries (shutdown and
// tests). It reports whether everything finished in time.
func (s *Server) FlushMail(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	done := make(chan struct{})
	go func() { s.mailer.pending.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
		return false
	}
	return s.mailer.outbox.Wait(time.Until(deadline))
}

// background runs f after the response, with a bounded number of jobs in
// flight. Work is dropped (and logged) when the server is saturated.
func (s *Server) background(name string, f func(ctx context.Context)) {
	select {
	case s.mailer.slots <- struct{}{}:
	default:
		s.log.Warn("background job dropped: too many in flight", "job", name)
		return
	}
	s.mailer.pending.Add(1)
	go func() {
		defer func() { <-s.mailer.slots; s.mailer.pending.Done() }()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		f(ctx)
	}()
}

func (s *Server) passwordResetEnabled() bool {
	return s.mailer.enabled.Load() && s.cfg().Auth.LocalEnabled
}

// link builds an absolute link from server.public_url.
func (s *Server) link(path string) string {
	return strings.TrimRight(s.cfg().Server.PublicURL, "/") + path
}

func mailLang(l string) string {
	if validLang(l) {
		return l
	}
	return "en"
}

// issueToken replaces the user's outstanding tokens of the purpose with a
// new one and returns the secret to put in the link.
func (s *Server) issueToken(ctx context.Context, u *store.User, purpose string, ttl time.Duration) (string, error) {
	if err := s.store.DeleteUserTokens(ctx, u.ID, purpose); err != nil {
		return "", err
	}
	token, selector, hash := auth.NewOneTimeToken()
	now := s.now()
	t := &store.UserToken{ID: selector, UserID: u.ID, Purpose: purpose, VerifierHash: hash, CreatedAt: now.UnixMilli(), ExpiresAt: now.Add(ttl).UnixMilli()}
	if err := s.store.CreateUserToken(ctx, t); err != nil {
		return "", err
	}
	return token, nil
}

// handleForgotPassword starts a password reset. The answer is the same
// whether or not the address has an account, and all lookups and the
// e-mail happen after the response, so neither content nor timing tells
// them apart.
func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	if !s.passwordResetEnabled() {
		writeErr(w, http.StatusNotFound, "disabled", "password reset by e-mail is not available")
		return
	}
	if s.d().lim.forgot != nil && !s.d().lim.forgot.Allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many attempts, wait a moment")
		return
	}
	if !s.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Language string `json:"language"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	email := store.NormalizeEmail(textutil.Line(in.Email, 320))
	if !validEmail(email) {
		s.fail(w, r, &model.ValidationError{Field: "email", Message: "enter a valid e-mail address"})
		return
	}
	lang := mailLang(in.Language)
	rc := r.Clone(context.WithoutCancel(r.Context()))
	if s.forgotAddr.Allow(email) {
		s.background("password_forgot", func(ctx context.Context) { s.sendReset(ctx, rc, email, lang) })
	} else {
		s.audit(r.Context(), r, email, "auth.password_forgot", "user", "", "rate_limited", nil)
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (s *Server) sendReset(ctx context.Context, r *http.Request, email, lang string) {
	u, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Error("password reset lookup failed", "err", err)
		}
		s.audit(ctx, r, email, "auth.password_forgot", "user", "", "unknown_account", nil)
		return
	}
	// Single sign-on accounts have no password to reset.
	if u.Disabled || (u.PasswordHash == "" && u.OIDCSubject != "") {
		s.audit(ctx, r, email, "auth.password_forgot", "user", u.ID, "ignored", map[string]any{"disabled": u.Disabled})
		return
	}
	ttl := s.cfg().Auth.PasswordResetTTL
	token, err := s.issueToken(ctx, u, store.TokenPasswordReset, ttl)
	if err != nil {
		s.log.Error("password reset token failed", "err", err)
		return
	}
	msg := mail.Render(mail.KindReset, lang, mail.Data{Product: s.cfg().Branding.ProductName, Email: u.Email,
		Link: s.link("/reset-password#token=" + token), Minutes: int(ttl / time.Minute)})
	msg.To = u.Email
	s.mailer.outbox.Enqueue(msg)
	s.audit(ctx, r, email, "auth.password_forgot", "user", u.ID, "success", nil)
}

var errInvalidToken = errors.New("invalid token")

// handleResetPassword sets a new password with a one-time link from a
// reset or invitation e-mail.
func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	if !s.cfg().Auth.LocalEnabled {
		writeErr(w, http.StatusNotFound, "disabled", "password login is disabled")
		return
	}
	if s.d().lim.forgot != nil && !s.d().lim.forgot.Allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many attempts, wait a moment")
		return
	}
	if !s.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
		return
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decode(w, r, 2048, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	t, u, err := s.checkToken(r.Context(), in.Token)
	if err != nil {
		if !errors.Is(err, errInvalidToken) {
			s.fail(w, r, err)
			return
		}
		s.audit(r.Context(), r, "", "auth.password_reset", "user", "", "failure", nil)
		writeErr(w, http.StatusBadRequest, "invalid_token", "this link is invalid, already used or expired")
		return
	}
	// Check the policy before consuming the token, so a rejected password
	// does not burn the link.
	if err := auth.CheckPolicy(in.Password, s.cfg().Auth.PasswordMinLength); err != nil {
		s.fail(w, r, err)
		return
	}
	h, err := auth.HashPassword(in.Password)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Exactly one concurrent request wins the token.
	if err := s.store.ConsumeUserToken(r.Context(), t.ID, s.now().UnixMilli()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "invalid_token", "this link is invalid, already used or expired")
			return
		}
		s.fail(w, r, err)
		return
	}
	u.PasswordHash, u.FailedLogins, u.LockedUntil = h, 0, 0
	if err := s.store.UpdateUser(r.Context(), u); err != nil {
		s.fail(w, r, err)
		return
	}
	// A reset ends every session and invalidates every other link.
	_ = s.store.DeleteUserSessions(r.Context(), u.ID)
	_ = s.store.DeleteUserTokens(r.Context(), u.ID, "")
	action := "auth.password_reset"
	if t.Purpose == store.TokenInvite {
		action = "auth.invite_accept"
	}
	s.audit(r.Context(), r, u.Email, action, "user", u.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// checkToken validates a presented token without consuming it.
func (s *Server) checkToken(ctx context.Context, token string) (*store.UserToken, *store.User, error) {
	sel, ver, ok := auth.SplitOneTimeToken(token)
	if !ok {
		return nil, nil, errInvalidToken
	}
	t, err := s.store.GetUserToken(ctx, sel)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, errInvalidToken
	}
	if err != nil {
		return nil, nil, err
	}
	if !auth.VerifierMatches(t.VerifierHash, ver) || t.UsedAt != 0 || t.ExpiresAt <= s.now().UnixMilli() {
		return nil, nil, errInvalidToken
	}
	u, err := s.store.GetUser(ctx, t.UserID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && u.Disabled) {
		return nil, nil, errInvalidToken
	}
	if err != nil {
		return nil, nil, err
	}
	return t, u, nil
}

// sendInvite e-mails a set-password link to a new (or not yet activated)
// account.
func (s *Server) sendInvite(ctx context.Context, r *http.Request, u *store.User, lang string) error {
	ttl := s.cfg().Auth.InviteTTL
	token, err := s.issueToken(ctx, u, store.TokenInvite, ttl)
	if err != nil {
		return err
	}
	inviter := principalFrom(r.Context()).user
	name := inviter.Name
	if name == "" {
		name = inviter.Email
	}
	msg := mail.Render(mail.KindInvite, mailLang(lang), mail.Data{Product: s.cfg().Branding.ProductName, Email: u.Email,
		Link: s.link("/reset-password#invite=1&token=" + token), Hours: int(ttl / time.Hour), Inviter: name})
	msg.To = u.Email
	if !s.mailer.outbox.Enqueue(msg) {
		return errMailQueue
	}
	return nil
}

var errMailQueue = errors.New("mail queue full")

// handleInviteUser (re)sends an invitation to set a password.
func (s *Server) handleInviteUser(w http.ResponseWriter, r *http.Request) {
	if !s.passwordResetEnabled() {
		writeErr(w, http.StatusConflict, "mail_disabled", "e-mail is not configured")
		return
	}
	var in struct {
		Language string `json:"language"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	u, ok := s.scopedUser(w, r, auth.UserInvite)
	if !ok {
		return
	}
	if u.Disabled {
		writeErr(w, http.StatusConflict, "disabled", "enable the account first")
		return
	}
	if err := s.sendInvite(r.Context(), r, u, in.Language); err != nil {
		s.mailFail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "user.invite", "user", u.ID, "success", map[string]any{"email": u.Email})
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
}

func (s *Server) mailFail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errMailQueue) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusServiceUnavailable, "busy", "too many e-mails are being sent, try again shortly")
		return
	}
	s.fail(w, r, err)
}

func (s *Server) purgeTokens(ctx context.Context) {
	if n, err := s.store.PurgeUserTokens(ctx, s.now().UnixMilli()); err != nil {
		s.log.Error("purging e-mail links failed", "err", err)
	} else if n > 0 {
		s.log.Info("purged expired e-mail links", "count", n)
	}
}

// Package server wires configuration, storage, authentication, the live
// engine and the embedded web UI into an HTTP server.
package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/audit"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

// Server is the Plenum HTTP application.
type Server struct {
	cfg      *config.Config
	log      *slog.Logger
	store    *store.Store
	engine   *live.Engine
	auditLog *audit.Logger
	sealer   *auth.Sealer
	web      fs.FS
	trusted  []*net.IPNet
	metrics  *httpMetrics
	started  time.Time
	ready    atomic.Bool

	oidcMu sync.Mutex
	oidc   *auth.OIDCProvider

	loginLimiter    *limiter
	joinLimiter     *limiter
	submitLimiter   *limiter
	apiLimiter      *limiter
	streamLimiter   *limiter
	codeMissLimiter *limiter

	totpMu   sync.Mutex
	totpSeen map[string]int64

	handler http.Handler
	bgWG    sync.WaitGroup
	bgStop  chan struct{}
}

func auditEvent(actorID, actor, action, tt, tid, ip, outcome string, d map[string]any) audit.Event {
	return audit.Event{ActorID: actorID, Actor: actor, Action: action, TargetType: tt, TargetID: tid, IP: ip, Outcome: outcome, Details: d}
}

// New builds a server. web may be nil (API only).
func New(ctx context.Context, cfg *config.Config, log *slog.Logger, st *store.Store, web fs.FS) (*Server, error) {
	s := &Server{
		cfg: cfg, log: log, store: st, web: web, metrics: newHTTPMetrics(), started: time.Now(),
		loginLimiter:    newLimiter(cfg.Limits.LoginPerMinute, cfg.Limits.LoginPerMinute),
		joinLimiter:     newLimiter(cfg.Limits.JoinPerMinute, cfg.Limits.JoinPerMinute),
		submitLimiter:   newLimiter(cfg.Limits.SubmitPerMinute, cfg.Limits.SubmitPerMinute/4+10),
		apiLimiter:      newLimiter(cfg.Limits.APIPerMinute, cfg.Limits.APIPerMinute/2+20),
		streamLimiter:   newLimiter(cfg.Limits.JoinPerMinute*4, cfg.Limits.JoinPerMinute*2),
		codeMissLimiter: newLimiter(cfg.Limits.CodeMissesPerMinute, cfg.Limits.CodeMissesPerMinute),
		bgStop:          make(chan struct{}),
	}
	for _, c := range cfg.Server.TrustedProxies {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			return nil, err
		}
		s.trusted = append(s.trusted, n)
	}
	key := cfg.Auth.MFA.EncryptionKey
	if key == "" {
		var err error
		if key, err = loadOrCreateKey(cfg.Storage.DataDir); err != nil {
			return nil, err
		}
	}
	sealer, err := auth.NewSealer(key)
	if err != nil {
		return nil, err
	}
	s.sealer = sealer
	s.auditLog = audit.New(st, log, cfg.Audit.Enabled, cfg.Audit.HashChain, cfg.Audit.LogToStdout)
	s.engine = live.NewEngine(st, log, cfg.Live)
	if err := s.seedThemes(ctx); err != nil {
		s.engine.Close()
		return nil, err
	}
	if err := s.bootstrapAdmin(ctx); err != nil {
		s.engine.Close()
		return nil, err
	}
	if cfg.Auth.OIDC.Enabled {
		if _, err := s.oidcProvider(ctx); err != nil {
			// Degrade gracefully: local login keeps working; discovery is retried on demand.
			log.Warn("OIDC discovery failed; will retry on first SSO login", "err", err)
		}
	}
	s.handler = s.routes()
	s.ready.Store(true)
	return s, nil
}

// Handler returns the root HTTP handler (used by tests).
func (s *Server) Handler() http.Handler { return s.handler }

// Engine exposes the live engine (used by tests and the CLI).
func (s *Server) Engine() *live.Engine { return s.engine }

func (s *Server) oidcProvider(ctx context.Context) (*auth.OIDCProvider, error) {
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	if s.oidc != nil {
		return s.oidc, nil
	}
	p, err := auth.NewOIDCProvider(ctx, s.cfg.Auth.OIDC)
	if err != nil {
		return nil, err
	}
	s.oidc = p
	return p, nil
}

// loadOrCreateKey keeps a random at-rest encryption key in the data dir.
func loadOrCreateKey(dataDir string) (string, error) {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return "", err
	}
	p := filepath.Join(dataDir, "secret.key")
	if b, err := os.ReadFile(p); err == nil {
		k := strings.TrimSpace(string(b))
		if len(k) >= 32 {
			return k, nil
		}
		return "", fmt.Errorf("%s is too short", p)
	}
	k := auth.RandomToken(48)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.WriteString(k + "\n"); err != nil {
		return "", err
	}
	return k, nil
}

// seedThemes stores built-in themes with deterministic IDs and refreshes them on upgrade.
func (s *Server) seedThemes(ctx context.Context) error {
	for _, key := range slides.BuiltinThemeOrder {
		bt := slides.BuiltinThemes[key]
		cfg, err := json.Marshal(bt.Config)
		if err != nil {
			return err
		}
		id := "builtin-" + key
		if t, err := s.store.ThemeByID(ctx, id); err == nil {
			if string(t.Config) != string(cfg) || t.Name != bt.Name {
				t.Config, t.Name = cfg, bt.Name
				if err := s.store.UpdateTheme(ctx, t); err != nil {
					return err
				}
			}
			continue
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err := s.store.CreateTheme(ctx, &store.Theme{ID: id, Name: bt.Name, Config: cfg}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) bootstrapAdmin(ctx context.Context) error {
	b := s.cfg.Auth.Bootstrap
	if b.AdminEmail == "" || b.AdminPassword == "" {
		return nil
	}
	n, err := s.store.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	if err := auth.CheckPasswordPolicy(b.AdminPassword, s.cfg.Auth.PasswordMinLength); err != nil {
		return fmt.Errorf("bootstrap admin password: %w", err)
	}
	h, err := auth.HashPassword(b.AdminPassword)
	if err != nil {
		return err
	}
	u := &store.User{Email: b.AdminEmail, Name: "Administrator", Role: "admin", PasswordHash: h}
	if err := s.store.CreateUser(ctx, u); err != nil {
		return err
	}
	s.log.Info("bootstrap admin created", "email", u.Email)
	_ = s.auditLog.Record(ctx, audit.Event{Action: "user.bootstrap", TargetType: "user", TargetID: u.ID, Actor: "system"})
	return nil
}

// Listen binds the configured address (done before privilege drop/sandbox).
func (s *Server) Listen() (net.Listener, error) {
	return net.Listen("tcp", s.cfg.Server.Listen)
}

// Serve runs until ctx is cancelled, then shuts down gracefully.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       s.cfg.Server.ReadTimeout,
		WriteTimeout:      s.cfg.Server.WriteTimeout,
		IdleTimeout:       s.cfg.Server.IdleTimeout,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(s.log.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	if s.cfg.Server.TLSCert != "" {
		srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256}}
	}
	s.startBackground()
	errCh := make(chan error, 1)
	go func() {
		var err error
		if s.cfg.Server.TLSCert != "" {
			err = srv.ServeTLS(ln, s.cfg.Server.TLSCert, s.cfg.Server.TLSKey)
		} else {
			err = srv.Serve(ln)
		}
		if !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	s.log.Info("plenum listening", "addr", ln.Addr().String(), "tls", s.cfg.Server.TLSCert != "")
	select {
	case <-ctx.Done():
	case err := <-errCh:
		return err
	}
	s.ready.Store(false)
	s.log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), s.cfg.Server.ShutdownTimeout)
	defer cancel()
	err := srv.Shutdown(sctx)
	s.Close()
	return err
}

// Close stops background jobs and flushes the live engine.
func (s *Server) Close() {
	select {
	case <-s.bgStop:
	default:
		close(s.bgStop)
	}
	s.bgWG.Wait()
	s.engine.Close()
}

// startBackground runs periodic maintenance: session purge, retention, GC.
func (s *Server) startBackground() {
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		t := time.NewTicker(5 * time.Minute)
		defer t.Stop()
		s.maintenance()
		for {
			select {
			case <-s.bgStop:
				return
			case <-t.C:
				s.maintenance()
			}
		}
	}()
}

func (s *Server) maintenance() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	now := time.Now()
	if n, err := s.store.PurgeExpiredSessions(ctx, now.UnixMilli(), now.Add(-s.cfg.Auth.SessionIdleTTL).UnixMilli()); err == nil && n > 0 {
		s.log.Info("purged login sessions", "count", n)
	}
	s.engine.ExpireStale(ctx)
	if r := s.cfg.Live.ResultsRetention; r > 0 {
		if n, err := s.store.PurgeEndedSessions(ctx, now.Add(-r).UnixMilli()); err == nil && n > 0 {
			s.log.Info("retention: deleted ended sessions", "count", n)
			_ = s.auditLog.Record(ctx, audit.Event{Actor: "system", Action: "retention.sessions", Details: map[string]any{"deleted": n}})
		}
	}
	if r := s.cfg.Audit.Retention; r > 0 {
		if n, err := s.store.PurgeAudit(ctx, now.Add(-r).UnixMilli()); err == nil && n > 0 {
			s.log.Info("retention: purged audit entries", "count", n)
		}
	}
	for _, l := range []*limiter{s.loginLimiter, s.joinLimiter, s.submitLimiter, s.apiLimiter, s.streamLimiter, s.codeMissLimiter} {
		l.gc()
	}
}

// NewLogger builds the configured slog logger.
func NewLogger(c config.Logging) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slogLevel(c.Level)}
	if c.Format == "text" {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, opts))
}

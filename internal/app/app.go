// Package app wires configuration, storage, the realtime engine, the HTTP
// server and sandboxing together, and implements the command line.
package app

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rom/plenum/examples"
	integrationsrc "github.com/rom/plenum/integrations"
	"github.com/rom/plenum/internal/auditchain"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/buildinfo"
	"github.com/rom/plenum/internal/certreload"
	"github.com/rom/plenum/internal/cluster/bus"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/harden"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/redis"
	"github.com/rom/plenum/internal/server"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/web"
)

const usage = `Plenum — live polls, quizzes, word clouds and Q&A.

Usage:
  plenum [serve] [-config FILE] [-dev] [-listen HOST:PORT | -address HOST -port N] [-public-url URL]
                                         run the server (default)
  plenum user add -email E -role R [-name N] [-password-file F]
  plenum user list
  plenum migrate                         apply database migrations and exit
  plenum audit verify FILE [-pubkey KEY] verify a signed audit export (hash chain + Ed25519 signature)
  plenum audit keygen -out FILE          create an Ed25519 audit signing key (FILE.pub holds the public key)
  plenum config check  [listen flags]    validate the configuration and exit
  plenum config print  [listen flags]    print the effective configuration (secrets redacted)
  plenum settings list                   list the settings changed in the admin interface
  plenum settings reset [KEY...]         drop admin-interface changes (all, or the keys named)
                                         so the configuration file applies again
  plenum healthcheck [-url URL] [-address HOST] [-port N]
                                         exit 0 if the server answers /healthz
  plenum version [-json]                 print version, source commit, build date and Go toolchain

Listen flags override server.listen and server.public_url from the config
file: -listen 0.0.0.0:8080, or -address 0.0.0.0 and/or -port 9000. When only
the port changes and public_url points at localhost, it follows the new port.

The configuration file defaults to $PLENUM_CONFIG, else ./plenum.yaml if it
exists, else built-in development defaults.
`

// Main runs the command line and returns the process exit code.
func Main(args []string, version string, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 {
		switch a := args[0]; {
		case a == "-h" || a == "--help" || a == "-help" || a == "--version" || a == "-version":
			cmd, args = strings.TrimLeft(a, "-"), args[1:]
		case !strings.HasPrefix(a, "-"):
			cmd, args = a, args[1:]
		}
	}
	var err error
	switch cmd {
	case "serve":
		err = cmdServe(args, version, stdout, stderr)
	case "user":
		err = cmdUser(args, stdout, stderr)
	case "migrate":
		err = cmdMigrate(args, stdout, stderr)
	case "audit":
		err = cmdAudit(args, stdout, stderr)
	case "config":
		err = cmdConfig(args, stdout, stderr)
	case "settings":
		err = cmdSettings(args, stdout, stderr)
	case "healthcheck":
		err = cmdHealthcheck(args, stdout, stderr)
	case "version":
		err = cmdVersion(args, version, stdout, stderr)
	case "help", "h":
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(stderr, "plenum:", err)
		return 1
	}
	return 0
}

func configPath(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if v := os.Getenv("PLENUM_CONFIG"); v != "" {
		return v
	}
	if _, err := os.Stat("plenum.yaml"); err == nil {
		return "plenum.yaml"
	}
	return ""
}

func newFlags(name string, stderr io.Writer) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfg := fs.String("config", "", "path to the YAML configuration file")
	return fs, cfg
}

func loadConfig(path string) (*config.Config, error) {
	return config.Load(configPath(path))
}

// addListenFlags registers -listen, -address, -port and -public-url and
// returns a function that reads them after fs.Parse. Flags override
// server.listen / server.public_url from the configuration file.
func addListenFlags(fs *flag.FlagSet) func() config.ListenOverride {
	listen := fs.String("listen", "", "listen address as host:port, e.g. 0.0.0.0:8080 or [::]:8443 (overrides server.listen)")
	address := fs.String("address", "", "IP address or host name to listen on, e.g. 0.0.0.0 or :: (keeps the configured port)")
	port := fs.Int("port", 0, "TCP port to listen on, 0 picks a free port (keeps the configured address)")
	publicURL := fs.String("public-url", "", "public URL used in join links and QR codes (overrides server.public_url)")
	return func() config.ListenOverride {
		o := config.ListenOverride{Listen: *listen, Address: *address, PublicURL: *publicURL}
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "port" {
				p := *port
				o.Port = &p
			}
		})
		return o
	}
}

// loadConfigWith loads the configuration and applies listen overrides.
func loadConfigWith(path string, o config.ListenOverride) (*config.Config, error) {
	cfg, err := loadConfig(path)
	if err != nil {
		return nil, err
	}
	if err := cfg.ApplyListen(o); err != nil {
		return nil, err
	}
	return cfg, nil
}

// NewLogger builds the structured logger.
func NewLogger(c config.Logging, w io.Writer) *slog.Logger {
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(c.Level))
	opts := &slog.HandlerOptions{Level: lvl}
	if c.Format == "text" {
		return slog.New(slog.NewTextHandler(w, opts))
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}

func openStore(ctx context.Context, cfg *config.Config) (*store.Store, error) {
	if cfg.Database.Driver == "sqlite" {
		if d := sqliteDir(cfg.Database.DSN); d != "" {
			if err := os.MkdirAll(d, 0o750); err != nil {
				return nil, fmt.Errorf("database directory: %w", err)
			}
		}
	}
	return store.Open(ctx, cfg.Database.Driver, cfg.Database.DSN, store.Options{
		MaxOpenConns: cfg.Database.MaxOpenConns, MaxIdleConns: cfg.Database.MaxIdleConns, ConnMaxLifetime: cfg.Database.ConnMaxLifetime,
		// Durable receipts promise that a "saved" answer survives a crash.
		SyncFull: cfg.Live.Durability != "fast"})
}

// sqliteDir returns the directory of a SQLite DSN ("file:data/x.db?...").
func sqliteDir(dsn string) string {
	p := strings.TrimPrefix(dsn, "file:")
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	if p == "" || p == ":memory:" {
		return ""
	}
	return filepath.Dir(p)
}

// Templates converts the embedded examples into server templates.
func Templates() ([]server.Template, error) {
	ex, err := examples.Load()
	if err != nil {
		return nil, err
	}
	out := make([]server.Template, 0, len(ex))
	for _, e := range ex {
		out = append(out, server.Template{ID: e.ID, Presentation: e.Presentation})
	}
	return out, nil
}

// bootstrap creates the first administrator if the user table is empty.
func bootstrap(ctx context.Context, cfg *config.Config, st *store.Store, dev bool, log *slog.Logger, stdout io.Writer) error {
	n, err := st.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	b := cfg.Auth.BootstrapAdmin
	switch {
	case b.Email != "":
		if _, err := server.CreateUser(ctx, st, cfg.Auth.PasswordMinLength, server.NewUserInput(b.Email, "Administrator", auth.RoleAdmin, b.Password)); err != nil {
			return fmt.Errorf("bootstrap admin: %w", err)
		}
		log.Info("created bootstrap administrator", "email", b.Email)
	case dev:
		pw := auth.RandomToken(12)
		if _, err := server.CreateUser(ctx, st, cfg.Auth.PasswordMinLength, server.NewUserInput("admin@localhost", "Administrator", auth.RoleAdmin, pw)); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "\n  Development admin created:\n    e-mail:   admin@localhost\n    password: %s\n\n", pw)
	default:
		log.Warn("no users exist yet: create one with `plenum user add -email you@example.com -role admin` or set auth.bootstrap_admin")
	}
	return nil
}

// sdNotify implements the systemd readiness protocol without dependencies.
func sdNotify(state string) {
	sock := os.Getenv("NOTIFY_SOCKET")
	if sock == "" {
		return
	}
	if strings.HasPrefix(sock, "@") {
		sock = "\x00" + sock[1:]
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: sock, Net: "unixgram"})
	if err != nil {
		return
	}
	defer c.Close()
	_, _ = c.Write([]byte(state))
}

// Runtime is a fully wired server, used by serve and by tests.
type Runtime struct {
	Config  *config.Config
	Store   *store.Store
	Live    *live.Manager
	Server  *server.Server
	Log     *slog.Logger
	Version string
	// Bus connects the nodes in cluster mode (nil on a single node).
	Bus bus.Bus
	// RateLimits keeps rate-limit buckets in Redis (nil unless
	// rate_limit.shared).
	RateLimits *ratelimit.Shared
	// rlRedis is the rate-limit Redis client when it is not the bus's.
	rlRedis *redis.Client
}

// Build wires all components from a configuration (used by tests; the
// admin settings stored in the database are laid over it).
func Build(ctx context.Context, cfg *config.Config, version string, logOut io.Writer) (*Runtime, error) {
	return build(ctx, config.SourceOf(cfg), cfg, version, logOut)
}

// BuildSource wires all components from a configuration file: it opens
// the database the file names, lays the admin settings stored there over
// the file (Admin → Settings) and starts with the result.
func BuildSource(ctx context.Context, src *config.Source, version string, logOut io.Writer) (*Runtime, error) {
	fileCfg, err := src.Build(nil)
	if err != nil {
		return nil, err
	}
	return build(ctx, src, fileCfg, version, logOut)
}

// build wires the components; fileCfg is src without admin settings.
func build(ctx context.Context, src *config.Source, fileCfg *config.Config, version string, logOut io.Writer) (*Runtime, error) {
	if err := os.MkdirAll(fileCfg.Hardening.DataDir, 0o750); err != nil {
		return nil, fmt.Errorf("data dir: %w", err)
	}
	secret, err := auth.LoadOrCreateSecret(fileCfg.Auth.SecretKey, fileCfg.Hardening.DataDir)
	if err != nil {
		return nil, fmt.Errorf("secret: %w", err)
	}
	st, err := openStore(ctx, fileCfg)
	if err != nil {
		return nil, err
	}
	cfg, settingsVersion, warnings, err := effectiveConfig(ctx, src, fileCfg, st, secret)
	if err != nil {
		st.Close()
		return nil, err
	}
	log := NewLogger(cfg.Logging, logOut)
	for _, w := range warnings {
		log.Error(w.msg, w.args...)
	}
	auditKey, generated, err := auditchain.LoadKey(cfg.Compliance.Audit.SigningKeyFile, cfg.Compliance.Audit.GenerateSigningKey)
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("compliance.audit.signing_key_file: %w", err)
	}
	if generated {
		log.Warn("generated a new audit signing key; keep a copy of the public key outside this server",
			"file", cfg.Compliance.Audit.SigningKeyFile, "public_key", cfg.Compliance.Audit.SigningKeyFile+".pub")
	}
	tpls, err := Templates()
	if err != nil {
		st.Close()
		return nil, err
	}
	filter := moderation.New(cfg.Moderation.ExtraWords, cfg.Moderation.AllowWords)
	var (
		cl *live.ClusterConfig
		bs bus.Bus
	)
	if c := cfg.Cluster; c.Enabled {
		bs, err = bus.Open(bus.Options{Kind: c.Bus.Kind, URL: c.Bus.URL, Username: c.Bus.Username, Password: c.Bus.Password,
			CAFile: c.Bus.CAFile, Name: "plenum-" + c.NodeID})
		if err != nil {
			st.Close()
			return nil, fmt.Errorf("cluster.bus: %w", err)
		}
		if err := bus.WaitHealthy(bs, 10*time.Second); err != nil {
			log.Warn("cluster bus not reachable yet; readiness stays down until it is", "err", err)
		}
		cl = &live.ClusterConfig{NodeID: c.NodeID, Addr: c.AdvertiseURL, LeaseTTL: c.LeaseTTL, Leases: st, Bus: bs,
			Key: bus.DeriveKey(secret)}
		log.Info("cluster mode", "node", c.NodeID, "advertise_url", c.AdvertiseURL, "bus", c.Bus.Kind, "lease_ttl", c.LeaseTTL.String())
	}
	rls, rlRedis, err := openSharedRateLimits(ctx, cfg, bs, secret, log)
	if err != nil {
		if bs != nil {
			bs.Close()
		}
		st.Close()
		return nil, err
	}
	lm := live.NewManager(live.Config{
		BroadcastInterval: cfg.Live.BroadcastInterval, HeartbeatInterval: cfg.Live.HeartbeatInterval,
		PersistInterval: cfg.Live.PersistInterval, IdleUnloadAfter: cfg.Live.IdleUnloadAfter,
		MaxParticipants: cfg.Live.MaxParticipants, MaxOpenTextPerSlide: cfg.Live.MaxOpenTextPerSlide,
		MaxQuestionsPerSession: cfg.Live.MaxQuestionsPerSession, ProfanityMode: moderation.Mode(cfg.Moderation.ProfanityFilter),
		Durability: live.Durability(cfg.Live.Durability), CommitDelay: commitDelay(cfg.Live.CommitDelay), CommitTimeout: cfg.Live.CommitTimeout,
		Cluster: cl, MinGroup: cfg.Privacy.BreakdownMinGroupSize,
	}, st, filter, log)
	srv := server.New(server.Deps{Config: cfg, Source: src, SettingsVersion: settingsVersion, Store: st, Live: lm, Log: log, Secret: secret, Web: web.FS(), Templates: tpls, Version: version,
		Integrations: integrationsrc.FS(), AuditKey: auditKey, RateLimits: rls})
	err = srv.SSOError()
	if err == nil {
		err = srv.ClusterError()
	}
	if err != nil {
		lm.Close()
		if bs != nil {
			bs.Close()
		}
		if rlRedis != nil {
			rlRedis.Close()
		}
		st.Close()
		return nil, err
	}
	return &Runtime{Config: cfg, Store: st, Live: lm, Server: srv, Log: log, Version: version, Bus: bs,
		RateLimits: rls, rlRedis: rlRedis}, nil
}

type startWarning struct {
	msg  string
	args []any
}

// effectiveConfig lays the stored admin settings over the file. A stored
// set that is not valid with this file (or with this node's secret) does
// not stop the server: it starts with the file's values for the keys
// concerned and says so; an administrator fixes the set in the admin
// interface or with "plenum settings reset".
func effectiveConfig(ctx context.Context, src *config.Source, fileCfg *config.Config, st *store.Store, secret []byte) (*config.Config, int64, []startWarning, error) {
	ov, o, skipped, err := server.LoadOverlay(ctx, st, secret)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("admin settings: %w", err)
	}
	var warns []startWarning
	for _, k := range skipped {
		warns = append(warns, startWarning{"admin setting cannot be decrypted (was the server secret changed?); using the file value", []any{"key", k}})
	}
	if len(ov) == 0 {
		return fileCfg, o.Version, warns, nil
	}
	cfg, err := src.Build(ov)
	if err != nil {
		warns = append(warns, startWarning{"admin settings are not valid with this configuration file; starting with the file alone (fix them in Admin → Settings or run \"plenum settings reset\")",
			[]any{"version", o.Version, "err", err}})
		cfg = fileCfg
	}
	return cfg, o.Version, warns, nil
}

// openSharedRateLimits connects the shared rate limits (rate_limit.shared).
// It reuses the cluster bus's Redis connection pool when the settings are
// the same; otherwise it opens a client of its own (returned for Close).
// An unreachable Redis is not fatal: the limiters use node-local buckets
// until it answers.
func openSharedRateLimits(ctx context.Context, cfg *config.Config, bs bus.Bus, secret []byte, log *slog.Logger) (*ratelimit.Shared, *redis.Client, error) {
	if !cfg.RateLimit.Enabled || !cfg.RateLimit.Shared {
		return nil, nil, nil
	}
	rc, fromBus := cfg.SharedRateLimitRedis()
	b := cfg.Cluster.Bus
	var c, owned *redis.Client
	if rb, ok := bs.(*bus.Redis); ok && (fromBus || (rc.URL == b.URL && rc.Username == b.Username && rc.Password == b.Password && rc.CAFile == b.CAFile)) {
		c = rb.Client()
	} else {
		var err error
		owned, err = redis.New(redis.Options{URL: rc.URL, Username: rc.Username, Password: rc.Password, CAFile: rc.CAFile, PoolSize: 16})
		if err != nil {
			return nil, nil, fmt.Errorf("rate_limit.redis: %w", err)
		}
		c = owned
	}
	s := ratelimit.NewShared(ratelimit.SharedOptions{Client: c, Secret: secret, Log: log})
	pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := s.Ping(pctx); err != nil {
		log.Warn("shared rate limits: Redis not reachable yet; using node-local limits until it is", "err", err)
	} else {
		log.Info("shared rate limits", "redis", "up", "shared_with_bus", owned == nil)
	}
	return s, owned, nil
}

// Close releases resources (flushing pending writes first).
func (rt *Runtime) Close() {
	rt.Server.FlushMail(10 * time.Second)
	rt.Server.CloseRehearsals()
	rt.Live.Close()
	if rt.Bus != nil {
		rt.Bus.Close()
	}
	if rt.rlRedis != nil {
		rt.rlRedis.Close()
	}
	rt.Store.Close()
}

func cmdServe(args []string, version string, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("serve", stderr)
	dev := fs.Bool("dev", false, "development mode: create an admin account with a random password if none exists")
	listen := addListenFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	src, err := config.LoadSource(configPath(*cfgPath))
	if err != nil {
		return err
	}
	src.SetListen(listen())
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	rt, err := BuildSource(ctx, src, version, stderr)
	if err != nil {
		return err
	}
	defer rt.Close()
	cfg := rt.Config
	if err := bootstrap(ctx, cfg, rt.Store, *dev, rt.Log, stdout); err != nil {
		return err
	}
	// Starter content is added in the background so a slow database does
	// not delay serving; it finishes (or is cancelled) before the store
	// closes, as this deferred wait runs before rt.Close.
	seeded := make(chan struct{})
	go func() {
		defer close(seeded)
		if err := rt.Server.SeedStarterCatalogue(ctx); err != nil && ctx.Err() == nil {
			// Not fatal: the catalogue works without it, and administrators
			// can add the starter content from the catalogue page.
			rt.Log.Warn("adding starter content to the catalogue failed", "err", err)
		}
	}()
	defer func() { <-seeded }()
	ln, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return err
	}
	var rl *certreload.Reloader
	if cfg.Server.TLS.CertFile != "" {
		// The pair is reloaded when a renewal replaces the files (and on
		// SIGHUP); a broken renewal keeps the pair being served.
		rl, err = certreload.New(certreload.Options{CertFile: cfg.Server.TLS.CertFile, KeyFile: cfg.Server.TLS.KeyFile,
			Interval: certReloadInterval, Log: rt.Log})
		if err != nil {
			ln.Close()
			return fmt.Errorf("tls: %w", err)
		}
		rt.Server.SetServedCert(rl)
		ln = tls.NewListener(ln, &tls.Config{GetCertificate: rl.GetCertificate, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}})
	}
	stopHUP := reloadOnHUP(ctx, rl, rt.Log)
	defer stopHUP()
	return Serve(ctx, rt, ln)
}

// certReloadInterval is how often the TLS files are looked at; tests
// shorten it.
var certReloadInterval = certreload.DefaultInterval

// reloadOnHUP reloads the TLS pair on SIGHUP (systemctl reload, or a
// renewal hook) until ctx ends or the returned stop is called. Without
// built-in TLS (rl nil) there is nothing to reload; SIGHUP is logged and
// ignored rather than stopping the server.
func reloadOnHUP(ctx context.Context, rl *certreload.Reloader, log *slog.Logger) (stop func()) {
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	quit, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-quit:
				return
			case <-hup:
				if rl == nil {
					log.Info("SIGHUP: nothing to reload (no built-in TLS); restart to apply configuration changes")
				} else if st := rl.Reload(); st.Pending == nil {
					log.Info("tls: reloaded on SIGHUP", "not_after", st.Leaf.NotAfter)
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			signal.Stop(hup)
			close(quit)
			<-done
		})
	}
}

// tlsReadPaths are the paths the sandbox must leave readable for the TLS
// pair to be reloaded: the directory of each file as configured (a
// renewal may replace the file or the symlink in it) and the directory of
// the file it currently leads to (certbot's archive/ directory, where the
// next renewal adds files).
func tlsReadPaths(files ...string) []string {
	var out []string
	for _, f := range files {
		if f == "" {
			continue
		}
		out = append(out, filepath.Dir(f))
		if r, err := filepath.EvalSymlinks(f); err == nil {
			out = append(out, filepath.Dir(r))
		}
	}
	return out
}

// Serve hardens the process and serves until ctx is cancelled.
func Serve(ctx context.Context, rt *Runtime, ln net.Listener) error {
	cfg := rt.Config
	rw := []string{cfg.Hardening.DataDir, os.TempDir()}
	if cfg.Database.Driver == "sqlite" {
		if d := sqliteDir(cfg.Database.DSN); d != "" {
			rw = append(rw, d)
		}
	}
	ro := cfg.Hardening.ReadOnlyPaths
	// SAML files are read after sandboxing: the metadata on every
	// metadata_refresh, and all of them when an administrator switches SAML
	// on in the admin interface. Only the file can name them.
	for _, f := range []string{cfg.Auth.SAML.IDPMetadataFile, cfg.Auth.SAML.SPCertFile, cfg.Auth.SAML.SPKeyFile} {
		if f != "" {
			ro = append(append([]string(nil), ro...), f)
		}
	}
	// The TLS pair is reloaded after sandboxing when a renewal replaces
	// it, so its directories stay readable (renewals add new files there).
	if t := cfg.Server.TLS; t.CertFile != "" {
		ro = append(append([]string(nil), ro...), tlsReadPaths(t.CertFile, t.KeyFile)...)
	}
	rep, err := harden.Apply(harden.Options{
		NoNewPrivs: cfg.Hardening.NoNewPrivs, DropCapabilities: cfg.Hardening.DropCapabilities,
		Landlock: harden.Mode(cfg.Hardening.Landlock), Seccomp: harden.Mode(cfg.Hardening.Seccomp),
		ReadOnly: ro, ReadWrite: append(rw, cfg.Hardening.ReadWritePaths...),
	})
	if err != nil {
		ln.Close()
		return err
	}
	rt.Server.SetHardening(rep)
	rt.Log.Info("sandbox", "landlock", rep.Landlock, "landlock_abi", rep.LandlockABI, "seccomp", rep.Seccomp,
		"no_new_privs", rep.NoNewPrivs, "capabilities_dropped", rep.CapabilitiesDrop, "warnings", rep.Warnings)

	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	hs := &http.Server{
		Handler:           rt.Server,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
		MaxHeaderBytes:    32 << 10,
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
		ErrorLog:          slog.NewLogLogger(rt.Log.Handler(), slog.LevelWarn),
	}
	mctx, cancelMaint := context.WithCancel(ctx)
	defer cancelMaint()
	go rt.Server.RunMaintenance(mctx)

	errc := make(chan error, 1)
	go func() { errc <- hs.Serve(ln) }()
	rt.Log.Info("plenum listening", "addr", ln.Addr().String(), "public_url", cfg.Server.PublicURL, "version", rt.Version,
		"database", cfg.Database.Driver, "cluster", cfg.Cluster.Enabled, "node", cfg.Cluster.NodeID)
	sdNotify("READY=1")
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sdNotify("STOPPING=1")
	rt.Log.Info("shutting down")
	// Cluster mode: hand sessions over first (save, release leases, close
	// streams without "bye") so clients reconnect to other nodes at once.
	rt.Live.Drain()
	cancelBase() // ends realtime streams so Shutdown can complete
	sctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := hs.Shutdown(sctx); err != nil {
		rt.Log.Warn("graceful shutdown incomplete", "err", err)
	}
	return nil
}

func cmdVersion(args []string, version string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	in := buildinfo.Get(version)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(in)
	}
	_, err := fmt.Fprint(stdout, in.String())
	return err
}

func cmdMigrate(args []string, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("migrate", stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	st, err := openStore(context.Background(), cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	v, err := st.SchemaVersion(context.Background())
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "database schema is at version %d\n", v)
	return nil
}

func cmdConfig(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("config: expected check or print")
	}
	sub := args[0]
	fs, cfgPath := newFlags("config "+sub, stderr)
	listen := addListenFlags(fs)
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	cfg, err := loadConfigWith(*cfgPath, listen())
	if err != nil {
		return err
	}
	switch sub {
	case "check":
		fmt.Fprintln(stdout, "configuration OK")
		return nil
	case "print":
		return printYAML(stdout, cfg.Redacted())
	}
	return fmt.Errorf("config: unknown subcommand %q", sub)
}

// cmdSettings manages the settings changed in the admin interface
// (Admin → Settings): the escape hatch when a change locks administrators
// out or keeps the server from working. Running servers pick a reset up
// within seconds.
func cmdSettings(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("settings: expected list or reset")
	}
	sub := args[0]
	fs, cfgPath := newFlags("settings "+sub, stderr)
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if sub != "list" && sub != "reset" {
		return fmt.Errorf("settings: unknown subcommand %q", sub)
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	o, err := st.GetConfigOverlay(ctx)
	if err != nil {
		return err
	}
	if sub == "list" {
		if len(o.Entries) == 0 {
			fmt.Fprintln(stdout, "no settings changed in the admin interface")
			return nil
		}
		for _, e := range o.Entries {
			v := e.Value
			if e.Secret {
				v = "(secret)"
			}
			fmt.Fprintf(stdout, "%s = %s\n", e.Name, v)
		}
		fmt.Fprintf(stdout, "version %d\n", o.Version)
		return nil
	}
	keys := fs.Args()
	for _, k := range keys {
		if !config.KnownPrefix(k) {
			return fmt.Errorf("settings reset: unknown key %q", k)
		}
	}
	var del []string
	for _, e := range o.Entries {
		if len(keys) == 0 || slices.ContainsFunc(keys, func(k string) bool { return e.Name == k || strings.HasPrefix(e.Name, k+".") }) {
			del = append(del, e.Name)
		}
	}
	if len(del) == 0 {
		fmt.Fprintln(stdout, "nothing to reset")
		return nil
	}
	v, err := st.UpdateConfigOverlay(ctx, store.AnyVersion, nil, del, "")
	if err != nil {
		return err
	}
	detail, _ := json.Marshal(map[string]any{"reset": del, "version": v, "via": "command line"})
	if err := st.AppendAudit(ctx, &store.AuditEvent{ID: model.NewID(), Actor: "plenum settings reset", Action: "settings.update",
		TargetType: "settings", Outcome: "success", Detail: string(detail)}); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "reset %s (version %d); running servers apply it within seconds, restart-only keys at their next restart\n", strings.Join(del, ", "), v)
	return nil
}

func cmdUser(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("user: expected add or list")
	}
	sub := args[0]
	fs, cfgPath := newFlags("user "+sub, stderr)
	email := fs.String("email", "", "e-mail address")
	name := fs.String("name", "", "display name")
	role := fs.String("role", "presenter", "role: admin, presenter or analyst")
	pwFile := fs.String("password-file", "", "file containing the password (default: read PLENUM_PASSWORD, else generate)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	switch sub {
	case "add":
		pw := os.Getenv("PLENUM_PASSWORD")
		generated := false
		if *pwFile != "" {
			b, err := os.ReadFile(*pwFile)
			if err != nil {
				return err
			}
			pw = strings.TrimSpace(string(b))
		}
		if pw == "" {
			pw, generated = auth.RandomToken(15), true
		}
		u, err := server.CreateUser(ctx, st, cfg.Auth.PasswordMinLength, server.NewUserInput(*email, *name, *role, pw))
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "created %s (%s)\n", u.Email, u.Role)
		if generated {
			fmt.Fprintf(stdout, "password: %s\n", pw)
		}
		return nil
	case "list":
		users, err := st.ListUsers(ctx)
		if err != nil {
			return err
		}
		for _, u := range users {
			mfa := "-"
			if u.MFAEnabled {
				mfa = "mfa"
			}
			state := "active"
			if u.Disabled {
				state = "disabled"
			}
			fmt.Fprintf(stdout, "%-32s %-10s %-4s %s\n", u.Email, u.Role, mfa, state)
		}
		return nil
	}
	return fmt.Errorf("user: unknown subcommand %q", sub)
}

func cmdHealthcheck(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	u := fs.String("url", "http://127.0.0.1:8080/healthz", "health endpoint")
	address := fs.String("address", "", "host or IP to check (replaces the host in -url)")
	port := fs.Int("port", 0, "port to check (replaces the port in -url)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	target, err := url.Parse(*u)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return fmt.Errorf("healthcheck: -url %q must be an absolute http(s) URL", *u)
	}
	if *address != "" || *port != 0 {
		h, p := target.Hostname(), target.Port()
		if *address != "" {
			h = strings.TrimSuffix(strings.TrimPrefix(*address, "["), "]")
		}
		if *port != 0 {
			if *port < 1 || *port > 65535 {
				return fmt.Errorf("healthcheck: -port %d must be from 1 to 65535", *port)
			}
			p = strconv.Itoa(*port)
		}
		if p == "" {
			target.Host = h
			if strings.Contains(h, ":") {
				target.Host = "[" + h + "]"
			}
		} else {
			target.Host = net.JoinHostPort(h, p)
		}
	}
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(target.String())
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check returned %d", resp.StatusCode)
	}
	fmt.Fprintln(stdout, "ok")
	return nil
}

// commitDelay maps live.commit_delay to live.Config, where 0 means the
// default: a configured 0 is "commit at once".
func commitDelay(d time.Duration) time.Duration {
	if d == 0 {
		return -1
	}
	return d
}

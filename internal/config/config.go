// Package config loads and validates the Plenum YAML configuration.
//
// Every field has a safe default; Load() applies defaults, expands
// ${ENV_VAR} references and validates the result. Secrets may be supplied
// through *_file fields so they never live in the YAML itself.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the root configuration document.
type Config struct {
	Server     Server     `yaml:"server"`
	Database   Database   `yaml:"database"`
	Storage    Storage    `yaml:"storage"`
	Auth       Auth       `yaml:"auth"`
	Live       Live       `yaml:"live"`
	Branding   Branding   `yaml:"branding"`
	Monitoring Monitoring `yaml:"monitoring"`
	Audit      Audit      `yaml:"audit"`
	Logging    Logging    `yaml:"logging"`
	Hardening  Hardening  `yaml:"hardening"`
	Limits     Limits     `yaml:"limits"`
}

// Server configures listeners and HTTP behaviour.
type Server struct {
	Listen          string        `yaml:"listen"`
	PublicURL       string        `yaml:"public_url"`
	TLSCert         string        `yaml:"tls_cert"`
	TLSKey          string        `yaml:"tls_key"`
	TrustedProxies  []string      `yaml:"trusted_proxies"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	IdleTimeout     time.Duration `yaml:"idle_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
	MaxBodyBytes    int64         `yaml:"max_body_bytes"`
	// DevCORSOrigin allows a Vite dev server to call the API. Never set in production.
	DevCORSOrigin string `yaml:"dev_cors_origin"`
}

// Database selects the SQL backend.
type Database struct {
	Driver          string        `yaml:"driver"` // sqlite | postgres | mysql (MariaDB)
	DSN             string        `yaml:"dsn"`
	DSNFile         string        `yaml:"dsn_file"`
	MaxOpenConns    int           `yaml:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"`
	AutoMigrate     bool          `yaml:"auto_migrate"`
}

// Storage configures where uploads live.
type Storage struct {
	DataDir        string   `yaml:"data_dir"`
	MaxUploadBytes int64    `yaml:"max_upload_bytes"`
	AllowedTypes   []string `yaml:"allowed_types"`
}

// Auth configures authentication and session policy.
type Auth struct {
	SessionTTL        time.Duration `yaml:"session_ttl"`
	SessionIdleTTL    time.Duration `yaml:"session_idle_ttl"`
	CookieName        string        `yaml:"cookie_name"`
	CookieSecure      *bool         `yaml:"cookie_secure"`
	PasswordMinLength int           `yaml:"password_min_length"`
	LocalLogin        bool          `yaml:"local_login"`
	LockoutThreshold  int           `yaml:"lockout_threshold"`
	LockoutDuration   time.Duration `yaml:"lockout_duration"`
	MFA               MFA           `yaml:"mfa"`
	OIDC              OIDC          `yaml:"oidc"`
	Bootstrap         Bootstrap     `yaml:"bootstrap"`
	DefaultRole       string        `yaml:"default_role"`
}

// MFA policy.
type MFA struct {
	Issuer         string   `yaml:"issuer"`
	RequiredRoles  []string `yaml:"required_roles"`
	TrustIdPMFA    bool     `yaml:"trust_idp_mfa"`
	RecoveryCodes  int      `yaml:"recovery_codes"`
	EncryptionKey  string   `yaml:"encryption_key"`
	EncryptionFile string   `yaml:"encryption_key_file"`
}

// OIDC single-sign-on configuration.
type OIDC struct {
	Enabled          bool              `yaml:"enabled"`
	DisplayName      string            `yaml:"display_name"`
	Issuer           string            `yaml:"issuer"`
	ClientID         string            `yaml:"client_id"`
	ClientSecret     string            `yaml:"client_secret"`
	ClientSecretFile string            `yaml:"client_secret_file"`
	RedirectURL      string            `yaml:"redirect_url"`
	Scopes           []string          `yaml:"scopes"`
	RoleClaim        string            `yaml:"role_claim"`
	RoleMapping      map[string]string `yaml:"role_mapping"`
	AutoProvision    bool              `yaml:"auto_provision"`
	AllowedDomains   []string          `yaml:"allowed_domains"`
}

// Bootstrap creates the first admin account on an empty database.
type Bootstrap struct {
	AdminEmail        string `yaml:"admin_email"`
	AdminPassword     string `yaml:"admin_password"`
	AdminPasswordFile string `yaml:"admin_password_file"`
}

// Live controls the real-time engine.
type Live struct {
	CodeLength        int           `yaml:"code_length"`
	BroadcastInterval time.Duration `yaml:"broadcast_interval"`
	MaxParticipants   int           `yaml:"max_participants"`
	MaxStreamsPerIP   int           `yaml:"max_streams_per_ip"`
	HeartbeatInterval time.Duration `yaml:"heartbeat_interval"`
	SessionExpiry     time.Duration `yaml:"session_expiry"`
	ProfanityFilter   bool          `yaml:"profanity_filter"`
	ExtraBlockedWords []string      `yaml:"extra_blocked_words"`
	MaxTextLength     int           `yaml:"max_text_length"`
	// ResultsRetention deletes ended sessions (participants, answers,
	// questions) after this long. 0 keeps them forever. GDPR: keep short.
	ResultsRetention time.Duration `yaml:"results_retention"`
}

// Branding defines the instance-wide look.
type Branding struct {
	ProductName  string `yaml:"product_name"`
	PrimaryColor string `yaml:"primary_color"`
	AccentColor  string `yaml:"accent_color"`
	LogoURL      string `yaml:"logo_url"`
	JoinHost     string `yaml:"join_host"`
	SupportURL   string `yaml:"support_url"`
	FooterText   string `yaml:"footer_text"`
}

// Monitoring exposes health, metrics and overview endpoints.
type Monitoring struct {
	MetricsEnabled bool   `yaml:"metrics_enabled"`
	Token          string `yaml:"token"`
	TokenFile      string `yaml:"token_file"`
	PprofListen    string `yaml:"pprof_listen"`
}

// Audit trail configuration.
type Audit struct {
	Enabled     bool          `yaml:"enabled"`
	Retention   time.Duration `yaml:"retention"`
	LogToStdout bool          `yaml:"log_to_stdout"`
	HashChain   bool          `yaml:"hash_chain"`
}

// Logging configuration.
type Logging struct {
	Level  string `yaml:"level"`  // debug | info | warn | error
	Format string `yaml:"format"` // json | text
}

// Hardening controls in-process OS sandboxing (Linux only; no-ops elsewhere).
type Hardening struct {
	Enabled       bool   `yaml:"enabled"`
	Landlock      bool   `yaml:"landlock"`
	Seccomp       bool   `yaml:"seccomp"`
	DropCaps      bool   `yaml:"drop_capabilities"`
	NoNewPrivs    bool   `yaml:"no_new_privs"`
	RunAsUser     string `yaml:"run_as_user"`
	RunAsGroup    string `yaml:"run_as_group"`
	StrictFailure bool   `yaml:"strict"`
}

// Limits contains per-client rate limits.
type Limits struct {
	LoginPerMinute  int `yaml:"login_per_minute"`
	JoinPerMinute   int `yaml:"join_per_minute"`
	SubmitPerMinute int `yaml:"submit_per_minute"`
	APIPerMinute    int `yaml:"api_per_minute"`
	// CodeMissesPerMinute caps wrong join codes per IP (join-code enumeration guard).
	CodeMissesPerMinute int `yaml:"code_misses_per_minute"`
}

// Default returns a configuration with secure defaults suitable for development.
func Default() *Config {
	return &Config{
		Server: Server{
			Listen:          "127.0.0.1:8080",
			ReadTimeout:     15 * time.Second,
			WriteTimeout:    0, // SSE streams need unbounded write time; per-handler deadlines are used instead.
			IdleTimeout:     120 * time.Second,
			ShutdownTimeout: 15 * time.Second,
			MaxBodyBytes:    1 << 20,
		},
		Database: Database{
			Driver:          "sqlite",
			DSN:             "file:plenum.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)",
			MaxOpenConns:    10,
			MaxIdleConns:    5,
			ConnMaxLifetime: 30 * time.Minute,
			AutoMigrate:     true,
		},
		Storage: Storage{
			DataDir:        "./data",
			MaxUploadBytes: 8 << 20,
			AllowedTypes:   []string{"image/png", "image/jpeg", "image/gif", "image/webp", "font/woff2", "font/woff", "font/ttf", "font/otf"},
		},
		Auth: Auth{
			SessionTTL:        12 * time.Hour,
			SessionIdleTTL:    2 * time.Hour,
			CookieName:        "plenum_session",
			PasswordMinLength: 12,
			LocalLogin:        true,
			LockoutThreshold:  10,
			LockoutDuration:   15 * time.Minute,
			DefaultRole:       "presenter",
			MFA: MFA{
				Issuer:        "Plenum",
				RequiredRoles: []string{"admin"},
				TrustIdPMFA:   true,
				RecoveryCodes: 10,
			},
			OIDC: OIDC{
				DisplayName:   "Single sign-on",
				Scopes:        []string{"openid", "profile", "email"},
				RoleClaim:     "groups",
				AutoProvision: true,
			},
		},
		Live: Live{
			CodeLength:        6,
			BroadcastInterval: 250 * time.Millisecond,
			MaxParticipants:   10000,
			MaxStreamsPerIP:   50,
			HeartbeatInterval: 20 * time.Second,
			SessionExpiry:     72 * time.Hour,
			ProfanityFilter:   true,
			MaxTextLength:     280,
			ResultsRetention:  180 * 24 * time.Hour,
		},
		Branding: Branding{
			ProductName:  "Plenum",
			PrimaryColor: "#5B3DF5",
			AccentColor:  "#FF5C8A",
		},
		Monitoring: Monitoring{MetricsEnabled: true},
		Audit:      Audit{Enabled: true, Retention: 365 * 24 * time.Hour, HashChain: true},
		Logging:    Logging{Level: "info", Format: "json"},
		Hardening: Hardening{
			Enabled:    true,
			Landlock:   true,
			Seccomp:    true,
			DropCaps:   true,
			NoNewPrivs: true,
		},
		Limits: Limits{
			LoginPerMinute:      10,
			JoinPerMinute:       30,
			SubmitPerMinute:     120,
			APIPerMinute:        600,
			CodeMissesPerMinute: 20,
		},
	}
}

var envRef = regexp.MustCompile(`\$\{([A-Z0-9_]+)\}`)

// expandEnv replaces ${VAR} with environment values. Only the braced form is
// supported so a literal '$' in passwords is not mangled.
func expandEnv(s string) string {
	return envRef.ReplaceAllStringFunc(s, func(m string) string {
		return os.Getenv(envRef.FindStringSubmatch(m)[1])
	})
}

// Load reads, expands, defaults and validates a YAML config file.
// An empty path returns the defaults (useful for development).
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		raw, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return nil, fmt.Errorf("read config: %w", err)
		}
		if len(raw) > 1<<20 {
			return nil, errors.New("config file too large")
		}
		dec := yaml.NewDecoder(strings.NewReader(expandEnv(string(raw))))
		dec.KnownFields(true) // typos in keys are errors, not silent no-ops
		if err := dec.Decode(cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}
	if err := cfg.resolveSecrets(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func readSecret(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("secret file: %w", err)
	}
	if fi.Mode().Perm()&0o077 != 0 && os.Getenv("PLENUM_ALLOW_INSECURE_SECRET_PERMS") == "" {
		return "", fmt.Errorf("secret file %s must not be group/world accessible (mode %v)", path, fi.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func (c *Config) resolveSecrets() error {
	type pair struct {
		dst  *string
		file string
	}
	for _, p := range []pair{
		{&c.Database.DSN, c.Database.DSNFile},
		{&c.Auth.OIDC.ClientSecret, c.Auth.OIDC.ClientSecretFile},
		{&c.Auth.Bootstrap.AdminPassword, c.Auth.Bootstrap.AdminPasswordFile},
		{&c.Auth.MFA.EncryptionKey, c.Auth.MFA.EncryptionFile},
		{&c.Monitoring.Token, c.Monitoring.TokenFile},
	} {
		if p.file == "" {
			continue
		}
		v, err := readSecret(p.file)
		if err != nil {
			return err
		}
		*p.dst = v
	}
	return nil
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ValidRoles lists the RBAC roles understood by the server.
var ValidRoles = map[string]bool{"admin": true, "presenter": true, "auditor": true}

// Validate checks the configuration for unsafe or inconsistent values.
func (c *Config) Validate() error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	if _, _, err := net.SplitHostPort(c.Server.Listen); err != nil {
		add("server.listen: %v", err)
	}
	if c.Server.PublicURL != "" {
		u, err := url.Parse(c.Server.PublicURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			add("server.public_url must be an absolute http(s) URL")
		}
	}
	if (c.Server.TLSCert == "") != (c.Server.TLSKey == "") {
		add("server.tls_cert and server.tls_key must be set together")
	}
	for _, p := range c.Server.TrustedProxies {
		if _, _, err := net.ParseCIDR(p); err != nil {
			add("server.trusted_proxies: %q is not a CIDR", p)
		}
	}
	if c.Server.MaxBodyBytes <= 0 || c.Server.MaxBodyBytes > 64<<20 {
		add("server.max_body_bytes must be in (0, 64MiB]")
	}
	switch c.Database.Driver {
	case "sqlite", "postgres", "mysql":
	case "mariadb":
		c.Database.Driver = "mysql"
	default:
		add("database.driver must be sqlite, postgres, mysql or mariadb")
	}
	if c.Database.DSN == "" {
		add("database.dsn (or dsn_file) is required")
	}
	if c.Storage.DataDir == "" {
		add("storage.data_dir is required")
	}
	if c.Storage.MaxUploadBytes <= 0 || c.Storage.MaxUploadBytes > 256<<20 {
		add("storage.max_upload_bytes must be in (0, 256MiB]")
	}
	if c.Auth.PasswordMinLength < 8 {
		add("auth.password_min_length must be >= 8")
	}
	if c.Auth.SessionTTL < time.Minute || c.Auth.SessionIdleTTL < time.Minute {
		add("auth.session_ttl and auth.session_idle_ttl must be >= 1m")
	}
	if !ValidRoles[c.Auth.DefaultRole] {
		add("auth.default_role %q is not a valid role", c.Auth.DefaultRole)
	}
	for _, r := range c.Auth.MFA.RequiredRoles {
		if !ValidRoles[r] {
			add("auth.mfa.required_roles: unknown role %q", r)
		}
	}
	if !c.Auth.LocalLogin && !c.Auth.OIDC.Enabled {
		add("at least one of auth.local_login or auth.oidc.enabled must be true")
	}
	if c.Auth.OIDC.Enabled {
		if c.Auth.OIDC.Issuer == "" || c.Auth.OIDC.ClientID == "" || c.Auth.OIDC.RedirectURL == "" {
			add("auth.oidc: issuer, client_id and redirect_url are required when enabled")
		}
		for k, v := range c.Auth.OIDC.RoleMapping {
			if !ValidRoles[v] {
				add("auth.oidc.role_mapping[%s]: unknown role %q", k, v)
			}
		}
	}
	if c.Live.CodeLength < 6 || c.Live.CodeLength > 10 {
		add("live.code_length must be between 6 and 10")
	}
	if c.Live.BroadcastInterval < 50*time.Millisecond {
		add("live.broadcast_interval must be >= 50ms")
	}
	if c.Live.ResultsRetention < 0 {
		add("live.results_retention must be >= 0")
	}
	if c.Live.MaxTextLength < 10 || c.Live.MaxTextLength > 4000 {
		add("live.max_text_length must be between 10 and 4000")
	}
	if c.Branding.PrimaryColor != "" && !hexColor.MatchString(c.Branding.PrimaryColor) {
		add("branding.primary_color must be #RRGGBB")
	}
	if c.Branding.AccentColor != "" && !hexColor.MatchString(c.Branding.AccentColor) {
		add("branding.accent_color must be #RRGGBB")
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		add("logging.level must be debug, info, warn or error")
	}
	switch c.Logging.Format {
	case "json", "text":
	default:
		add("logging.format must be json or text")
	}
	if c.Limits.CodeMissesPerMinute < 0 {
		add("limits.code_misses_per_minute must be >= 0 (0 disables the guard)")
	}
	if c.Monitoring.PprofListen != "" {
		host, _, err := net.SplitHostPort(c.Monitoring.PprofListen)
		if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
			add("monitoring.pprof_listen must be a loopback address such as 127.0.0.1:6060")
		}
	}
	if c.Monitoring.Token != "" && len(c.Monitoring.Token) < 16 {
		add("monitoring.token must be at least 16 characters")
	}
	return errors.Join(errs...)
}

// SecureCookies reports whether cookies should carry the Secure attribute.
func (c *Config) SecureCookies() bool {
	if c.Auth.CookieSecure != nil {
		return *c.Auth.CookieSecure
	}
	return c.Server.TLSCert != "" || strings.HasPrefix(c.Server.PublicURL, "https://")
}

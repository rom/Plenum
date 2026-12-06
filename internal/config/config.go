// Package config loads, defaults and validates the Plenum YAML configuration.
//
// Configuration is read from a single YAML file. Unknown keys are rejected so
// that typos are caught at startup rather than silently ignored. Secrets can
// be supplied indirectly through "*_file" keys or ${ENV} references so they do
// not need to live in the configuration file itself.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/rom/plenum/internal/theme"
)

// MaxConfigBytes bounds the size of a configuration file.
const MaxConfigBytes = 1 << 20

// Config is the root configuration document.
type Config struct {
	Server   Server   `yaml:"server"`
	Database Database `yaml:"database"`
	Auth     Auth     `yaml:"auth"`
	Live     Live     `yaml:"live"`
	// Rehearsal: rehearsal and demo runs with a simulated audience.
	Rehearsal  Rehearsal  `yaml:"rehearsal"`
	RateLimit  RateLimit  `yaml:"rate_limit"`
	Moderation Moderation `yaml:"moderation"`
	Privacy    Privacy    `yaml:"privacy"`
	Media      Media      `yaml:"media"`
	Branding   Branding   `yaml:"branding"`
	Hardening  Hardening  `yaml:"hardening"`
	Logging    Logging    `yaml:"logging"`
	Metrics    Metrics    `yaml:"metrics"`
	Mail       Mail       `yaml:"mail"`
	Sharing    Sharing    `yaml:"sharing"`
	Catalogue  Catalogue  `yaml:"catalogue"`
	AI         AI         `yaml:"ai"`
	// Integrations: embed links, add-ins and meeting apps.
	Integrations Integrations `yaml:"integrations"`
	RBAC         RBAC         `yaml:"rbac"`
	SCIM         SCIM         `yaml:"scim"`
	Compliance   Compliance   `yaml:"compliance"`
	// Cluster: several nodes sharing one database (scale-out).
	Cluster Cluster `yaml:"cluster"`
	// LTI: Plenum as an LTI 1.3 tool in learning management systems.
	LTI LTI `yaml:"lti"`
	// Scheduler: timed starts and recurring sessions.
	Scheduler Scheduler `yaml:"scheduler"`
	// Versions: version history of presentations.
	Versions Versions `yaml:"versions"`
	// AdminSettings: editing these settings in the admin interface
	// (see settings.go). Only the configuration file can change it.
	AdminSettings AdminSettings `yaml:"admin_settings"`
}

// Server holds HTTP listener settings.
type Server struct {
	Listen          string        `yaml:"listen"`
	PublicURL       string        `yaml:"public_url"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	IdleTimeout     time.Duration `yaml:"idle_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
	MaxBodyBytes    int64         `yaml:"max_body_bytes"`
	TrustedProxies  []string      `yaml:"trusted_proxies"`
	FrameAncestors  []string      `yaml:"frame_ancestors"`
	TLS             TLS           `yaml:"tls"`
	HSTS            bool          `yaml:"hsts"`
	MaxStreams      int           `yaml:"max_streams"`
	WebSocket       WebSocket     `yaml:"websocket"`
}

// WebSocket configures the optional WebSocket realtime transport. It
// carries the same snapshot frames as Server-Sent Events for networks whose
// proxies buffer or cut SSE.
type WebSocket struct {
	Enabled bool `yaml:"enabled"`
	// Prefer makes clients try WebSocket before SSE.
	Prefer bool `yaml:"prefer"`
	// MaxPerIP bounds concurrent WebSocket connections from one client
	// address (schools often share one public address: keep it generous).
	MaxPerIP     int           `yaml:"max_per_ip"`
	PingInterval time.Duration `yaml:"ping_interval"`
}

// TLS configures optional built-in TLS termination.
type TLS struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

// Database selects the SQL backend.
type Database struct {
	Driver          string        `yaml:"driver"`
	DSN             string        `yaml:"dsn"`
	DSNFile         string        `yaml:"dsn_file"`
	MaxOpenConns    int           `yaml:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"`
}

// Auth configures operator (presenter/admin) authentication. Participants
// never authenticate.
type Auth struct {
	SessionTTL        time.Duration  `yaml:"session_ttl"`
	CookieSecure      bool           `yaml:"cookie_secure"`
	LocalEnabled      bool           `yaml:"local_enabled"`
	PasswordMinLength int            `yaml:"password_min_length"`
	RequireMFARoles   []string       `yaml:"require_mfa_roles"`
	MFAIssuer         string         `yaml:"mfa_issuer"`
	BootstrapAdmin    BootstrapAdmin `yaml:"bootstrap_admin"`
	OIDC              OIDC           `yaml:"oidc"`
	SAML              SAML           `yaml:"saml"`
	SecretKey         string         `yaml:"secret_key"`
	SecretKeyFile     string         `yaml:"secret_key_file"`
	// PasswordResetTTL is how long a "forgot password" link stays valid.
	PasswordResetTTL time.Duration `yaml:"password_reset_ttl"`
	// InviteTTL is how long an invitation (set-password) link stays valid.
	InviteTTL time.Duration `yaml:"invite_ttl"`
	// RemoteTTL is the lifetime of phone remote-control links.
	RemoteTTL time.Duration `yaml:"remote_ttl"`
}

// BootstrapAdmin creates the first administrator when the user table is empty.
type BootstrapAdmin struct {
	Email        string `yaml:"email"`
	Password     string `yaml:"password"`
	PasswordFile string `yaml:"password_file"`
}

// OIDC configures single sign-on with an OpenID Connect provider.
type OIDC struct {
	Enabled          bool              `yaml:"enabled"`
	Name             string            `yaml:"name"`
	Issuer           string            `yaml:"issuer"`
	ClientID         string            `yaml:"client_id"`
	ClientSecret     string            `yaml:"client_secret"`
	ClientSecretFile string            `yaml:"client_secret_file"`
	RedirectURL      string            `yaml:"redirect_url"`
	Scopes           []string          `yaml:"scopes"`
	RoleClaim        string            `yaml:"role_claim"`
	RoleMapping      map[string]string `yaml:"role_mapping"`
	DefaultRole      string            `yaml:"default_role"`
	AllowedDomains   []string          `yaml:"allowed_domains"`
	// LinkByEmail links a first-time SSO login to an existing account with
	// the same e-mail address (e.g. one an administrator pre-created). Turn
	// it off if the identity provider does not guarantee verified e-mail
	// addresses; such logins are then refused instead of linked.
	LinkByEmail bool `yaml:"link_by_email"`
	// TrustMFAClaim treats an "amr" claim containing "mfa"/"otp"/"hwk" as
	// satisfying the MFA requirement.
	TrustMFAClaim bool `yaml:"trust_mfa_claim"`
	// ParticipantGroupsClaim is the ID token claim holding the groups that
	// a presentation's access_groups are matched against in exam mode
	// (default: role_claim, else "groups").
	ParticipantGroupsClaim string `yaml:"participant_groups_claim"`
	// ParticipantTTL is how long a participant sign-in (exam mode) lasts
	// before the participant must sign in again (default 8h, 5m-7d).
	ParticipantTTL time.Duration `yaml:"participant_ttl"`
}

// Live configures the realtime engine.
type Live struct {
	BroadcastInterval      time.Duration `yaml:"broadcast_interval"`
	MaxParticipants        int           `yaml:"max_participants"`
	CodeLength             int           `yaml:"code_length"`
	HeartbeatInterval      time.Duration `yaml:"heartbeat_interval"`
	PersistInterval        time.Duration `yaml:"persist_interval"`
	IdleUnloadAfter        time.Duration `yaml:"idle_unload_after"`
	MaxOpenTextPerSlide    int           `yaml:"max_open_text_per_slide"`
	MaxQuestionsPerSession int           `yaml:"max_questions_per_session"`
	// Durability is the answer receipt mode: "durable" (a receipt says
	// "saved" only once the answer is committed to the database) or
	// "fast" (a receipt says "sent"; a crash can lose the last write
	// interval of answers). Exam mode is always durable.
	Durability string `yaml:"durability"`
	// CommitDelay is how long the writer gathers more answers before it
	// commits one that a durable receipt waits for (group commit).
	CommitDelay time.Duration `yaml:"commit_delay"`
	// CommitTimeout bounds how long an answer request waits for the
	// commit; after it the phone shows "sent" and asks again later.
	CommitTimeout time.Duration `yaml:"commit_timeout"`
	// CustomCodes lets presenters choose their own join code instead of
	// the random one. ReservedCodes are codes nobody may choose (on top
	// of the built-in list), e.g. the organisation's name.
	CustomCodes   bool     `yaml:"custom_codes"`
	ReservedCodes []string `yaml:"reserved_codes"`
	// CodeQuarantine is how long a join code that a presentation gave up
	// stays blocked for every other presentation. Participants who joined
	// with the old code keep working with it for as long.
	CodeQuarantine time.Duration `yaml:"code_quarantine"`
}

// Rehearsal configures rehearsal and demo runs: a presentation played to a
// simulated audience in memory, never stored (see docs/ARCHITECTURE.md).
type Rehearsal struct {
	// Enabled turns rehearsal and demo runs on for the server.
	Enabled bool `yaml:"enabled"`
	// MaxSyntheticPerServer caps the simulated participants of all runs
	// on one node together; MaxSyntheticPerRun those of one run.
	MaxSyntheticPerServer int `yaml:"max_synthetic_per_server"`
	MaxSyntheticPerRun    int `yaml:"max_synthetic_per_run"`
	// MaxRuns caps concurrent runs on one node.
	MaxRuns int `yaml:"max_runs"`
	// MaxDuration ends a run automatically.
	MaxDuration time.Duration `yaml:"max_duration"`
	// RealJoiners is how many real phones may join one run.
	RealJoiners int `yaml:"real_joiners"`
	// StartsPerHour limits how often one user can start a run (0: no
	// limit).
	StartsPerHour int `yaml:"starts_per_hour"`
	// DemoEnabled lets presenters start demo runs (a simulated audience
	// shown as a demo); rehearsals stay available either way.
	DemoEnabled bool `yaml:"demo_enabled"`
}

// RateLimit configures abuse protection for anonymous endpoints.
type RateLimit struct {
	Enabled             bool    `yaml:"enabled"`
	JoinPerMinutePerIP  float64 `yaml:"join_per_minute_per_ip"`
	RespondPerMinute    float64 `yaml:"respond_per_minute"`
	QAPerMinute         float64 `yaml:"qa_per_minute"`
	UpvotePerMinute     float64 `yaml:"upvote_per_minute"`
	LoginPerMinutePerIP float64 `yaml:"login_per_minute_per_ip"`
	APIPerMinutePerIP   float64 `yaml:"api_per_minute_per_ip"`
	// CodeMissesPerMinutePerIP caps unknown join codes per IP across all
	// audience endpoints (join-code enumeration guard). 0 disables it.
	CodeMissesPerMinutePerIP float64 `yaml:"code_misses_per_minute_per_ip"`
	// Shared keeps the token buckets in Redis so all nodes behind a load
	// balancer share them (see ratelimit.Shared). Needs Redis: Redis below,
	// or cluster.bus when its kind is redis.
	Shared bool           `yaml:"shared"`
	Redis  RateLimitRedis `yaml:"redis"`
}

// Moderation configures text filtering.
type Moderation struct {
	// ProfanityFilter is one of "mask", "block" or "off".
	ProfanityFilter string   `yaml:"profanity_filter"`
	ExtraWords      []string `yaml:"extra_words"`
	AllowWords      []string `yaml:"allow_words"`
}

// Privacy configures GDPR related data handling.
type Privacy struct {
	RetentionDays      int           `yaml:"retention_days"`
	AuditRetentionDays int           `yaml:"audit_retention_days"`
	PurgeInterval      time.Duration `yaml:"purge_interval"`
	DataRegion         string        `yaml:"data_region"`
	// MinGroupSize hides analytics breakdowns of sessions, rounds and
	// cohorts with fewer participants (small-group suppression).
	MinGroupSize int `yaml:"min_group_size"`
	// BreakdownMinGroupSize is the organisation minimum group size of
	// "Break down by…" tables: smaller groups are merged (see
	// internal/analytics/breakdown.go). A presentation may raise it.
	BreakdownMinGroupSize int `yaml:"breakdown_min_group_size"`
}

// Media configures uploads of images used in slides and branding.
type Media struct {
	MaxBytes int64 `yaml:"max_bytes"`
	// Video configures video uploads and embeds (see video.go).
	Video Video `yaml:"video"`
	// Audio configures audio uploads (see audio.go).
	Audio Audio `yaml:"audio"`
}

// Branding configures organisation wide look and feel.
type Branding struct {
	ProductName     string   `yaml:"product_name"`
	LogoURL         string   `yaml:"logo_url"`
	PrimaryColor    string   `yaml:"primary_color"`
	AccentColor     string   `yaml:"accent_color"`
	DefaultTheme    string   `yaml:"default_theme"`
	DefaultFont     string   `yaml:"default_font"`
	BackgroundImage string   `yaml:"background_image"`
	FontOrigins     []string `yaml:"font_origins"`
	ImageOrigins    []string `yaml:"image_origins"`
	SupportURL      string   `yaml:"support_url"`
	PrivacyURL      string   `yaml:"privacy_url"`
	// AppTheme is the organisation default appearance of the application
	// itself (dashboard, editor, presenter console, admin, account, login)
	// for users who have not chosen one: "system" (light or dark, as the
	// device prefers), or a theme name. Presentations keep their own theme.
	AppTheme string `yaml:"app_theme"`
}

// Hardening configures in-process sandboxing on Linux.
type Hardening struct {
	// Landlock and Seccomp take "off", "best_effort" or "required".
	Landlock         string   `yaml:"landlock"`
	Seccomp          string   `yaml:"seccomp"`
	NoNewPrivs       bool     `yaml:"no_new_privs"`
	DropCapabilities bool     `yaml:"drop_capabilities"`
	DataDir          string   `yaml:"data_dir"`
	ReadOnlyPaths    []string `yaml:"read_only_paths"`
	ReadWritePaths   []string `yaml:"read_write_paths"`
}

// Logging configures structured logging.
type Logging struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

// Metrics configures the Prometheus endpoint.
type Metrics struct {
	Enabled   bool   `yaml:"enabled"`
	Token     string `yaml:"token"`
	TokenFile string `yaml:"token_file"`
}

// Mail configures outgoing e-mail over SMTP. E-mail is optional: with an
// empty Host nothing is sent and the features that need it (forgotten
// password, invitations, share notifications) are turned off.
type Mail struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port"`
	Username     string `yaml:"username"`
	Password     string `yaml:"password"`
	PasswordFile string `yaml:"password_file"`
	From         string `yaml:"from"`
	// Security is "starttls" (default, port 587), "tls" (implicit TLS,
	// port 465) or "none" (plain SMTP to a local relay only).
	Security string        `yaml:"security"`
	Timeout  time.Duration `yaml:"timeout"`
}

// Enabled reports whether an SMTP server is configured.
func (m Mail) Enabled() bool { return m.Host != "" }

// Sharing configures per-presentation sharing between operators.
// Catalogue configures the content catalogue.
type Catalogue struct {
	// StarterContent adds example questions and quiz sets (from the
	// built-in templates, tagged "starter") as approved organisation items
	// the first time the server starts with an empty catalogue. It runs
	// once; deleted items do not come back.
	StarterContent bool `yaml:"starter_content"`
	// ApprovedOnly restricts insertion from the catalogue to approved
	// items for everybody.
	ApprovedOnly bool `yaml:"approved_only"`
}

type Sharing struct {
	// UserSearch controls the colleague picker: "prefix" suggests accounts
	// whose e-mail or name starts with what was typed (at least 3
	// characters); "exact" only finds a full e-mail address.
	UserSearch string `yaml:"user_search"`
	// Notify sends an e-mail to people a presentation is shared with
	// (when mail is configured and the sharer leaves "notify" on).
	Notify bool `yaml:"notify"`
}

// Default returns a configuration with secure, development friendly defaults.
func Default() *Config {
	return &Config{
		Server: Server{
			Listen:          "127.0.0.1:8080",
			PublicURL:       "http://localhost:8080",
			ReadTimeout:     15 * time.Second,
			WriteTimeout:    30 * time.Second,
			IdleTimeout:     120 * time.Second,
			ShutdownTimeout: 15 * time.Second,
			MaxBodyBytes:    64 << 10,
			FrameAncestors:  []string{"'none'"},
			MaxStreams:      20000,
			WebSocket:       WebSocket{Enabled: true, MaxPerIP: 2000, PingInterval: 25 * time.Second},
		},
		Database: Database{
			Driver:          "sqlite",
			DSN:             "file:plenum.db",
			MaxOpenConns:    10,
			MaxIdleConns:    5,
			ConnMaxLifetime: 30 * time.Minute,
		},
		Auth: Auth{
			SessionTTL:        12 * time.Hour,
			CookieSecure:      false,
			LocalEnabled:      true,
			PasswordMinLength: 12,
			MFAIssuer:         "Plenum",
			RemoteTTL:         12 * time.Hour,
			OIDC: OIDC{
				Name:           "Single sign-on",
				Scopes:         []string{"openid", "email", "profile"},
				RoleClaim:      "groups",
				DefaultRole:    "presenter",
				LinkByEmail:    true,
				ParticipantTTL: 8 * time.Hour,
			},
			SAML:             defaultSAML(),
			PasswordResetTTL: 30 * time.Minute,
			InviteTTL:        72 * time.Hour,
		},
		Live: Live{
			BroadcastInterval:      250 * time.Millisecond,
			MaxParticipants:        10000,
			CodeLength:             6,
			HeartbeatInterval:      20 * time.Second,
			PersistInterval:        2 * time.Second,
			IdleUnloadAfter:        6 * time.Hour,
			MaxOpenTextPerSlide:    5000,
			MaxQuestionsPerSession: 2000,
			Durability:             "durable",
			CommitDelay:            10 * time.Millisecond,
			CommitTimeout:          5 * time.Second,
			CustomCodes:            true,
			CodeQuarantine:         24 * time.Hour,
		},
		Rehearsal: Rehearsal{
			Enabled:               true,
			MaxSyntheticPerServer: 2000,
			MaxSyntheticPerRun:    500,
			MaxRuns:               20,
			MaxDuration:           4 * time.Hour,
			RealJoiners:           50,
			StartsPerHour:         30,
			DemoEnabled:           true,
		},
		RateLimit: RateLimit{
			Enabled:                  true,
			JoinPerMinutePerIP:       1200,
			RespondPerMinute:         60,
			QAPerMinute:              6,
			UpvotePerMinute:          60,
			LoginPerMinutePerIP:      10,
			APIPerMinutePerIP:        1200,
			CodeMissesPerMinutePerIP: 30,
		},
		Moderation: Moderation{ProfanityFilter: "mask"},
		Privacy: Privacy{
			RetentionDays:         180,
			AuditRetentionDays:    365,
			PurgeInterval:         time.Hour,
			DataRegion:            "EU",
			MinGroupSize:          5,
			BreakdownMinGroupSize: 5,
		},
		Media: Media{MaxBytes: 5 << 20, Video: defaultVideo(), Audio: defaultAudio()},
		Branding: Branding{
			ProductName:  "Plenum",
			PrimaryColor: "#5B5BF7",
			AccentColor:  "#FF7A59",
			DefaultTheme: "light",
			DefaultFont:  "inter",
			AppTheme:     AppThemeSystem,
		},
		Integrations: defaultIntegrations(),
		LTI:          defaultLTI(),
		Scheduler:    defaultScheduler(),
		Versions:     defaultVersions(),
		Hardening: Hardening{
			Landlock:         "best_effort",
			Seccomp:          "best_effort",
			NoNewPrivs:       true,
			DropCapabilities: true,
			DataDir:          ".",
		},
		Logging:   Logging{Level: "info", Format: "json"},
		Metrics:   Metrics{Enabled: true},
		Mail:      Mail{Port: 587, Security: "starttls", Timeout: 15 * time.Second},
		Sharing:   Sharing{UserSearch: "prefix", Notify: true},
		Catalogue: Catalogue{StarterContent: true},
		AI:        defaultAI(),
		SCIM:      defaultSCIM(),

		Compliance:    defaultCompliance(),
		Cluster:       defaultCluster(),
		AdminSettings: AdminSettings{Enabled: true, PollInterval: 2 * time.Second},
	}
}

// Load reads, expands, decodes and validates a configuration file. An empty
// path returns the defaults (after validation).
func Load(path string) (*Config, error) {
	src, err := LoadSource(path)
	if err != nil {
		return nil, err
	}
	return src.Build(nil)
}

// Parse decodes configuration from r on top of the defaults.
func Parse(r io.Reader) (*Config, error) {
	src, err := ParseSource(r)
	if err != nil {
		return nil, err
	}
	return src.Build(nil)
}

// decodeYAML decodes an (expanded) configuration document on top of c.
func decodeYAML(c *Config, data []byte) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("config: decode: %w", err)
	}
	return nil
}

var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:-([^}]*))?\}`)

// expandEnv replaces ${NAME} and ${NAME:-default}. Unset variables without a
// default are an error, so a missing secret is never silently empty.
func expandEnv(s string) (string, error) {
	var missing []string
	out := envRef.ReplaceAllStringFunc(s, func(m string) string {
		sub := envRef.FindStringSubmatch(m)
		if v, ok := os.LookupEnv(sub[1]); ok {
			return v
		}
		if sub[2] != "" {
			return sub[3]
		}
		missing = append(missing, sub[1])
		return ""
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("config: environment variable(s) not set: %s", strings.Join(missing, ", "))
	}
	return out, nil
}

func readSecretFile(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.Size() > 64<<10 {
		return "", errors.New("secret file too large")
	}
	b, err := os.ReadFile(path) // #nosec G304 -- operator supplied path
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// secretReader reads a "*_file" secret. Source caches the reads so that
// rebuilding the configuration later (admin settings) does not touch the
// file system, which the sandbox may no longer allow.
type secretReader func(path string) (string, error)

func (c *Config) finalize() error { return c.finalizeWith(readSecretFile) }

func (c *Config) finalizeWith(rd secretReader) error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	secret := func(dst *string, file, name string) {
		if file == "" {
			return
		}
		v, err := rd(file)
		if err != nil {
			add("%s: %v", name, err)
			return
		}
		*dst = v
	}
	secret(&c.Database.DSN, c.Database.DSNFile, "database.dsn_file")
	secret(&c.Auth.SecretKey, c.Auth.SecretKeyFile, "auth.secret_key_file")
	secret(&c.Auth.BootstrapAdmin.Password, c.Auth.BootstrapAdmin.PasswordFile, "auth.bootstrap_admin.password_file")
	secret(&c.Auth.OIDC.ClientSecret, c.Auth.OIDC.ClientSecretFile, "auth.oidc.client_secret_file")
	secret(&c.Metrics.Token, c.Metrics.TokenFile, "metrics.token_file")
	secret(&c.Mail.Password, c.Mail.PasswordFile, "mail.password_file")
	secret(&c.Integrations.Google.ClientSecret, c.Integrations.Google.ClientSecretFile, "integrations.google.client_secret_file")

	if _, _, err := net.SplitHostPort(c.Server.Listen); err != nil {
		add("server.listen: %v", err)
	}
	if u, err := url.Parse(c.Server.PublicURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		add("server.public_url: must be an absolute http(s) URL")
	}
	for _, p := range c.Server.TrustedProxies {
		if _, _, err := net.ParseCIDR(p); err != nil {
			add("server.trusted_proxies: %q is not a CIDR", p)
		}
	}
	for _, fa := range c.Server.FrameAncestors {
		if strings.ContainsAny(fa, ";,\r\n") || fa == "" {
			add("server.frame_ancestors: invalid source %q", fa)
		}
	}
	if (c.Server.TLS.CertFile == "") != (c.Server.TLS.KeyFile == "") {
		add("server.tls: cert_file and key_file must both be set")
	}
	if c.Server.MaxBodyBytes < 1024 || c.Server.MaxBodyBytes > 16<<20 {
		add("server.max_body_bytes: must be between 1KiB and 16MiB")
	}
	if c.Server.MaxStreams < 1 {
		add("server.max_streams: must be positive")
	}
	if c.Server.WebSocket.MaxPerIP < 1 {
		add("server.websocket.max_per_ip: must be positive")
	}
	if d := c.Server.WebSocket.PingInterval; d < time.Second || d > 5*time.Minute {
		add("server.websocket.ping_interval: must be between 1s and 5m")
	}
	if d := c.Auth.RemoteTTL; d < 5*time.Minute || d > 7*24*time.Hour {
		add("auth.remote_ttl: must be between 5m and 168h")
	}
	positive := map[string]time.Duration{
		"server.read_timeout":        c.Server.ReadTimeout,
		"server.idle_timeout":        c.Server.IdleTimeout,
		"server.shutdown_timeout":    c.Server.ShutdownTimeout,
		"auth.session_ttl":           c.Auth.SessionTTL,
		"live.heartbeat_interval":    c.Live.HeartbeatInterval,
		"live.persist_interval":      c.Live.PersistInterval,
		"live.idle_unload_after":     c.Live.IdleUnloadAfter,
		"privacy.purge_interval":     c.Privacy.PurgeInterval,
		"server.write_timeout":       c.Server.WriteTimeout,
		"database.conn_max_lifetime": c.Database.ConnMaxLifetime,
	}
	for name, d := range positive {
		if d <= 0 {
			add("%s: must be a positive duration", name)
		}
	}
	switch c.Database.Driver {
	case "sqlite", "postgres", "mysql":
	case "mariadb":
		c.Database.Driver = "mysql"
	case "postgresql", "pgx":
		c.Database.Driver = "postgres"
	default:
		add("database.driver: must be sqlite, postgres or mysql/mariadb")
	}
	if c.Database.DSN == "" {
		add("database.dsn: required")
	}
	if c.Database.MaxOpenConns < 1 || c.Database.MaxIdleConns < 0 {
		add("database: connection pool sizes must be positive")
	}
	if c.Auth.PasswordMinLength < 8 || c.Auth.PasswordMinLength > 128 {
		add("auth.password_min_length: must be between 8 and 128")
	}
	for _, r := range c.Auth.RequireMFARoles {
		if !validRole(r) {
			add("auth.require_mfa_roles: unknown role %q", r)
		}
	}
	if c.Auth.SecretKey != "" && len(c.Auth.SecretKey) < 32 {
		add("auth.secret_key: must be at least 32 characters")
	}
	if !c.Auth.LocalEnabled && !c.Auth.OIDC.Enabled && !c.Auth.SAML.Enabled {
		add("auth: at least one of local_enabled, oidc.enabled or saml.enabled must be true")
	}
	if o := c.Auth.OIDC; o.Enabled {
		if u, err := url.Parse(o.Issuer); err != nil || u.Scheme == "" || u.Host == "" {
			add("auth.oidc.issuer: must be an absolute URL")
		}
		if o.ClientID == "" {
			add("auth.oidc.client_id: required")
		}
		if o.RedirectURL == "" {
			add("auth.oidc.redirect_url: required")
		}
		if !validRole(o.DefaultRole) && o.DefaultRole != "" {
			add("auth.oidc.default_role: unknown role %q", o.DefaultRole)
		}
		for k, v := range o.RoleMapping {
			if !validRole(v) {
				add("auth.oidc.role_mapping[%s]: unknown role %q", k, v)
			}
		}
		if d := o.ParticipantTTL; d != 0 && (d < 5*time.Minute || d > 7*24*time.Hour) {
			add("auth.oidc.participant_ttl: must be between 5m and 168h")
		}
	}
	if c.Auth.BootstrapAdmin.Email != "" && len(c.Auth.BootstrapAdmin.Password) < c.Auth.PasswordMinLength {
		add("auth.bootstrap_admin.password: shorter than password_min_length")
	}
	if c.Live.BroadcastInterval < 50*time.Millisecond || c.Live.BroadcastInterval > 5*time.Second {
		add("live.broadcast_interval: must be between 50ms and 5s")
	}
	if r := c.Rehearsal; r.MaxSyntheticPerRun < 1 || r.MaxSyntheticPerRun > 10000 || r.MaxSyntheticPerServer < r.MaxSyntheticPerRun ||
		r.MaxSyntheticPerServer > 100000 || r.MaxRuns < 1 || r.MaxRuns > 1000 || r.RealJoiners < 0 || r.RealJoiners > 10000 ||
		r.StartsPerHour < 0 || r.MaxDuration < 5*time.Minute || r.MaxDuration > 24*time.Hour {
		add("rehearsal: max_synthetic_per_run 1-10000, max_synthetic_per_server at least that (at most 100000), max_runs 1-1000, real_joiners 0-10000, starts_per_hour >= 0, max_duration 5m-24h")
	}
	if c.Live.CodeLength < 4 || c.Live.CodeLength > 12 {
		add("live.code_length: must be between 4 and 12")
	}
	if c.Live.CodeQuarantine < time.Minute || c.Live.CodeQuarantine > 30*24*time.Hour {
		add("live.code_quarantine: must be between 1m and 720h")
	}
	if len(c.Live.ReservedCodes) > 1000 {
		add("live.reserved_codes: at most 1000 entries")
	}
	if c.Live.MaxParticipants < 1 || c.Live.MaxOpenTextPerSlide < 1 || c.Live.MaxQuestionsPerSession < 1 {
		add("live: limits must be positive")
	}
	if c.Live.Durability != "durable" && c.Live.Durability != "fast" {
		add("live.durability: must be durable or fast")
	}
	if c.Live.CommitDelay < 0 || c.Live.CommitDelay > 500*time.Millisecond {
		add("live.commit_delay: must be between 0 and 500ms")
	}
	if c.Live.CommitTimeout < 100*time.Millisecond || c.Live.CommitTimeout > 30*time.Second {
		add("live.commit_timeout: must be between 100ms and 30s")
	} else if c.Server.WriteTimeout > 0 && c.Live.CommitTimeout >= c.Server.WriteTimeout {
		add("live.commit_timeout: must be shorter than server.write_timeout")
	}
	rl := c.RateLimit
	for name, v := range map[string]float64{
		"join_per_minute_per_ip":  rl.JoinPerMinutePerIP,
		"respond_per_minute":      rl.RespondPerMinute,
		"qa_per_minute":           rl.QAPerMinute,
		"upvote_per_minute":       rl.UpvotePerMinute,
		"login_per_minute_per_ip": rl.LoginPerMinutePerIP,
		"api_per_minute_per_ip":   rl.APIPerMinutePerIP,
	} {
		if v <= 0 {
			add("rate_limit.%s: must be positive", name)
		}
	}
	if rl.CodeMissesPerMinutePerIP < 0 {
		add("rate_limit.code_misses_per_minute_per_ip: must be >= 0 (0 disables)")
	}
	switch c.Moderation.ProfanityFilter {
	case "mask", "block", "off":
	default:
		add("moderation.profanity_filter: must be mask, block or off")
	}
	if c.Privacy.RetentionDays < 0 || c.Privacy.AuditRetentionDays < 0 {
		add("privacy: retention days cannot be negative")
	}
	if c.Privacy.MinGroupSize < 1 || c.Privacy.MinGroupSize > 1000 {
		add("privacy.min_group_size: must be between 1 and 1000")
	}
	if c.Privacy.BreakdownMinGroupSize < 2 || c.Privacy.BreakdownMinGroupSize > 1000 {
		add("privacy.breakdown_min_group_size: must be between 2 and 1000")
	}
	if c.Media.MaxBytes < 1024 || c.Media.MaxBytes > 64<<20 {
		add("media.max_bytes: must be between 1KiB and 64MiB")
	}
	for _, col := range []string{c.Branding.PrimaryColor, c.Branding.AccentColor} {
		if !hexColor.MatchString(col) {
			add("branding: invalid colour %q (use #RRGGBB)", col)
		}
	}
	if !ValidAppTheme(c.Branding.AppTheme) {
		add("branding.app_theme: must be system or a theme name (%s)", strings.Join(theme.Names(), ", "))
	}
	for _, o := range append(append([]string{}, c.Branding.FontOrigins...), c.Branding.ImageOrigins...) {
		u, err := url.Parse(o)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || strings.ContainsAny(o, " ;'\"") {
			add("branding: origin %q must look like https://host", o)
		}
	}
	for _, m := range []string{c.Hardening.Landlock, c.Hardening.Seccomp} {
		switch m {
		case "off", "best_effort", "required":
		default:
			add("hardening: mode %q must be off, best_effort or required", m)
		}
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		add("logging.level: must be debug, info, warn or error")
	}
	switch c.Logging.Format {
	case "json", "text":
	default:
		add("logging.format: must be json or text")
	}
	c.finalizeMail(add)
	c.finalizeAI(add, rd)
	c.finalizeVideo(add)
	c.finalizeAudio(add)
	c.finalizeIntegrations(add)
	c.validateRBAC(add)
	c.finalizeSSO(add, rd)
	c.finalizeCompliance(add)
	c.finalizeCluster(add, rd)
	c.finalizeRateLimit(add, rd)
	c.finalizeLTI(add)
	c.finalizeScheduler(add)
	c.finalizeVersions(add)
	c.finalizeAdminSettings(add)
	return errors.Join(errs...)
}

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Roles known to the RBAC system. Kept here so config validation does not
// depend on the auth package.
var Roles = []string{"admin", "presenter", "analyst"}

func validRole(r string) bool {
	for _, x := range Roles {
		if x == r {
			return true
		}
	}
	return false
}

// RequiresMFA reports whether operators with role must use MFA.
func (c *Config) RequiresMFA(role string) bool {
	for _, r := range c.Auth.RequireMFARoles {
		if r == role {
			return true
		}
	}
	return false
}

// Redacted returns a copy with secrets removed, for logging and the overview
// API.
func (c *Config) Redacted() Config {
	r := *c
	r.Database.DSN = redact(r.Database.DSN)
	r.Auth.SecretKey = redact(r.Auth.SecretKey)
	r.Auth.BootstrapAdmin.Password = redact(r.Auth.BootstrapAdmin.Password)
	r.Auth.OIDC.ClientSecret = redact(r.Auth.OIDC.ClientSecret)
	r.Metrics.Token = redact(r.Metrics.Token)
	r.Mail.Password = redact(r.Mail.Password)
	r.Integrations.Google.ClientSecret = redact(r.Integrations.Google.ClientSecret)
	r.Cluster.Bus.Password = redact(r.Cluster.Bus.Password)
	r.Cluster.Bus.URL = redactURL(r.Cluster.Bus.URL)
	r.RateLimit.Redis.Password = redact(r.RateLimit.Redis.Password)
	r.RateLimit.Redis.URL = redactURL(r.RateLimit.Redis.URL)
	r.AI = redactAI(r.AI)
	redactSSO(&r)
	return r
}

func redact(s string) string {
	if s == "" {
		return ""
	}
	return "REDACTED"
}

// redactURL removes a password embedded in a URL.
func redactURL(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return s
	}
	if _, ok := u.User.Password(); ok {
		u.User = url.UserPassword(u.User.Username(), "REDACTED")
	}
	return u.String()
}

// AppThemeSystem is the appearance that follows the device: light or dark.
const AppThemeSystem = "system"

// AppThemes lists the appearances of the application: "system" first, then
// every theme of internal/theme.
func AppThemes() []string { return append([]string{AppThemeSystem}, theme.Names()...) }

// ValidAppTheme reports whether v is an appearance of the application.
func ValidAppTheme(v string) bool {
	if v == AppThemeSystem {
		return true
	}
	_, ok := theme.Get(v)
	return ok
}

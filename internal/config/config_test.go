package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func parse(t *testing.T, y string) (*Config, error) {
	t.Helper()
	return Parse(strings.NewReader(y))
}

func TestDefault_Valid(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.Driver != "sqlite" || c.Live.BroadcastInterval != 250*time.Millisecond {
		t.Fatalf("unexpected defaults %+v", c.Database)
	}
}

func TestParse_Empty(t *testing.T) {
	c, err := parse(t, "")
	if err != nil || c.Server.Listen != Default().Server.Listen {
		t.Fatalf("empty config: %v", err)
	}
}

func TestLoad_FullFile(t *testing.T) {
	c, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.Driver != "postgres" {
		t.Errorf("driver alias not normalised: %s", c.Database.Driver)
	}
	if !c.RequiresMFA("admin") || c.RequiresMFA("presenter") {
		t.Error("RequiresMFA")
	}
	if c.Live.BroadcastInterval != 300*time.Millisecond {
		t.Error("duration")
	}
	r := c.Redacted()
	if r.Auth.SecretKey != "REDACTED" || r.Database.DSN != "REDACTED" || r.Auth.OIDC.ClientSecret != "" {
		t.Errorf("redaction: %+v", r.Auth)
	}
	if c.Auth.SecretKey == "REDACTED" {
		t.Error("Redacted modified the original")
	}
}

func TestLoad_Missing(t *testing.T) {
	if _, err := Load("testdata/does-not-exist.yaml"); err == nil {
		t.Fatal("expected error")
	}
}

func TestParse_Negative(t *testing.T) {
	bad := map[string]string{
		"unknown key":          "server:\n  lisen: x\n",
		"bad listen":           "server:\n  listen: nope\n",
		"bad url":              "server:\n  public_url: ftp://x\n",
		"relative url":         "server:\n  public_url: /x\n",
		"bad cidr":             "server:\n  trusted_proxies: [10.0.0.1]\n",
		"bad frame":            "server:\n  frame_ancestors: [\"'self'; script-src *\"]\n",
		"empty frame":          "server:\n  frame_ancestors: [\"\"]\n",
		"tls half":             "server:\n  tls:\n    cert_file: a\n",
		"body small":           "server:\n  max_body_bytes: 10\n",
		"body big":             "server:\n  max_body_bytes: 999999999\n",
		"streams":              "server:\n  max_streams: 0\n",
		"neg duration":         "server:\n  read_timeout: -1s\n",
		"driver":               "database:\n  driver: oracle\n",
		"dsn":                  "database:\n  dsn: \"\"\n",
		"pool":                 "database:\n  max_open_conns: 0\n",
		"pw len":               "auth:\n  password_min_length: 4\n",
		"mfa role":             "auth:\n  require_mfa_roles: [root]\n",
		"short secret":         "auth:\n  secret_key: short\n",
		"no login":             "auth:\n  local_enabled: false\n",
		"oidc incomplete":      "auth:\n  oidc:\n    enabled: true\n",
		"oidc role":            "auth:\n  oidc:\n    enabled: true\n    issuer: https://x\n    client_id: a\n    redirect_url: https://y\n    default_role: god\n    role_mapping: {g: king}\n",
		"bootstrap short":      "auth:\n  bootstrap_admin:\n    email: a@b.c\n    password: short\n",
		"interval":             "live:\n  broadcast_interval: 1ms\n",
		"code":                 "live:\n  code_length: 3\n",
		"limits":               "live:\n  max_participants: 0\n",
		"durability":           "live:\n  durability: sometimes\n",
		"commit delay":         "live:\n  commit_delay: 2s\n",
		"commit delay neg":     "live:\n  commit_delay: -1ms\n",
		"commit timeout":       "live:\n  commit_timeout: 1ms\n",
		"commit vs write":      "live:\n  commit_timeout: 20s\nserver:\n  write_timeout: 10s\n",
		"code quarantine":      "live:\n  code_quarantine: 10s\n",
		"code quarantine long": "live:\n  code_quarantine: 9000h\n",
		"rate":                 "rate_limit:\n  qa_per_minute: 0\n",
		"filter":               "moderation:\n  profanity_filter: maybe\n",
		"retention":            "privacy:\n  retention_days: -1\n",
		"media":                "media:\n  max_bytes: 1\n",
		"colour":               "branding:\n  primary_color: red\n",
		"origin":               "branding:\n  font_origins: [\"http://x\"]\n",
		"origin path":          "branding:\n  image_origins: [\"https://x/path\"]\n",
		"harden":               "hardening:\n  landlock: sometimes\n",
		"log level":            "logging:\n  level: loud\n",
		"log format":           "logging:\n  format: xml\n",
		"type":                 "server:\n  max_streams: lots\n",
		"syntax":               "server: [\n",
		"secret file":          "auth:\n  secret_key_file: /nonexistent/secret\n",
	}
	for name, y := range bad {
		if _, err := parse(t, y); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestParse_AllErrorsReported(t *testing.T) {
	_, err := parse(t, "logging:\n  level: loud\n  format: xml\n")
	if err == nil || !strings.Contains(err.Error(), "logging.level") || !strings.Contains(err.Error(), "logging.format") {
		t.Fatalf("want both errors, got %v", err)
	}
}

func TestParse_EnvExpansion(t *testing.T) {
	t.Setenv("PLENUM_TEST_DSN", "file:env.db")
	c, err := parse(t, "database:\n  dsn: ${PLENUM_TEST_DSN}\nserver:\n  listen: ${PLENUM_TEST_UNSET:-127.0.0.1:9999}\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.DSN != "file:env.db" || c.Server.Listen != "127.0.0.1:9999" {
		t.Fatalf("expansion: %q %q", c.Database.DSN, c.Server.Listen)
	}
	if _, err := parse(t, "database:\n  dsn: ${PLENUM_TEST_DEFINITELY_UNSET}\n"); err == nil {
		t.Fatal("unset variable must fail")
	}
}

func TestParse_SecretFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, v string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	key := write("key", "  abcdefghijklmnopqrstuvwxyz0123456789  \n")
	dsn := write("dsn", "file:secret.db\n")
	pw := write("pw", "correct horse battery staple")
	tok := write("tok", "metrics-token")
	cs := write("cs", "client-secret")
	big := write("big", strings.Repeat("x", 70<<10))
	y := "auth:\n  secret_key_file: " + key + "\n  bootstrap_admin:\n    email: a@b.c\n    password_file: " + pw +
		"\n  oidc:\n    client_secret_file: " + cs + "\ndatabase:\n  dsn_file: " + dsn + "\nmetrics:\n  token_file: " + tok + "\n"
	c, err := parse(t, y)
	if err != nil {
		t.Fatal(err)
	}
	if c.Auth.SecretKey != "abcdefghijklmnopqrstuvwxyz0123456789" || c.Database.DSN != "file:secret.db" ||
		c.Auth.BootstrapAdmin.Password != "correct horse battery staple" || c.Metrics.Token != "metrics-token" || c.Auth.OIDC.ClientSecret != "client-secret" {
		t.Fatalf("secrets not loaded: %+v", c.Auth)
	}
	if _, err := parse(t, "metrics:\n  token_file: "+big+"\n"); err == nil {
		t.Fatal("oversized secret file accepted")
	}
	if _, err := parse(t, "metrics:\n  token_file: "+dir+"\n"); err == nil {
		t.Fatal("directory as secret file accepted")
	}
}

func TestParse_SizeResource(t *testing.T) {
	big := "# " + strings.Repeat("x", MaxConfigBytes+10) + "\n"
	if _, err := parse(t, big); err == nil {
		t.Fatal("oversized config accepted")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, os.ErrClosed }

func TestParse_Resilience(t *testing.T) {
	if _, err := Parse(errReader{}); err == nil {
		t.Fatal("read error not propagated")
	}
}

func TestParse_DriverAliases(t *testing.T) {
	for in, want := range map[string]string{"mariadb": "mysql", "pgx": "postgres", "mysql": "mysql", "sqlite": "sqlite"} {
		c, err := parse(t, "database:\n  driver: "+in+"\n")
		if err != nil || c.Database.Driver != want {
			t.Errorf("%s: %v %v", in, c, err)
		}
	}
}

func TestParse_Encoding(t *testing.T) {
	c, err := parse(t, "branding:\n  product_name: \"Röstlådan – Åsa & Ørjan\"\n")
	if err != nil || c.Branding.ProductName != "Röstlådan – Åsa & Ørjan" {
		t.Fatalf("%v %q", err, c.Branding.ProductName)
	}
}

func TestRedact_Empty(t *testing.T) {
	if redact("") != "" || redact("x") != "REDACTED" {
		t.Fatal("redact")
	}
}

func TestSampleConfigs(t *testing.T) {
	// Validate every sample shipped in /config (if present) so docs never rot.
	files, _ := filepath.Glob("../../config/*.yaml")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "${") || strings.Contains(string(b), "_file:") || strings.Contains(string(b), "cert_file") {
			continue // needs environment; validated in CI with variables set
		}
		if _, err := Load(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func FuzzConfigParse(f *testing.F) {
	f.Add("server:\n  listen: 127.0.0.1:1\n")
	f.Add("database: {driver: mariadb}")
	f.Add("${X:-y}")
	f.Add("[")
	f.Fuzz(func(t *testing.T, y string) {
		c, err := Parse(strings.NewReader(y))
		if err == nil && c == nil {
			t.Fatal("nil config without error")
		}
	})
}

func TestValidate_CodeMissesNegativeRejected(t *testing.T) {
	c := Default()
	c.RateLimit.CodeMissesPerMinutePerIP = -1
	if c.finalize() == nil {
		t.Fatal("negative code_misses_per_minute_per_ip must be rejected")
	}
	c.RateLimit.CodeMissesPerMinutePerIP = 0
	if err := c.finalize(); err != nil {
		t.Fatalf("0 disables the guard and must be valid: %v", err)
	}
}

func TestValidate_BoundaryMinGroupSize(t *testing.T) {
	if Default().Privacy.MinGroupSize != 5 {
		t.Fatal("default min_group_size must be 5")
	}
	for v, ok := range map[int]bool{0: false, 1: true, 5: true, 1000: true, 1001: false, -3: false} {
		c := Default()
		c.Privacy.MinGroupSize = v
		if err := c.finalize(); (err == nil) != ok {
			t.Errorf("min_group_size %d: %v", v, err)
		}
	}
	c, err := parse(t, "privacy:\n  min_group_size: 10\n")
	if err != nil || c.Privacy.MinGroupSize != 10 {
		t.Fatalf("parse: %v", err)
	}
}

func TestParse_LiveDurability(t *testing.T) {
	c, err := parse(t, "")
	if err != nil || c.Live.Durability != "durable" || c.Live.CommitDelay != 10*time.Millisecond || c.Live.CommitTimeout != 5*time.Second {
		t.Fatal(c.Live, err)
	}
	c, err = parse(t, "live:\n  durability: fast\n  commit_delay: 0s\n  commit_timeout: 2s\n")
	if err != nil || c.Live.Durability != "fast" || c.Live.CommitDelay != 0 || c.Live.CommitTimeout != 2*time.Second {
		t.Fatal(c.Live, err)
	}
}

func TestValidate_BoundaryBreakdownMinGroupSize(t *testing.T) {
	if Default().Privacy.BreakdownMinGroupSize != 5 {
		t.Fatal("default breakdown_min_group_size must be 5")
	}
	for v, ok := range map[int]bool{0: false, 1: false, 2: true, 5: true, 1000: true, 1001: false} {
		c := Default()
		c.Privacy.BreakdownMinGroupSize = v
		if err := c.finalize(); (err == nil) != ok {
			t.Errorf("breakdown_min_group_size %d: %v", v, err)
		}
	}
	c, err := parse(t, "privacy:\n  breakdown_min_group_size: 12\n")
	if err != nil || c.Privacy.BreakdownMinGroupSize != 12 {
		t.Fatalf("parse: %v", err)
	}
}

func TestValidate_BoundarySettingsPoll(t *testing.T) {
	if Default().AdminSettings.PollInterval != 2*time.Second {
		t.Fatal("default admin_settings.poll_interval must be 2s")
	}
	for v, ok := range map[time.Duration]bool{0: false, 499 * time.Millisecond: false, MinSettingsPoll: true, 2 * time.Second: true, MaxSettingsPoll: true, MaxSettingsPoll + time.Second: false, -time.Second: false} {
		c := Default()
		c.AdminSettings.PollInterval = v
		if err := c.finalize(); (err == nil) != ok {
			t.Errorf("poll_interval %v: %v", v, err)
		}
	}
	c, err := parse(t, "admin_settings:\n  poll_interval: 30s\n")
	if err != nil || c.AdminSettings.PollInterval != 30*time.Second {
		t.Fatalf("parse: %v", err)
	}
	if f := Lookup("admin_settings.poll_interval"); f == nil || f.ReadOnly != ROOperator {
		t.Fatalf("poll_interval must be file-only: %+v", f)
	}
}

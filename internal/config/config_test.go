package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDefault_IsValid(t *testing.T) {
	c := Default()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.SecureCookies() {
		t.Error("plain-http dev default should not force Secure cookies")
	}
	cfg, err := Load("")
	if err != nil || cfg.Server.Listen != "127.0.0.1:8080" {
		t.Fatalf("Load(\"\"): %v", err)
	}
}

func TestLoad_Corpus(t *testing.T) {
	t.Setenv("PLENUM_TEST_DB_PASS", "s3cr$t")
	cases := map[string]string{ // file -> substring of the expected error ("" = valid)
		"minimal.yaml":        "",
		"full.yaml":           "",
		"typo.yaml":           "field lisen not found",
		"typo_nested.yaml":    "field client_secrett not found",
		"wrong_type.yaml":     "cannot unmarshal",
		"malformed.yaml":      "parse config",
		"invalid_values.yaml": "server.listen",
	}
	for file, wantErr := range cases {
		t.Run(file, func(t *testing.T) {
			_, err := Load(filepath.Join("testdata", file))
			if wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if wantErr != "" && (err == nil || !strings.Contains(err.Error(), wantErr)) {
				t.Fatalf("got %v, want %q", err, wantErr)
			}
		})
	}
}

func TestLoad_Full_Logical(t *testing.T) {
	t.Setenv("PLENUM_TEST_DB_PASS", "s3cr$t")
	c, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.Driver != "mysql" {
		t.Errorf("mariadb alias not normalised: %q", c.Database.Driver)
	}
	if !strings.Contains(c.Database.DSN, "plenum:s3cr$t@") {
		t.Errorf("env not expanded: %q", c.Database.DSN)
	}
	if c.Server.ReadTimeout != 10*time.Second || c.Live.CodeLength != 8 || c.Branding.ProductName != "Röstå 🗳️" {
		t.Errorf("values: %+v", c)
	}
	// Defaults survive for keys not in the file.
	if c.Auth.CookieName != "plenum_session" || c.Live.MaxTextLength != 280 {
		t.Error("defaults lost")
	}
	if !c.SecureCookies() {
		t.Error("TLS config should imply Secure cookies")
	}
}

func TestLoad_InvalidValues_ReportsAll(t *testing.T) {
	_, err := Load("testdata/invalid_values.yaml")
	if err == nil {
		t.Fatal("accepted")
	}
	for _, want := range []string{
		"server.listen", "public_url", "tls_cert and server.tls_key", "trusted_proxies", "max_body_bytes",
		"database.driver", "database.dsn", "storage.data_dir", "max_upload_bytes", "password_min_length",
		"session_ttl", "default_role", "required_roles",
		"issuer, client_id and redirect_url", "role_mapping[x]", "code_length", "broadcast_interval",
		"results_retention", "max_text_length", "primary_color", "accent_color", "logging.level",
		"logging.format", "monitoring.token",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q", want)
		}
	}
}

func TestLoad_Negative(t *testing.T) {
	if _, err := Load("testdata/does-not-exist.yaml"); err == nil {
		t.Error("missing file accepted")
	}
	dir := t.TempDir()
	if _, err := Load(dir); err == nil {
		t.Error("directory accepted")
	}
	// Multiple documents / empty document.
	p := filepath.Join(dir, "empty.yaml")
	_ = os.WriteFile(p, nil, 0o600)
	if _, err := Load(p); err == nil {
		t.Error("empty config file accepted")
	}
	c := Default()
	c.Auth.LocalLogin = false
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "local_login or auth.oidc.enabled") {
		t.Errorf("no login method: %v", err)
	}
}

func TestLoad_SizeResource(t *testing.T) {
	p := filepath.Join(t.TempDir(), "big.yaml")
	big := "server:\n  listen: \"127.0.0.1:1\"\n#" + strings.Repeat("x", 1<<20)
	if err := os.WriteFile(p, []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized config: %v", err)
	}
}

func TestExpandEnv_Logical_Security(t *testing.T) {
	t.Setenv("PLENUM_A", "alpha")
	t.Setenv("lower", "nope")
	cases := map[string]string{
		"${PLENUM_A}":            "alpha",
		"x${PLENUM_A}y":          "xalphay",
		"$PLENUM_A":              "$PLENUM_A", // only braced form
		"pa$$word":               "pa$$word",
		"${lower}":               "${lower}",
		"${PLENUM_UNSET_XYZ}":    "",
		"${ PLENUM_A }":          "${ PLENUM_A }",
		"${PLENUM_A":             "${PLENUM_A",
		"${PLENUM_A}${PLENUM_A}": "alphaalpha",
	}
	for in, want := range cases {
		if got := expandEnv(in); got != want {
			t.Errorf("expandEnv(%q) = %q, want %q", in, got, want)
		}
	}
	// Expanded values are not re-expanded (no recursive injection).
	t.Setenv("PLENUM_B", "${PLENUM_A}")
	if got := expandEnv("${PLENUM_B}"); got != "${PLENUM_A}" {
		t.Errorf("recursive expansion: %q", got)
	}
}

func writeSecret(t *testing.T, dir, name, val string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(val), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSecretFiles_Security_Permissions(t *testing.T) {
	t.Setenv("PLENUM_ALLOW_INSECURE_SECRET_PERMS", "")
	dir := t.TempDir()
	good := writeSecret(t, dir, "token", "  0123456789abcdef-token \n", 0o600)
	cfgPath := filepath.Join(dir, "c.yaml")
	write := func(body string) {
		if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("monitoring:\n  token_file: " + good + "\n")
	c, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if c.Monitoring.Token != "0123456789abcdef-token" {
		t.Errorf("secret not trimmed/loaded: %q", c.Monitoring.Token)
	}
	for _, mode := range []os.FileMode{0o640, 0o604, 0o644, 0o666, 0o610} {
		p := writeSecret(t, dir, "loose", "0123456789abcdef-token", mode)
		write("monitoring:\n  token_file: " + p + "\n")
		if _, err := Load(cfgPath); err == nil || !strings.Contains(err.Error(), "group/world") {
			t.Errorf("mode %o accepted: %v", mode, err)
		}
	}
	// Escape hatch for container secrets mounted with loose modes.
	t.Setenv("PLENUM_ALLOW_INSECURE_SECRET_PERMS", "1")
	p := writeSecret(t, dir, "loose2", "0123456789abcdef-token", 0o644)
	write("monitoring:\n  token_file: " + p + "\n")
	if _, err := Load(cfgPath); err != nil {
		t.Errorf("override ignored: %v", err)
	}
	t.Setenv("PLENUM_ALLOW_INSECURE_SECRET_PERMS", "")
	write("monitoring:\n  token_file: " + filepath.Join(dir, "missing") + "\n")
	if _, err := Load(cfgPath); err == nil {
		t.Error("missing secret file accepted")
	}
	// Unreadable (mode 000) file: owner bits only, passes the perm check but read fails (unless root).
	if os.Geteuid() != 0 {
		p := writeSecret(t, dir, "noread", "x", 0o000)
		write("monitoring:\n  token_file: " + p + "\n")
		if _, err := Load(cfgPath); err == nil {
			t.Error("unreadable secret accepted")
		}
	} else {
		dirSecret := filepath.Join(dir, "asdir")
		_ = os.Mkdir(dirSecret, 0o700)
		write("monitoring:\n  token_file: " + dirSecret + "\n")
		if _, err := Load(cfgPath); err == nil {
			t.Error("directory as secret accepted")
		}
	}
}

func TestSecretFiles_AllFields(t *testing.T) {
	dir := t.TempDir()
	dsn := writeSecret(t, dir, "dsn", "file:x.db", 0o600)
	cs := writeSecret(t, dir, "cs", "client-secret", 0o400)
	ap := writeSecret(t, dir, "ap", "Admin-Pässwörd-1", 0o600)
	ek := writeSecret(t, dir, "ek", strings.Repeat("k", 40), 0o600)
	cfgPath := filepath.Join(dir, "c.yaml")
	body := "database:\n  dsn_file: " + dsn + "\nauth:\n  oidc:\n    client_secret_file: " + cs +
		"\n  bootstrap:\n    admin_password_file: " + ap + "\n  mfa:\n    encryption_key_file: " + ek + "\n"
	_ = os.WriteFile(cfgPath, []byte(body), 0o600)
	c, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.DSN != "file:x.db" || c.Auth.OIDC.ClientSecret != "client-secret" ||
		c.Auth.Bootstrap.AdminPassword != "Admin-Pässwörd-1" || len(c.Auth.MFA.EncryptionKey) != 40 {
		t.Errorf("secrets: %+v", c.Auth)
	}
	if s, err := readSecret(""); s != "" || err != nil {
		t.Error("empty path")
	}
}

func TestValidate_Boundary(t *testing.T) {
	type mut func(*Config)
	ok := []mut{
		func(c *Config) { c.Server.MaxBodyBytes = 64 << 20 },
		func(c *Config) { c.Storage.MaxUploadBytes = 256 << 20 },
		func(c *Config) { c.Auth.PasswordMinLength = 8 },
		func(c *Config) { c.Auth.SessionTTL, c.Auth.SessionIdleTTL = time.Minute, time.Minute },
		func(c *Config) { c.Live.CodeLength = 6 },
		func(c *Config) { c.Live.CodeLength = 10 },
		func(c *Config) { c.Live.BroadcastInterval = 50 * time.Millisecond },
		func(c *Config) { c.Live.ResultsRetention = 0 },
		func(c *Config) { c.Live.MaxTextLength = 10 },
		func(c *Config) { c.Live.MaxTextLength = 4000 },
		func(c *Config) { c.Monitoring.Token = strings.Repeat("t", 16) },
		func(c *Config) { c.Branding.PrimaryColor, c.Branding.AccentColor = "", "" },
		func(c *Config) { c.Database.Driver = "postgres" },
		func(c *Config) { c.Server.PublicURL = "http://localhost:8080" },
	}
	bad := []mut{
		func(c *Config) { c.Server.MaxBodyBytes = 64<<20 + 1 },
		func(c *Config) { c.Storage.MaxUploadBytes = 0 },
		func(c *Config) { c.Auth.SessionIdleTTL = time.Minute - 1 },
		func(c *Config) { c.Live.CodeLength = 5 },
		func(c *Config) { c.Live.BroadcastInterval = 49 * time.Millisecond },
		func(c *Config) { c.Live.MaxTextLength = 4001 },
		func(c *Config) { c.Monitoring.Token = strings.Repeat("t", 15) },
		func(c *Config) { c.Server.PublicURL = "https://" },
		func(c *Config) { c.Server.PublicURL = "://bad" },
		func(c *Config) { c.Server.PublicURL = "javascript:alert(1)" },
		func(c *Config) { c.Branding.PrimaryColor = "#12345G" },
		func(c *Config) { c.Branding.PrimaryColor = "#123456;" },
		func(c *Config) { c.Server.Listen = "" },
	}
	for i, m := range ok {
		c := Default()
		m(c)
		if err := c.Validate(); err != nil {
			t.Errorf("ok[%d]: %v", i, err)
		}
	}
	for i, m := range bad {
		c := Default()
		m(c)
		if err := c.Validate(); err == nil {
			t.Errorf("bad[%d] accepted", i)
		}
	}
}

func TestSecureCookies_Logical(t *testing.T) {
	c := Default()
	c.Server.PublicURL = "https://x.se"
	if !c.SecureCookies() {
		t.Error("https public url")
	}
	f := false
	c.Auth.CookieSecure = &f
	if c.SecureCookies() {
		t.Error("explicit false ignored")
	}
	tr := true
	c = Default()
	c.Auth.CookieSecure = &tr
	if !c.SecureCookies() {
		t.Error("explicit true ignored")
	}
}

func TestLoad_EncodingWhitespace(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]bool{ // body -> valid
		"\xEF\xBB\xBFlogging:\n  level: warn\n":                  true,
		"logging:\n\tlevel: warn\n":                              false, // tabs are not YAML indentation
		"logging:\r\n  level: warn\r\n":                          true,
		"   \n\n# only comments\n":                               false,
		"branding:\n  footer_text: \"Åäö ÆØÅ 😀 \u200b مرحبا\"\n": true,
		"branding:\n  footer_text: \"bad \xff\"\n":               false,
		"logging:\n  level: \" info \"\n":                        false,
	}
	i := 0
	for body, valid := range cases {
		i++
		p := filepath.Join(dir, "c"+string(rune('a'+i))+".yaml")
		_ = os.WriteFile(p, []byte(body), 0o600)
		_, err := Load(p)
		if valid && err != nil {
			t.Errorf("%q: %v", body, err)
		}
		if !valid && err == nil {
			t.Errorf("%q accepted", body)
		}
	}
}

func TestLoad_Concurrency(t *testing.T) {
	t.Setenv("PLENUM_TEST_DB_PASS", "x")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := Load("testdata/full.yaml")
			if err != nil || c.Database.Driver != "mysql" {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	// Default returns independent copies.
	a, b := Default(), Default()
	a.Storage.AllowedTypes[0] = "x"
	if b.Storage.AllowedTypes[0] == "x" {
		t.Error("Default shares slices")
	}
}

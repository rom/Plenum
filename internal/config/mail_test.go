package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMail_DefaultsDisabled(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if c.Mail.Enabled() || c.Mail.Port != 587 || c.Mail.Security != "starttls" || c.Mail.Timeout != 15*time.Second {
		t.Fatalf("mail defaults: %+v", c.Mail)
	}
	if c.Auth.PasswordResetTTL != 30*time.Minute || c.Auth.InviteTTL != 72*time.Hour {
		t.Fatalf("ttl defaults: %v %v", c.Auth.PasswordResetTTL, c.Auth.InviteTTL)
	}
	if c.Sharing.UserSearch != "prefix" || !c.Sharing.Notify {
		t.Fatalf("sharing defaults: %+v", c.Sharing)
	}
}

func TestMail_Valid(t *testing.T) {
	dir := t.TempDir()
	pw := filepath.Join(dir, "smtp")
	if err := os.WriteFile(pw, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := parse(t, `
mail:
  host: " smtp.example.com "
  port: 465
  username: plenum
  password_file: `+pw+`
  from: "Plenum <plenum@example.com>"
  security: tls
  timeout: 5s
auth:
  password_reset_ttl: 1h
  invite_ttl: 720h
sharing:
  user_search: exact
  notify: false
`)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Mail.Enabled() || c.Mail.Host != "smtp.example.com" || c.Mail.Password != "s3cret" || c.Sharing.UserSearch != "exact" || c.Sharing.Notify {
		t.Fatalf("parsed: %+v %+v", c.Mail, c.Sharing)
	}
	if r := c.Redacted(); r.Mail.Password != "REDACTED" || c.Mail.Password != "s3cret" {
		t.Fatal("mail password not redacted")
	}
	// A local relay without TLS is fine when no credentials are sent.
	if _, err := parse(t, "mail: {host: localhost, port: 25, from: a@b.se, security: none, username: u}"); err != nil {
		t.Fatal(err)
	}
	if _, err := parse(t, "mail: {host: 127.0.0.1, port: 25, from: a@b.se, security: none, username: u}"); err != nil {
		t.Fatal(err)
	}
	if _, err := parse(t, "mail: {host: relay.internal, port: 25, from: a@b.se, security: none}"); err != nil {
		t.Fatal(err)
	}
}

func TestMail_Invalid(t *testing.T) {
	base := "from: a@example.com, host: smtp.example.com"
	cases := map[string]string{
		"mail: {" + base + ", port: 0}":                            "mail.port",
		"mail: {" + base + ", port: 70000}":                        "mail.port",
		"mail: {host: smtp.example.com}":                           "mail.from",
		"mail: {host: smtp.example.com, from: not-an-address}":     "mail.from",
		"mail: {host: 'smtp.example.com:25', from: a@example.com}": "mail.host",
		"mail: {host: 'a b', from: a@example.com}":                 "mail.host",
		"mail: {" + base + ", timeout: 0s}":                        "mail.timeout",
		"mail: {" + base + ", timeout: 3m}":                        "mail.timeout",
		"mail: {" + base + ", security: ssl}":                      "mail.security",
		"mail: {" + base + ", security: none, username: u}":        "localhost",
		"mail: {" + base + ", username: \"u\\r\\nRCPT TO:<x@y>\"}": "line breaks",
		"mail: {" + base + ", password_file: /does/not/exist}":     "mail.password_file",
		"auth: {password_reset_ttl: 5m}":                           "auth.password_reset_ttl",
		"auth: {password_reset_ttl: 2h}":                           "auth.password_reset_ttl",
		"auth: {invite_ttl: 30m}":                                  "auth.invite_ttl",
		"auth: {invite_ttl: 721h}":                                 "auth.invite_ttl",
		"sharing: {user_search: fuzzy}":                            "sharing.user_search",
		"sharing: {user_search: ''}":                               "sharing.user_search",
		"mail: {" + base + ", smtp_host: x}":                       "smtp_host",
	}
	for y, want := range cases {
		_, err := parse(t, y)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want error mentioning %q", y, err, want)
		}
	}
}

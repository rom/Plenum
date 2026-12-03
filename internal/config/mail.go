package config

import (
	"net"
	"net/mail"
	"strings"
	"time"
)

// finalizeMail validates the mail, sharing and account-link settings.
func (c *Config) finalizeMail(add func(string, ...any)) {
	if d := c.Auth.PasswordResetTTL; d < 30*time.Minute || d > time.Hour {
		add("auth.password_reset_ttl: must be between 30m and 1h")
	}
	if d := c.Auth.InviteTTL; d < time.Hour || d > 30*24*time.Hour {
		add("auth.invite_ttl: must be between 1h and 720h (30 days)")
	}
	switch c.Sharing.UserSearch {
	case "prefix", "exact":
	default:
		add("sharing.user_search: must be prefix or exact")
	}
	m := &c.Mail
	m.Host = strings.TrimSpace(m.Host)
	if m.Host == "" {
		return
	}
	if strings.ContainsAny(m.Host, " /\\\r\n:@") {
		add("mail.host: must be a host name or IP address without a port")
	}
	if m.Port < 1 || m.Port > 65535 {
		add("mail.port: must be between 1 and 65535")
	}
	if a, err := mail.ParseAddress(m.From); err != nil || strings.ContainsAny(m.From, "\r\n") || a.Address == "" {
		add("mail.from: must be an e-mail address such as \"Plenum <plenum@example.com>\"")
	}
	if m.Timeout < time.Second || m.Timeout > 2*time.Minute {
		add("mail.timeout: must be between 1s and 2m")
	}
	if strings.ContainsAny(m.Username+m.Password, "\r\n") {
		add("mail: username and password cannot contain line breaks")
	}
	switch m.Security {
	case "starttls", "tls":
	case "none":
		// Credentials are never sent over an unencrypted connection to a
		// remote host (net/smtp refuses too; this fails at startup instead).
		if m.Username != "" && !isLoopback(m.Host) {
			add("mail.security: \"none\" with a username is only allowed for a localhost relay")
		}
	default:
		add("mail.security: must be starttls, tls or none")
	}
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

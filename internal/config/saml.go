package config

import (
	"net/url"
	"strings"
	"time"
)

// SAML configures single sign-on as a SAML 2.0 service provider
// (SP-initiated, HTTP-Redirect AuthnRequest, HTTP-POST Response).
type SAML struct {
	Enabled bool `yaml:"enabled"`
	// Name is the label on the login button.
	Name string `yaml:"name"`
	// EntityID is the SP entity ID. Empty means
	// <public_url>/api/v1/auth/saml/metadata.
	EntityID string `yaml:"entity_id"`
	// IDPMetadataFile or IDPMetadataURL (https only) supply the IdP
	// metadata: entity ID, SSO endpoint and signing certificates.
	IDPMetadataFile string `yaml:"idp_metadata_file"`
	IDPMetadataURL  string `yaml:"idp_metadata_url"`
	// MetadataRefresh is how often the metadata is re-read.
	MetadataRefresh time.Duration `yaml:"metadata_refresh"`
	// SPCertFile and SPKeyFile (PEM) are optional: with them Plenum signs
	// AuthnRequests (when SignRequests is set) and can decrypt encrypted
	// assertions.
	SPCertFile   string `yaml:"sp_cert_file"`
	SPKeyFile    string `yaml:"sp_key_file"`
	SignRequests bool   `yaml:"sign_requests"`
	// NameIDFormat requested from the IdP: "", "persistent",
	// "emailAddress", "unspecified" or "transient".
	NameIDFormat string `yaml:"name_id_format"`
	// Attribute names; empty means "try the well-known names".
	EmailAttribute  string            `yaml:"email_attribute"`
	NameAttribute   string            `yaml:"name_attribute"`
	GroupsAttribute string            `yaml:"groups_attribute"`
	RoleMapping     map[string]string `yaml:"role_mapping"`
	DefaultRole     string            `yaml:"default_role"`
	AllowedDomains  []string          `yaml:"allowed_domains"`
	LinkByEmail     bool              `yaml:"link_by_email"`
	// RequireAuthnContext refuses logins whose AuthnContextClassRef is not
	// in the list (and asks the IdP for one of them).
	RequireAuthnContext []string `yaml:"require_authn_context"`
	// MFAAuthnContexts are AuthnContextClassRef values that satisfy
	// require_mfa_roles.
	MFAAuthnContexts []string `yaml:"mfa_authn_contexts"`
	// ClockSkew tolerated on NotBefore/NotOnOrAfter.
	ClockSkew time.Duration `yaml:"clock_skew"`
}

// SCIM configures SCIM 2.0 user and group provisioning under /scim/v2/.
type SCIM struct {
	Enabled bool        `yaml:"enabled"`
	Tokens  []SCIMToken `yaml:"tokens"`
	// DeleteMode is "deactivate" (DELETE disables the account) or
	// "delete" (DELETE removes it).
	DeleteMode string `yaml:"delete_mode"`
	// DefaultRole is the role of provisioned users without a mapped group.
	DefaultRole string `yaml:"default_role"`
	// GroupRoleMapping maps a SCIM group displayName to a Plenum role.
	GroupRoleMapping map[string]string `yaml:"group_role_mapping"`
	// RequestsPerMinute limits SCIM requests per token.
	RequestsPerMinute float64 `yaml:"requests_per_minute"`
}

// SCIMToken is one named bearer token for a provisioning client.
type SCIMToken struct {
	Name      string `yaml:"name"`
	Token     string `yaml:"token"`
	TokenFile string `yaml:"token_file"`
}

// SAMLNameIDFormats maps the short names to SAML URNs.
var SAMLNameIDFormats = map[string]string{
	"":             "",
	"persistent":   "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent",
	"transient":    "urn:oasis:names:tc:SAML:2.0:nameid-format:transient",
	"emailAddress": "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress",
	"unspecified":  "urn:oasis:names:tc:SAML:1.1:nameid-format:unspecified",
}

func defaultSAML() SAML {
	return SAML{Name: "Single sign-on (SAML)", MetadataRefresh: 24 * time.Hour, DefaultRole: "presenter",
		LinkByEmail: true, ClockSkew: 2 * time.Minute}
}

func defaultSCIM() SCIM {
	return SCIM{DeleteMode: "deactivate", DefaultRole: "presenter", RequestsPerMinute: 600}
}

// SAMLEntityID returns the effective SP entity ID.
func (c *Config) SAMLEntityID() string {
	if c.Auth.SAML.EntityID != "" {
		return c.Auth.SAML.EntityID
	}
	return strings.TrimRight(c.Server.PublicURL, "/") + "/api/v1/auth/saml/metadata"
}

// SAMLACSURL returns the assertion consumer service URL.
func (c *Config) SAMLACSURL() string {
	return strings.TrimRight(c.Server.PublicURL, "/") + "/api/v1/auth/saml/acs"
}

// finalizeSSO validates SAML and SCIM settings and reads their secrets.
func (c *Config) finalizeSSO(add func(string, ...any), rd secretReader) {
	s := &c.Auth.SAML
	if s.Enabled {
		if (s.IDPMetadataFile == "") == (s.IDPMetadataURL == "") {
			add("auth.saml: set exactly one of idp_metadata_file and idp_metadata_url")
		}
		if s.IDPMetadataURL != "" {
			if u, err := url.Parse(s.IDPMetadataURL); err != nil || u.Scheme != "https" || u.Host == "" {
				add("auth.saml.idp_metadata_url: must be an absolute https URL")
			}
		}
		if s.MetadataRefresh < time.Hour || s.MetadataRefresh > 7*24*time.Hour {
			add("auth.saml.metadata_refresh: must be between 1h and 168h")
		}
		if (s.SPCertFile == "") != (s.SPKeyFile == "") {
			add("auth.saml: sp_cert_file and sp_key_file must both be set")
		}
		if s.SignRequests && s.SPKeyFile == "" {
			add("auth.saml.sign_requests: needs sp_cert_file and sp_key_file")
		}
		if _, ok := SAMLNameIDFormats[s.NameIDFormat]; !ok {
			add("auth.saml.name_id_format: must be persistent, transient, emailAddress or unspecified")
		}
		if s.DefaultRole != "" && !validRole(s.DefaultRole) {
			add("auth.saml.default_role: unknown role %q", s.DefaultRole)
		}
		for k, v := range s.RoleMapping {
			if !validRole(v) {
				add("auth.saml.role_mapping[%s]: unknown role %q", k, v)
			}
		}
		if s.ClockSkew < 0 || s.ClockSkew > 5*time.Minute {
			add("auth.saml.clock_skew: must be between 0 and 5m")
		}
		if u, err := url.Parse(c.Server.PublicURL); err == nil && u.Scheme != "https" {
			h := u.Hostname()
			if h != "localhost" && h != "127.0.0.1" && h != "::1" {
				add("auth.saml: server.public_url must use https (the IdP posts the login back cross-site, which needs a Secure cookie)")
			}
		}
	}
	m := &c.SCIM
	if !m.Enabled {
		return
	}
	if len(m.Tokens) == 0 {
		add("scim.tokens: at least one token is required")
	}
	names := map[string]bool{}
	for i := range m.Tokens {
		t := &m.Tokens[i]
		if t.TokenFile != "" {
			v, err := rd(t.TokenFile)
			if err != nil {
				add("scim.tokens[%d].token_file: %v", i, err)
				continue
			}
			t.Token = v
		}
		if t.Name == "" || len(t.Name) > 64 || strings.ContainsAny(t.Name, " \t\r\n:") {
			add("scim.tokens[%d].name: required, at most 64 characters, no spaces or colons", i)
		}
		if names[t.Name] {
			add("scim.tokens[%d].name: duplicate name %q", i, t.Name)
		}
		names[t.Name] = true
		if len(t.Token) < 32 {
			add("scim.tokens[%d]: token must be at least 32 characters", i)
		}
	}
	switch m.DeleteMode {
	case "deactivate", "delete":
	default:
		add("scim.delete_mode: must be deactivate or delete")
	}
	if !validRole(m.DefaultRole) {
		add("scim.default_role: unknown role %q", m.DefaultRole)
	}
	for k, v := range m.GroupRoleMapping {
		if !validRole(v) {
			add("scim.group_role_mapping[%s]: unknown role %q", k, v)
		}
	}
	if m.RequestsPerMinute <= 0 {
		add("scim.requests_per_minute: must be positive")
	}
}

// redactSSO removes SCIM tokens from a redacted copy.
func redactSSO(r *Config) {
	toks := make([]SCIMToken, len(r.SCIM.Tokens))
	for i, t := range r.SCIM.Tokens {
		toks[i] = SCIMToken{Name: t.Name, Token: redact(t.Token), TokenFile: t.TokenFile}
	}
	r.SCIM.Tokens = toks
}

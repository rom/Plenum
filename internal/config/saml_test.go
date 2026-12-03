package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSSO_LogicValid(t *testing.T) {
	dir := t.TempDir()
	tok := filepath.Join(dir, "tok")
	if err := os.WriteFile(tok, []byte("  0123456789abcdef0123456789abcdef-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Parse(strings.NewReader(`
server:
  public_url: https://plenum.example.se/
auth:
  local_enabled: false
  saml:
    enabled: true
    idp_metadata_url: https://login.example.com/federationmetadata.xml
    name_id_format: persistent
    role_mapping: {admins: admin}
    require_authn_context: [urn:x]
scim:
  enabled: true
  tokens:
    - name: entra
      token_file: ` + tok + `
    - name: okta
      token: 0123456789abcdef0123456789abcdef-inline
  group_role_mapping: {Plenum Admins: admin}
  delete_mode: delete
`))
	if err != nil {
		t.Fatal(err)
	}
	if c.SCIM.Tokens[0].Token != "0123456789abcdef0123456789abcdef-file" {
		t.Fatal(c.SCIM.Tokens[0].Token)
	}
	if c.SAMLEntityID() != "https://plenum.example.se/api/v1/auth/saml/metadata" || c.SAMLACSURL() != "https://plenum.example.se/api/v1/auth/saml/acs" {
		t.Fatal(c.SAMLEntityID(), c.SAMLACSURL())
	}
	c.Auth.SAML.EntityID = "urn:plenum"
	if c.SAMLEntityID() != "urn:plenum" {
		t.Fatal(c.SAMLEntityID())
	}
	r := c.Redacted()
	if r.SCIM.Tokens[0].Token != "REDACTED" || c.SCIM.Tokens[0].Token == "REDACTED" || r.SCIM.Tokens[1].Name != "okta" {
		t.Fatal(r.SCIM.Tokens)
	}
}

func TestSSO_Negative(t *testing.T) {
	cases := map[string]string{
		"no metadata":        "auth:\n  saml:\n    enabled: true\n",
		"both metadata":      "auth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n    idp_metadata_url: https://x/\n",
		"http metadata":      "auth:\n  saml:\n    enabled: true\n    idp_metadata_url: http://x/md\n",
		"refresh":            "auth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n    metadata_refresh: 1m\n",
		"half key":           "auth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n    sp_cert_file: c\n",
		"sign without key":   "auth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n    sign_requests: true\n",
		"nameid":             "auth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n    name_id_format: x509\n",
		"default role":       "auth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n    default_role: god\n",
		"role mapping":       "auth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n    role_mapping: {g: god}\n",
		"skew":               "auth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n    clock_skew: 10m\n",
		"http public url":    "server:\n  public_url: http://plenum.example.se\nauth:\n  saml:\n    enabled: true\n    idp_metadata_file: a\n",
		"no tokens":          "scim:\n  enabled: true\n",
		"short token":        "scim:\n  enabled: true\n  tokens: [{name: a, token: short}]\n",
		"bad name":           "scim:\n  enabled: true\n  tokens: [{name: 'a b', token: 0123456789abcdef0123456789abcdef}]\n",
		"duplicate name":     "scim:\n  enabled: true\n  tokens: [{name: a, token: 0123456789abcdef0123456789abcdef}, {name: a, token: 0123456789abcdef0123456789abcdeg}]\n",
		"missing token file": "scim:\n  enabled: true\n  tokens: [{name: a, token_file: /nonexistent}]\n",
		"delete mode":        "scim:\n  enabled: true\n  delete_mode: purge\n  tokens: [{name: a, token: 0123456789abcdef0123456789abcdef}]\n",
		"scim role":          "scim:\n  enabled: true\n  default_role: god\n  tokens: [{name: a, token: 0123456789abcdef0123456789abcdef}]\n",
		"group mapping":      "scim:\n  enabled: true\n  group_role_mapping: {g: god}\n  tokens: [{name: a, token: 0123456789abcdef0123456789abcdef}]\n",
		"rate":               "scim:\n  enabled: true\n  requests_per_minute: 0\n  tokens: [{name: a, token: 0123456789abcdef0123456789abcdef}]\n",
	}
	for name, y := range cases {
		if _, err := Parse(strings.NewReader(y)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// SAML alone satisfies "at least one login method"; localhost http is fine.
	if _, err := Parse(strings.NewReader("auth:\n  local_enabled: false\n  saml:\n    enabled: true\n    idp_metadata_file: a\n")); err != nil {
		t.Fatal(err)
	}
}

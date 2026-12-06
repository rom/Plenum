package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Overlay holds the values administrators set in the admin interface, by
// key path, as JSON in the form Field.Raw produces.
type Overlay map[string]json.RawMessage

// Reasons why a key cannot be edited in the admin interface.
const (
	// ROBootstrap: needed before the database is opened, or the identity of
	// the installation (keys, URLs that integrations and SSO derive from).
	ROBootstrap = "bootstrap"
	// ROFile: a path on the server. The admin interface never points the
	// server at files.
	ROFile = "file"
	// RONode: differs per node of a cluster, but admin settings are shared.
	RONode = "node"
	// ROSandbox: process sandbox, applied before anything else runs.
	ROSandbox = "sandbox"
	// ROOperator: controls the admin interface itself.
	ROOperator = "operator"
)

// Kinds of values (the control the admin interface shows).
const (
	KindBool      = "bool"
	KindInt       = "int"
	KindFloat     = "float"
	KindDuration  = "duration"
	KindString    = "string"
	KindList      = "list"      // []string
	KindMap       = "map"       // map[string]string
	KindGrants    = "grants"    // map[string][]string
	KindProviders = "providers" // []AIProvider
	KindTokens    = "tokens"    // []SCIMToken
)

// Field describes one configuration key for the admin interface.
type Field struct {
	Key     string   `json:"key"`
	Section string   `json:"section"`
	Kind    string   `json:"kind"`
	Enum    []string `json:"enum,omitempty"`
	// Unit of numbers: "bytes" (shown with KiB/MiB), else plain.
	Unit string `json:"unit,omitempty"`
	// Secret values are write-only: never returned, encrypted at rest.
	Secret bool `json:"secret,omitempty"`
	// Restart: saved at once, used after the next restart.
	Restart bool `json:"restart,omitempty"`
	// ReadOnly is the reason the key cannot be edited ("" if it can).
	ReadOnly string `json:"read_only,omitempty"`
	// Risky changes (sign-in, permissions, cluster, privacy) are confirmed
	// in the admin interface before saving.
	Risky bool `json:"risky,omitempty"`
	// FileKey is the "*_file" key that supplies this secret instead.
	FileKey string `json:"-"`

	index []int
	typ   reflect.Type
}

var (
	roles      = append([]string{}, Roles...)
	rolesEmpty = append([]string{""}, Roles...)
)

// schemaTable lists every configuration key. TestSchemaComplete fails when
// a key of Config is missing here, so no key is left out silently.
var schemaTable = []Field{
	{Key: "server.listen", ReadOnly: ROBootstrap},
	{Key: "server.public_url", ReadOnly: ROBootstrap},
	{Key: "server.read_timeout", Restart: true},
	{Key: "server.write_timeout", Restart: true},
	{Key: "server.idle_timeout", Restart: true},
	{Key: "server.shutdown_timeout", Restart: true},
	{Key: "server.max_body_bytes", Unit: "bytes"},
	{Key: "server.trusted_proxies", Risky: true},
	{Key: "server.frame_ancestors"},
	{Key: "server.tls.cert_file", ReadOnly: ROFile},
	{Key: "server.tls.key_file", ReadOnly: ROFile},
	{Key: "server.hsts"},
	{Key: "server.max_streams"},
	{Key: "server.websocket.enabled"},
	{Key: "server.websocket.prefer"},
	{Key: "server.websocket.max_per_ip"},
	{Key: "server.websocket.ping_interval"},

	{Key: "database.driver", ReadOnly: ROBootstrap},
	{Key: "database.dsn", ReadOnly: ROBootstrap, Secret: true, FileKey: "database.dsn_file"},
	{Key: "database.dsn_file", ReadOnly: ROFile},
	{Key: "database.max_open_conns", ReadOnly: ROBootstrap},
	{Key: "database.max_idle_conns", ReadOnly: ROBootstrap},
	{Key: "database.conn_max_lifetime", ReadOnly: ROBootstrap},

	{Key: "auth.session_ttl", Risky: true},
	{Key: "auth.cookie_secure", Risky: true},
	{Key: "auth.local_enabled", Risky: true},
	{Key: "auth.password_min_length"},
	{Key: "auth.require_mfa_roles", Enum: roles, Risky: true},
	{Key: "auth.mfa_issuer"},
	{Key: "auth.bootstrap_admin.email", ReadOnly: ROBootstrap},
	{Key: "auth.bootstrap_admin.password", ReadOnly: ROBootstrap, Secret: true, FileKey: "auth.bootstrap_admin.password_file"},
	{Key: "auth.bootstrap_admin.password_file", ReadOnly: ROFile},
	{Key: "auth.oidc.enabled", Risky: true},
	{Key: "auth.oidc.name"},
	{Key: "auth.oidc.issuer", Risky: true},
	{Key: "auth.oidc.client_id", Risky: true},
	{Key: "auth.oidc.client_secret", Secret: true, FileKey: "auth.oidc.client_secret_file", Risky: true},
	{Key: "auth.oidc.client_secret_file", ReadOnly: ROFile},
	{Key: "auth.oidc.redirect_url", Risky: true},
	{Key: "auth.oidc.scopes"},
	{Key: "auth.oidc.role_claim", Risky: true},
	{Key: "auth.oidc.role_mapping", Enum: roles, Risky: true},
	{Key: "auth.oidc.default_role", Enum: rolesEmpty, Risky: true},
	{Key: "auth.oidc.allowed_domains", Risky: true},
	{Key: "auth.oidc.link_by_email", Risky: true},
	{Key: "auth.oidc.trust_mfa_claim", Risky: true},
	{Key: "auth.oidc.participant_groups_claim"},
	{Key: "auth.oidc.participant_ttl"},
	{Key: "auth.saml.enabled", Risky: true},
	{Key: "auth.saml.name"},
	{Key: "auth.saml.entity_id", Risky: true},
	{Key: "auth.saml.idp_metadata_file", ReadOnly: ROFile},
	{Key: "auth.saml.idp_metadata_url", Risky: true},
	{Key: "auth.saml.metadata_refresh"},
	{Key: "auth.saml.sp_cert_file", ReadOnly: ROFile},
	{Key: "auth.saml.sp_key_file", ReadOnly: ROFile},
	{Key: "auth.saml.sign_requests", Risky: true},
	{Key: "auth.saml.name_id_format", Enum: []string{"", "persistent", "transient", "emailAddress", "unspecified"}, Risky: true},
	{Key: "auth.saml.email_attribute", Risky: true},
	{Key: "auth.saml.name_attribute"},
	{Key: "auth.saml.groups_attribute", Risky: true},
	{Key: "auth.saml.role_mapping", Enum: roles, Risky: true},
	{Key: "auth.saml.default_role", Enum: rolesEmpty, Risky: true},
	{Key: "auth.saml.allowed_domains", Risky: true},
	{Key: "auth.saml.link_by_email", Risky: true},
	{Key: "auth.saml.require_authn_context", Risky: true},
	{Key: "auth.saml.mfa_authn_contexts", Risky: true},
	{Key: "auth.saml.clock_skew"},
	{Key: "auth.secret_key", ReadOnly: ROBootstrap, Secret: true, FileKey: "auth.secret_key_file"},
	{Key: "auth.secret_key_file", ReadOnly: ROFile},
	{Key: "auth.password_reset_ttl"},
	{Key: "auth.invite_ttl"},
	{Key: "auth.remote_ttl"},

	{Key: "live.broadcast_interval", Restart: true},
	{Key: "live.max_participants", Restart: true},
	{Key: "live.code_length"},
	{Key: "live.heartbeat_interval", Restart: true},
	{Key: "live.persist_interval", Restart: true},
	{Key: "live.idle_unload_after", Restart: true},
	{Key: "live.max_open_text_per_slide", Restart: true},
	{Key: "live.max_questions_per_session", Restart: true},
	{Key: "live.durability", Enum: []string{"durable", "fast"}, Restart: true},
	{Key: "live.commit_delay", Restart: true},
	{Key: "live.commit_timeout", Restart: true},
	{Key: "live.custom_codes"},
	{Key: "live.reserved_codes"},
	{Key: "live.code_quarantine"},

	{Key: "rehearsal.enabled"},
	{Key: "rehearsal.max_synthetic_per_server", Restart: true},
	{Key: "rehearsal.max_synthetic_per_run", Restart: true},
	{Key: "rehearsal.max_runs", Restart: true},
	{Key: "rehearsal.max_duration", Restart: true},
	{Key: "rehearsal.real_joiners", Restart: true},
	{Key: "rehearsal.starts_per_hour"},
	{Key: "rehearsal.demo_enabled"},

	{Key: "rate_limit.enabled"},
	{Key: "rate_limit.join_per_minute_per_ip"},
	{Key: "rate_limit.respond_per_minute"},
	{Key: "rate_limit.qa_per_minute"},
	{Key: "rate_limit.upvote_per_minute"},
	{Key: "rate_limit.login_per_minute_per_ip"},
	{Key: "rate_limit.api_per_minute_per_ip"},
	{Key: "rate_limit.code_misses_per_minute_per_ip"},
	{Key: "rate_limit.shared", Restart: true},
	{Key: "rate_limit.redis.url", Restart: true, Secret: true},
	{Key: "rate_limit.redis.username", Restart: true},
	{Key: "rate_limit.redis.password", Restart: true, Secret: true, FileKey: "rate_limit.redis.password_file"},
	{Key: "rate_limit.redis.password_file", ReadOnly: ROFile},
	{Key: "rate_limit.redis.ca_file", ReadOnly: ROFile},

	{Key: "moderation.profanity_filter", Enum: []string{"mask", "block", "off"}},
	{Key: "moderation.extra_words"},
	{Key: "moderation.allow_words"},

	{Key: "privacy.retention_days", Risky: true},
	{Key: "privacy.audit_retention_days", Risky: true},
	{Key: "privacy.purge_interval", Restart: true},
	{Key: "privacy.data_region"},
	{Key: "privacy.min_group_size", Risky: true},
	{Key: "privacy.breakdown_min_group_size", Risky: true},

	{Key: "media.max_bytes", Unit: "bytes"},
	{Key: "media.video.max_bytes", Unit: "bytes"},
	{Key: "media.video.cache_bytes", Unit: "bytes", Restart: true},
	{Key: "media.video.embeds.youtube"},
	{Key: "media.video.embeds.vimeo"},
	{Key: "media.video.embeds.peertube"},
	{Key: "media.audio.max_bytes", Unit: "bytes"},
	{Key: "media.audio.max_seconds"},

	{Key: "branding.product_name"},
	{Key: "branding.logo_url"},
	{Key: "branding.primary_color"},
	{Key: "branding.accent_color"},
	{Key: "branding.default_theme"},
	{Key: "branding.default_font"},
	{Key: "branding.app_theme", Enum: AppThemes()},
	{Key: "branding.background_image"},
	{Key: "branding.font_origins"},
	{Key: "branding.image_origins"},
	{Key: "branding.support_url"},
	{Key: "branding.privacy_url"},

	{Key: "hardening.landlock", ReadOnly: ROSandbox},
	{Key: "hardening.seccomp", ReadOnly: ROSandbox},
	{Key: "hardening.no_new_privs", ReadOnly: ROSandbox},
	{Key: "hardening.drop_capabilities", ReadOnly: ROSandbox},
	{Key: "hardening.data_dir", ReadOnly: ROFile},
	{Key: "hardening.read_only_paths", ReadOnly: ROFile},
	{Key: "hardening.read_write_paths", ReadOnly: ROFile},

	{Key: "logging.level", Enum: []string{"debug", "info", "warn", "error"}, Restart: true},
	{Key: "logging.format", Enum: []string{"json", "text"}, Restart: true},

	{Key: "metrics.enabled"},
	{Key: "metrics.token", Secret: true, FileKey: "metrics.token_file"},
	{Key: "metrics.token_file", ReadOnly: ROFile},

	{Key: "mail.host"},
	{Key: "mail.port"},
	{Key: "mail.username"},
	{Key: "mail.password", Secret: true, FileKey: "mail.password_file"},
	{Key: "mail.password_file", ReadOnly: ROFile},
	{Key: "mail.from"},
	{Key: "mail.security", Enum: []string{"starttls", "tls", "none"}},
	{Key: "mail.timeout"},

	{Key: "sharing.user_search", Enum: []string{"prefix", "exact"}},
	{Key: "sharing.notify"},

	{Key: "catalogue.starter_content", Restart: true},
	{Key: "catalogue.approved_only"},

	{Key: "ai.enabled"},
	{Key: "ai.providers", Secret: true},
	{Key: "ai.timeout"},
	{Key: "ai.max_input_chars"},
	{Key: "ai.max_output_chars"},
	{Key: "ai.max_output_tokens"},
	{Key: "ai.rate_limit_per_hour"},
	{Key: "ai.max_concurrent"},

	{Key: "integrations.frame_ancestors"},
	{Key: "integrations.embed_ttl"},
	{Key: "integrations.embed.enabled"},
	{Key: "integrations.powerpoint.enabled"},
	{Key: "integrations.powerpoint.addin_id"},
	{Key: "integrations.google_slides.enabled"},
	{Key: "integrations.teams.enabled"},
	{Key: "integrations.teams.app_id"},
	{Key: "integrations.teams.entra_app_id"},
	{Key: "integrations.zoom.enabled"},
	{Key: "integrations.present_from.enabled"},
	{Key: "integrations.present_from.allowed_hosts"},
	{Key: "integrations.present_from.max_bytes", Unit: "bytes"},
	{Key: "integrations.present_from.timeout"},
	{Key: "integrations.google.client_id"},
	{Key: "integrations.google.client_secret", Secret: true, FileKey: "integrations.google.client_secret_file"},
	{Key: "integrations.google.client_secret_file", ReadOnly: ROFile},
	{Key: "integrations.google.scope", Enum: []string{GoogleScopeReadonly, GoogleScopeFile}},

	{Key: "rbac.grants", Enum: GrantablePermissions, Risky: true},

	{Key: "scim.enabled", Risky: true},
	{Key: "scim.tokens", Secret: true, Risky: true},
	{Key: "scim.delete_mode", Enum: []string{"deactivate", "delete"}, Risky: true},
	{Key: "scim.default_role", Enum: roles, Risky: true},
	{Key: "scim.group_role_mapping", Enum: roles, Risky: true},
	{Key: "scim.requests_per_minute"},

	{Key: "compliance.retention.allow_override", Risky: true},
	{Key: "compliance.retention.min_days", Risky: true},
	{Key: "compliance.retention.max_days", Risky: true},
	{Key: "compliance.retention.allow_keep_forever", Risky: true},
	{Key: "compliance.deletion.soft_delete", Risky: true},
	{Key: "compliance.deletion.trash_days", Risky: true},
	{Key: "compliance.deletion.four_eyes.user_delete", Risky: true},
	{Key: "compliance.deletion.four_eyes.results_erase", Risky: true},
	{Key: "compliance.deletion.four_eyes.expiry"},
	{Key: "compliance.audit.signing_key_file", ReadOnly: ROFile},
	{Key: "compliance.audit.generate_signing_key", ReadOnly: ROFile},
	{Key: "compliance.audit.anchor_interval"},
	{Key: "compliance.dsar.max_bytes", Unit: "bytes"},
	{Key: "compliance.dsar.per_user_per_hour"},

	{Key: "cluster.enabled", Restart: true, Risky: true},
	{Key: "cluster.node_id", ReadOnly: RONode},
	{Key: "cluster.advertise_url", ReadOnly: RONode},
	{Key: "cluster.ca_file", ReadOnly: ROFile},
	{Key: "cluster.lease_ttl", Restart: true, Risky: true},
	{Key: "cluster.bus.kind", Enum: []string{"", "redis", "nats"}, Restart: true, Risky: true},
	{Key: "cluster.bus.url", Restart: true, Secret: true, Risky: true},
	{Key: "cluster.bus.username", Restart: true, Risky: true},
	{Key: "cluster.bus.password", Restart: true, Secret: true, FileKey: "cluster.bus.password_file", Risky: true},
	{Key: "cluster.bus.password_file", ReadOnly: ROFile},
	{Key: "cluster.bus.ca_file", ReadOnly: ROFile},

	{Key: "lti.enabled"},
	{Key: "lti.key_overlap"},
	{Key: "lti.allow_insecure_urls", Risky: true},
	{Key: "lti.grade_max_attempts"},
	{Key: "lti.launches_per_minute_per_ip"},

	{Key: "scheduler.enabled", Restart: true},
	{Key: "scheduler.interval", Restart: true},
	{Key: "scheduler.catch_up", Enum: []string{"skip", "late"}},
	{Key: "scheduler.grace"},
	{Key: "scheduler.catch_up_window"},
	{Key: "scheduler.lookahead"},
	{Key: "scheduler.mails_per_minute", Restart: true},

	{Key: "versions.enabled"},
	{Key: "versions.auto_interval"},
	{Key: "versions.max_auto"},
	{Key: "versions.max_named"},
	{Key: "versions.max_bytes", Unit: "bytes"},

	{Key: "admin_settings.enabled", ReadOnly: ROOperator},
	{Key: "admin_settings.locked", ReadOnly: ROOperator},
	{Key: "admin_settings.poll_interval", ReadOnly: ROOperator},
}

var (
	schemaByKey = map[string]*Field{}
	durationT   = reflect.TypeOf(time.Duration(0))
)

func init() {
	root := reflect.TypeOf(Config{})
	for i := range schemaTable {
		f := &schemaTable[i]
		f.Section, _, _ = strings.Cut(f.Key, ".")
		idx, typ, ok := resolve(root, f.Key)
		if !ok {
			panic("config: schema key " + f.Key + " is not in Config")
		}
		f.index, f.typ = idx, typ
		f.Kind = kindOf(typ)
		schemaByKey[f.Key] = f
	}
}

func resolve(t reflect.Type, key string) ([]int, reflect.Type, bool) {
	var idx []int
	for _, part := range strings.Split(key, ".") {
		if t.Kind() != reflect.Struct || t == durationT {
			return nil, nil, false
		}
		found := false
		for i := 0; i < t.NumField(); i++ {
			if yamlName(t.Field(i)) == part {
				idx = append(idx, i)
				t = t.Field(i).Type
				found = true
				break
			}
		}
		if !found {
			return nil, nil, false
		}
	}
	return idx, t, true
}

func yamlName(f reflect.StructField) string {
	n, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
	return n
}

func kindOf(t reflect.Type) string {
	switch {
	case t == durationT:
		return KindDuration
	case t.Kind() == reflect.Bool:
		return KindBool
	case t.Kind() == reflect.Int || t.Kind() == reflect.Int64:
		return KindInt
	case t.Kind() == reflect.Float64:
		return KindFloat
	case t.Kind() == reflect.String:
		return KindString
	case t == reflect.TypeOf([]string{}):
		return KindList
	case t == reflect.TypeOf(map[string]string{}):
		return KindMap
	case t == reflect.TypeOf(map[string][]string{}):
		return KindGrants
	case t == reflect.TypeOf([]AIProvider{}):
		return KindProviders
	case t == reflect.TypeOf([]SCIMToken{}):
		return KindTokens
	}
	panic("config: no settings kind for " + t.String())
}

// Schema returns every configuration key in file order.
func Schema() []*Field {
	out := make([]*Field, len(schemaTable))
	for i := range schemaTable {
		out[i] = &schemaTable[i]
	}
	return out
}

// Lookup returns the field for a key path (nil if unknown).
func Lookup(key string) *Field { return schemaByKey[key] }

// KnownPrefix reports whether p is a key or a section/sub-section of keys.
func KnownPrefix(p string) bool {
	if p == "" {
		return false
	}
	for k := range schemaByKey {
		if k == p || strings.HasPrefix(k, p+".") {
			return true
		}
	}
	return false
}

func (f *Field) value(c *Config) reflect.Value {
	return reflect.ValueOf(c).Elem().FieldByIndex(f.index)
}

// Equal reports whether a and b hold the same value for the key (an empty
// and an unset list or map are the same).
func (f *Field) Equal(a, b *Config) bool {
	va, vb := f.value(a), f.value(b)
	switch va.Kind() {
	case reflect.Slice, reflect.Map:
		if va.Len() == 0 && vb.Len() == 0 {
			return true
		}
	}
	return reflect.DeepEqual(va.Interface(), vb.Interface())
}

// Copy sets the key in dst to its value in src (lists and maps are
// copied, not shared).
func (f *Field) Copy(dst, src *Config) {
	raw := f.Raw(src)
	_ = f.set(dst, raw, true)
}

// IsSet reports whether a secret (or any value) is non-empty.
func (f *Field) IsSet(c *Config) bool {
	return !f.value(c).IsZero() && !(f.isCollection() && f.value(c).Len() == 0)
}

func (f *Field) isCollection() bool {
	k := f.typ.Kind()
	return k == reflect.Slice || k == reflect.Map
}

// Raw is the key's value in storage form (secrets included).
func (f *Field) Raw(c *Config) json.RawMessage {
	b, _ := json.Marshal(f.encode(c, true))
	return b
}

// Value is the key's value for the admin interface: nil for secrets;
// object lists show whether each item's secret is set instead of it.
func (f *Field) Value(c *Config) any {
	if f.Secret && f.Kind != KindProviders && f.Kind != KindTokens {
		return nil
	}
	return f.encode(c, false)
}

type providerJSON struct {
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	BaseURL        string  `json:"base_url"`
	Model          string  `json:"model"`
	APIKey         *string `json:"api_key,omitempty"`
	APIKeyFile     string  `json:"api_key_file,omitempty"`
	APIKeySet      bool    `json:"api_key_set,omitempty"`
	APIKeyFromFile bool    `json:"api_key_from_file,omitempty"`
	Residency      string  `json:"residency"`
	Timeout        string  `json:"timeout"`
}

type tokenJSON struct {
	Name          string  `json:"name"`
	Token         *string `json:"token,omitempty"`
	TokenFile     string  `json:"token_file,omitempty"`
	TokenSet      bool    `json:"token_set,omitempty"`
	TokenFromFile bool    `json:"token_from_file,omitempty"`
}

func (f *Field) encode(c *Config, withSecrets bool) any {
	v := f.value(c)
	switch f.Kind {
	case KindDuration:
		return FormatDuration(time.Duration(v.Int()))
	case KindList:
		out := []string{}
		return append(out, v.Interface().([]string)...)
	case KindMap:
		out := map[string]string{}
		for k, x := range v.Interface().(map[string]string) {
			out[k] = x
		}
		return out
	case KindGrants:
		out := map[string][]string{}
		for k, x := range v.Interface().(map[string][]string) {
			out[k] = append([]string{}, x...)
		}
		return out
	case KindProviders:
		out := []providerJSON{}
		for _, p := range v.Interface().([]AIProvider) {
			j := providerJSON{Name: p.Name, Kind: p.Kind, BaseURL: p.BaseURL, Model: p.Model, Residency: p.Residency, Timeout: ""}
			if p.Timeout != 0 {
				j.Timeout = FormatDuration(p.Timeout)
			}
			if withSecrets {
				key := p.APIKey
				j.APIKey, j.APIKeyFile = &key, p.APIKeyFile
			} else {
				j.APIKeySet, j.APIKeyFromFile = p.APIKey != "" || p.APIKeyFile != "", p.APIKeyFile != ""
			}
			out = append(out, j)
		}
		return out
	case KindTokens:
		out := []tokenJSON{}
		for _, t := range v.Interface().([]SCIMToken) {
			j := tokenJSON{Name: t.Name}
			if withSecrets {
				tok := t.Token
				j.Token, j.TokenFile = &tok, t.TokenFile
			} else {
				j.TokenSet, j.TokenFromFile = t.Token != "" || t.TokenFile != "", t.TokenFile != ""
			}
			out = append(out, j)
		}
		return out
	}
	return v.Interface()
}

// FormatDuration writes d compactly: 1h, 1h30m, 15s, 250ms.
func FormatDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = s[:len(s)-2]
	}
	if strings.HasSuffix(s, "h0m") {
		s = s[:len(s)-2]
	}
	return s
}

func strict(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return errors.New("invalid value")
	}
	if dec.More() {
		return errors.New("invalid value")
	}
	return nil
}

func cleanList(in []string) []string {
	out := []string{}
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// set decodes raw into the key of c. Untrusted input (the admin API) may
// not name files.
func (f *Field) set(c *Config, raw json.RawMessage, trusted bool) error {
	v := f.value(c)
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errors.New("a value is required")
	}
	switch f.Kind {
	case KindBool:
		var b bool
		if err := strict(raw, &b); err != nil {
			return errors.New("must be true or false")
		}
		v.SetBool(b)
	case KindInt:
		var n json.Number
		if err := strict(raw, &n); err != nil {
			return errors.New("must be a whole number")
		}
		i, err := strconv.ParseInt(n.String(), 10, 64)
		if err != nil {
			return errors.New("must be a whole number")
		}
		if v.OverflowInt(i) {
			return errors.New("number too large")
		}
		v.SetInt(i)
	case KindFloat:
		var n json.Number
		if err := strict(raw, &n); err != nil {
			return errors.New("must be a number")
		}
		x, err := n.Float64()
		if err != nil {
			return errors.New("must be a number")
		}
		v.SetFloat(x)
	case KindDuration:
		var s string
		if err := strict(raw, &s); err != nil {
			return errors.New("must be a duration such as 90s, 15m or 2h")
		}
		d, err := time.ParseDuration(strings.TrimSpace(s))
		if err != nil {
			return errors.New("must be a duration such as 90s, 15m or 2h")
		}
		v.SetInt(int64(d))
	case KindString:
		var s string
		if err := strict(raw, &s); err != nil {
			return errors.New("must be text")
		}
		if len(s) > 4096 {
			return errors.New("too long")
		}
		if len(f.Enum) > 0 && !contains(f.Enum, s) {
			return fmt.Errorf("must be one of %s", strings.Join(nonEmpty(f.Enum), ", "))
		}
		v.SetString(s)
	case KindList:
		var l []string
		if err := strict(raw, &l); err != nil {
			return errors.New("must be a list of texts")
		}
		l = cleanList(l)
		if len(l) > 1000 {
			return errors.New("at most 1000 entries")
		}
		for _, s := range l {
			if len(f.Enum) > 0 && !contains(f.Enum, s) {
				return fmt.Errorf("%q is not one of %s", s, strings.Join(nonEmpty(f.Enum), ", "))
			}
		}
		v.Set(reflect.ValueOf(l))
	case KindMap:
		var m map[string]string
		if err := strict(raw, &m); err != nil {
			return errors.New("must map names to values")
		}
		out := map[string]string{}
		for k, x := range m {
			if k = strings.TrimSpace(k); k != "" {
				out[k] = strings.TrimSpace(x)
			}
		}
		if len(out) > 1000 {
			return errors.New("at most 1000 entries")
		}
		v.Set(reflect.ValueOf(out))
	case KindGrants:
		var m map[string][]string
		if err := strict(raw, &m); err != nil {
			return errors.New("must map roles to lists of permissions")
		}
		out := map[string][]string{}
		for k, x := range m {
			out[strings.TrimSpace(k)] = cleanList(x)
		}
		v.Set(reflect.ValueOf(out))
	case KindProviders:
		var l []providerJSON
		if err := strict(raw, &l); err != nil {
			return errors.New("invalid list of providers")
		}
		out := []AIProvider{}
		for _, j := range l {
			if !trusted && j.APIKeyFile != "" {
				return errors.New("api_key_file can only be set in the configuration file")
			}
			p := AIProvider{Name: strings.TrimSpace(j.Name), Kind: j.Kind, BaseURL: strings.TrimSpace(j.BaseURL), Model: j.Model,
				Residency: j.Residency, APIKeyFile: j.APIKeyFile}
			if j.APIKey != nil {
				p.APIKey = *j.APIKey
			}
			if t := strings.TrimSpace(j.Timeout); t != "" {
				d, err := time.ParseDuration(t)
				if err != nil {
					return fmt.Errorf("provider %q: timeout must be a duration such as 60s", p.Name)
				}
				p.Timeout = d
			}
			out = append(out, p)
		}
		v.Set(reflect.ValueOf(out))
	case KindTokens:
		var l []tokenJSON
		if err := strict(raw, &l); err != nil {
			return errors.New("invalid list of tokens")
		}
		out := []SCIMToken{}
		for _, j := range l {
			if !trusted && j.TokenFile != "" {
				return errors.New("token_file can only be set in the configuration file")
			}
			t := SCIMToken{Name: strings.TrimSpace(j.Name), TokenFile: j.TokenFile}
			if j.Token != nil {
				t.Token = *j.Token
			}
			out = append(out, t)
		}
		v.Set(reflect.ValueOf(out))
	}
	return nil
}

// Normalize turns a value from the admin API into storage form. prev is
// the current configuration (defaults ← file ← overlay, unvalidated): an
// AI provider or SCIM token sent without its secret keeps the secret (or
// the operator's key file) of the item with the same name in prev.
func (f *Field) Normalize(raw json.RawMessage, prev *Config) (json.RawMessage, error) {
	tmp := Default()
	if err := f.set(tmp, raw, false); err != nil {
		return nil, err
	}
	switch f.Kind {
	case KindProviders:
		var in []providerJSON
		_ = json.Unmarshal(raw, &in)
		ps := tmp.AI.Providers
		for i := range ps {
			if i < len(in) && in[i].APIKey == nil {
				for _, old := range prev.AI.Providers {
					if old.Name == ps[i].Name {
						ps[i].APIKey, ps[i].APIKeyFile = old.APIKey, old.APIKeyFile
					}
				}
			}
		}
	case KindTokens:
		var in []tokenJSON
		_ = json.Unmarshal(raw, &in)
		ts := tmp.SCIM.Tokens
		for i := range ts {
			if i < len(in) && in[i].Token == nil {
				for _, old := range prev.SCIM.Tokens {
					if old.Name == ts[i].Name {
						ts[i].Token, ts[i].TokenFile = old.Token, old.TokenFile
					}
				}
			}
		}
	}
	return f.Raw(tmp), nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func nonEmpty(list []string) []string {
	var out []string
	for _, s := range list {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Sections lists the top-level sections in file order.
func Sections() []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range schemaTable {
		if !seen[f.Section] {
			seen[f.Section] = true
			out = append(out, f.Section)
		}
	}
	return out
}

// SortedKeys returns the keys of an overlay in schema order (unknown keys
// last, alphabetically).
func SortedKeys(ov Overlay) []string {
	pos := map[string]int{}
	for i, f := range schemaTable {
		pos[f.Key] = i
	}
	keys := make([]string, 0, len(ov))
	for k := range ov {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		pi, oki := pos[keys[i]]
		pj, okj := pos[keys[j]]
		switch {
		case oki && okj:
			return pi < pj
		case oki != okj:
			return oki
		}
		return keys[i] < keys[j]
	})
	return keys
}

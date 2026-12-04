package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Every key of Config must be in the settings schema, either editable or
// read-only with a reason: a new configuration key cannot be forgotten.
func TestSchemaComplete(t *testing.T) {
	var leaves []string
	var walk func(p string, ty reflect.Type)
	walk = func(p string, ty reflect.Type) {
		for i := 0; i < ty.NumField(); i++ {
			f := ty.Field(i)
			k := yamlName(f)
			if p != "" {
				k = p + "." + k
			}
			if f.Type.Kind() == reflect.Struct && f.Type != durationT {
				walk(k, f.Type)
				continue
			}
			leaves = append(leaves, k)
		}
	}
	walk("", reflect.TypeOf(Config{}))
	for _, k := range leaves {
		if Lookup(k) == nil {
			t.Errorf("configuration key %s is missing from the settings schema (schemaTable in schema.go)", k)
		}
	}
	if len(leaves) != len(schemaTable) {
		t.Errorf("schema has %d keys, Config %d", len(schemaTable), len(leaves))
	}
	seen := map[string]bool{}
	for _, f := range Schema() {
		if seen[f.Key] {
			t.Errorf("duplicate schema key %s", f.Key)
		}
		seen[f.Key] = true
		if len(f.Key) > 64 {
			t.Errorf("%s: key longer than the store's 64 characters", f.Key)
		}
		switch f.ReadOnly {
		case "", ROBootstrap, ROFile, RONode, ROSandbox, ROOperator:
		default:
			t.Errorf("%s: unknown read-only reason %q", f.Key, f.ReadOnly)
		}
		// Every path on disk is read-only.
		if (strings.HasSuffix(f.Key, "_file") || strings.HasSuffix(f.Key, "_paths") || strings.HasSuffix(f.Key, "data_dir")) && f.ReadOnly == "" {
			t.Errorf("%s names a file but is editable", f.Key)
		}
		if f.FileKey != "" && Lookup(f.FileKey) == nil {
			t.Errorf("%s: unknown file key %s", f.Key, f.FileKey)
		}
		if f.ReadOnly != "" && (f.Restart || f.Risky) {
			t.Errorf("%s: read-only keys are neither restart nor risky", f.Key)
		}
	}
	// The bootstrap keys named in the design stay read-only.
	for _, k := range []string{"database.driver", "database.dsn", "server.listen", "server.tls.cert_file", "auth.secret_key",
		"hardening.landlock", "cluster.node_id", "admin_settings.enabled", "admin_settings.locked"} {
		if Lookup(k).ReadOnly == "" {
			t.Errorf("%s must be read-only", k)
		}
	}
	if !strings.Contains(strings.Join(Sections(), ","), "admin_settings") || Sections()[0] != "server" {
		t.Errorf("sections %v", Sections())
	}
}

func TestKnownPrefixAndLocks(t *testing.T) {
	for _, p := range []string{"auth", "auth.oidc", "auth.oidc.issuer", "cluster.bus"} {
		if !KnownPrefix(p) {
			t.Errorf("%s should be known", p)
		}
	}
	for _, p := range []string{"", "aut", "auth.oid", "nope"} {
		if KnownPrefix(p) {
			t.Errorf("%q should be unknown", p)
		}
	}
	a := AdminSettings{Locked: []string{"auth.oidc", "mail.host"}}
	if !a.IsLocked("auth.oidc.issuer") || !a.IsLocked("mail.host") || a.IsLocked("mail.hostname") || a.IsLocked("auth.saml.enabled") {
		t.Fatal("IsLocked")
	}
	if _, err := parse(t, "admin_settings:\n  locked: [auth.oidc, nosuch]\n"); err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Fatalf("unknown lock accepted: %v", err)
	}
}

func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

func src(t *testing.T, y string) *Source {
	t.Helper()
	s, err := ParseSource(strings.NewReader(y))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Precedence: defaults ← file ← overlay, validated as a whole.
func TestOverlayPrecedence(t *testing.T) {
	s := src(t, "moderation:\n  extra_words: [file]\nbranding:\n  product_name: FileName\n")
	c, err := s.Build(Overlay{"branding.product_name": raw("Admin"), "rate_limit.qa_per_minute": raw(3.5),
		"live.code_quarantine": raw("2h"), "auth.require_mfa_roles": raw([]string{"admin", " "})})
	if err != nil {
		t.Fatal(err)
	}
	if c.Branding.ProductName != "Admin" || c.Moderation.ExtraWords[0] != "file" || c.RateLimit.QAPerMinute != 3.5 ||
		c.Live.CodeQuarantine != 2*time.Hour || !reflect.DeepEqual(c.Auth.RequireMFARoles, []string{"admin"}) {
		t.Fatalf("%+v", c.Branding)
	}
	// Defaults where neither sets a value.
	if c.Branding.PrimaryColor != Default().Branding.PrimaryColor {
		t.Fatal("default lost")
	}
	// An invalid combination is reported by key.
	_, err = s.Build(Overlay{"auth.local_enabled": raw(false), "branding.primary_color": raw("red")})
	var fe *FieldErrors
	if !errors.As(err, &fe) || len(fe.Fields["auth"]) != 1 || len(fe.Fields["branding"]) != 1 {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(fe.Error(), "auth: at least one") {
		t.Fatal(fe.Error())
	}
	// Wrong types are refused per key.
	for k, v := range map[string]any{"server.hsts": "yes", "live.code_length": 4.5, "live.code_quarantine": 5, "moderation.profanity_filter": "loud",
		"auth.require_mfa_roles": []string{"root"}, "mail.port": "x", "rate_limit.qa_per_minute": "x", "moderation.extra_words": "x",
		"auth.oidc.role_mapping": []string{}, "rbac.grants": "x", "ai.providers": "x", "scim.tokens": 1, "branding.logo_url": nil,
		"mail.host": strings.Repeat("x", 5000), "live.max_participants": 1e30} {
		_, err := s.Build(Overlay{k: raw(v)})
		if !errors.As(err, &fe) || len(fe.Fields[k]) == 0 {
			t.Errorf("%s=%v: %v", k, v, err)
		}
	}
}

func TestOverlayLocksAndDisabled(t *testing.T) {
	s := src(t, "admin_settings:\n  locked: [branding]\n")
	c, err := s.Build(Overlay{"branding.product_name": raw("X"), "mail.from": raw("a@b.c"), "database.dsn": raw("evil"), "gone.key": raw(1)})
	if err != nil {
		t.Fatal(err)
	}
	if c.Branding.ProductName != "Plenum" || c.Mail.From != "a@b.c" || c.Database.DSN != Default().Database.DSN {
		t.Fatalf("locked or read-only key applied: %q %q", c.Branding.ProductName, c.Database.DSN)
	}
	off := src(t, "admin_settings:\n  enabled: false\n")
	c, err = off.Build(Overlay{"mail.from": raw("a@b.c")})
	if err != nil || c.Mail.From != "" {
		t.Fatalf("disabled admin settings still applied: %v %q", err, c.Mail.From)
	}
}

func TestValuesRoundTrip(t *testing.T) {
	c := Default()
	c.AI.Providers = []AIProvider{{Name: "a", Kind: "openai", BaseURL: "https://x", Model: "m", APIKey: "k", Residency: "EU", Timeout: time.Minute},
		{Name: "b", Kind: "ollama", APIKeyFile: "/run/k"}}
	c.SCIM.Tokens = []SCIMToken{{Name: "t", Token: "secret"}, {Name: "f", TokenFile: "/run/t"}}
	c.RBAC.Grants = map[string][]string{"presenter": {"template.publish"}}
	c.Auth.OIDC.RoleMapping = map[string]string{"staff": "admin"}
	c.Auth.OIDC.ClientSecret = "cs"
	for _, f := range Schema() {
		d := Default()
		f.Copy(d, c)
		if !f.Equal(d, c) {
			t.Errorf("%s does not round trip", f.Key)
		}
	}
	// Secrets never appear in public values.
	if Lookup("auth.oidc.client_secret").Value(c) != nil {
		t.Fatal("secret value returned")
	}
	b, _ := json.Marshal(Lookup("ai.providers").Value(c))
	if strings.Contains(string(b), `"k"`) || strings.Contains(string(b), "/run/k") || !strings.Contains(string(b), `"api_key_set":true`) ||
		!strings.Contains(string(b), `"api_key_from_file":true`) || !strings.Contains(string(b), `"timeout":"1m"`) {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(Lookup("scim.tokens").Value(c))
	if strings.Contains(string(b), "secret") || !strings.Contains(string(b), `"token_set":true`) {
		t.Fatal(string(b))
	}
	if v := Lookup("live.code_quarantine").Value(c); v != "24h" {
		t.Fatalf("%v", v)
	}
	if FormatDuration(90*time.Minute) != "1h30m" || FormatDuration(250*time.Millisecond) != "250ms" || FormatDuration(15*time.Second) != "15s" {
		t.Fatal("FormatDuration")
	}
	if !Lookup("auth.oidc.client_secret").IsSet(c) || Lookup("mail.password").IsSet(c) || Lookup("moderation.extra_words").IsSet(c) {
		t.Fatal("IsSet")
	}
}

// Secrets of object lists: sent without the secret, an item keeps the one
// of the same-named item; files can never be named from the admin API.
func TestNormalizeObjectLists(t *testing.T) {
	prev := Default()
	prev.AI.Providers = []AIProvider{{Name: "a", APIKey: "old"}, {Name: "f", APIKeyFile: "/run/k"}}
	prev.SCIM.Tokens = []SCIMToken{{Name: "t", Token: "oldtok"}, {Name: "f", TokenFile: "/run/t"}}
	f := Lookup("ai.providers")
	out, err := f.Normalize(raw([]map[string]any{{"name": "a", "kind": "openai"}, {"name": "f"}, {"name": "n", "api_key": "new"}, {"name": "c", "api_key": ""}}), prev)
	if err != nil {
		t.Fatal(err)
	}
	c := Default()
	if err := f.set(c, out, true); err != nil {
		t.Fatal(err)
	}
	p := c.AI.Providers
	if p[0].APIKey != "old" || p[1].APIKeyFile != "/run/k" || p[2].APIKey != "new" || p[3].APIKey != "" {
		t.Fatalf("%+v", p)
	}
	if _, err := f.Normalize(raw([]map[string]any{{"name": "x", "api_key_file": "/etc/shadow"}}), prev); err == nil {
		t.Fatal("api_key_file accepted from the API")
	}
	if _, err := f.Normalize(raw([]map[string]any{{"name": "x", "timeout": "soon"}}), prev); err == nil {
		t.Fatal("bad timeout")
	}
	tf := Lookup("scim.tokens")
	out, err = tf.Normalize(raw([]map[string]any{{"name": "t"}, {"name": "f"}, {"name": "n", "token": strings.Repeat("x", 40)}}), prev)
	if err != nil {
		t.Fatal(err)
	}
	if err := tf.set(c, out, true); err != nil || c.SCIM.Tokens[0].Token != "oldtok" || c.SCIM.Tokens[1].TokenFile != "/run/t" {
		t.Fatalf("%v %+v", err, c.SCIM.Tokens)
	}
	if _, err := tf.Normalize(raw([]map[string]any{{"name": "x", "token_file": "/etc/shadow"}}), prev); err == nil {
		t.Fatal("token_file accepted from the API")
	}
	if _, err := Lookup("mail.port").Normalize(raw("x"), prev); err == nil {
		t.Fatal("bad type")
	}
}

// A file reference inside an admin-set list must be one the operator
// configured: an overlay row cannot make the server read another file.
func TestOverlayFileRefsConfined(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "k")
	if err := os.WriteFile(key, []byte("filekey\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := src(t, "ai:\n  providers:\n    - {name: a, kind: anthropic, model: m, residency: US, api_key_file: "+key+"}\n")
	ok := raw([]map[string]any{{"name": "a", "kind": "anthropic", "model": "m2", "residency": "US", "api_key_file": key}})
	c, err := s.Build(Overlay{"ai.providers": ok})
	if err != nil || c.AI.Providers[0].APIKey != "filekey" || c.AI.Providers[0].Model != "m2" {
		t.Fatalf("%v %+v", err, c)
	}
	// The read is cached: the file may disappear (sandbox) after startup.
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	if c, err = s.Build(Overlay{"ai.providers": ok}); err != nil || c.AI.Providers[0].APIKey != "filekey" {
		t.Fatalf("cached secret: %v", err)
	}
	bad := raw([]map[string]any{{"name": "a", "kind": "anthropic", "model": "m", "residency": "US", "api_key_file": "/etc/passwd"}})
	var fe *FieldErrors
	if _, err := s.Build(Overlay{"ai.providers": bad}); !errors.As(err, &fe) || len(fe.Fields["ai.providers"]) == 0 {
		t.Fatalf("foreign file accepted: %v", err)
	}
	badTok := raw([]map[string]any{{"name": "a", "token_file": "/etc/passwd"}})
	if _, err := s.Build(Overlay{"scim.tokens": badTok}); !errors.As(err, &fe) || len(fe.Fields["scim.tokens"]) == 0 {
		t.Fatalf("foreign token file accepted: %v", err)
	}
}

func TestSourceMisc(t *testing.T) {
	if s, err := LoadSource(""); err != nil || s.yaml != nil {
		t.Fatal(err)
	}
	if _, err := LoadSource("testdata/nope.yaml"); err == nil {
		t.Fatal("missing file")
	}
	if _, err := ParseSource(strings.NewReader("x: ${PLENUM_TEST_UNSET_VAR}")); err == nil {
		t.Fatal("unset env")
	}
	if _, err := ParseSource(strings.NewReader(strings.Repeat("#", MaxConfigBytes+1))); err == nil {
		t.Fatal("too large")
	}
	if _, err := src(t, "nope: 1\n").Build(nil); err == nil {
		t.Fatal("unknown key")
	}
	if _, err := src(t, "nope: 1\n").Layered(nil); err == nil {
		t.Fatal("unknown key")
	}
	d := Default()
	d.Branding.ProductName = "Of"
	c, err := SourceOf(d).Build(nil)
	if err != nil || c.Branding.ProductName != "Of" {
		t.Fatalf("SourceOf: %v", err)
	}
	s := src(t, "")
	s.SetListen(ListenOverride{Listen: "0.0.0.0:9999"})
	if c, err := s.Build(nil); err != nil || c.Server.Listen != "0.0.0.0:9999" {
		t.Fatalf("listen override: %v", err)
	}
	s.SetListen(ListenOverride{Listen: "bad"})
	if _, err := s.Build(nil); err == nil {
		t.Fatal("bad listen override")
	}
	if k, m := splitKey("ai.providers[x].model: required"); k != "ai.providers" || m != "ai.providers[x].model: required" {
		t.Fatal(k, m)
	}
	if k, m := splitKey("no key here"); k != "" || m != "no key here" {
		t.Fatal(k)
	}
	if k, _ := splitKey("two words: x"); k != "" {
		t.Fatal(k)
	}
	fe := fieldErrorsOf(errors.New("plain"))
	if fe.Len() != 1 || fe.Error() != "config: plain" {
		t.Fatal(fe.Error())
	}
	if keys := SortedKeys(Overlay{"zz": nil, "mail.host": nil, "server.hsts": nil, "aa": nil}); strings.Join(keys, ",") != "server.hsts,mail.host,aa,zz" {
		t.Fatal(keys)
	}
}

// Every key, section and read-only reason has a label and help text in
// every language of the admin interface (Admin → Settings).
func TestSchemaTranslated(t *testing.T) {
	files, _ := filepath.Glob("../../web/src/i18n/*.json")
	if len(files) < 5 {
		t.Fatalf("translations not found: %v", files)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var d map[string]string
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatal(f, err)
		}
		need := []string{}
		for _, s := range Sections() {
			need = append(need, "settings.s."+s)
		}
		for _, fl := range Schema() {
			need = append(need, "settings.k."+fl.Key, "settings.h."+fl.Key)
			if fl.ReadOnly != "" {
				need = append(need, "settings.ro."+fl.ReadOnly)
			}
		}
		for _, k := range need {
			if strings.TrimSpace(d[k]) == "" {
				t.Errorf("%s: missing %s", filepath.Base(f), k)
			}
		}
	}
}

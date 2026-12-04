package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type settingsResp struct {
	Version        int64            `json:"version"`
	Editable       bool             `json:"editable"`
	UpdatedBy      string           `json:"updated_by"`
	Sections       []string         `json:"sections"`
	Fields         []map[string]any `json:"fields"`
	PendingRestart []string         `json:"pending_restart"`
}

func (v settingsResp) field(key string) map[string]any {
	for _, f := range v.Fields {
		if f["key"] == key {
			return f
		}
	}
	return nil
}

type settingsErrResp struct {
	Error  apiError            `json:"error"`
	Fields map[string][]string `json:"fields"`
}

func getSettings(t *testing.T, c *client) settingsResp {
	t.Helper()
	r := c.do("GET", "/api/v1/admin/settings", nil)
	if r.code != 200 {
		t.Fatalf("get settings: %d %s", r.code, r.body)
	}
	var v settingsResp
	r.json(t, &v)
	if r.header.Get("ETag") != strconv.Quote(strconv.FormatInt(v.Version, 10)) {
		t.Fatalf("etag %q for version %d", r.header.Get("ETag"), v.Version)
	}
	return v
}

func putSettings(c *client, version int64, set map[string]any, reset ...string) resp {
	body := map[string]any{"version": version, "set": set}
	if len(reset) > 0 {
		body["reset"] = reset
	}
	return c.do("PUT", "/api/v1/admin/settings", body)
}

func mustPut(t *testing.T, c *client, set map[string]any, reset ...string) settingsResp {
	t.Helper()
	v := getSettings(t, c)
	r := putSettings(c, v.Version, set, reset...)
	if r.code != 200 {
		t.Fatalf("put settings: %d %s", r.code, r.body)
	}
	var out settingsResp
	r.json(t, &out)
	return out
}

func settingsErr(t *testing.T, r resp) settingsErrResp {
	t.Helper()
	var e settingsErrResp
	r.json(t, &e)
	return e
}

func TestSettings_LogicViewAndSources(t *testing.T) {
	e := newEnv(t, withMail)
	v := getSettings(t, e.admin)
	if v.Version != 0 || !v.Editable || len(v.Sections) == 0 || v.Sections[0] != "server" || len(v.Fields) != len(config.Schema()) {
		t.Fatalf("%+v", v)
	}
	host := v.field("mail.host")
	if host["value"] != "smtp.test" || host["source"] != "file" || host["file"] != "smtp.test" || host["kind"] != "string" {
		t.Fatalf("%v", host)
	}
	if f := v.field("branding.product_name"); f["source"] != "default" || f["default"] != "Plenum" {
		t.Fatalf("%v", f)
	}
	if f := v.field("database.dsn"); f["read_only"] != "bootstrap" || f["secret"] != true || f["value"] != nil || f["set"] != true {
		t.Fatalf("%v", f)
	}
	if f := v.field("live.broadcast_interval"); f["restart"] != true || f["kind"] != "duration" {
		t.Fatalf("%v", f)
	}
	if f := v.field("moderation.profanity_filter"); f["kind"] != "string" || len(f["enum"].([]any)) != 3 {
		t.Fatalf("%v", f)
	}
	out := mustPut(t, e.admin, map[string]any{"branding.product_name": "Aula", "moderation.extra_words": []string{"pineapple"}})
	if out.Version != 1 || out.UpdatedBy != "admin@example.com" {
		t.Fatalf("%+v", out)
	}
	if f := out.field("branding.product_name"); f["source"] != "admin" || f["value"] != "Aula" || f["file"] != "Plenum" {
		t.Fatalf("%v", f)
	}
	// Applied at once: the public info carries the new name.
	var info map[string]any
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info["product_name"] != "Aula" {
		t.Fatalf("info %v", info["product_name"])
	}
	// Reset one key to the file value (DELETE with If-Match).
	r := e.admin.raw("DELETE", "/api/v1/admin/settings/branding.product_name", nil, map[string]string{"If-Match": `"1"`})
	if r.code != 200 {
		t.Fatalf("reset: %d %s", r.code, r.body)
	}
	if e.srv.cfg().Branding.ProductName != "Plenum" {
		t.Fatal("reset not applied")
	}
	v = getSettings(t, e.admin)
	if v.Version != 2 || v.field("branding.product_name")["source"] != "default" || v.field("moderation.extra_words")["source"] != "admin" {
		t.Fatalf("%+v", v.field("branding.product_name"))
	}
	// The audit log records before and after.
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "settings.update"})
	if len(evs) != 2 || !strings.Contains(evs[1].Detail, `"before":"Plenum"`) || !strings.Contains(evs[1].Detail, `"after":"Aula"`) {
		t.Fatalf("%+v", evs)
	}
}

// Changing a setting takes effect without a restart: the profanity word
// list and the rate limits.
func TestSettings_LogicLiveApply(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(&model.Presentation{Title: "T", Slides: []model.Slide{{ID: "ot", Type: model.OpenText, Title: "Q"}}})
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	if r := a.respond("ot", model.Answer{Text: "pineapple pizza"}); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	mustPut(t, e.admin, map[string]any{"moderation.extra_words": []string{"pineapple"}, "moderation.profanity_filter": "block"})
	if r := a.respond("ot", model.Answer{Text: "more pineapple"}); r.code != 422 {
		t.Fatalf("word list not applied: %d %s", r.code, r.body)
	}
	// Rate limiting switched on with a tiny join limit.
	for i := 0; i < 3; i++ {
		e.join(p.Code)
	}
	mustPut(t, e.admin, map[string]any{"rate_limit.enabled": true, "rate_limit.join_per_minute_per_ip": 1})
	limited := false
	for i := 0; i < 20 && !limited; i++ {
		limited = e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code}).code == 429
	}
	if !limited {
		t.Fatal("new join limit not applied")
	}
	// Unrelated changes keep the limiters (and their buckets).
	before := e.srv.d().lim.join
	mustPut(t, e.admin, map[string]any{"branding.accent_color": "#123456"})
	if e.srv.d().lim.join != before {
		t.Fatal("limiters rebuilt for an unrelated change")
	}
	if !strings.Contains(e.srv.d().csp, "default-src 'self'") {
		t.Fatal(e.srv.d().csp)
	}
	// CSP follows branding origins at once.
	mustPut(t, e.admin, map[string]any{"branding.image_origins": []string{"https://cdn.example.org"}})
	if h := e.client().do("GET", "/api/v1/info", nil).header.Get("Content-Security-Policy"); !strings.Contains(h, "img-src 'self' data: blob: https://cdn.example.org") {
		t.Fatal(h)
	}
}

// Keys that need a restart are saved and listed as pending; the server
// keeps running with the value it started with.
func TestSettings_LogicRestartPending(t *testing.T) {
	e := newEnv(t)
	boot := e.srv.cfg().Live.MaxParticipants
	// (The test server runs with a broadcast interval below what a file
	// may set, so that key always differs from its file value here.)
	pending := func(v settingsResp) string {
		return strings.TrimPrefix(strings.Join(v.PendingRestart, ","), "live.broadcast_interval,")
	}
	out := mustPut(t, e.admin, map[string]any{"live.max_participants": 123, "logging.level": "debug"})
	if pending(out) != "live.max_participants,logging.level" {
		t.Fatalf("%v", out.PendingRestart)
	}
	if f := out.field("live.max_participants"); f["pending_restart"] != true || f["value"] != float64(123) {
		t.Fatalf("%v", f)
	}
	if e.srv.cfg().Live.MaxParticipants != boot || e.srv.cfg().Logging.Level != "info" {
		t.Fatal("restart-only key applied live")
	}
	// Setting it back clears the banner.
	out = mustPut(t, e.admin, nil, "live.max_participants", "logging.level")
	if strings.Contains(pending(out), ",") || strings.Contains(pending(out), "max_participants") {
		t.Fatalf("%v", out.PendingRestart)
	}
}

func TestSettings_SecurityAccess(t *testing.T) {
	o := newOrgEnv(t)
	// Presenters, analysts and unit administrators get no access.
	for name, c := range map[string]*client{"presenter": o.pA, "analyst": o.da, "unit admin": o.sa, "unit admin (admin role elsewhere)": o.plain} {
		for _, r := range []resp{c.do("GET", "/api/v1/admin/settings", nil), putSettings(c, 0, map[string]any{"branding.product_name": "x"}),
			c.do("GET", "/api/v1/admin/settings/export", nil), c.raw("DELETE", "/api/v1/admin/settings/branding.product_name", nil, map[string]string{"If-Match": `"0"`})} {
			if r.code != 403 {
				t.Errorf("%s: %d %s", name, r.code, r.body)
			}
		}
	}
	if r := o.client().do("GET", "/api/v1/admin/settings", nil); r.code != 401 {
		t.Fatal(r.code)
	}
	// CSRF: a write without the token (or from another origin) is refused.
	noCSRF := *o.admin
	noCSRF.csrf = ""
	if r := putSettings(&noCSRF, 0, map[string]any{"branding.product_name": "x"}); r.code != 403 || r.errCode() != "csrf" {
		t.Fatal(r.code, string(r.body))
	}
	if r := o.admin.raw("PUT", "/api/v1/admin/settings", strings.NewReader(`{"version":0,"set":{"branding.product_name":"x"}}`),
		map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}); r.code != 403 {
		t.Fatal(r.code)
	}
	if o.srv.cfg().Branding.ProductName != "Plenum" {
		t.Fatal("refused change applied")
	}
	// system.settings can never be granted through rbac.grants.
	r := putSettings(o.admin, 0, map[string]any{"rbac.grants": map[string][]string{"presenter": {"system.settings"}}})
	if r.code != 400 || len(settingsErr(t, r).Fields["rbac.grants"]) == 0 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// The admin role has the permission (the UI shows the tab).
	if !strings.Contains(string(o.admin.do("GET", "/api/v1/auth/me", nil).body), "system.settings") ||
		strings.Contains(string(o.sa.do("GET", "/api/v1/auth/me", nil).body), "system.settings") {
		t.Fatal("permission list")
	}
}

// Secrets are write-only: never returned, sealed in the database, and
// shown in audit entries only as set / not set.
func TestSettings_SecuritySecretsNeverReturned(t *testing.T) {
	e := newEnv(t, withMail)
	const pw = "s3cret-Mail-Password"
	const tok = "scim-token-0123456789abcdef0123456789"
	out := mustPut(t, e.admin, map[string]any{"mail.password": pw, "mail.username": "plenum",
		"scim.enabled": true, "scim.tokens": []map[string]any{{"name": "entra", "token": tok}},
		"ai.providers": []map[string]any{{"name": "local", "kind": "ollama", "base_url": "http://localhost:11434", "model": "m", "residency": "local", "api_key": "ai-key-123"}}})
	if f := out.field("mail.password"); f["set"] != true || f["value"] != nil {
		t.Fatalf("%v", f)
	}
	if e.srv.cfg().Mail.Password != pw || e.srv.cfg().SCIM.Tokens[0].Token != tok || e.srv.cfg().AI.Providers[0].APIKey != "ai-key-123" {
		t.Fatal("secrets not applied")
	}
	// Changing another field of a provider keeps its key.
	mustPut(t, e.admin, map[string]any{"ai.providers": []map[string]any{{"name": "local", "kind": "ollama", "base_url": "http://localhost:11434", "model": "m2", "residency": "local"}}})
	if p := e.srv.cfg().AI.Providers[0]; p.APIKey != "ai-key-123" || p.Model != "m2" {
		t.Fatalf("%+v", p)
	}
	all := string(e.admin.do("GET", "/api/v1/admin/settings", nil).body)
	export := e.admin.do("GET", "/api/v1/admin/settings/export", nil)
	o, _ := e.st.GetConfigOverlay(context.Background())
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "settings.update"})
	var stored, audit strings.Builder
	for _, x := range o.Entries {
		stored.WriteString(x.Value)
		if (x.Name == "mail.password" || x.Name == "scim.tokens" || x.Name == "ai.providers") && (!x.Secret || !strings.HasPrefix(x.Value, "v1.")) {
			t.Fatalf("%s stored in the clear", x.Name)
		}
	}
	for _, ev := range evs {
		audit.WriteString(ev.Detail)
	}
	for _, secret := range []string{pw, tok, "ai-key-123"} {
		for where, text := range map[string]string{"API": all, "export": string(export.body), "database": stored.String(), "audit": audit.String(), "log": e.logText()} {
			if strings.Contains(text, secret) {
				t.Errorf("secret %q found in %s", secret, where)
			}
		}
	}
	if !strings.Contains(audit.String(), `"after":"(set)"`) || !strings.Contains(string(export.body), "#   mail.password") ||
		!strings.Contains(string(export.body), "username: plenum") {
		t.Fatalf("audit %s\nexport %s", audit.String(), export.body)
	}
	// A secret can be cleared (set to empty) and reset to the file value.
	mustPut(t, e.admin, map[string]any{"mail.password": ""})
	if e.srv.cfg().Mail.Password != "" {
		t.Fatal("not cleared")
	}
	// An undecryptable value (server secret changed) falls back to the file.
	if _, err := e.st.UpdateConfigOverlay(context.Background(), store.AnyVersion, []store.OverlayEntry{{Name: "mail.password", Value: "v1.AAAA", Secret: true}}, nil, "x"); err != nil {
		t.Fatal(err)
	}
	e.srv.syncSettings(context.Background())
	if e.srv.cfg().Mail.Password != "" || !strings.Contains(e.logText(), "cannot be decrypted") {
		t.Fatal("bad sealed value")
	}
	// Files can never be named from the API.
	r := putSettings(e.admin, getSettings(t, e.admin).Version, map[string]any{"scim.tokens": []map[string]any{{"name": "x", "token_file": "/etc/passwd"}}})
	if r.code != 400 {
		t.Fatalf("%d %s", r.code, r.body)
	}
}

func TestSettings_NegativeLocksAndValidation(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.AdminSettings.Locked = []string{"branding", "auth.oidc.issuer"}
		c.Metrics.TokenFile = "/run/metrics-token"
	})
	v := getSettings(t, e.admin)
	if v.field("branding.logo_url")["locked"] != "locked" || v.field("auth.oidc.issuer")["locked"] != "locked" ||
		v.field("auth.oidc.client_id")["locked"] != nil || v.field("metrics.token")["locked"] != "file_secret" {
		t.Fatalf("%v", v.field("branding.logo_url"))
	}
	cases := map[string]struct {
		set    map[string]any
		reset  []string
		status int
		code   string
		field  string
	}{
		"locked section":   {set: map[string]any{"branding.product_name": "x"}, status: 409, code: "locked", field: "branding.product_name"},
		"locked reset":     {reset: []string{"auth.oidc.issuer"}, status: 409, code: "locked", field: "auth.oidc.issuer"},
		"read-only":        {set: map[string]any{"database.dsn": "postgres://evil"}, status: 409, code: "locked", field: "database.dsn"},
		"file path":        {set: map[string]any{"server.tls.cert_file": "/etc/passwd"}, status: 409, code: "locked", field: "server.tls.cert_file"},
		"operator":         {set: map[string]any{"admin_settings.enabled": false}, status: 409, code: "locked", field: "admin_settings.enabled"},
		"file secret":      {set: map[string]any{"metrics.token": "x"}, status: 409, code: "locked", field: "metrics.token"},
		"unknown":          {set: map[string]any{"nope.key": 1}, status: 400, code: "unknown", field: "nope.key"},
		"wrong type":       {set: map[string]any{"server.hsts": "yes"}, status: 400, code: "invalid", field: "server.hsts"},
		"out of range":     {set: map[string]any{"live.code_length": 99}, status: 400, code: "invalid", field: "live.code_length"},
		"invalid together": {set: map[string]any{"branding.privacy_url": "x", "privacy.min_group_size": 0}, status: 409, code: "locked", field: "branding.privacy_url"},
		"section message":  {set: map[string]any{"rehearsal.max_runs": 0}, status: 400, code: "invalid", field: "rehearsal.max_runs"},
		"nothing":          {status: 400, code: "invalid"},
	}
	for name, c := range cases {
		r := putSettings(e.admin, v.Version, c.set, c.reset...)
		er := settingsErr(t, r)
		if r.code != c.status || er.Error.Code != c.code || (c.field != "" && len(er.Fields[c.field]) == 0) {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	// No version: 428; malformed body: 400.
	if r := e.admin.do("PUT", "/api/v1/admin/settings", map[string]any{"set": map[string]any{"mail.host": "x"}}); r.code != 428 {
		t.Fatal(r.code)
	}
	if r := e.admin.raw("DELETE", "/api/v1/admin/settings/mail.host", nil, nil); r.code != 428 {
		t.Fatal(r.code)
	}
	if r := e.admin.do("PUT", "/api/v1/admin/settings", `{"version":0,"set":{},"extra":1}`); r.code != 400 {
		t.Fatal(r.code)
	}
	if getSettings(t, e.admin).Version != 0 {
		t.Fatal("refused changes stored")
	}
	// Editing switched off in the file: everything is read-only.
	off := newEnv(t, func(c *config.Config) { c.AdminSettings.Enabled = false })
	ov := getSettings(t, off.admin)
	if ov.Editable || ov.field("mail.host")["locked"] != "disabled" {
		t.Fatalf("%+v", ov.field("mail.host"))
	}
	if r := putSettings(off.admin, 0, map[string]any{"mail.host": "x"}); r.code != 409 {
		t.Fatal(r.code)
	}
	// The older single-purpose endpoints respect it too.
	if r := off.admin.do("PUT", "/api/v1/admin/catalogue/settings", map[string]bool{"approved_only": true}); r.code != 409 {
		t.Fatal(r.code)
	}
}

// Two administrators edit the same version: the second is refused.
func TestSettings_NegativeConcurrentEdit(t *testing.T) {
	e := newEnv(t)
	other := e.user("admin2@example.com", auth.RoleAdmin)
	v := getSettings(t, e.admin)
	if r := putSettings(e.admin, v.Version, map[string]any{"branding.product_name": "A"}); r.code != 200 {
		t.Fatal(r.code)
	}
	r := putSettings(other, v.Version, map[string]any{"branding.product_name": "B"})
	if r.code != 409 || r.errCode() != "stale" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	r = other.raw("PUT", "/api/v1/admin/settings", strings.NewReader(`{"set":{"branding.product_name":"B"}}`),
		map[string]string{"Content-Type": "application/json", "If-Match": `W/"0"`})
	if r.code != 409 {
		t.Fatal(r.code)
	}
	if e.srv.cfg().Branding.ProductName != "A" {
		t.Fatal("overwritten")
	}
}

// Changes that would leave no administrator able to sign in are refused.
func TestSettings_SecurityLockout(t *testing.T) {
	idp := newIdP(t)
	e := newEnv(t)
	sso := map[string]any{"auth.oidc.enabled": true, "auth.oidc.issuer": idp.srv.URL, "auth.oidc.client_id": "plenum",
		"auth.oidc.redirect_url": e.ts.URL + "/api/v1/auth/oidc/callback"}
	mustPut(t, e.admin, sso)
	v := getSettings(t, e.admin)
	r := putSettings(e.admin, v.Version, map[string]any{"auth.local_enabled": false})
	if er := settingsErr(t, r); r.code != 409 || er.Error.Code != "lockout" || len(er.Fields["auth.local_enabled"]) == 0 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Once an administrator has signed in with that SSO, it is allowed.
	u, _ := e.st.GetUserByEmail(context.Background(), "admin@example.com")
	u.OIDCSubject = idp.srv.URL + "/|sub-1"
	if err := e.st.UpdateUser(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	if r := putSettings(e.admin, v.Version, map[string]any{"auth.local_enabled": false}); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// ... but switching that SSO off again would lock everyone out.
	v = getSettings(t, e.admin)
	if r := putSettings(e.admin, v.Version, map[string]any{"auth.oidc.issuer": "https://other.example.org"}); r.code != 409 || r.errCode() != "lockout" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Secure cookies over plain HTTP would sign the administrator out.
	if r := putSettings(e.admin, v.Version, map[string]any{"auth.cookie_secure": true}); r.code != 409 || r.errCode() != "lockout" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// SAML: an administrator linked through SAML keeps access.
	users := []*store.User{{Role: auth.RoleAdmin, OIDCSubject: "saml|https://idp|x"}}
	c := config.Default()
	c.Auth.LocalEnabled, c.Auth.SAML.Enabled = false, true
	if !adminCanSignIn(users, c) || adminCanSignIn([]*store.User{{Role: auth.RoleAdmin, Disabled: true, PasswordHash: "x"}}, config.Default()) {
		t.Fatal("adminCanSignIn")
	}
}

// The older endpoints of the catalogue and rehearsal toggles keep working
// and are ordinary settings now.
func TestSettings_RegressionRuntimeToggles(t *testing.T) {
	e := newEnv(t)
	if r := e.admin.do("PUT", "/api/v1/admin/catalogue/settings", map[string]bool{"approved_only": true}); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := e.admin.do("PUT", "/api/v1/admin/rehearsal/settings", map[string]bool{"demo_enabled": false}); r.code != 200 {
		t.Fatal(r.code)
	}
	v := getSettings(t, e.admin)
	if v.field("catalogue.approved_only")["value"] != true || v.field("rehearsal.demo_enabled")["value"] != false ||
		v.field("rehearsal.demo_enabled")["source"] != "admin" {
		t.Fatalf("%v", v.field("catalogue.approved_only"))
	}
	var cs map[string]bool
	e.admin.do("GET", "/api/v1/admin/catalogue/settings", nil).json(t, &cs)
	if !cs["approved_only"] {
		t.Fatal(cs)
	}
	mustPut(t, e.admin, map[string]any{"rehearsal.demo_enabled": true})
	e.admin.do("GET", "/api/v1/admin/rehearsal/settings", nil).json(t, &cs)
	if !cs["demo_enabled"] {
		t.Fatal(cs)
	}
}

func TestSettings_LogicExport(t *testing.T) {
	e := newEnv(t)
	if r := e.admin.do("GET", "/api/v1/admin/settings/export", nil); r.code != 200 || !strings.Contains(string(r.body), "{}") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	mustPut(t, e.admin, map[string]any{"live.code_quarantine": "2h", "moderation.extra_words": []string{"a", "b"}, "rate_limit.qa_per_minute": 4.5})
	r := e.admin.do("GET", "/api/v1/admin/settings/export", nil)
	if r.header.Get("Content-Type") != "application/yaml; charset=utf-8" || !strings.Contains(r.header.Get("Content-Disposition"), "attachment") {
		t.Fatal(r.header)
	}
	// The export is a valid configuration file giving the same values.
	c, err := config.Parse(strings.NewReader(string(r.body)))
	if err != nil {
		t.Fatalf("%v\n%s", err, r.body)
	}
	if c.Live.CodeQuarantine != 2*time.Hour || len(c.Moderation.ExtraWords) != 2 || c.RateLimit.QAPerMinute != 4.5 {
		t.Fatalf("%s", r.body)
	}
}

// Another node (or the command line) changes the settings: every node
// picks the change up by polling the version.
func TestSettings_ClusterPropagation(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 2)
		a, b := c.nodes[0], c.nodes[1]
		ca := c.client(a)
		v := getSettings(t, ca)
		if r := putSettings(ca, v.Version, map[string]any{"moderation.extra_words": []string{"pineapple"}, "branding.product_name": "Node A"}); r.code != 200 {
			t.Fatalf("%d %s", r.code, r.body)
		}
		if a.srv.cfg().Branding.ProductName != "Node A" || b.srv.cfg().Branding.ProductName == "Node A" {
			t.Fatal("applied on A only so far")
		}
		b.srv.settings.poll = 20 * time.Millisecond
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go b.srv.runSettingsWatch(ctx)
		deadline := time.Now().Add(5 * time.Second)
		for b.srv.cfg().Branding.ProductName != "Node A" {
			if time.Now().After(deadline) {
				t.Fatal("node B did not pick up the change")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !b.lm.Offensive("pineapple") {
			t.Fatal("node B's word list not updated")
		}
		// A reset from the command line (any version) reaches both.
		if _, err := a.st.UpdateConfigOverlay(context.Background(), store.AnyVersion, nil, []string{"branding.product_name"}, ""); err != nil {
			t.Fatal(err)
		}
		a.srv.syncSettings(context.Background())
		for b.srv.cfg().Branding.ProductName != "Plenum" || a.srv.cfg().Branding.ProductName != "Plenum" {
			if time.Now().After(deadline.Add(5 * time.Second)) {
				t.Fatal("reset not picked up")
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
}

// A stored set that this node's file makes invalid is not applied; the
// node keeps its settings and logs the problem once.
func TestSettings_FaultsInvalidStoredSet(t *testing.T) {
	e := newEnv(t)
	if _, err := e.st.UpdateConfigOverlay(context.Background(), store.AnyVersion, []store.OverlayEntry{{Name: "live.code_length", Value: "99"}}, nil, ""); err != nil {
		t.Fatal(err)
	}
	e.srv.syncSettings(context.Background())
	e.srv.syncSettings(context.Background())
	if e.srv.cfg().Live.CodeLength != 6 || strings.Count(e.logText(), "not valid with this configuration file") != 1 {
		t.Fatal(e.logText())
	}
	// The API still answers (showing the stored values).
	v := getSettings(t, e.admin)
	if v.field("live.code_length")["value"] != float64(99) {
		t.Fatalf("%v", v.field("live.code_length"))
	}
	// Fixing it applies again.
	r := e.admin.raw("DELETE", "/api/v1/admin/settings/live.code_length", nil, map[string]string{"If-Match": strconv.Quote(strconv.FormatInt(v.Version, 10))})
	if r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Rate limit of changes per administrator.
	e.srv.settings.lim.SetClock(func() time.Time { return time.Unix(0, 0) })
	got429 := false
	for i := 0; i < 40 && !got429; i++ {
		got429 = putSettings(e.admin, 0, map[string]any{"mail.host": ""}).code == http.StatusTooManyRequests
	}
	if !got429 {
		t.Fatal("settings changes are not rate limited")
	}
}

func TestSettings_UnitHelpers(t *testing.T) {
	got := attribute(map[string][]string{"auth": {"x"}, "branding": {"y"}, "mail.host": {"z"}, "": {"w"}}, []string{"auth.local_enabled", "branding.a", "branding.b"})
	if len(got["auth.local_enabled"]) != 1 || len(got["branding"]) != 1 || len(got["mail.host"]) != 1 || len(got[""]) != 1 {
		t.Fatalf("%v", got)
	}
	if _, ok := expectedVersion(&http.Request{Header: http.Header{"If-Match": {`"x"`}}}, nil); ok {
		t.Fatal("bad If-Match")
	}
	b, err := exportYAML(config.Overlay{"mail.password": json.RawMessage(`"x"`), "database.dsn": json.RawMessage(`"y"`)}, config.Default(), 3)
	if err != nil || !strings.Contains(string(b), "{}") || strings.Contains(string(b), "database") {
		t.Fatalf("%s", b)
	}
}

// admin_settings.poll_interval sets how often the watcher checks the
// stored version.
func TestSettings_PollIntervalFromConfig(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.AdminSettings.PollInterval = 750 * time.Millisecond })
	if e.srv.settings.poll != 750*time.Millisecond {
		t.Fatalf("poll %v", e.srv.settings.poll)
	}
	e = newEnv(t, func(c *config.Config) { c.AdminSettings.PollInterval = 0 })
	if e.srv.settings.poll != 2*time.Second {
		t.Fatalf("an unset interval must fall back to 2s, got %v", e.srv.settings.poll)
	}
}

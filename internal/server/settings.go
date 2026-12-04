package server

// Admin settings (Admin → Settings): administrators change the server's
// configuration in the admin interface. Values are stored in the database
// as an overlay on the configuration file (store/settings.go) and the
// effective configuration is
//
//	defaults ← configuration file ← admin settings
//
// validated as a whole by the configuration file's rules. Changes apply at
// once where the component can be rebuilt (dynamic.go) and after a restart
// otherwise; other nodes pick them up by polling the overlay version.
// Secrets are write-only and sealed at rest. The configuration file can
// switch editing off or lock keys (admin_settings).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/store"
)

// sealPurpose derives the key that seals secret settings.
const sealPurpose = "settings"

// settingsPollInterval is how often a node checks the overlay version.
const settingsPollInterval = 2 * time.Second

// settingsState is the admin settings side of the server.
type settingsState struct {
	// mu serialises changes and applying them (API and poller).
	mu   sync.Mutex
	src  *config.Source
	boot *config.Config // the configuration the process started with
	// version is the overlay version the running configuration reflects.
	version atomic.Int64
	// badVersion is a stored version that failed to apply (logged once).
	badVersion atomic.Int64
	poll       time.Duration
	samlKick   chan struct{}
	lim        *ratelimit.Limiter // changes per administrator
}

func (s *Server) initSettings(d Deps) {
	st := &s.settings
	st.src = d.Source
	if st.src == nil {
		st.src = config.SourceOf(d.Config)
	}
	st.boot = d.Config
	st.version.Store(d.SettingsVersion)
	st.poll = settingsPollInterval
	st.samlKick = make(chan struct{}, 1)
	st.lim = ratelimit.New(30, 30, 1000)
}

// SealSetting seals a secret setting value (its JSON) for storage.
func SealSetting(secret []byte, name, value string) (string, error) {
	return auth.SealString(secret, sealPurpose, name, value)
}

// LoadOverlay reads the admin settings and opens sealed values. A value
// that cannot be opened (the server secret changed) is left out and
// reported in skipped, so the file value applies to it.
func LoadOverlay(ctx context.Context, st *store.Store, secret []byte) (ov config.Overlay, o *store.ConfigOverlay, skipped []string, err error) {
	o, err = st.GetConfigOverlay(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	ov = config.Overlay{}
	for _, e := range o.Entries {
		v := e.Value
		if e.Secret {
			if v, err = auth.OpenString(secret, sealPurpose, e.Name, e.Value); err != nil {
				skipped = append(skipped, e.Name)
				continue
			}
		}
		ov[e.Name] = json.RawMessage(v)
	}
	return ov, o, skipped, nil
}

func (s *Server) loadOverlay(ctx context.Context) (config.Overlay, *store.ConfigOverlay, error) {
	ov, o, skipped, err := LoadOverlay(ctx, s.store, s.secret)
	for _, k := range skipped {
		s.log.Error("admin setting cannot be decrypted (was the server secret changed?); using the file value", "key", k)
	}
	return ov, o, err
}

// syncSettings applies the stored admin settings if another node (or the
// command line) changed them.
func (s *Server) syncSettings(ctx context.Context) {
	v, err := s.store.ConfigOverlayVersion(ctx)
	if err != nil || v == s.settings.version.Load() || v == s.settings.badVersion.Load() {
		return
	}
	st := &s.settings
	st.mu.Lock()
	defer st.mu.Unlock()
	ov, o, err := s.loadOverlay(ctx)
	if err != nil || o.Version == st.version.Load() {
		return
	}
	desired, err := st.src.Build(ov)
	if err != nil {
		st.badVersion.Store(o.Version)
		s.log.Error("admin settings are not valid with this configuration file; keeping the running settings", "version", o.Version, "err", err)
		return
	}
	next := s.buildDynamic(s.running(desired), s.d())
	if next.ssoErr != nil && s.d().ssoErr == nil {
		st.badVersion.Store(o.Version)
		s.log.Error("admin settings: SAML set-up failed; keeping the running settings", "version", o.Version, "err", next.ssoErr)
		return
	}
	s.apply(next)
	st.version.Store(o.Version)
	s.log.Info("admin settings applied", "version", o.Version, "pending_restart", len(s.pendingRestart(desired)))
}

// runSettingsWatch polls the overlay version until ctx ends.
func (s *Server) runSettingsWatch(ctx context.Context) {
	t := time.NewTicker(s.settings.poll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.syncSettings(ctx)
		}
	}
}

// ---- API ----

type settingsField struct {
	*config.Field
	// Locked: "" (editable), "locked" (admin_settings.locked), "disabled"
	// (admin_settings.enabled is false) or "file_secret" (the file names
	// a key file for this secret).
	Locked string `json:"locked,omitempty"`
	// Source of the current value: default, file or admin.
	Source string `json:"source"`
	Value  any    `json:"value,omitempty"`
	// Set tells whether a secret has a value (secrets are never returned).
	Set     *bool `json:"set,omitempty"`
	Default any   `json:"default,omitempty"`
	File    any   `json:"file,omitempty"`
	FileSet *bool `json:"file_set,omitempty"`
	// Pending: a restart-only key saved with a value not in use yet.
	Pending bool `json:"pending_restart,omitempty"`
}

type settingsView struct {
	Version   int64  `json:"version"`
	Editable  bool   `json:"editable"`
	UpdatedBy string `json:"updated_by,omitempty"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
	// Sections in file order.
	Sections       []string        `json:"sections"`
	Fields         []settingsField `json:"fields"`
	PendingRestart []string        `json:"pending_restart"`
}

func boolp(b bool) *bool { return &b }

// settingsSnapshot reads the stored settings and the configuration they
// give.
type settingsSnapshot struct {
	ov      config.Overlay
	stored  *store.ConfigOverlay
	file    *config.Config // defaults ← file
	layered *config.Config // ← overlay, unvalidated
	desired *config.Config // validated; nil if the stored set is invalid
}

func (s *Server) snapshot(ctx context.Context) (*settingsSnapshot, error) {
	ov, o, err := s.loadOverlay(ctx)
	if err != nil {
		return nil, err
	}
	sn := &settingsSnapshot{ov: ov, stored: o}
	if sn.file, err = s.settings.src.File(); err != nil {
		return nil, err
	}
	if sn.layered, err = s.settings.src.Layered(ov); err != nil {
		// Values that no longer decode: show the file instead.
		sn.layered = sn.file
	}
	sn.desired, _ = s.settings.src.Build(ov)
	return sn, nil
}

func lockOf(f *config.Field, file *config.Config) string {
	switch {
	case f.ReadOnly != "":
		return ""
	case !file.AdminSettings.Enabled:
		return "disabled"
	case file.AdminSettings.IsLocked(f.Key):
		return "locked"
	case f.FileKey != "" && config.Lookup(f.FileKey).IsSet(file):
		return "file_secret"
	}
	return ""
}

func (s *Server) settingsView(ctx context.Context) (*settingsView, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	def := config.Default()
	shown := sn.layered
	if sn.desired != nil {
		shown = sn.desired
	}
	v := &settingsView{Version: sn.stored.Version, Editable: sn.file.AdminSettings.Enabled, UpdatedAt: sn.stored.UpdatedAt,
		Sections: config.Sections(), PendingRestart: s.pendingRestart(shown)}
	if sn.stored.UpdatedBy != "" {
		v.UpdatedBy = sn.stored.UpdatedBy
		if u, err := s.store.GetUser(ctx, sn.stored.UpdatedBy); err == nil {
			v.UpdatedBy = u.Email
		}
	}
	pending := map[string]bool{}
	for _, k := range v.PendingRestart {
		pending[k] = true
	}
	for _, f := range config.Schema() {
		sf := settingsField{Field: f, Locked: lockOf(f, sn.file), Source: "default", Pending: pending[f.Key]}
		_, admin := sn.ov[f.Key]
		switch {
		case admin && f.ReadOnly == "" && sn.file.AdminSettings.Enabled && !sn.file.AdminSettings.IsLocked(f.Key):
			sf.Source = "admin"
		case !f.Equal(sn.file, def):
			sf.Source = "file"
		}
		// Read-only keys show what the server runs with (e.g. a listen
		// address from the command line); the others what is saved.
		cur := shown
		if f.ReadOnly != "" {
			cur = s.cfg()
		}
		if f.Secret && f.Kind != config.KindProviders && f.Kind != config.KindTokens {
			sf.Set = boolp(f.IsSet(cur) || (f.FileKey != "" && config.Lookup(f.FileKey).IsSet(sn.file)))
			sf.FileSet = boolp(f.IsSet(sn.file) || (f.FileKey != "" && config.Lookup(f.FileKey).IsSet(sn.file)))
		} else {
			sf.Value, sf.Default, sf.File = f.Value(cur), f.Value(def), f.Value(sn.file)
		}
		v.Fields = append(v.Fields, sf)
	}
	return v, nil
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	v, err := s.settingsView(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(v.Version, 10)))
	writeJSON(w, http.StatusOK, v)
}

// settingsError is a refused change, with messages by key.
type settingsError struct {
	status int
	code   string
	msg    string
	fields map[string][]string
}

func (e *settingsError) Error() string { return e.msg }

func (s *Server) writeSettingsErr(w http.ResponseWriter, err *settingsError) {
	fields := err.fields
	if fields == nil {
		fields = map[string][]string{}
	}
	writeJSON(w, err.status, map[string]any{"error": apiError{Code: err.code, Message: err.msg}, "fields": fields})
}

type settingsInput struct {
	Version *int64                     `json:"version"`
	Set     map[string]json.RawMessage `json:"set"`
	Reset   []string                   `json:"reset"`
}

// expectedVersion reads the version the client edited: If-Match, else
// the body's version. One of them is required.
func expectedVersion(r *http.Request, body *int64) (int64, bool) {
	if m := strings.Trim(strings.TrimPrefix(r.Header.Get("If-Match"), "W/"), `" `); m != "" {
		v, err := strconv.ParseInt(m, 10, 64)
		return v, err == nil
	}
	if body != nil {
		return *body, true
	}
	return 0, false
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	if !s.settingsAllowed(w, r) {
		return
	}
	var in settingsInput
	if err := decode(w, r, 256<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	expect, ok := expectedVersion(r, in.Version)
	if !ok {
		writeErr(w, http.StatusPreconditionRequired, "version_required", "send the settings version you edited (If-Match or version)")
		return
	}
	s.changeSettings(w, r, expect, in.Set, in.Reset)
}

func (s *Server) handleResetSetting(w http.ResponseWriter, r *http.Request) {
	if !s.settingsAllowed(w, r) {
		return
	}
	expect, ok := expectedVersion(r, nil)
	if !ok {
		writeErr(w, http.StatusPreconditionRequired, "version_required", "send the settings version you edited (If-Match)")
		return
	}
	s.changeSettings(w, r, expect, nil, []string{r.PathValue("key")})
}

// settingsAllowed rate-limits changes per administrator.
func (s *Server) settingsAllowed(w http.ResponseWriter, r *http.Request) bool {
	if !s.settings.lim.Allow(principalFrom(r.Context()).user.ID) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many settings changes, please wait a moment")
		return false
	}
	return true
}

func (s *Server) changeSettings(w http.ResponseWriter, r *http.Request, expect int64, set map[string]json.RawMessage, reset []string) {
	changes, err := s.updateSettings(r.Context(), r, expect, set, reset)
	if err != nil {
		var se *settingsError
		if errors.As(err, &se) {
			s.audit(r.Context(), r, "", "settings.update", "settings", "", "denied", map[string]any{"reason": se.code, "keys": keysOf(set, reset)})
			s.writeSettingsErr(w, se)
			return
		}
		s.fail(w, r, err)
		return
	}
	_ = changes
	v, err := s.settingsView(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(v.Version, 10)))
	writeJSON(w, http.StatusOK, v)
}

func keysOf(set map[string]json.RawMessage, reset []string) []string {
	out := append([]string{}, reset...)
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// settingChange is one key of an audited change. Secrets show only
// whether they are set.
type settingChange struct {
	Key    string `json:"key"`
	Before any    `json:"before"`
	After  any    `json:"after"`
	Reset  bool   `json:"reset,omitempty"`
}

func auditValue(f *config.Field, c *config.Config) any {
	if f.Secret && f.Kind != config.KindProviders && f.Kind != config.KindTokens {
		if f.IsSet(c) {
			return "(set)"
		}
		return "(not set)"
	}
	return f.Value(c)
}

// updateSettings validates and stores a change, applies it and audits it.
// expect is the version the caller edited (store.AnyVersion: any).
func (s *Server) updateSettings(ctx context.Context, r *http.Request, expect int64, set map[string]json.RawMessage, reset []string) ([]settingChange, error) {
	st := &s.settings
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(set) == 0 && len(reset) == 0 {
		return nil, &settingsError{status: http.StatusBadRequest, code: "invalid", msg: "nothing to change"}
	}
	if len(set)+len(reset) > 500 {
		return nil, &settingsError{status: http.StatusBadRequest, code: "invalid", msg: "too many changes at once"}
	}
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	if expect != store.AnyVersion && expect != sn.stored.Version {
		return nil, &settingsError{status: http.StatusConflict, code: "stale",
			msg: "another administrator changed the settings meanwhile; reload to see their changes"}
	}
	// Which keys may change at all.
	locked := map[string][]string{}
	unknown := map[string][]string{}
	check := func(k string) *config.Field {
		f := config.Lookup(k)
		switch {
		case f == nil:
			unknown[k] = []string{"unknown setting"}
		case f.ReadOnly != "":
			locked[k] = []string{"can only be set in the configuration file (" + f.ReadOnly + ")"}
		case lockOf(f, sn.file) == "disabled":
			locked[k] = []string{"editing settings in the admin interface is switched off (admin_settings.enabled)"}
		case lockOf(f, sn.file) == "locked":
			locked[k] = []string{"locked by the configuration file (admin_settings.locked)"}
		case lockOf(f, sn.file) == "file_secret":
			locked[k] = []string{"read from " + f.FileKey + " in the configuration file"}
		default:
			return f
		}
		return nil
	}
	for k := range set {
		check(k)
	}
	for _, k := range reset {
		check(k)
	}
	if len(unknown) > 0 {
		return nil, &settingsError{status: http.StatusBadRequest, code: "unknown", msg: "unknown setting", fields: unknown}
	}
	if len(locked) > 0 {
		return nil, &settingsError{status: http.StatusConflict, code: "locked", msg: "some settings cannot be changed here", fields: locked}
	}
	// The new overlay.
	next := config.Overlay{}
	for k, v := range sn.ov {
		next[k] = v
	}
	bad := map[string][]string{}
	for k, v := range set {
		n, err := config.Lookup(k).Normalize(v, sn.layered)
		if err != nil {
			bad[k] = []string{err.Error()}
			continue
		}
		next[k] = n
	}
	for _, k := range reset {
		delete(next, k)
	}
	if len(bad) > 0 {
		return nil, &settingsError{status: http.StatusBadRequest, code: "invalid", msg: "some values are not valid", fields: bad}
	}
	desired, err := st.src.Build(next)
	if err != nil {
		var fe *config.FieldErrors
		if errors.As(err, &fe) {
			return nil, &settingsError{status: http.StatusBadRequest, code: "invalid", msg: "the settings are not valid together",
				fields: attribute(fe.Fields, keysOf(set, reset))}
		}
		return nil, &settingsError{status: http.StatusBadRequest, code: "invalid", msg: err.Error()}
	}
	if msg, key := s.lockout(ctx, r, s.cfg(), desired); msg != "" {
		return nil, &settingsError{status: http.StatusConflict, code: "lockout", msg: msg, fields: map[string][]string{key: {msg}}}
	}
	dyn := s.buildDynamic(s.running(desired), s.d())
	if dyn.ssoErr != nil && s.d().ssoErr == nil {
		return nil, &settingsError{status: http.StatusBadRequest, code: "invalid", msg: "SAML set-up failed",
			fields: map[string][]string{"auth.saml": {dyn.ssoErr.Error()}}}
	}
	// Store: changed keys only.
	var puts []store.OverlayEntry
	var dels []string
	var changes []settingChange
	before := sn.layered
	for _, k := range config.SortedKeys(set) {
		f := config.Lookup(k)
		val := string(next[k])
		if f.Secret {
			if val, err = SealSetting(s.secret, k, val); err != nil {
				return nil, err
			}
		}
		puts = append(puts, store.OverlayEntry{Name: k, Value: val, Secret: f.Secret})
	}
	for _, k := range reset {
		if _, isSet := set[k]; !isSet {
			dels = append(dels, k)
		}
	}
	keys := keysOf(set, reset)
	after, _ := st.src.Layered(next)
	for _, k := range keys {
		f := config.Lookup(k)
		_, isReset := set[k]
		changes = append(changes, settingChange{Key: k, Before: auditValue(f, before), After: auditValue(f, after), Reset: !isReset})
	}
	by := ""
	if p := principalFrom(ctx); p != nil {
		by = p.user.ID
	}
	ver, err := s.store.UpdateConfigOverlay(ctx, sn.stored.Version, puts, dels, by)
	if errors.Is(err, store.ErrStale) {
		return nil, &settingsError{status: http.StatusConflict, code: "stale",
			msg: "another administrator changed the settings meanwhile; reload to see their changes"}
	}
	if err != nil {
		return nil, err
	}
	s.apply(dyn)
	st.version.Store(ver)
	pending := s.pendingRestart(desired)
	s.audit(ctx, r, "", "settings.update", "settings", strconv.FormatInt(ver, 10), "success",
		map[string]any{"changes": changes, "version": ver, "pending_restart": pending})
	return changes, nil
}

// attribute moves messages about a section ("auth: ...") to the changed
// key they must be about when only one changed key lies in that section,
// so the admin interface can show them next to the field.
func attribute(fields map[string][]string, changed []string) map[string][]string {
	out := map[string][]string{}
	for k, msgs := range fields {
		target := k
		// A message about part of a value (rbac.grants.presenter) belongs
		// to the key holding it.
		for p := k; config.Lookup(target) == nil && strings.Contains(p, "."); {
			p = p[:strings.LastIndex(p, ".")]
			if config.Lookup(p) != nil {
				target = p
			}
		}
		if config.Lookup(target) == nil {
			var in []string
			for _, c := range changed {
				if k == "" || strings.HasPrefix(c, k+".") {
					in = append(in, c)
				}
			}
			if len(in) == 1 {
				target = in[0]
			}
		}
		out[target] = append(out[target], msgs...)
	}
	return out
}

// lockout refuses a change that would leave no active administrator able
// to sign in, or that makes the session cookie unusable on this
// connection. It returns a message and the key it is about.
func (s *Server) lockout(ctx context.Context, r *http.Request, cur, next *config.Config) (string, string) {
	if next.Auth.CookieSecure && !cur.Auth.CookieSecure && r != nil && !secureRequest(r) && !strings.HasPrefix(next.Server.PublicURL, "https://") {
		return "secure cookies need HTTPS: you would be signed out and could not sign in again over this connection", "auth.cookie_secure"
	}
	authOf := func(c *config.Config) any {
		return []any{c.Auth.LocalEnabled, c.Auth.OIDC.Enabled, c.Auth.OIDC.Issuer, c.Auth.SAML.Enabled}
	}
	if fmt.Sprint(authOf(cur)) == fmt.Sprint(authOf(next)) {
		return "", ""
	}
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return "the administrators cannot be checked: " + err.Error(), "auth"
	}
	if adminCanSignIn(users, cur) && !adminCanSignIn(users, next) {
		key := "auth.local_enabled"
		if next.Auth.LocalEnabled {
			key = "auth.oidc.enabled"
			if cur.Auth.SAML.Enabled && !next.Auth.SAML.Enabled {
				key = "auth.saml.enabled"
			}
		}
		return "no active administrator could sign in afterwards: keep a sign-in method that an administrator account uses " +
			"(a password, or single sign-on an administrator has signed in with before)", key
	}
	return "", ""
}

func secureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// adminCanSignIn reports whether some active administrator has a sign-in
// method that c enables.
func adminCanSignIn(users []*store.User, c *config.Config) bool {
	for _, u := range users {
		if u.Role != auth.RoleAdmin || u.Disabled {
			continue
		}
		if c.Auth.LocalEnabled && u.PasswordHash != "" {
			return true
		}
		if sub := u.OIDCSubject; sub != "" {
			iss, _, _ := strings.Cut(sub, "|")
			if c.Auth.SAML.Enabled && iss == "saml" {
				return true
			}
			if c.Auth.OIDC.Enabled && strings.TrimRight(iss, "/") == strings.TrimRight(c.Auth.OIDC.Issuer, "/") {
				return true
			}
		}
	}
	return false
}

// handleExportSettings writes the admin settings as YAML for the
// configuration file. Secrets are left out (named in a comment).
func (s *Server) handleExportSettings(w http.ResponseWriter, r *http.Request) {
	sn, err := s.snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body, err := exportYAML(sn.ov, sn.layered, sn.stored.Version)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "settings.export", "settings", strconv.FormatInt(sn.stored.Version, 10), "success", nil)
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="plenum-admin-settings.yaml"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func exportYAML(ov config.Overlay, c *config.Config, version int64) ([]byte, error) {
	root := map[string]any{}
	var secrets []string
	for _, k := range config.SortedKeys(ov) {
		f := config.Lookup(k)
		if f == nil || f.ReadOnly != "" {
			continue
		}
		if f.Secret {
			secrets = append(secrets, k)
			continue
		}
		parts := strings.Split(k, ".")
		m := root
		for _, p := range parts[:len(parts)-1] {
			sub, ok := m[p].(map[string]any)
			if !ok {
				sub = map[string]any{}
				m[p] = sub
			}
			m = sub
		}
		m[parts[len(parts)-1]] = f.Value(c)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Plenum admin settings (version %d), set in Admin → Settings.\n", version)
	b.WriteString("# Merge into the configuration file, then reset them in the admin interface\n# (or with `plenum settings reset`) so the file is the only source.\n")
	if len(secrets) > 0 {
		b.WriteString("# Secrets are not exported; set them with *_file keys or ${ENV} references:\n")
		for _, k := range secrets {
			b.WriteString("#   " + k + "\n")
		}
	}
	if len(root) == 0 {
		b.WriteString("{}\n")
		return []byte(b.String()), nil
	}
	out, err := yaml.Marshal(root)
	if err != nil {
		return nil, err
	}
	b.Write(out)
	return []byte(b.String()), nil
}

// putSetting changes one setting for the older single-purpose endpoints
// (catalogue and rehearsal toggles): the latest write wins, but locks and
// validation apply as in Admin → Settings. It reports whether it worked.
func (s *Server) putSetting(w http.ResponseWriter, r *http.Request, key string, v any) bool {
	b, _ := json.Marshal(v)
	_, err := s.updateSettings(r.Context(), r, store.AnyVersion, map[string]json.RawMessage{key: b}, nil)
	var se *settingsError
	switch {
	case errors.As(err, &se):
		s.writeSettingsErr(w, se)
		return false
	case err != nil:
		s.fail(w, r, err)
		return false
	}
	return true
}

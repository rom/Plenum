package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Source is the operator's configuration before admin settings: the
// built-in defaults and the (environment-expanded) configuration file. The
// effective configuration is
//
//	defaults ← configuration file ← admin settings (Overlay)
//
// validated as a whole by the same rules as the file alone. Command-line
// listen overrides apply last. A Source is safe for concurrent use.
type Source struct {
	yaml   []byte // nil: defaults only
	listen ListenOverride

	mu sync.Mutex
	// secrets caches "*_file" reads: the first Build reads the files at
	// startup, later builds (admin changes, after the sandbox is applied)
	// reuse what was read.
	secrets map[string]secretResult
}

type secretResult struct {
	v   string
	err error
}

// LoadSource reads a configuration file ("" gives the defaults only).
func LoadSource(path string) (*Source, error) {
	if path == "" {
		return &Source{}, nil
	}
	f, err := os.Open(path) // #nosec G304 -- operator supplied path
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	defer f.Close()
	return ParseSource(f)
}

// ParseSource reads configuration from r and expands ${ENV} references. It
// does not validate: Build does.
func ParseSource(r io.Reader) (*Source, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxConfigBytes+1))
	if err != nil {
		return nil, fmt.Errorf("config: read: %w", err)
	}
	if len(data) > MaxConfigBytes {
		return nil, errors.New("config: file too large")
	}
	expanded, err := expandEnv(string(data))
	if err != nil {
		return nil, err
	}
	return &Source{yaml: []byte(expanded)}, nil
}

// SourceOf returns a Source whose file holds c (used where a server is
// built from a configuration value, as in tests).
func SourceOf(c *Config) *Source {
	b, err := yaml.Marshal(c)
	if err != nil {
		return &Source{}
	}
	return &Source{yaml: b}
}

// SetListen records command-line listen overrides, applied by Build.
func (s *Source) SetListen(o ListenOverride) { s.listen = o }

// File returns defaults ← configuration file, not validated and with
// "*_file" secrets not read: the values as the operator wrote them.
func (s *Source) File() (*Config, error) {
	c := Default()
	if len(s.yaml) > 0 {
		if err := decodeYAML(c, s.yaml); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Layered returns defaults ← file ← overlay without validating the
// result. Overlay values of locked keys, and all of them while
// admin_settings.enabled is false, are ignored. Values that do not decode
// are reported per key.
func (s *Source) Layered(ov Overlay) (*Config, error) {
	file, err := s.File()
	if err != nil {
		return nil, err
	}
	c, err := s.File()
	if err != nil {
		return nil, err
	}
	if !file.AdminSettings.Enabled {
		return c, nil
	}
	fe := &FieldErrors{}
	keys := make([]string, 0, len(ov))
	for k := range ov {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		f := Lookup(k)
		if f == nil || f.ReadOnly != "" || file.AdminSettings.IsLocked(k) {
			continue // a key that was dropped, locked or made read-only later
		}
		if err := f.set(c, ov[k], true); err != nil {
			fe.Add(k, err.Error())
			continue
		}
		if err := fileRefsAllowed(f, c, file); err != nil {
			fe.Add(k, err.Error())
		}
	}
	if fe.Len() > 0 {
		return nil, fe
	}
	return c, nil
}

// Build returns the validated effective configuration for an overlay
// (nil: the file alone). Validation errors are a *FieldErrors.
func (s *Source) Build(ov Overlay) (*Config, error) {
	c, err := s.Layered(ov)
	if err != nil {
		return nil, err
	}
	if err := c.finalizeWith(s.readSecret); err != nil {
		return nil, fieldErrorsOf(err)
	}
	if err := c.ApplyListen(s.listen); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Source) readSecret(path string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.secrets[path]; ok {
		return r.v, r.err
	}
	v, err := readSecretFile(path)
	if s.secrets == nil {
		s.secrets = map[string]secretResult{}
	}
	s.secrets[path] = secretResult{v, err}
	return v, err
}

// fileRefsAllowed checks the "*_file" references inside admin-set object
// lists (AI providers, SCIM tokens): an admin may keep a key read from a
// file the operator configured, but never point the server at another
// file.
func fileRefsAllowed(f *Field, c, file *Config) error {
	allowed := map[string]bool{}
	switch f.Key {
	case "ai.providers":
		for _, p := range file.AI.Providers {
			allowed[p.APIKeyFile] = true
		}
		for _, p := range c.AI.Providers {
			if p.APIKeyFile != "" && !allowed[p.APIKeyFile] {
				return errors.New("api_key_file can only be set in the configuration file")
			}
		}
	case "scim.tokens":
		for _, t := range file.SCIM.Tokens {
			allowed[t.TokenFile] = true
		}
		for _, t := range c.SCIM.Tokens {
			if t.TokenFile != "" && !allowed[t.TokenFile] {
				return errors.New("token_file can only be set in the configuration file")
			}
		}
	}
	return nil
}

// FieldErrors are validation errors by configuration key. Keys are the
// most specific key path the message names: a field ("auth.oidc.issuer"),
// a section ("branding") or "" for messages without one.
type FieldErrors struct {
	Fields map[string][]string
}

// Add records msg for key.
func (e *FieldErrors) Add(key, msg string) {
	if e.Fields == nil {
		e.Fields = map[string][]string{}
	}
	e.Fields[key] = append(e.Fields[key], msg)
}

// Len is the number of messages.
func (e *FieldErrors) Len() int {
	n := 0
	for _, m := range e.Fields {
		n += len(m)
	}
	return n
}

func (e *FieldErrors) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b []string
	for _, k := range keys {
		for _, m := range e.Fields[k] {
			if k == "" {
				b = append(b, m)
			} else {
				b = append(b, k+": "+m)
			}
		}
	}
	return "config: " + strings.Join(b, "; ")
}

// fieldErrorsOf splits finalize's joined errors ("key: message") by key.
func fieldErrorsOf(err error) *FieldErrors {
	fe := &FieldErrors{}
	var msgs []string
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range j.Unwrap() {
			msgs = append(msgs, e.Error())
		}
	} else {
		msgs = []string{err.Error()}
	}
	for _, m := range msgs {
		key, msg := splitKey(m)
		fe.Add(key, msg)
	}
	return fe
}

// splitKey takes the key path off a validation message: "a.b[x].c: msg"
// gives "a.b" (the list key) and "a.b[x].c: msg" is kept as the message.
func splitKey(m string) (string, string) {
	i := strings.Index(m, ": ")
	if i < 0 {
		return "", m
	}
	path := m[:i]
	if strings.ContainsAny(path, " \t") {
		return "", m
	}
	msg := m[i+2:]
	if j := strings.IndexByte(path, '['); j >= 0 {
		return path[:j], m
	}
	return path, msg
}

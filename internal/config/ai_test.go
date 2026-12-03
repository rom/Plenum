package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAI_LogicOffByDefault(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if c.AI.Enabled || len(c.AI.Providers) != 0 || c.AI.Timeout != 60*time.Second || c.AI.RateLimitPerHour != 30 || c.AI.MaxConcurrent != 4 {
		t.Fatalf("defaults: %+v", c.AI)
	}
}

func TestAI_LogicValidProviders(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	if err := os.WriteFile(key, []byte("sk-from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLENUM_TEST_MISTRAL_KEY", "sk-env")
	c, err := parse(t, `
ai:
  enabled: true
  timeout: 20s
  max_input_chars: 8000
  rate_limit_per_hour: 5
  providers:
    - {name: local, kind: ollama, base_url: "http://localhost:11434/", model: "llama3.1:8b", residency: local}
    - {name: lan, kind: openai, base_url: "http://ollama:8080/v1", model: m, residency: local}
    - {name: priv, kind: openai, base_url: "http://10.1.2.3:8000/v1", model: m, residency: local}
    - {name: mistral, kind: openai, base_url: "https://api.mistral.ai/v1", model: mistral-small-latest, api_key: "${PLENUM_TEST_MISTRAL_KEY}", residency: EU, timeout: 30s}
    - {name: claude, kind: anthropic, model: claude-sonnet-5-5, api_key_file: `+key+`, residency: US}
`)
	if err != nil {
		t.Fatal(err)
	}
	ps := c.AI.Providers
	if ps[0].BaseURL != "http://localhost:11434" || ps[3].APIKey != "sk-env" || ps[4].APIKey != "sk-from-file" || ps[4].BaseURL != DefaultAnthropicURL {
		t.Fatalf("providers: %+v", ps)
	}
	r := c.Redacted()
	if r.AI.Providers[4].APIKey != "REDACTED" || r.AI.Providers[0].APIKey != "" || c.AI.Providers[4].APIKey != "sk-from-file" {
		t.Fatal("redaction must copy the provider list")
	}
}

func TestAI_NegativeInvalid(t *testing.T) {
	p := func(s string) string { return "ai:\n  providers:\n    - " + s + "\n" }
	cases := map[string]string{
		"ai: {enabled: true}":          "at least one provider",
		"ai: {timeout: 0s}":            "ai.timeout",
		"ai: {max_input_chars: 10}":    "ai.max_input_chars",
		"ai: {max_output_chars: 10}":   "ai.max_output_chars",
		"ai: {max_output_tokens: 1}":   "ai.max_output_tokens",
		"ai: {rate_limit_per_hour: 0}": "ai.rate_limit_per_hour",
		"ai: {max_concurrent: 0}":      "ai.max_concurrent",
		p("{name: 'Bad Name', kind: ollama, base_url: 'http://localhost', model: m, residency: local}"):                                                                                                 "name",
		p("{name: a, kind: gpt, base_url: 'https://x.example', model: m, residency: EU}"):                                                                                                               "kind",
		p("{name: a, kind: ollama, base_url: 'http://api.example.com', model: m, residency: EU}"):                                                                                                       "must use https",
		p("{name: a, kind: ollama, base_url: 'ftp://localhost', model: m, residency: EU}"):                                                                                                              "absolute http(s)",
		p("{name: a, kind: ollama, base_url: 'https://u:p@x.example', model: m, residency: EU}"):                                                                                                        "credentials",
		p("{name: a, kind: ollama, base_url: 'https://x.example/?k=1', model: m, residency: EU}"):                                                                                                       "query",
		p("{name: a, kind: ollama, base_url: '', model: m, residency: EU}"):                                                                                                                             "base_url: required",
		p("{name: a, kind: ollama, base_url: 'https://x.example', residency: EU}"):                                                                                                                      "model",
		p("{name: a, kind: ollama, base_url: 'https://x.example', model: m}"):                                                                                                                           "residency",
		p("{name: a, kind: ollama, base_url: 'https://x.example', model: m, residency: '<b>'}"):                                                                                                         "residency",
		p("{name: a, kind: anthropic, model: m, residency: US}"):                                                                                                                                        "api_key: required",
		p("{name: a, kind: openai, base_url: 'https://x.example', model: m, residency: EU, api_key: \"a\\nb\"}"):                                                                                        "line breaks",
		p("{name: a, kind: openai, base_url: 'https://x.example', model: m, residency: EU, timeout: 10m}"):                                                                                              "timeout",
		p("{name: a, kind: openai, base_url: 'https://x.example', model: m, residency: EU, api_key_file: /nonexistent/key}"):                                                                            "api_key_file",
		"ai:\n  providers:\n    - {name: a, kind: ollama, base_url: 'http://localhost', model: m, residency: l}\n    - {name: a, kind: ollama, base_url: 'http://localhost', model: m, residency: l}\n": "duplicate",
	}
	for y, want := range cases {
		_, err := parse(t, y)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", y, err, want)
		}
	}
	var many strings.Builder
	many.WriteString("ai:\n  providers:\n")
	for i := 0; i < 9; i++ {
		many.WriteString("    - {name: p" + string(rune('a'+i)) + ", kind: ollama, base_url: 'http://localhost', model: m, residency: l}\n")
	}
	if _, err := parse(t, many.String()); err == nil || !strings.Contains(err.Error(), "at most 8") {
		t.Fatalf("9 providers: %v", err)
	}
}

func TestAI_SecurityLocalHostRules(t *testing.T) {
	local := []string{"localhost", "LOCALHOST.", "ollama", "gpu.localhost", "box.local", "llm.internal", "pc.lan", "nas.home.arpa", "127.0.0.1", "::1", "10.0.0.5", "192.168.1.2", "172.16.0.1", "fd00::1", "169.254.1.1"}
	for _, h := range local {
		if !LocalHost(h) {
			t.Errorf("%s should be local", h)
		}
	}
	public := []string{"", "api.example.com", "8.8.8.8", "localhost.example.com", "2001:4860::1", "internal.example.org"}
	for _, h := range public {
		if LocalHost(h) {
			t.Errorf("%s should not be local", h)
		}
	}
	if ValidAIURL("http://[::1]:11434") != "" || ValidAIURL("https://api.example.com/v1") != "" || ValidAIURL("http://x.example#f") == "" || ValidAIURL("http:///x") == "" || ValidAIURL("http://a b") == "" {
		t.Fatal("ValidAIURL")
	}
}

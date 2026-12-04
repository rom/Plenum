package config

import (
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// AI configures the optional AI assistant (question generation, summaries
// of open answers and follow-up suggestions). It is off by default; when it
// is off or a call fails, Plenum uses its deterministic built-in features.
type AI struct {
	Enabled bool `yaml:"enabled"`
	// Providers are tried in order; the next one is used when one fails.
	Providers []AIProvider `yaml:"providers"`
	// Timeout bounds one call to one provider (default 60s).
	Timeout time.Duration `yaml:"timeout"`
	// MaxInputChars bounds the prompt sent to a provider (characters).
	MaxInputChars int `yaml:"max_input_chars"`
	// MaxOutputChars bounds the text a provider may return.
	MaxOutputChars int `yaml:"max_output_chars"`
	// MaxOutputTokens is passed to the provider as its generation limit.
	MaxOutputTokens int `yaml:"max_output_tokens"`
	// RateLimitPerHour bounds AI calls per operator account.
	RateLimitPerHour int `yaml:"rate_limit_per_hour"`
	// MaxConcurrent bounds simultaneous AI calls on this server.
	MaxConcurrent int `yaml:"max_concurrent"`
}

// AIProvider is one configured AI backend.
type AIProvider struct {
	// Name identifies the provider in the admin overview and audit log.
	Name string `yaml:"name"`
	// Kind is "ollama", "openai" (any OpenAI-compatible chat-completions
	// endpoint: llama.cpp server, vLLM, Mistral, many EU-hosted APIs) or
	// "anthropic" (the Anthropic Messages API).
	Kind string `yaml:"kind"`
	// BaseURL is the API root, e.g. http://localhost:11434 (Ollama),
	// https://api.mistral.ai/v1 (OpenAI-compatible) or
	// https://api.anthropic.com (Anthropic, the default for that kind).
	BaseURL string `yaml:"base_url"`
	// Model is the provider's model name. There is no built-in default.
	Model      string `yaml:"model"`
	APIKey     string `yaml:"api_key"`
	APIKeyFile string `yaml:"api_key_file"`
	// Residency is shown to users next to AI features, e.g. "local",
	// "EU" or "US".
	Residency string `yaml:"residency"`
	// Timeout overrides ai.timeout for this provider.
	Timeout time.Duration `yaml:"timeout"`
}

// AI provider kinds.
const (
	AIOllama    = "ollama"
	AIOpenAI    = "openai"
	AIAnthropic = "anthropic"
)

// DefaultAnthropicURL is the base URL used for kind "anthropic" when none
// is configured.
const DefaultAnthropicURL = "https://api.anthropic.com"

func defaultAI() AI {
	return AI{
		Timeout:          60 * time.Second,
		MaxInputChars:    24000,
		MaxOutputChars:   16000,
		MaxOutputTokens:  2048,
		RateLimitPerHour: 30,
		MaxConcurrent:    4,
	}
}

var aiName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// finalizeAI reads key files and validates the ai section. Providers are
// validated even while AI is disabled, so mistakes surface early.
func (c *Config) finalizeAI(add func(string, ...any), rd secretReader) {
	a := &c.AI
	if a.Timeout < time.Second || a.Timeout > 5*time.Minute {
		add("ai.timeout: must be between 1s and 5m")
	}
	if a.MaxInputChars < 8000 || a.MaxInputChars > 400000 {
		add("ai.max_input_chars: must be between 8000 and 400000")
	}
	if a.MaxOutputChars < 1000 || a.MaxOutputChars > 200000 {
		add("ai.max_output_chars: must be between 1000 and 200000")
	}
	if a.MaxOutputTokens < 64 || a.MaxOutputTokens > 32768 {
		add("ai.max_output_tokens: must be between 64 and 32768")
	}
	if a.RateLimitPerHour < 1 || a.RateLimitPerHour > 100000 {
		add("ai.rate_limit_per_hour: must be between 1 and 100000")
	}
	if a.MaxConcurrent < 1 || a.MaxConcurrent > 256 {
		add("ai.max_concurrent: must be between 1 and 256")
	}
	if a.Enabled && len(a.Providers) == 0 {
		add("ai.providers: at least one provider is required when ai.enabled is true")
	}
	if len(a.Providers) > 8 {
		add("ai.providers: at most 8 providers")
	}
	names := map[string]bool{}
	for i := range a.Providers {
		p := &a.Providers[i]
		pre := "ai.providers[" + p.Name + "]"
		if !aiName.MatchString(p.Name) {
			add("ai.providers: name %q must be 1-32 lower-case letters, digits, '-' or '_'", p.Name)
		}
		if names[p.Name] {
			add("%s: duplicate name", pre)
		}
		names[p.Name] = true
		if p.APIKeyFile != "" {
			v, err := rd(p.APIKeyFile)
			if err != nil {
				add("%s.api_key_file: %v", pre, err)
			} else {
				p.APIKey = v
			}
		}
		switch p.Kind {
		case AIOllama, AIOpenAI:
		case AIAnthropic:
			if p.BaseURL == "" {
				p.BaseURL = DefaultAnthropicURL
			}
			if p.APIKey == "" {
				add("%s.api_key: required for kind anthropic", pre)
			}
		default:
			add("%s.kind: must be ollama, openai or anthropic", pre)
		}
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		if err := ValidAIURL(p.BaseURL); err != "" {
			add("%s.base_url: %s", pre, err)
		}
		if p.Model = strings.TrimSpace(p.Model); p.Model == "" || len(p.Model) > 200 || strings.ContainsAny(p.Model, "\r\n\"") {
			add("%s.model: required (the provider's model name)", pre)
		}
		if strings.ContainsAny(p.APIKey, "\r\n") {
			add("%s.api_key: cannot contain line breaks", pre)
		}
		if p.Residency = strings.TrimSpace(p.Residency); p.Residency == "" || len([]rune(p.Residency)) > 32 || strings.ContainsAny(p.Residency, "\r\n<>") {
			add("%s.residency: required, at most 32 characters (e.g. local, EU, US)", pre)
		}
		if p.Timeout != 0 && (p.Timeout < time.Second || p.Timeout > 5*time.Minute) {
			add("%s.timeout: must be between 1s and 5m", pre)
		}
	}
}

// ValidAIURL checks an AI provider base URL and returns a reason when it
// is not acceptable. HTTPS is required, except for local model servers
// (localhost, loopback and private addresses, single-label host names and
// .local/.internal/.lan/.home.arpa names), where plain HTTP is allowed.
func ValidAIURL(raw string) string {
	if raw == "" {
		return "required"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "must be an absolute http(s) URL"
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(raw, " \r\n\t") {
		return "must not contain credentials, a query or a fragment"
	}
	switch u.Scheme {
	case "https":
		return ""
	case "http":
		if LocalHost(u.Hostname()) {
			return ""
		}
		return "must use https (plain http is only allowed for local or private addresses)"
	default:
		return "must be an absolute http(s) URL"
	}
}

// LocalHost reports whether host names a local or private-network machine.
func LocalHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	if h == "" {
		return false
	}
	if h == "localhost" || !strings.Contains(h, ".") {
		return true
	}
	for _, s := range []string{".localhost", ".local", ".internal", ".lan", ".home.arpa"} {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	return false
}

// redactAI returns a copy of the ai section with API keys removed. The
// provider slice is copied so the live configuration is never modified.
func redactAI(a AI) AI {
	ps := make([]AIProvider, len(a.Providers))
	copy(ps, a.Providers)
	for i := range ps {
		ps[i].APIKey = redact(ps[i].APIKey)
	}
	a.Providers = ps
	return a
}

// Package ai is Plenum's optional, privacy-preserving AI assistant.
//
// It defines a small Provider interface with three dependency-free HTTP
// backends (Ollama, any OpenAI-compatible chat-completions endpoint, and
// the Anthropic Messages API) and the features built on it: question
// drafts from slides or outlines, themes with representative quotes from
// open answers and Q&A, and follow-up question suggestions.
//
// The package never logs prompts, outputs or keys. Participant text is
// redacted (e-mail addresses, phone and identity numbers), wrapped and
// marked as untrusted data, and every model output is parsed strictly as
// JSON against a fixed shape, validated and sanitised before it is
// returned. Callers fall back to the deterministic features in
// internal/convert whenever a call fails.
package ai

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/rom/plenum/internal/config"
)

// Errors returned by providers and the client. They are safe to show to
// operators: none of them carries prompt or output content.
var (
	ErrDisabled      = errors.New("ai: disabled")
	ErrInputTooLarge = errors.New("ai: input too large")
	ErrTimeout       = errors.New("ai: provider timed out")
	ErrRateLimited   = errors.New("ai: provider rate limit")
	ErrUnavailable   = errors.New("ai: provider unavailable")
	ErrAuth          = errors.New("ai: provider rejected the credentials")
	ErrMalformed     = errors.New("ai: malformed provider response")
	ErrOutputTooBig  = errors.New("ai: provider output too large")
	ErrInvalidOutput = errors.New("ai: output did not match the expected shape")
	ErrBusy          = errors.New("ai: too many concurrent requests")
	ErrEmpty         = errors.New("ai: nothing to send")
)

// Reason maps an error to a short, stable code for clients and audit
// entries.
func Reason(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrDisabled):
		return "disabled"
	case errors.Is(err, ErrInputTooLarge):
		return "input_too_large"
	case errors.Is(err, ErrTimeout):
		return "timeout"
	case errors.Is(err, ErrRateLimited):
		return "rate_limited"
	case errors.Is(err, ErrAuth):
		return "auth"
	case errors.Is(err, ErrOutputTooBig):
		return "output_too_large"
	case errors.Is(err, ErrInvalidOutput), errors.Is(err, ErrMalformed):
		return "invalid_output"
	case errors.Is(err, ErrBusy):
		return "busy"
	case errors.Is(err, ErrEmpty):
		return "empty"
	default:
		return "unavailable"
	}
}

// Message is one chat message. Role is "user" or "assistant"; the system
// prompt travels in Request.System.
type Message struct {
	Role    string
	Content string
}

// Request is a provider-neutral chat request that expects a JSON object.
type Request struct {
	System   string
	Messages []Message
	// Schema is an optional JSON Schema of the expected object. Backends
	// that support structured output (Ollama) enforce it.
	Schema    []byte
	MaxTokens int
}

// Chars is the size of the request in characters (runes are not needed:
// it is a budget, not a display length).
func (r Request) Chars() int {
	n := len(r.System)
	for _, m := range r.Messages {
		n += len(m.Content)
	}
	return n
}

// Response is the raw text a provider produced.
type Response struct {
	Text string
}

// Provider is one AI backend.
type Provider interface {
	// Complete sends req and returns the model's text. Implementations
	// must honour ctx, bound the response size to maxOutput bytes of text
	// and never log content.
	Complete(ctx context.Context, req Request, maxOutput int) (Response, error)
}

// Info describes a configured provider for status endpoints and the admin
// overview. It never contains keys.
type Info struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Model     string `json:"model"`
	Residency string `json:"residency"`
	Host      string `json:"host"`
}

type backend struct {
	info    Info
	p       Provider
	timeout time.Duration
}

// NewProvider builds the backend for one configured provider. client may
// be nil (a default client without redirects is used).
func NewProvider(pc config.AIProvider, client *http.Client) Provider {
	if client == nil {
		client = DefaultHTTPClient()
	}
	switch pc.Kind {
	case config.AIOllama:
		return &Ollama{BaseURL: pc.BaseURL, Model: pc.Model, APIKey: pc.APIKey, Client: client}
	case config.AIAnthropic:
		return &Anthropic{BaseURL: pc.BaseURL, Model: pc.Model, APIKey: pc.APIKey, Client: client}
	default:
		return &OpenAI{BaseURL: pc.BaseURL, Model: pc.Model, APIKey: pc.APIKey, Client: client}
	}
}

// DefaultHTTPClient returns the HTTP client used for providers: it never
// follows redirects (a redirect could carry the API key or the prompt to
// another host) and has no overall timeout (contexts bound each call).
func DefaultHTTPClient() *http.Client {
	return &http.Client{
		Transport: http.DefaultTransport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

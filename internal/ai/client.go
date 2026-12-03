package ai

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/rom/plenum/internal/config"
)

// Client runs requests against the configured providers, in order, with
// input and output limits, a timeout per provider and a bound on
// concurrent calls. A nil *Client is a valid, disabled client.
type Client struct {
	cfg      config.AI
	backends []backend
	sem      chan struct{}
}

// New builds a client from the ai configuration. hc may be nil.
func New(cfg config.AI, hc *http.Client) *Client {
	c := &Client{cfg: cfg}
	for _, pc := range cfg.Providers {
		c.backends = append(c.backends, newBackend(pc, NewProvider(pc, hc), cfg.Timeout))
	}
	n := cfg.MaxConcurrent
	if n < 1 {
		n = 1
	}
	c.sem = make(chan struct{}, n)
	return c
}

// NewWith builds a client with explicit providers (tests and embedding).
// The providers are matched to cfg.Providers by position for their names
// and residency labels.
func NewWith(cfg config.AI, ps ...Provider) *Client {
	c := New(config.AI{MaxConcurrent: cfg.MaxConcurrent}, nil)
	c.cfg = cfg
	for i, p := range ps {
		var pc config.AIProvider
		if i < len(cfg.Providers) {
			pc = cfg.Providers[i]
		}
		c.backends = append(c.backends, newBackend(pc, p, cfg.Timeout))
	}
	return c
}

func newBackend(pc config.AIProvider, p Provider, def time.Duration) backend {
	host := ""
	if u, err := url.Parse(pc.BaseURL); err == nil {
		host = u.Host
	}
	t := pc.Timeout
	if t <= 0 {
		t = def
	}
	if t <= 0 {
		t = time.Minute
	}
	return backend{info: Info{Name: pc.Name, Kind: pc.Kind, Model: pc.Model, Residency: pc.Residency, Host: host}, p: p, timeout: t}
}

// Enabled reports whether AI features may be offered.
func (c *Client) Enabled() bool { return c != nil && c.cfg.Enabled && len(c.backends) > 0 }

// Providers lists the configured providers (also when disabled, for the
// admin overview).
func (c *Client) Providers() []Info {
	if c == nil {
		return []Info{}
	}
	out := make([]Info, 0, len(c.backends))
	for _, b := range c.backends {
		out = append(out, b.info)
	}
	return out
}

// Residency returns the residency labels of the configured providers in
// order, without duplicates.
func (c *Client) Residency() []string {
	out := []string{}
	seen := map[string]bool{}
	for _, p := range c.Providers() {
		if !seen[p.Residency] {
			seen[p.Residency] = true
			out = append(out, p.Residency)
		}
	}
	return out
}

// MaxInputChars is the prompt budget.
func (c *Client) MaxInputChars() int {
	if c == nil || c.cfg.MaxInputChars <= 0 {
		return 24000
	}
	return c.cfg.MaxInputChars
}

// promptOverhead is reserved in the input budget for the fixed system
// prompt, schema and framing.
const promptOverhead = 3500

// budget is the number of characters left for data in a prompt.
func (c *Client) budget() int {
	return max(c.MaxInputChars()-promptOverhead, 0)
}

// Meta describes a finished call for audit entries. It never contains
// content.
type Meta struct {
	Provider    string
	Kind        string
	Residency   string
	Model       string
	InputChars  int
	OutputChars int
	Attempts    int
	Duration    time.Duration
}

// Run sends req to the providers in order until one returns text that
// accept takes. accept parses and validates the output; an error from it
// counts as a failed attempt and the next provider is tried.
func (c *Client) Run(ctx context.Context, req Request, accept func(text string) error) (Meta, error) {
	var m Meta
	if !c.Enabled() {
		return m, ErrDisabled
	}
	m.InputChars = req.Chars()
	if m.InputChars > c.MaxInputChars() {
		return m, ErrInputTooLarge
	}
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	default:
		return m, ErrBusy
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = c.cfg.MaxOutputTokens
	}
	maxOut := c.cfg.MaxOutputChars
	if maxOut <= 0 {
		maxOut = 16000
	}
	start := time.Now()
	defer func() { m.Duration = time.Since(start) }()
	var last error
	for _, b := range c.backends {
		if ctx.Err() != nil {
			break
		}
		m.Attempts++
		m.Provider, m.Kind, m.Residency, m.Model = b.info.Name, b.info.Kind, b.info.Residency, b.info.Model
		text, err := c.call(ctx, b, req, maxOut)
		m.OutputChars = len(text)
		if err == nil {
			err = accept(text)
		}
		if err == nil {
			return m, nil
		}
		last = err
	}
	if last == nil {
		last = ErrTimeout
	}
	return m, last
}

func (c *Client) call(ctx context.Context, b backend, req Request, maxOut int) (string, error) {
	tctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	resp, err := b.p.Complete(tctx, req, maxOut)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(tctx.Err(), context.DeadlineExceeded) {
			return "", ErrTimeout
		}
		return "", err
	}
	if len(resp.Text) > maxOut {
		return "", ErrOutputTooBig
	}
	return resp.Text, nil
}

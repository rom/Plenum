package ai

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
)

type fakeProvider func(ctx context.Context, req Request, maxOut int) (Response, error)

func (f fakeProvider) Complete(ctx context.Context, req Request, maxOut int) (Response, error) {
	return f(ctx, req, maxOut)
}

func reply(text string) fakeProvider {
	return func(context.Context, Request, int) (Response, error) { return Response{Text: text}, nil }
}

func failing(err error) fakeProvider {
	return func(context.Context, Request, int) (Response, error) { return Response{}, err }
}

func testConfig(names ...string) config.AI {
	c := config.AI{Enabled: true, Timeout: time.Second, MaxInputChars: 24000, MaxOutputChars: 16000, MaxOutputTokens: 512, RateLimitPerHour: 10, MaxConcurrent: 2}
	for _, n := range names {
		c.Providers = append(c.Providers, config.AIProvider{Name: n, Kind: config.AIOllama, BaseURL: "http://localhost:11434", Model: "m-" + n, Residency: "local-" + n})
	}
	return c
}

func accept(string) error { return nil }

func TestClient_NegativeDisabled(t *testing.T) {
	var nilClient *Client
	if nilClient.Enabled() || len(nilClient.Providers()) != 0 || nilClient.MaxInputChars() != 24000 {
		t.Fatal("nil client must be disabled")
	}
	if _, err := nilClient.Run(context.Background(), Request{}, accept); !errors.Is(err, ErrDisabled) {
		t.Fatalf("nil: %v", err)
	}
	cfg := testConfig("a")
	cfg.Enabled = false
	c := NewWith(cfg, reply(`{}`))
	if c.Enabled() {
		t.Fatal("enabled")
	}
	if _, err := c.Run(context.Background(), Request{}, accept); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled: %v", err)
	}
	if len(c.Providers()) != 1 {
		t.Fatal("providers must be listed while disabled")
	}
	if c := NewWith(testConfig()); c.Enabled() {
		t.Fatal("no providers must be disabled")
	}
}

func TestClient_LogicNewFromConfig(t *testing.T) {
	cfg := testConfig("local", "eu")
	cfg.Providers[1] = config.AIProvider{Name: "eu", Kind: config.AIOpenAI, BaseURL: "https://api.example.eu/v1", Model: "x", Residency: "EU", Timeout: 3 * time.Second}
	cfg.Providers = append(cfg.Providers, config.AIProvider{Name: "us", Kind: config.AIAnthropic, BaseURL: config.DefaultAnthropicURL, Model: "claude-sonnet-5-5", Residency: "EU", APIKey: "k"})
	c := New(cfg, &http.Client{})
	ps := c.Providers()
	if len(ps) != 3 || ps[1].Host != "api.example.eu" || ps[2].Kind != "anthropic" || ps[0].Model != "m-local" {
		t.Fatalf("providers: %+v", ps)
	}
	if got := c.Residency(); strings.Join(got, ",") != "local-local,EU" {
		t.Fatalf("residency: %v", got)
	}
	if c.backends[1].timeout != 3*time.Second || c.backends[0].timeout != time.Second {
		t.Fatal("timeouts")
	}
	if _, ok := c.backends[0].p.(*Ollama); !ok {
		t.Fatal("kind ollama")
	}
	if _, ok := c.backends[1].p.(*OpenAI); !ok {
		t.Fatal("kind openai")
	}
	if _, ok := c.backends[2].p.(*Anthropic); !ok {
		t.Fatal("kind anthropic")
	}
	// Defaults when nothing is configured.
	z := New(config.AI{Providers: []config.AIProvider{{Name: "z", BaseURL: "::bad"}}}, nil)
	if z.backends[0].timeout != time.Minute || cap(z.sem) != 1 || z.Providers()[0].Host != "" {
		t.Fatal("zero defaults")
	}
}

func TestClient_ResilienceFailover(t *testing.T) {
	c := NewWith(testConfig("first", "second"), failing(ErrUnavailable), reply(`{"ok":1}`))
	m, err := c.Run(context.Background(), Request{System: "abc"}, accept)
	if err != nil || m.Provider != "second" || m.Attempts != 2 || m.Residency != "local-second" || m.InputChars != 3 || m.OutputChars != 8 {
		t.Fatalf("meta %+v err %v", m, err)
	}
}

func TestClient_ResilienceInvalidOutputTriesNext(t *testing.T) {
	c := NewWith(testConfig("a", "b"), reply(`bad`), reply(`good`))
	m, err := c.Run(context.Background(), Request{}, func(s string) error {
		if s != "good" {
			return ErrInvalidOutput
		}
		return nil
	})
	if err != nil || m.Provider != "b" {
		t.Fatalf("%+v %v", m, err)
	}
}

func TestClient_ResilienceAllFail(t *testing.T) {
	c := NewWith(testConfig("a", "b"), failing(ErrAuth), failing(ErrRateLimited))
	if _, err := c.Run(context.Background(), Request{}, accept); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
}

func TestClient_ResilienceTimeoutPerProvider(t *testing.T) {
	cfg := testConfig("slow", "fast")
	cfg.Timeout = 30 * time.Millisecond
	slow := fakeProvider(func(ctx context.Context, _ Request, _ int) (Response, error) {
		<-ctx.Done()
		return Response{}, ctx.Err()
	})
	c := NewWith(cfg, slow, reply("{}"))
	m, err := c.Run(context.Background(), Request{}, accept)
	if err != nil || m.Provider != "fast" {
		t.Fatalf("%+v %v", m, err)
	}
	c = NewWith(cfg, slow)
	if _, err := c.Run(context.Background(), Request{}, accept); !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v", err)
	}
	// A provider that hides the deadline in another error is still a timeout.
	hidden := fakeProvider(func(ctx context.Context, _ Request, _ int) (Response, error) {
		<-ctx.Done()
		return Response{}, ErrUnavailable
	})
	if _, err := NewWith(cfg, hidden).Run(context.Background(), Request{}, accept); !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v", err)
	}
}

func TestClient_EdgeCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := NewWith(testConfig("a"), reply("{}"))
	if _, err := c.Run(ctx, Request{}, accept); !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v", err)
	}
}

func TestClient_BoundaryInputSize(t *testing.T) {
	cfg := testConfig("a")
	cfg.MaxInputChars = 10
	c := NewWith(cfg, reply("{}"))
	if _, err := c.Run(context.Background(), Request{System: strings.Repeat("x", 10)}, accept); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	if _, err := c.Run(context.Background(), Request{System: strings.Repeat("x", 11)}, accept); !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("over the limit: %v", err)
	}
	if c.budget() != 0 {
		t.Fatal("budget must not be negative")
	}
}

func TestClient_SizeOutputLimit(t *testing.T) {
	cfg := testConfig("a")
	cfg.MaxOutputChars = 5
	c := NewWith(cfg, reply("123456"))
	if _, err := c.Run(context.Background(), Request{}, accept); !errors.Is(err, ErrOutputTooBig) {
		t.Fatalf("got %v", err)
	}
	cfg.MaxOutputChars = 0
	var got int
	c = NewWith(cfg, fakeProvider(func(_ context.Context, r Request, max int) (Response, error) {
		got = max
		if r.MaxTokens != 512 {
			t.Errorf("max tokens default: %d", r.MaxTokens)
		}
		return Response{Text: "{}"}, nil
	}))
	if _, err := c.Run(context.Background(), Request{}, accept); err != nil || got != 16000 {
		t.Fatalf("default output limit %d %v", got, err)
	}
}

func TestClient_ConcurrencyBusy(t *testing.T) {
	cfg := testConfig("a")
	cfg.MaxConcurrent = 1
	started := make(chan struct{})
	release := make(chan struct{})
	c := NewWith(cfg, fakeProvider(func(context.Context, Request, int) (Response, error) {
		close(started)
		<-release
		return Response{Text: "{}"}, nil
	}))
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := c.Run(context.Background(), Request{}, accept); err != nil {
			t.Errorf("first: %v", err)
		}
	}()
	<-started
	if _, err := c.Run(context.Background(), Request{}, accept); !errors.Is(err, ErrBusy) {
		t.Fatalf("second: %v", err)
	}
	close(release)
	wg.Wait()
}

func TestReason_LogicCodes(t *testing.T) {
	cases := map[error]string{
		nil: "", ErrDisabled: "disabled", ErrInputTooLarge: "input_too_large", ErrTimeout: "timeout",
		ErrRateLimited: "rate_limited", ErrAuth: "auth", ErrOutputTooBig: "output_too_large",
		ErrInvalidOutput: "invalid_output", ErrMalformed: "invalid_output", ErrBusy: "busy", ErrEmpty: "empty",
		ErrUnavailable: "unavailable", errors.New("other"): "unavailable",
	}
	for err, want := range cases {
		if got := Reason(err); got != want {
			t.Errorf("%v: %q want %q", err, got, want)
		}
	}
}

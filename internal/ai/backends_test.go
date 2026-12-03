package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
)

const secretKey = "sk-test-SECRET-0123456789"

// capture records the last request a fake provider received.
type capture struct {
	path    string
	headers http.Header
	body    map[string]any
	raw     string
}

func fakeServer(t *testing.T, status int, reply string, c *capture) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if c != nil {
			c.path, c.headers, c.raw = r.URL.Path, r.Header.Clone(), string(b)
			_ = json.Unmarshal(b, &c.body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func provider(kind, url string) Provider {
	return NewProvider(config.AIProvider{Kind: kind, BaseURL: url, Model: "test-model", APIKey: secretKey}, nil)
}

func ollamaReply(content string) string {
	b, _ := json.Marshal(map[string]any{"model": "m", "message": map[string]string{"role": "assistant", "content": content}, "done": true, "done_reason": "stop"})
	return string(b)
}

func openaiReply(content string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "finish_reason": "stop"}}})
	return string(b)
}

func anthropicReply(content string) string {
	b, _ := json.Marshal(map[string]any{"type": "message", "content": []any{map[string]string{"type": "text", "text": content}}, "stop_reason": "end_turn"})
	return string(b)
}

var testReq = Request{System: "sys", Messages: []Message{{Role: "user", Content: "hello"}, {Role: "weird", Content: "x"}}, Schema: []byte(`{"type":"object"}`), MaxTokens: 99}

func TestOllama_LogicSuccess(t *testing.T) {
	var c capture
	srv := fakeServer(t, 200, ollamaReply(`{"ok":true}`), &c)
	resp, err := provider(config.AIOllama, srv.URL).Complete(context.Background(), testReq, 1000)
	if err != nil || resp.Text != `{"ok":true}` {
		t.Fatalf("resp %+v err %v", resp, err)
	}
	if c.path != "/api/chat" || c.body["model"] != "test-model" || c.body["stream"] != false {
		t.Fatalf("request: %s %v", c.path, c.body)
	}
	if f, ok := c.body["format"].(map[string]any); !ok || f["type"] != "object" {
		t.Fatalf("schema not passed as format: %v", c.body["format"])
	}
	msgs := c.body["messages"].([]any)
	if len(msgs) != 3 || msgs[0].(map[string]any)["role"] != "system" || msgs[2].(map[string]any)["role"] != "user" {
		t.Fatalf("messages: %v", msgs)
	}
	if c.headers.Get("Authorization") != "Bearer "+secretKey {
		t.Fatalf("auth header: %q", c.headers.Get("Authorization"))
	}
}

func TestOllama_EdgeNoSchemaUsesJSONMode(t *testing.T) {
	var c capture
	srv := fakeServer(t, 200, ollamaReply(`{}`), &c)
	p := NewProvider(config.AIProvider{Kind: config.AIOllama, BaseURL: srv.URL, Model: "m"}, nil)
	if _, err := p.Complete(context.Background(), Request{Messages: []Message{{Role: "user", Content: "x"}}}, 100); err != nil {
		t.Fatal(err)
	}
	if c.body["format"] != "json" || c.headers.Get("Authorization") != "" {
		t.Fatalf("format %v auth %q", c.body["format"], c.headers.Get("Authorization"))
	}
}

func TestOpenAI_LogicSuccess(t *testing.T) {
	var c capture
	srv := fakeServer(t, 200, openaiReply(`{"a":1}`), &c)
	resp, err := provider(config.AIOpenAI, srv.URL+"/v1").Complete(context.Background(), testReq, 1000)
	if err != nil || resp.Text != `{"a":1}` {
		t.Fatalf("resp %+v err %v", resp, err)
	}
	if c.path != "/v1/chat/completions" || c.body["max_tokens"].(float64) != 99 {
		t.Fatalf("request: %s %v", c.path, c.body)
	}
	if rf, _ := c.body["response_format"].(map[string]any); rf["type"] != "json_object" {
		t.Fatalf("response_format: %v", c.body["response_format"])
	}
	if c.headers.Get("Authorization") != "Bearer "+secretKey {
		t.Fatal("missing bearer")
	}
}

func TestAnthropic_LogicSuccess(t *testing.T) {
	var c capture
	srv := fakeServer(t, 200, anthropicReply(`{"b":2}`), &c)
	resp, err := provider(config.AIAnthropic, srv.URL).Complete(context.Background(), testReq, 1000)
	if err != nil || resp.Text != `{"b":2}` {
		t.Fatalf("resp %+v err %v", resp, err)
	}
	if c.path != "/v1/messages" || c.headers.Get("x-api-key") != secretKey || c.headers.Get("anthropic-version") != AnthropicVersion {
		t.Fatalf("request: %s %v", c.path, c.headers)
	}
	if c.body["system"] != "sys" || c.body["model"] != "test-model" || c.headers.Get("Authorization") != "" {
		t.Fatalf("body: %v", c.body)
	}
	for _, m := range c.body["messages"].([]any) {
		if m.(map[string]any)["role"] == "system" {
			t.Fatal("system must not be a message for Anthropic")
		}
	}
}

func TestBackends_NegativeStatusCodes(t *testing.T) {
	cases := map[int]error{401: ErrAuth, 403: ErrAuth, 429: ErrRateLimited, 408: ErrTimeout, 504: ErrTimeout, 500: ErrUnavailable, 404: ErrUnavailable}
	for _, kind := range []string{config.AIOllama, config.AIOpenAI, config.AIAnthropic} {
		for code, want := range cases {
			srv := fakeServer(t, code, `{"error":{"message":"echo `+secretKey+`"}}`, nil)
			_, err := provider(kind, srv.URL).Complete(context.Background(), testReq, 1000)
			if !errors.Is(err, want) {
				t.Errorf("%s %d: got %v want %v", kind, code, err, want)
			}
			if err != nil && strings.Contains(err.Error(), secretKey) {
				t.Errorf("%s %d: error leaks the key", kind, code)
			}
		}
	}
}

func TestBackends_MalformedResponses(t *testing.T) {
	cases := []struct{ kind, reply string }{
		{config.AIOllama, `not json`},
		{config.AIOllama, `{"done":true}`},
		{config.AIOpenAI, `{"choices":[]}`},
		{config.AIOpenAI, `{"choices":[{"message":{}}]}`},
		{config.AIOpenAI, `[1,2`},
		{config.AIAnthropic, `{"content":[]}`},
		{config.AIAnthropic, `{"content":[{"type":"tool_use"}]}`},
		{config.AIAnthropic, `<html>`},
	}
	for _, c := range cases {
		srv := fakeServer(t, 200, c.reply, nil)
		if _, err := provider(c.kind, srv.URL).Complete(context.Background(), testReq, 1000); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s %q: %v", c.kind, c.reply, err)
		}
	}
}

func TestBackends_TruncationLengthStop(t *testing.T) {
	cases := map[string]string{
		config.AIOllama:    `{"message":{"content":"{"},"done_reason":"length"}`,
		config.AIOpenAI:    `{"choices":[{"message":{"content":"{"},"finish_reason":"length"}]}`,
		config.AIAnthropic: `{"content":[{"type":"text","text":"{"}],"stop_reason":"max_tokens"}`,
	}
	for kind, reply := range cases {
		srv := fakeServer(t, 200, reply, nil)
		if _, err := provider(kind, srv.URL).Complete(context.Background(), testReq, 1000); !errors.Is(err, ErrOutputTooBig) {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestBackends_SizeOversizedEnvelope(t *testing.T) {
	huge := ollamaReply(strings.Repeat("x", int(envelopeBytes(10))+10))
	srv := fakeServer(t, 200, huge, nil)
	if _, err := provider(config.AIOllama, srv.URL).Complete(context.Background(), testReq, 10); !errors.Is(err, ErrOutputTooBig) {
		t.Fatalf("got %v", err)
	}
}

func TestBackends_ResilienceTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := provider(config.AIOpenAI, srv.URL).Complete(ctx, testReq, 100)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v", err)
	}
}

func TestBackends_ResilienceConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err := provider(config.AIOllama, url).Complete(context.Background(), testReq, 100)
	if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), "hello") {
		t.Fatalf("got %v", err)
	}
}

func TestBackends_NegativeBadURL(t *testing.T) {
	_, err := provider(config.AIOllama, "http://bad host\x7f").Complete(context.Background(), testReq, 100)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("got %v", err)
	}
}

func TestBackends_SecurityRedirectNotFollowed(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, ollamaReply(`{}`))
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/api/chat", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	_, err := provider(config.AIOllama, srv.URL).Complete(context.Background(), testReq, 100)
	if err == nil || hits.Load() != 0 {
		t.Fatalf("redirect followed: err %v hits %d", err, hits.Load())
	}
}

func TestBackends_SecurityKeyOnlyInHeaders(t *testing.T) {
	for _, kind := range []string{config.AIOllama, config.AIOpenAI, config.AIAnthropic} {
		var c capture
		srv := fakeServer(t, 200, `{}`, &c)
		_, _ = provider(kind, srv.URL).Complete(context.Background(), testReq, 100)
		if strings.Contains(c.raw, secretKey) {
			t.Errorf("%s: key in request body", kind)
		}
	}
}

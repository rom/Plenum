package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// envelopeBytes bounds a provider's JSON envelope for maxOutput characters
// of text: escaping can grow text up to six bytes per character.
func envelopeBytes(maxOutput int) int64 { return int64(maxOutput)*6 + 64<<10 }

// postJSON sends body to url and decodes the JSON answer into out. Status
// codes map to the package errors; the response is read up to maxBytes.
// Errors never include the request (which holds the prompt) or headers
// (which hold the key).
func postJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, body, out any, maxBytes int64) error {
	b, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("%w: encode request", ErrUnavailable)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("%w: bad provider URL", ErrUnavailable)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Plenum")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%w: %w", ErrTimeout, ctx.Err())
		}
		return fmt.Errorf("%w: connection failed", ErrUnavailable)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%w: %w", ErrTimeout, ctx.Err())
		}
		return fmt.Errorf("%w: reading response failed", ErrUnavailable)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrAuth
	case resp.StatusCode == http.StatusTooManyRequests:
		return ErrRateLimited
	case resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusGatewayTimeout:
		return ErrTimeout
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if int64(len(data)) > maxBytes {
		return ErrOutputTooBig
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: not JSON", ErrMalformed)
	}
	return nil
}

func bearer(key string) string {
	if key == "" {
		return ""
	}
	return "Bearer " + key
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func chatMessages(req Request, withSystem bool) []chatMessage {
	var out []chatMessage
	if withSystem && req.System != "" {
		out = append(out, chatMessage{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		role := m.Role
		if role != "assistant" {
			role = "user"
		}
		out = append(out, chatMessage{Role: role, Content: m.Content})
	}
	return out
}

// Ollama talks to a local Ollama server (POST /api/chat).
type Ollama struct {
	BaseURL, Model, APIKey string
	Client                 *http.Client
}

// Complete implements Provider.
func (o *Ollama) Complete(ctx context.Context, req Request, maxOutput int) (Response, error) {
	var format any = "json"
	if len(req.Schema) > 0 && json.Valid(req.Schema) {
		format = json.RawMessage(req.Schema)
	}
	body := map[string]any{
		"model": o.Model, "messages": chatMessages(req, true), "stream": false, "format": format,
		"options": map[string]any{"num_predict": req.MaxTokens, "temperature": 0.2},
	}
	var out struct {
		Message *struct {
			Content string `json:"content"`
		} `json:"message"`
		DoneReason string `json:"done_reason"`
	}
	if err := postJSON(ctx, o.Client, o.BaseURL+"/api/chat", map[string]string{"Authorization": bearer(o.APIKey)}, body, &out, envelopeBytes(maxOutput)); err != nil {
		return Response{}, err
	}
	if out.Message == nil {
		return Response{}, fmt.Errorf("%w: no message", ErrMalformed)
	}
	if out.DoneReason == "length" {
		return Response{}, ErrOutputTooBig
	}
	return Response{Text: out.Message.Content}, nil
}

// OpenAI talks to an OpenAI-compatible chat-completions endpoint
// (POST {base}/chat/completions): llama.cpp server, vLLM, Mistral and many
// EU-hosted APIs. BaseURL includes the version path, e.g. .../v1.
type OpenAI struct {
	BaseURL, Model, APIKey string
	Client                 *http.Client
}

// Complete implements Provider.
func (o *OpenAI) Complete(ctx context.Context, req Request, maxOutput int) (Response, error) {
	body := map[string]any{
		"model": o.Model, "messages": chatMessages(req, true), "max_tokens": req.MaxTokens,
		"temperature": 0.2, "stream": false, "response_format": map[string]string{"type": "json_object"},
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content *string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := postJSON(ctx, o.Client, o.BaseURL+"/chat/completions", map[string]string{"Authorization": bearer(o.APIKey)}, body, &out, envelopeBytes(maxOutput)); err != nil {
		return Response{}, err
	}
	if len(out.Choices) == 0 || out.Choices[0].Message.Content == nil {
		return Response{}, fmt.Errorf("%w: no choices", ErrMalformed)
	}
	if out.Choices[0].FinishReason == "length" {
		return Response{}, ErrOutputTooBig
	}
	return Response{Text: *out.Choices[0].Message.Content}, nil
}

// AnthropicVersion is the Messages API version header value.
const AnthropicVersion = "2023-06-01"

// Anthropic talks to the Anthropic Messages API (POST {base}/v1/messages).
type Anthropic struct {
	BaseURL, Model, APIKey string
	Client                 *http.Client
}

// Complete implements Provider.
func (a *Anthropic) Complete(ctx context.Context, req Request, maxOutput int) (Response, error) {
	body := map[string]any{"model": a.Model, "max_tokens": req.MaxTokens, "messages": chatMessages(req, false)}
	if req.System != "" {
		body["system"] = req.System
	}
	var out struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
	}
	h := map[string]string{"x-api-key": a.APIKey, "anthropic-version": AnthropicVersion}
	if err := postJSON(ctx, a.Client, a.BaseURL+"/v1/messages", h, body, &out, envelopeBytes(maxOutput)); err != nil {
		return Response{}, err
	}
	if out.StopReason == "max_tokens" {
		return Response{}, ErrOutputTooBig
	}
	var b strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	if b.Len() == 0 {
		return Response{}, fmt.Errorf("%w: no text content", ErrMalformed)
	}
	return Response{Text: b.String()}, nil
}

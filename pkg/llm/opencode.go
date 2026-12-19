// Package llm contains the chat-completion client used by the portfolio
// assistant. It targets the OpenCode Go OpenAI-compatible endpoint.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the OpenAI-compatible chat completions endpoint for the
	// OpenCode Go subscription (see https://opencode.ai/docs/console/go).
	DefaultBaseURL = "https://opencode.ai/inference/go/openai/v1/chat/completions"
	// DefaultModel is the model requested by default on OpenCode Go.
	DefaultModel = "deepseek-v4.1-flash"
	// DefaultUsageURL exposes the Go subscription's rolling, weekly and monthly
	// usage meters (see https://opencode.ai/docs/go/#usage).
	DefaultUsageURL = "https://opencode.ai/inference/go/v1/usage"
	// DefaultUserAgent identifies this client, as OpenCode Go asks clients to
	// send their own user agent rather than a generic SDK name.
	DefaultUserAgent = "kelanach-portfolio-assistant/1.0"

	// DefaultMaxTokens bounds completion length (including reasoning tokens for
	// reasoning models) so one public chat request cannot consume a huge slice
	// of the OpenCode Go allowance; verified supported by the endpoint.
	DefaultMaxTokens = 1024

	defaultTimeout  = 45 * time.Second
	maxResponseSize = 1 << 20
)

// Message is one chat message in the OpenAI wire format.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// OpenCode calls the OpenCode Go chat completions API.
type OpenCode struct {
	apiKey     string
	baseURL    string
	usageURL   string
	model      string
	userAgent  string
	httpClient *http.Client
}

// NewOpenCode builds a client. Empty baseURL/model fall back to the package
// defaults.
func NewOpenCode(apiKey, baseURL, model string) *OpenCode {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if model == "" {
		model = DefaultModel
	}
	return &OpenCode{
		apiKey:     apiKey,
		baseURL:    baseURL,
		usageURL:   DefaultUsageURL,
		model:      model,
		userAgent:  DefaultUserAgent,
		httpClient: &http.Client{Timeout: defaultTimeout},
	}
}

type chatRequest struct {
	Model     string    `json:"model"`
	Messages  []Message `json:"messages"`
	MaxTokens int       `json:"max_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Chat sends messages and returns the first assistant content. ctx bounds the
// upstream call (e.g. the request context, so a disconnected client stops the
// request). sessionID is forwarded as x-opencode-session so OpenCode Go can
// route and cache the conversation consistently.
func (c *OpenCode) Chat(ctx context.Context, messages []Message, sessionID string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(c.apiKey) == "" {
		return "", fmt.Errorf("opencode: api key is empty")
	}

	body, err := json.Marshal(chatRequest{Model: c.model, Messages: messages, MaxTokens: DefaultMaxTokens})
	if err != nil {
		return "", fmt.Errorf("opencode: encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("opencode: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if sessionID = strings.TrimSpace(sessionID); sessionID != "" {
		req.Header.Set("x-opencode-session", sessionID)
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("opencode: request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return "", fmt.Errorf("opencode: status %d: %s", res.StatusCode, strings.TrimSpace(string(snippet)))
	}

	var parsed chatResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, maxResponseSize)).Decode(&parsed); err != nil {
		return "", fmt.Errorf("opencode: decode response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("opencode: response has no choices")
	}

	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", fmt.Errorf("opencode: empty response content")
	}
	return content, nil
}

// UsageMeter is one OpenCode Go allowance meter.
type UsageMeter struct {
	Status   string `json:"status"`
	Percent  int    `json:"percent"`
	ResetsAt string `json:"resetsAt"`
}

// Usage is the OpenCode Go subscription usage snapshot.
type Usage struct {
	Rolling UsageMeter `json:"rolling"`
	Weekly  UsageMeter `json:"weekly"`
	Monthly UsageMeter `json:"monthly"`
}

type usageResponse struct {
	Usage Usage `json:"usage"`
}

// Usage fetches the current OpenCode Go allowance meters. It never includes
// the API key in errors (the key is only sent in the Authorization header).
func (c *OpenCode) Usage(ctx context.Context) (Usage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(c.apiKey) == "" {
		return Usage{}, fmt.Errorf("opencode: api key is empty")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.usageURL, nil)
	if err != nil {
		return Usage{}, fmt.Errorf("opencode: build usage request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return Usage{}, fmt.Errorf("opencode: usage request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return Usage{}, fmt.Errorf("opencode: usage status %d: %s", res.StatusCode, strings.TrimSpace(string(snippet)))
	}
	var parsed usageResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&parsed); err != nil {
		return Usage{}, fmt.Errorf("opencode: decode usage: %w", err)
	}
	return parsed.Usage, nil
}

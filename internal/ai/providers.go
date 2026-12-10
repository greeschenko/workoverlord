package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// Ollama is a local Ollama chat provider. It never sends data off the machine
// unless OLLAMA_URL points elsewhere on the user's own network.
type Ollama struct {
	baseURL string
	model   string
	tier    domain.AITier
	client  *http.Client
}

// NewOllama builds a local Ollama provider. Empty URL/model fall back to the
// standard local endpoint and a common model name.
func NewOllama(baseURL, model string, tier domain.AITier, timeout time.Duration) *Ollama {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:11434"
	}
	if !tier.Valid() {
		tier = domain.AITierLocal
	}
	if model == "" {
		model = "llama3.1"
	}
	return &Ollama{baseURL: baseURL, model: model, tier: tier, client: httpClient(timeout)}
}

func (o *Ollama) Name() string        { return "ollama" }
func (o *Ollama) Tier() domain.AITier { return o.tier }

func (o *Ollama) Propose(ctx context.Context, req repository.AIRequest) (*repository.AIProposeResult, error) {
	body := map[string]any{
		"model":    o.model,
		"messages": promptMessages(req),
		"stream":   false,
		"format":   "json",
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/api/chat", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ollama: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var out struct {
		Message  chatMessage `json:"message"`
		Response string      `json:"response"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("ollama: decode response: %w", err)
	}
	content := out.Message.Content
	if content == "" {
		content = out.Response
	}
	return parseProposalContent(content)
}

func httpClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &http.Client{Timeout: timeout}
}

// OpenAICompatible talks to the /chat/completions API shape served by OpenAI
// and many compatible local/cloud gateways.
type OpenAICompatible struct {
	baseURL string
	model   string
	apiKey  string
	tier    domain.AITier
	client  *http.Client
}

func NewOpenAI(baseURL, model, apiKey string, tier domain.AITier, timeout time.Duration) *OpenAICompatible {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if !tier.Valid() {
		tier = domain.AITierCloud
	}
	if model == "" {
		model = "gpt-4o-mini"
	}
	return &OpenAICompatible{baseURL: baseURL, model: model, apiKey: apiKey, tier: tier, client: httpClient(timeout)}
}

func (o *OpenAICompatible) Name() string        { return "openai" }
func (o *OpenAICompatible) Tier() domain.AITier { return o.tier }

func (o *OpenAICompatible) Propose(ctx context.Context, req repository.AIRequest) (*repository.AIProposeResult, error) {
	endpoint, err := url.JoinPath(o.baseURL, "chat", "completions")
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"model":           o.model,
		"messages":        promptMessages(req),
		"temperature":     0.2,
		"response_format": map[string]string{"type": "json_object"},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if o.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+o.apiKey)
	}

	resp, err := o.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("openai: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var out struct {
		Choices []struct {
			Message chatMessage `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("openai: decode response: %w", err)
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("openai: response has no choices")
	}
	return parseProposalContent(out.Choices[0].Message.Content)
}

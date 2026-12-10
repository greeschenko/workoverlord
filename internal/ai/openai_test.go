package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"workoverlord/internal/domain"
)

func TestOpenAIPropose(t *testing.T) {
	var got map[string]any
	var auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		auth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{
				map[string]any{"message": map[string]any{"content": proposalJSON()}},
			},
		})
	}))
	defer server.Close()

	client := NewOpenAI(server.URL+"/v1", "gpt-test", "secret", domain.AITierCloud, time.Second)
	if client.Name() != "openai" || client.Tier() != domain.AITierCloud {
		t.Fatalf("identity: %s/%s", client.Name(), client.Tier())
	}
	res, err := client.Propose(context.Background(), aiRequest())
	if err != nil {
		t.Fatalf("propose: %v", err)
	}
	if len(res.Tasks) != 1 || len(res.Plans) != 1 {
		t.Fatalf("result: %+v", res)
	}
	if auth != "Bearer secret" {
		t.Fatalf("auth = %q", auth)
	}
	if got["model"] != "gpt-test" {
		t.Fatalf("model = %v", got["model"])
	}
	if _, ok := got["response_format"]; !ok {
		t.Fatalf("response_format missing: %+v", got)
	}
}

func TestOpenAIErrorsAreReadable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := NewOpenAI(server.URL, "m", "nope", domain.AITierCloud, time.Second).Propose(context.Background(), aiRequest())
	if err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "bad key") {
		t.Fatalf("expected status/body error, got %v", err)
	}
}

func TestFromConfig(t *testing.T) {
	if client, err := FromConfig("none", "", "", "", "", "", "", time.Second); err != nil || client != nil {
		t.Fatalf("none: %v %v", client, err)
	}
	stub, err := FromConfig("stub", "cloud", "", "", "", "", "", time.Second)
	if err != nil || stub == nil || stub.Tier() != domain.AITierCloud {
		t.Fatalf("stub: %v %v", stub, err)
	}
	if _, err := FromConfig("openai", "", "", "", "", "", "", time.Second); err == nil {
		t.Fatal("openai without an API key must fail")
	}
	if _, err := FromConfig("mystery", "", "", "", "", "", "", time.Second); err == nil {
		t.Fatal("unknown provider must fail")
	}
	ollama, err := FromConfig("ollama", "", "http://localhost:11434", "m", "", "", "", time.Second)
	if err != nil || ollama.Tier() != domain.AITierLocal {
		t.Fatalf("ollama: %v %v", ollama, err)
	}
}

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
	"workoverlord/internal/repository"
)

func aiRequest() repository.AIRequest {
	return repository.AIRequest{
		Tier: domain.AITierLocal,
		Context: []domain.AIContextNote{
			{ID: "note-1", Type: domain.NoteTypeTask, Title: "Ship", Privacy: domain.PrivacyPublic},
		},
		Goal: "plan the week",
	}
}

func proposalJSON() string {
	return `{"tasks":[{"id":"p1","note_id":"note-1","importance":5,"reason":"focus"}],"plans":[{"id":"p2","title":"Next step","type":"task","reason":"breakdown"}]}`
}

func TestOllamaPropose(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{"content": proposalJSON()},
		})
	}))
	defer server.Close()

	client := NewOllama(server.URL, "llama-test", domain.AITierLocal, time.Second)
	if client.Name() != "ollama" || client.Tier() != domain.AITierLocal {
		t.Fatalf("identity: %s/%s", client.Name(), client.Tier())
	}
	res, err := client.Propose(context.Background(), aiRequest())
	if err != nil {
		t.Fatalf("propose: %v", err)
	}
	if len(res.Tasks) != 1 || res.Tasks[0].Importance == nil || *res.Tasks[0].Importance != 5 {
		t.Fatalf("task proposal: %+v", res.Tasks)
	}
	if len(res.Plans) != 1 || res.Plans[0].Title != "Next step" {
		t.Fatalf("plan proposal: %+v", res.Plans)
	}
	if got["model"] != "llama-test" || got["format"] != "json" || got["stream"] != false {
		t.Fatalf("request shape: %+v", got)
	}
	messages, _ := got["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("messages: %+v", messages)
	}
}

func TestOllamaErrorsAreReadable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "model not found", http.StatusNotFound)
	}))
	defer server.Close()

	_, err := NewOllama(server.URL, "missing", domain.AITierLocal, time.Second).Propose(context.Background(), aiRequest())
	if err == nil || !strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("expected status/body error, got %v", err)
	}
}

func TestOllamaRejectsMalformedProposalJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{"content": "not json"},
		})
	}))
	defer server.Close()

	_, err := NewOllama(server.URL, "m", domain.AITierLocal, time.Second).Propose(context.Background(), aiRequest())
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "json") {
		t.Fatalf("expected parse error, got %v", err)
	}
}

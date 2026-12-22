package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/memory"
)

type fakeHTTPChat struct{}

func (fakeHTTPChat) Status(context.Context) (*repository.ChatStatus, error) {
	return &repository.ChatStatus{Available: true, Workspace: "/tmp/chat"}, nil
}
func (fakeHTTPChat) EnsureSession(context.Context) (*repository.ChatSession, error) {
	return &repository.ChatSession{ID: "ses_1", Agent: "workoverlord"}, nil
}
func (fakeHTTPChat) Sessions(context.Context) ([]repository.ChatSession, error) {
	return []repository.ChatSession{{ID: "ses_1", Agent: "workoverlord"}, {ID: "ses_0", Title: "Older"}}, nil
}
func (fakeHTTPChat) NewSession(_ context.Context, title string) (*repository.ChatSession, error) {
	if title == "" {
		title = "WorkOverlord chat"
	}
	return &repository.ChatSession{ID: "ses_new", Title: title, Agent: "workoverlord"}, nil
}
func (fakeHTTPChat) SelectSession(_ context.Context, id string) (*repository.ChatSession, error) {
	return &repository.ChatSession{ID: id, Agent: "workoverlord"}, nil
}
func (fakeHTTPChat) Models(context.Context) ([]repository.ChatModel, *repository.ChatModelRef, error) {
	return []repository.ChatModel{{ID: "m1", ProviderID: "p1", ModelID: "m1", Name: "M1"}}, &repository.ChatModelRef{ID: "m1", ProviderID: "p1"}, nil
}
func (fakeHTTPChat) SetModel(context.Context, repository.ChatModelRef) error { return nil }
func (fakeHTTPChat) Messages(context.Context) ([]repository.ChatMessage, error) {
	return []repository.ChatMessage{{ID: "msg1", Role: "user", Text: "hi"}}, nil
}
func (fakeHTTPChat) Prompt(_ context.Context, text string, emit func(repository.ChatEvent)) error {
	emit(repository.ChatEvent{Type: "delta", Text: "echo " + text})
	emit(repository.ChatEvent{Type: "tool", Tool: &repository.ChatTool{ID: "t1", Name: "search_notes", Status: "done"}})
	emit(repository.ChatEvent{Type: "done"})
	return nil
}
func (fakeHTTPChat) Interrupt(context.Context) error                       { return nil }
func (fakeHTTPChat) ReplyPermission(context.Context, string, string) error { return nil }

func newChatHTTP(t *testing.T) http.Handler {
	t.Helper()
	return NewHandler(application.New(memory.New(), memory.NewBlobStore(), application.WithChatBackend(fakeHTTPChat{})))
}

func TestChatHTTPBootstrapAndModel(t *testing.T) {
	h := newChatHTTP(t)
	rec, resp := do(t, h, "GET", "/api/v1/chat/bootstrap", "")
	if rec.Code != http.StatusOK || resp["status"] == nil {
		t.Fatalf("bootstrap: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "GET", "/api/v1/chat/sessions", "")
	if rec.Code != http.StatusOK || len(resp["sessions"].([]any)) != 2 {
		t.Fatalf("sessions: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "POST", "/api/v1/chat/sessions", `{"title":"Fresh"}`)
	if rec.Code != http.StatusCreated || resp["session"].(map[string]any)["id"] != "ses_new" {
		t.Fatalf("new session: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "POST", "/api/v1/chat/sessions/ses_0/select", "")
	if rec.Code != http.StatusOK || resp["session"].(map[string]any)["id"] != "ses_0" {
		t.Fatalf("select session: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "POST", "/api/v1/chat/model", `{"id":"m1","provider_id":"p1"}`)
	if rec.Code != http.StatusOK || resp["model"] == nil {
		t.Fatalf("model: %d %+v", rec.Code, resp)
	}
	rec, _ = do(t, h, "POST", "/api/v1/chat/permissions/p1", `{"decision":"bogus"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad permission decision: %d", rec.Code)
	}
	rec, _ = do(t, h, "POST", "/api/v1/chat/stop", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("stop: %d", rec.Code)
	}
}

func TestChatHTTPMessagesStream(t *testing.T) {
	h := newChatHTTP(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/messages", strings.NewReader(`{"text":"map","context":{"map_point":{"x":1,"y":2}}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	body := rec.Body.String()
	for _, want := range []string{"event: delta", "Map point (world coordinates): x=1.00, y=2.00", "User message:", "event: tool", `"name":"search_notes"`, "event: done"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in stream:\n%s", want, body)
		}
	}
}

func TestChatHTTPServiceUnavailable(t *testing.T) {
	svc := application.New(memory.New(), memory.NewBlobStore())
	rec, resp := do(t, NewHandler(svc), "GET", "/api/v1/chat/bootstrap", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("bootstrap unavailable: %d", rec.Code)
	}
	var parsed application.ChatBootstrap
	raw, _ := json.Marshal(resp)
	_ = json.Unmarshal(raw, &parsed)
	if parsed.Status.Available {
		t.Fatalf("expected unavailable: %+v", parsed)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/messages", strings.NewReader(`{"text":"x"}`))
	rec = httptest.NewRecorder()
	NewHandler(svc).ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "event: error") {
		t.Fatalf("unavailable prompt should stream an error: %s", rec.Body.String())
	}
	_ = domain.ErrChatUnavailable
}

package mcpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
	"workoverlord/internal/storage/memory"
)

type headerTransport struct{ token string }

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if h.token != "" {
		r.Header.Set("Authorization", "Bearer "+h.token)
	}
	return http.DefaultTransport.RoundTrip(r)
}

func TestHTTPHandlerAuth(t *testing.T) {
	store := memory.New()
	svc := application.New(store, memory.NewBlobStore())
	h := NewHandler(svc.Agent, Config{Token: "secret"})
	srv := httptest.NewServer(h)
	defer srv.Close()

	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	for _, tc := range []struct {
		auth string
		want int
	}{
		{"", http.StatusUnauthorized},
		{"Bearer wrong", http.StatusUnauthorized},
		{"Bearer secret", http.StatusOK},
	} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want && !(tc.want == http.StatusOK && resp.StatusCode < 300) {
			t.Fatalf("auth %q: status %d want %d", tc.auth, resp.StatusCode, tc.want)
		}
	}
}

func TestMCPToolsAndPrivacy(t *testing.T) {
	store := memory.New()
	svc := application.New(store, memory.NewBlobStore(), application.WithAgentTier(domain.AITierCloud))
	// Seed via export? Use application CreateNote to get generated ids.
	ctx := context.Background()
	pub, err := svc.Notes.CreateNote(ctx, application.CreateNoteInput{
		Type: domain.NoteTypeInfo, Title: "Public MCP", Body: "hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	local, err := svc.Notes.CreateNote(ctx, application.CreateNoteInput{
		Type: domain.NoteTypeInfo, Title: "Local MCP", Privacy: domain.PrivacyLocalAI,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc.Agent, Config{Token: "secret"})
	srv := httptest.NewServer(h)
	defer srv.Close()

	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	transport := &sdk.StreamableClientTransport{
		Endpoint:             srv.URL,
		DisableStandaloneSSE: true,
		HTTPClient:           &http.Client{Transport: headerTransport{token: "secret"}},
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	tools, err := session.ListTools(ctx, &sdk.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"search_notes", "get_note", "create_note", "update_note", "set_positions", "delete_note"} {
		if !names[want] {
			t.Fatalf("missing tool %s in %v", want, names)
		}
	}

	call := func(name string, args any) *sdk.CallToolResult {
		t.Helper()
		res, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("call %s: %v", name, err)
		}
		return res
	}
	textOf := func(res *sdk.CallToolResult) string {
		t.Helper()
		for _, c := range res.Content {
			if tc, ok := c.(*sdk.TextContent); ok {
				return tc.Text
			}
		}
		return ""
	}

	// Search sees public only.
	res := call("search_notes", map[string]any{"query": "MCP"})
	if res.IsError || !strings.Contains(textOf(res), pub.ID) || strings.Contains(textOf(res), local.ID) {
		t.Fatalf("search privacy: isError=%v text=%s", res.IsError, textOf(res))
	}
	// Hidden note looks like an ordinary tool error.
	res = call("get_note", map[string]any{"id": local.ID})
	if !res.IsError {
		t.Fatalf("hidden get_note must be a tool error: %s", textOf(res))
	}
	// Create defaults to public, update body, move position.
	res = call("create_note", map[string]any{"title": "Created via MCP", "body": "one"})
	if res.IsError {
		t.Fatalf("create: %s", textOf(res))
	}
	var created struct {
		Note domain.Note `json:"note"`
	}
	if err := json.Unmarshal([]byte(textOf(res)), &created); err != nil {
		t.Fatalf("decode create result: %v: %s", err, textOf(res))
	}
	if created.Note.Privacy != domain.PrivacyPublic || created.Note.ID == "" {
		t.Fatalf("created note: %+v", created.Note)
	}
	res = call("append_body", map[string]any{"id": created.Note.ID, "text": " two"})
	if res.IsError || !strings.Contains(textOf(res), "one two") {
		t.Fatalf("append: %s", textOf(res))
	}
	res = call("set_position", map[string]any{"kind": "note", "node_id": created.Note.ID, "x": 12, "y": 34})
	if res.IsError || !strings.Contains(textOf(res), `"x":12`) {
		t.Fatalf("position: %s", textOf(res))
	}
	res = call("delete_note", map[string]any{"id": created.Note.ID})
	if res.IsError {
		t.Fatalf("delete note: %s", textOf(res))
	}
	res = call("restore_note", map[string]any{"id": created.Note.ID})
	if res.IsError || !strings.Contains(textOf(res), "Created via MCP") {
		t.Fatalf("restore note: %s", textOf(res))
	}
}

func TestMCPWritePublishesChangeSignal(t *testing.T) {
	hub := application.NewChangeHub()
	svc := application.New(application.WithChangeNotifications(memory.New(), hub), memory.NewBlobStore())
	srv := httptest.NewServer(NewHandler(svc.Agent, Config{}))
	defer srv.Close()
	defer hub.Close()

	ctx := context.Background()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint: srv.URL, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	changes, cancel := hub.Subscribe()
	defer cancel()
	res, err := session.CallTool(ctx, &sdk.CallToolParams{
		Name:      "create_note",
		Arguments: map[string]any{"title": "MCP live note"},
	})
	if err != nil || res.IsError {
		t.Fatalf("create_note: err=%v res=%+v", err, res)
	}
	select {
	case <-changes:
	case <-time.After(2 * time.Second):
		t.Fatal("MCP write did not publish a change signal")
	}
}

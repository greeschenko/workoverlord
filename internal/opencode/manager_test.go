package opencode

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"workoverlord/internal/repository"
)

func TestManagerMissingBinaryIsUnavailable(t *testing.T) {
	m := NewManager(Config{
		Bin:       filepath.Join(t.TempDir(), "no-such-opencode"),
		Workspace: t.TempDir(),
		MCPURL:    "http://127.0.0.1:8080/mcp",
	})
	status, err := m.Status(context.Background())
	if err != nil || status.Available || !strings.Contains(status.Reason, "not found") {
		t.Fatalf("missing binary status: %+v err=%v", status, err)
	}
}

func TestGeneratedConfigTargetsMCPAndRestrictsWorkspace(t *testing.T) {
	dir := t.TempDir()
	m := &Manager{
		cfg:       Config{MCPURL: "http://127.0.0.1:8080/mcp", MCPToken: "secret"},
		workspace: dir,
	}
	if err := os.MkdirAll(filepath.Join(dir, ".opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.writeConfig(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".opencode", "opencode.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["default_agent"] != agentID {
		t.Fatalf("default_agent: %v", cfg["default_agent"])
	}
	mcp := cfg["mcp"].(map[string]any)["servers"].(map[string]any)["workoverlord"].(map[string]any)
	if mcp["url"] != "http://127.0.0.1:8080/mcp" || mcp["oauth"] != false {
		t.Fatalf("mcp config: %+v", mcp)
	}
	headers := mcp["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer secret" {
		t.Fatalf("mcp auth header: %+v", headers)
	}
	agent := cfg["agents"].(map[string]any)[agentID].(map[string]any)
	perms := agent["permissions"].([]any)
	permitted := map[string]string{}
	for _, p := range perms {
		rule := p.(map[string]any)
		permitted[rule["action"].(string)+":"+rule["resource"].(string)] = rule["effect"].(string)
	}
	for key, want := range map[string]string{
		"workoverlord_*:*":     "allow",
		"external_directory:*": "deny",
		"webfetch:*":           "allow",
		"websearch:*":          "allow",
		"shell:*":              "allow",
		"read:*.env*":          "deny",
		"question:*":           "deny",
	} {
		if permitted[key] != want {
			t.Fatalf("permission %s = %q want %q (all=%v)", key, permitted[key], want, permitted)
		}
	}
	system := agent["system"].(string)
	for _, phrase := range []string{"WorkOverlord", "workoverlord_*", "websearch", "dedicated chat workspace"} {
		if !strings.Contains(system, phrase) {
			t.Fatalf("system prompt missing %q: %s", phrase, system)
		}
	}
}

type fakeOpenCode struct {
	mu           sync.Mutex
	workspace    string
	sessions     []ocSession
	createCount  int
	agentSwitch  int
	lastModel    map[string]any
	lastPrompt   string
	lastDecision string
	interrupted  int
	eventCh      chan string
}

func newFakeOpenCode(t *testing.T, workspace string, sessions []ocSession) (*fakeOpenCode, *httptest.Server) {
	t.Helper()
	f := &fakeOpenCode{workspace: workspace, sessions: sessions}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "opencode" || pass != "pass" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		path := r.URL.Path
		switch {
		case path == "/api/session" && r.Method == http.MethodGet:
			f.mu.Lock()
			data := append([]ocSession(nil), f.sessions...)
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
		case path == "/api/session" && r.Method == http.MethodPost:
			var body struct {
				Title    string     `json:"title"`
				Agent    string     `json:"agent"`
				Location ocLocation `json:"location"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.createCount++
			id := "ses_new"
			if f.createCount > 1 {
				id = "ses_new_" + string(rune('0'+f.createCount))
			}
			s := ocSession{ID: id, Title: body.Title, Agent: body.Agent, Location: body.Location}
			s.Time.Created, s.Time.Updated = int64(100+f.createCount), int64(100+f.createCount)
			f.sessions = append(f.sessions, s)
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"data": s})
		case strings.HasPrefix(path, "/api/session/") && strings.HasSuffix(path, "/agent"):
			var body struct {
				Agent string `json:"agent"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/session/"), "/agent")
			f.mu.Lock()
			f.agentSwitch++
			for i := range f.sessions {
				if f.sessions[i].ID == id {
					f.sessions[i].Agent = body.Agent
				}
			}
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{})
		case strings.HasPrefix(path, "/api/session/") && strings.HasSuffix(path, "/model"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.lastModel = body
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{})
		case strings.HasPrefix(path, "/api/session/") && strings.HasSuffix(path, "/message"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
				{"id": "m1", "type": "user", "text": "hello", "time": map[string]any{"created": 1}},
				{"id": "m2", "type": "assistant", "time": map[string]any{"created": 2}, "content": []map[string]any{
					{"type": "text", "text": "world"},
					{"type": "tool", "id": "t1", "name": "search_notes", "state": map[string]any{"status": "completed"}},
				}},
			}})
		case strings.HasPrefix(path, "/api/session/") && strings.HasSuffix(path, "/prompt"):
			var body struct {
				Text string `json:"text"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.lastPrompt = body.Text
			ch := f.eventCh
			f.mu.Unlock()
			if ch != nil {
				ch <- `{"type":"session.text.delta","data":{"sessionID":"ses_old","delta":"Hi "}}`
				ch <- `{"type":"session.tool.input.started","data":{"sessionID":"ses_old","id":"t1","name":"workoverlord_search_notes"}}`
				ch <- `{"type":"session.tool.called","data":{"sessionID":"ses_old","id":"t1"}}`
				ch <- `{"type":"session.tool.success","data":{"sessionID":"ses_old","id":"t1"}}`
				ch <- `{"type":"permission.asked","data":{"id":"perm1","sessionID":"ses_old","action":"workoverlord_search_notes","resources":["*"]}}`
				ch <- `{"type":"session.execution.succeeded","data":{"sessionID":"ses_old"}}`
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": "inbox1"}})
		case strings.HasPrefix(path, "/api/session/") && strings.HasSuffix(path, "/interrupt"):
			f.mu.Lock()
			f.interrupted++
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"interrupted": true})
		case strings.HasPrefix(path, "/api/session/") && strings.HasSuffix(path, "/reply"):
			var body struct {
				Decision string `json:"decision"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.lastDecision = body.Decision
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{})
		case path == "/api/model":
			if r.URL.Query().Get("location[directory]") != workspace {
				http.Error(w, "bad location", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
				{"id": "m1", "providerID": "p1", "modelID": "m1", "name": "Model One", "enabled": true, "variants": []map[string]any{{"id": "high"}}},
				{"id": "disabled", "providerID": "p1", "modelID": "disabled", "name": "Off", "enabled": false},
			}})
		case path == "/api/model/default":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": "m1", "providerID": "p1", "modelID": "m1", "name": "Model One"}})
		case path == "/api/event":
			flusher := w.(http.Flusher)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "data: {\"type\":\"server.connected\",\"data\":{}}\n\n")
			flusher.Flush()
			ch := make(chan string, 16)
			f.mu.Lock()
			f.eventCh = ch
			f.mu.Unlock()
			defer func() {
				f.mu.Lock()
				f.eventCh = nil
				f.mu.Unlock()
			}()
			for {
				select {
				case line := <-ch:
					_, _ = io.WriteString(w, "data: "+line+"\n\n")
					flusher.Flush()
				case <-r.Context().Done():
					return
				}
			}
		default:
			// GET session by id and other cases
			if strings.HasPrefix(path, "/api/session/") && r.Method == http.MethodGet {
				id := strings.TrimPrefix(path, "/api/session/")
				f.mu.Lock()
				var found *ocSession
				for i := range f.sessions {
					if f.sessions[i].ID == id {
						s := f.sessions[i]
						found = &s
					}
				}
				f.mu.Unlock()
				if found == nil {
					http.Error(w, "not found", http.StatusNotFound)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": found})
				return
			}
			http.NotFound(w, r)
		}
	})
	return f, httptest.NewServer(mux)
}

func newTestManager(t *testing.T, srv *httptest.Server, workspace string) *Manager {
	t.Helper()
	return &Manager{
		cfg:       Config{MCPURL: "http://127.0.0.1:8080/mcp"},
		workspace: workspace,
		baseURL:   srv.URL,
		password:  "pass",
		client:    srv.Client(),
		streaming: srv.Client(),
		started:   true,
	}
}

func TestManagerReusesExistingWorkspaceSessionAndModelsMessages(t *testing.T) {
	dir := t.TempDir()
	old := ocSession{ID: "ses_old", Title: "Old chat", Agent: "build", Location: ocLocation{Directory: dir}}
	old.Time.Updated = 50
	fake, srv := newFakeOpenCode(t, dir, []ocSession{old})
	defer srv.Close()
	m := newTestManager(t, srv, dir)
	ctx := context.Background()

	sess, err := m.EnsureSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sess.ID != "ses_old" || sess.Agent != agentID {
		t.Fatalf("existing session not reused/switched: %+v", sess)
	}
	if fake.createCount != 0 || fake.agentSwitch != 1 {
		t.Fatalf("create=%d agentSwitch=%d", fake.createCount, fake.agentSwitch)
	}
	if _, err := os.Stat(filepath.Join(dir, sessionFileName)); err != nil {
		t.Fatalf("session file not saved: %v", err)
	}
	// Second call uses the saved id and must not create another session.
	if _, err := m.EnsureSession(ctx); err != nil {
		t.Fatal(err)
	}
	if fake.createCount != 0 || fake.agentSwitch != 1 {
		t.Fatalf("second ensure: create=%d agentSwitch=%d", fake.createCount, fake.agentSwitch)
	}

	models, current, err := m.Models(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "m1" || len(models[0].Variants) != 1 || current == nil || current.ID != "m1" {
		t.Fatalf("models=%+v current=%+v", models, current)
	}
	if err := m.SetModel(ctx, repository.ChatModelRef{ID: "m1", ProviderID: "p1", Variant: "high"}); err != nil {
		t.Fatal(err)
	}
	ref := fake.lastModel["model"].(map[string]any)
	if ref["id"] != "m1" || ref["variant"] != "high" || ref["providerID"] != "p1" {
		t.Fatalf("set model body: %+v", fake.lastModel)
	}

	msgs, err := m.Messages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Role != "user" || msgs[0].Text != "hello" ||
		msgs[1].Role != "assistant" || msgs[1].Text != "world" || len(msgs[1].Tools) != 1 ||
		msgs[1].Tools[0].Name != "search_notes" || msgs[1].Tools[0].Status != "done" {
		t.Fatalf("messages: %+v", msgs)
	}

	var events []repository.ChatEvent
	if err := m.Prompt(ctx, "do it", func(ev repository.ChatEvent) { events = append(events, ev) }); err != nil {
		t.Fatal(err)
	}
	if fake.lastPrompt != "do it" {
		t.Fatalf("prompt not forwarded: %q", fake.lastPrompt)
	}
	var sawDelta, sawToolDone, sawPermission, sawDone bool
	for _, ev := range events {
		switch ev.Type {
		case "delta":
			sawDelta = sawDelta || ev.Text == "Hi "
		case "tool":
			sawToolDone = sawToolDone || (ev.Tool != nil && ev.Tool.Name == "workoverlord_search_notes" && ev.Tool.Status == "done")
		case "permission":
			sawPermission = sawPermission || (ev.Permission != nil && ev.Permission.ID == "perm1")
		case "done":
			sawDone = true
		}
	}
	if !sawDelta || !sawToolDone || !sawPermission || !sawDone {
		t.Fatalf("events missing: %+v", events)
	}
	if err := m.ReplyPermission(ctx, "perm1", "once"); err != nil || fake.lastDecision != "once" {
		t.Fatalf("permission reply: %q err=%v", fake.lastDecision, err)
	}
	if err := m.Interrupt(ctx); err != nil || fake.interrupted != 1 {
		t.Fatalf("interrupt: %d err=%v", fake.interrupted, err)
	}
}

func TestManagerCreatesOneSessionWhenWorkspaceEmpty(t *testing.T) {
	dir := t.TempDir()
	fake, srv := newFakeOpenCode(t, dir, nil)
	defer srv.Close()
	m := newTestManager(t, srv, dir)
	sess, err := m.EnsureSession(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sess.ID != "ses_new" || fake.createCount != 1 || sess.Agent != agentID {
		t.Fatalf("create session: %+v create=%d", sess, fake.createCount)
	}
	if _, err := m.EnsureSession(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fake.createCount != 1 {
		t.Fatalf("second ensure created another session: %d", fake.createCount)
	}
	_ = time.Now()
}

func TestManagerListsCreatesAndSelectsSessions(t *testing.T) {
	dir := t.TempDir()
	otherDir := t.TempDir()
	first := ocSession{ID: "ses_old", Title: "Old chat", Agent: agentID, Location: ocLocation{Directory: dir}}
	first.Time.Created, first.Time.Updated = 10, 10
	second := ocSession{ID: "ses_other", Title: "Other", Agent: agentID, Location: ocLocation{Directory: otherDir}}
	second.Time.Created, second.Time.Updated = 20, 20
	_, srv := newFakeOpenCode(t, dir, []ocSession{first, second})
	defer srv.Close()
	m := newTestManager(t, srv, dir)
	ctx := context.Background()

	if _, err := m.EnsureSession(ctx); err != nil {
		t.Fatal(err)
	}
	sessions, err := m.Sessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != "ses_old" {
		t.Fatalf("sessions must be workspace-scoped: %+v", sessions)
	}

	created, err := m.NewSession(ctx, "Fresh chat")
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "ses_new" || created.Title != "Fresh chat" {
		t.Fatalf("created session: %+v", created)
	}
	if id, _ := m.readSessionFile(); id != "ses_new" {
		t.Fatalf("active session file: %q", id)
	}
	sessions, err = m.Sessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 || sessions[0].ID != "ses_new" || sessions[0].UpdatedAt == 0 {
		t.Fatalf("sessions after create: %+v", sessions)
	}

	selected, err := m.SelectSession(ctx, "ses_old")
	if err != nil || selected.ID != "ses_old" {
		t.Fatalf("select existing: %+v err=%v", selected, err)
	}
	if id, _ := m.readSessionFile(); id != "ses_old" {
		t.Fatalf("active session file after select: %q", id)
	}
	if _, err := m.SelectSession(ctx, "ses_other"); err == nil {
		t.Fatal("selecting another workspace session must fail")
	}
	if _, err := m.SelectSession(ctx, "missing"); err == nil {
		t.Fatal("selecting a missing session must fail")
	}
}

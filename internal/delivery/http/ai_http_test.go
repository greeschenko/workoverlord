package httpapi

import (
	"net/http"
	"testing"

	"workoverlord/internal/ai"
	"workoverlord/internal/application"
	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/memory"
)

// newAIServer builds a server with an AI provider attached (nil = none).
func newAIServer(t *testing.T, client repository.AIClient) http.Handler {
	t.Helper()
	return NewHandler(application.New(memory.New(), memory.NewBlobStore(), application.WithAIClient(client)))
}

// setPrivacy flips a note's privacy scope through the human PATCH endpoint.
func setPrivacy(t *testing.T, h http.Handler, id, scope string) {
	t.Helper()
	rec, _ := do(t, h, "PATCH", "/api/v1/notes/"+id, `{"privacy":"`+scope+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("set privacy: %d", rec.Code)
	}
}

// notesInContext pulls the note ids out of an /ai/context response.
func notesInContext(t *testing.T, resp map[string]any) map[string]string {
	t.Helper()
	raw, _ := resp["notes"].([]any)
	out := make(map[string]string, len(raw))
	for _, item := range raw {
		m, _ := item.(map[string]any)
		id, _ := m["id"].(string)
		privacy, _ := m["privacy"].(string)
		out[id] = privacy
	}
	return out
}

// listNoteCount returns how many non-deleted notes the store currently holds.
func listNoteCount(t *testing.T, h http.Handler) int {
	t.Helper()
	rec, resp := do(t, h, "GET", "/api/v1/notes", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	raw, _ := resp["notes"].([]any)
	return len(raw)
}

// TestAIContextRequiresTier: the tier query is mandatory — no silent default.
func TestAIContextRequiresTier(t *testing.T) {
	h := newAIServer(t, nil)
	rec, resp := do(t, h, "GET", "/api/v1/ai/context", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_ai_tier" {
		t.Fatalf("missing tier: %d %s", rec.Code, errCode(t, resp))
	}
	rec, resp = do(t, h, "GET", "/api/v1/ai/context?tier=edge", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_ai_tier" {
		t.Fatalf("invalid tier: %d %s", rec.Code, errCode(t, resp))
	}
}

// TestAIStatus: clients can discover whether AI is available and which tier
// its context will be pruned for, without exposing credentials.
func TestAIStatus(t *testing.T) {
	rec, resp := do(t, newAIServer(t, nil), "GET", "/api/v1/ai/status", "")
	if rec.Code != http.StatusOK || resp["configured"] != false {
		t.Fatalf("unconfigured status: %d %+v", rec.Code, resp)
	}

	rec, resp = do(t, newAIServer(t, ai.NewStub(domain.AITierLocal)), "GET", "/api/v1/ai/status", "")
	if rec.Code != http.StatusOK || resp["configured"] != true ||
		resp["provider"] != "stub" || resp["tier"] != "local" {
		t.Fatalf("stub status: %d %+v", rec.Code, resp)
	}
}

// TestAIContextPrunesByTier: the context endpoint exposes exactly the notes a
// tier may see — the privacy discipline is visible to clients.
func TestAIContextPrunesByTier(t *testing.T) {
	h := newAIServer(t, nil)
	createNote(t, h, `{"type":"task","title":"Public task"}`)
	local := createNoteID(t, h, `{"type":"task","title":"Local task"}`)
	forbid := createNoteID(t, h, `{"type":"task","title":"Forbidden task"}`)
	setPrivacy(t, h, local, "local-ai")
	setPrivacy(t, h, forbid, "cloud-forbidden")

	rec, resp := do(t, h, "GET", "/api/v1/ai/context?tier=local", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("local context: %d", rec.Code)
	}
	localCtx := notesInContext(t, resp)
	if len(localCtx) != 2 {
		t.Fatalf("local context notes = %d, want 2", len(localCtx))
	}
	if localCtx[forbid] != "" {
		t.Fatalf("cloud-forbidden note leaked into local context")
	}

	rec, resp = do(t, h, "GET", "/api/v1/ai/context?tier=cloud", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("cloud context: %d", rec.Code)
	}
	cloudCtx := notesInContext(t, resp)
	if len(cloudCtx) != 1 {
		t.Fatalf("cloud context notes = %d, want 1", len(cloudCtx))
	}
	if cloudCtx[local] != "" || cloudCtx[forbid] != "" {
		t.Fatalf("cloud context leaked non-public note: %+v", cloudCtx)
	}
}

// TestAIProposalsNoProvider: generation fails closed with 503 — a client is
// never told "yes" with nothing behind it.
func TestAIProposalsNoProvider(t *testing.T) {
	h := newAIServer(t, nil)
	rec, resp := do(t, h, "POST", "/api/v1/ai/proposals", `{}`)
	if rec.Code != http.StatusServiceUnavailable || errCode(t, resp) != "ai_unavailable" {
		t.Fatalf("no provider: %d %s", rec.Code, errCode(t, resp))
	}
}

// TestAIProposalsThroughStub: generation returns structured proposals built
// only from what the tier may see, and writes nothing.
func TestAIProposalsThroughStub(t *testing.T) {
	h := newAIServer(t, ai.NewStub(domain.AITierLocal))
	pub := createNoteID(t, h, `{"type":"task","title":"Public task"}`)
	forbid := createNoteID(t, h, `{"type":"task","title":"Forbidden task"}`)
	setPrivacy(t, h, forbid, "cloud-forbidden")

	rec, resp := do(t, h, "POST", "/api/v1/ai/proposals", `{"goal":"plan the quarter"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("generate: %d %s %v", rec.Code, errCode(t, resp), resp)
	}
	props, _ := resp["proposals"].(map[string]any)
	tasks, _ := props["tasks"].([]any)
	plans, _ := props["plans"].([]any)
	if len(tasks) != 1 || len(plans) != 1 {
		t.Fatalf("tasks=%d plans=%d, want 1+1", len(tasks), len(plans))
	}
	taskNote := taskNoteID(t, tasks[0])
	planParent := planParentID(t, plans[0])
	if taskNote == forbid || planParent == forbid {
		t.Fatalf("proposal referenced a forbidden note: task=%s plan=%s", taskNote, planParent)
	}
	if planParent != pub && taskNote != pub {
		t.Fatalf("stub proposals must reference the visible note: task=%s plan=%s", taskNote, planParent)
	}

	// Generation is read-only.
	if got := listNoteCount(t, h); got != 2 {
		t.Fatalf("generate wrote state: %d notes, want 2", got)
	}
}

// TestAIApplyTaskProposal: applying a task proposal persists the delta like a
// human PATCH.
func TestAIApplyTaskProposal(t *testing.T) {
	h := newAIServer(t, nil)
	id := createNoteID(t, h, `{"type":"task","title":"Refactor"}`)

	rec, resp := do(t, h, "POST", "/api/v1/ai/proposals/apply",
		`{"kind":"task","note_id":"`+id+`","importance":5,"effort_min":40}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply task: %d %s %v", rec.Code, errCode(t, resp), resp)
	}
	note, _ := resp["note"].(map[string]any)
	task, _ := note["task"].(map[string]any)
	if task["importance"] != float64(5) {
		t.Fatalf("importance not applied: %+v", task)
	}
	if task["status"] != "pending" {
		t.Fatalf("untouched fields must stay: %+v", task)
	}
}

// TestAIApplyTaskProposalRejected: an invalid proposal maps to the same error
// contract as a human PATCH and leaves the note untouched.
func TestAIApplyTaskProposalRejected(t *testing.T) {
	h := newAIServer(t, nil)
	id := createNoteID(t, h, `{"type":"task","title":"Refactor"}`)

	rec, resp := do(t, h, "POST", "/api/v1/ai/proposals/apply",
		`{"kind":"task","note_id":"`+id+`","status":"paused"}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_task_status" {
		t.Fatalf("invalid delta: %d %s", rec.Code, errCode(t, resp))
	}
	rec, resp = do(t, h, "GET", "/api/v1/notes/"+id, "")
	note, _ := resp["task"].(map[string]any)
	if note["status"] != "pending" {
		t.Fatalf("rejected proposal changed state: %+v", note)
	}
}

// TestAIApplyTaskProposalMissingNote: unknown/missing targets read as 404.
func TestAIApplyTaskProposalMissingNote(t *testing.T) {
	h := newAIServer(t, nil)
	rec, resp := do(t, h, "POST", "/api/v1/ai/proposals/apply",
		`{"kind":"task","note_id":"missing"}`)
	if rec.Code != http.StatusNotFound || errCode(t, resp) != "not_found" {
		t.Fatalf("missing note: %d %s", rec.Code, errCode(t, resp))
	}
}

// TestAIApplyPlanProposal: applying a plan proposal creates a note (201) and
// attaches it under the parent via part_of.
func TestAIApplyPlanProposal(t *testing.T) {
	h := newAIServer(t, nil)
	parent := createNoteID(t, h, `{"type":"goal","title":"Quarter"}`)

	rec, resp := do(t, h, "POST", "/api/v1/ai/proposals/apply",
		`{"kind":"plan","title":"Break it down","type":"task","parent_id":"`+parent+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("apply plan: %d %s %v", rec.Code, errCode(t, resp), resp)
	}
	note, _ := resp["note"].(map[string]any)
	child, _ := note["id"].(string)
	if child == "" {
		t.Fatalf("plan apply must return the created note")
	}

	rec, children := do(t, h, "GET", "/api/v1/notes/"+parent+"/children", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("children: %d", rec.Code)
	}
	kids, _ := children["nodes"].([]any)
	found := false
	for _, k := range kids {
		if m, _ := k.(map[string]any); m["id"] == child {
			found = true
		}
	}
	if !found {
		t.Fatalf("plan child not under parent: %v", kids)
	}
}

// TestAIApplyPlanProposalRejected: rejected plan proposals leave state
// untouched and surface through the shared contract.
func TestAIApplyPlanProposalRejected(t *testing.T) {
	h := newAIServer(t, nil)
	rec, resp := do(t, h, "POST", "/api/v1/ai/proposals/apply",
		`{"kind":"plan","title":"","parent_id":"nope"}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "empty_title" {
		t.Fatalf("empty title: %d %s", rec.Code, errCode(t, resp))
	}
	rec, resp = do(t, h, "POST", "/api/v1/ai/proposals/apply",
		`{"kind":"plan","title":"x","parent_id":"nope"}`)
	if rec.Code != http.StatusNotFound || errCode(t, resp) != "not_found" {
		t.Fatalf("missing parent: %d %s", rec.Code, errCode(t, resp))
	}
	if got := listNoteCount(t, h); got != 0 {
		t.Fatalf("rejected plans wrote state: %d notes, want 0", got)
	}
}

// TestAIApplyProposalUnknownKind: an unknown proposal kind is malformed input.
func TestAIApplyProposalUnknownKind(t *testing.T) {
	h := newAIServer(t, nil)
	rec, resp := do(t, h, "POST", "/api/v1/ai/proposals/apply",
		`{"kind":"frobnicate"}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_proposal" {
		t.Fatalf("unknown kind: %d %s", rec.Code, errCode(t, resp))
	}
}

func createNoteID(t *testing.T, h http.Handler, body string) string {
	t.Helper()
	id, _ := createNote(t, h, body)
	return id
}

func taskNoteID(t *testing.T, item any) string {
	t.Helper()
	m, _ := item.(map[string]any)
	id, _ := m["note_id"].(string)
	return id
}

func planParentID(t *testing.T, item any) string {
	t.Helper()
	m, _ := item.(map[string]any)
	id, _ := m["parent_id"].(string)
	return id
}

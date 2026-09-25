package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"workoverlord/internal/application"
	"workoverlord/internal/storage/memory"
)

// frozenNow matches the application-level clock so materialization windows are
// deterministic (weekly anchored Sep 21 -> occurrences Sep 21, 28, Oct 5).
var instFrozenNow = time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)

func newServerFrozen(t *testing.T) http.Handler {
	t.Helper()
	return NewHandler(application.New(memory.New(), memory.NewBlobStore(),
		application.WithClock(func() time.Time { return instFrozenNow })))
}

// insts extracts the "instances" array from a response.
func insts(t *testing.T, resp map[string]any) []map[string]any {
	t.Helper()
	raw, ok := resp["instances"].([]any)
	if !ok {
		t.Fatalf("response has no instances array: %+v", resp)
	}
	out := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		obj, ok := r.(map[string]any)
		if !ok {
			t.Fatalf("instance not an object: %v", r)
		}
		out = append(out, obj)
	}
	return out
}

func createRecurringTask(t *testing.T, h http.Handler) (string, map[string]any) {
	t.Helper()
	id, resp := createNote(t, h, `{
		"type":"task","title":"Standup prep",
		"task":{"status":"pending","importance":3,
			"due_at":"2026-09-21T09:00:00Z",
			"recurrence":{"frequency":"weekly","interval":1}}
	}`)
	rec, resp := do(t, h, "GET", "/api/v1/notes/"+id, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get note: %d", rec.Code)
	}
	return id, resp
}

func TestCreateRecurringTaskAutoMaterializes(t *testing.T) {
	h := newServerFrozen(t)
	id, resp := createRecurringTask(t, h)

	// The recurrence round-trips through the note.
	task, _ := resp["task"].(map[string]any)
	recObj, _ := task["recurrence"].(map[string]any)
	if recObj["frequency"] != "weekly" || recObj["interval"] != float64(1) {
		t.Fatalf("recurrence not serialized: %+v", task)
	}

	// Instances materialized on create: Sep 21, Sep 28, Oct 5.
	rec, resp := do(t, h, "GET", "/api/v1/notes/"+id+"/instances", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list instances: %d %+v", rec.Code, resp)
	}
	got := insts(t, resp)
	if len(got) != 3 {
		t.Fatalf("expected 3 materialized instances, got %d", len(got))
	}
	for _, in := range got {
		if in["status"] != "pending" || in["note_id"] != id {
			t.Fatalf("bad instance: %+v", in)
		}
	}
}

func TestCompleteInstanceContinuesSeries(t *testing.T) {
	h := newServerFrozen(t)
	id, _ := createRecurringTask(t, h)

	_, resp := do(t, h, "GET", "/api/v1/notes/"+id+"/instances", "")
	first := insts(t, resp)[0]
	instID, _ := first["id"].(string)

	rec, resp := do(t, h, "POST", "/api/v1/instances/"+instID+"/complete", "")
	if rec.Code != http.StatusOK || resp["status"] != "done" {
		t.Fatalf("complete: %d %+v", rec.Code, resp)
	}

	_, resp = do(t, h, "GET", "/api/v1/notes/"+id+"/instances", "")
	open := 0
	for _, in := range insts(t, resp) {
		if in["status"] == "pending" || in["status"] == "in_progress" {
			open++
		}
	}
	if open != 2 {
		t.Fatalf("series must stay alive after completion: %+v", resp)
	}
}

func TestInstanceUpdateAndTerminalImmutability(t *testing.T) {
	h := newServerFrozen(t)
	id, _ := createRecurringTask(t, h)

	_, resp := do(t, h, "GET", "/api/v1/notes/"+id+"/instances", "")
	first := insts(t, resp)[0]
	instID, _ := first["id"].(string)

	// PATCH status + override.
	rec, resp := do(t, h, "PATCH", "/api/v1/instances/"+instID,
		`{"status":"in_progress","override":true}`)
	if rec.Code != http.StatusOK || resp["status"] != "in_progress" || resp["override"] != true {
		t.Fatalf("patch: %d %+v", rec.Code, resp)
	}

	// Terminal immutability: complete, then try to reopen.
	if rec, _ := do(t, h, "POST", "/api/v1/instances/"+instID+"/complete", ""); rec.Code != http.StatusOK {
		t.Fatalf("complete: %d", rec.Code)
	}
	rec, resp = do(t, h, "PATCH", "/api/v1/instances/"+instID, `{"status":"pending"}`)
	if rec.Code != http.StatusConflict || errCode(t, resp) != "instance_terminal" {
		t.Fatalf("terminal instance must reject reopen: %d %+v", rec.Code, resp)
	}
}

func TestCancelInstance(t *testing.T) {
	h := newServerFrozen(t)
	id, _ := createRecurringTask(t, h)

	_, resp := do(t, h, "GET", "/api/v1/notes/"+id+"/instances", "")
	first := insts(t, resp)[0]
	instID, _ := first["id"].(string)

	rec, resp := do(t, h, "POST", "/api/v1/instances/"+instID+"/cancel", "")
	if rec.Code != http.StatusOK || resp["status"] != "cancelled" {
		t.Fatalf("cancel: %d %+v", rec.Code, resp)
	}
}

func TestMaterializeOneOffExplicitly(t *testing.T) {
	h := newServerFrozen(t)
	id, _ := createNote(t, h, `{
		"type":"task","title":"Someday task",
		"task":{"status":"pending","importance":2,"due_at":"2026-09-30T09:00:00Z"}
	}`)

	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/instances/materialize", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("materialize: %d %+v", rec.Code, resp)
	}
	if got := insts(t, resp); len(got) != 1 {
		t.Fatalf("one-off must yield a single copy, got %d", len(got))
	}

	// Idempotent: a second call creates nothing.
	rec, resp = do(t, h, "POST", "/api/v1/notes/"+id+"/instances/materialize", "")
	if rec.Code != http.StatusOK || len(insts(t, resp)) != 0 {
		t.Fatalf("re-materialize must be a no-op: %d %+v", rec.Code, resp)
	}
}

func TestMaterializeHorizonParam(t *testing.T) {
	h := newServerFrozen(t)
	id, _ := createRecurringTask(t, h)

	// A 0 horizon is rejected by the handler as a parse error is impossible,
	// but an explicit tiny horizon narrows the window to the anchor only.
	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/instances/materialize?horizon=30m", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("tiny horizon materialize: %d %+v", rec.Code, resp)
	}
	if got := insts(t, resp); len(got) != 0 {
		t.Fatalf("existing instances within a tiny window: got %d", len(got))
	}

	rec, resp = do(t, h, "POST", "/api/v1/notes/"+id+"/instances/materialize?horizon=bogus", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_horizon" {
		t.Fatalf("bad horizon: %d %+v", rec.Code, resp)
	}
}

func TestInstanceErrorPaths(t *testing.T) {
	h := newServerFrozen(t)

	// Recurring task without a due anchor is invalid.
	rec, resp := do(t, h, "POST", "/api/v1/notes", `{
		"type":"task","title":"No anchor",
		"task":{"status":"pending","importance":3,
			"recurrence":{"frequency":"daily","interval":1}}
	}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_task" {
		t.Fatalf("recurrence without anchor: %d %+v", rec.Code, resp)
	}

	// Bogus frequency.
	rec, resp = do(t, h, "POST", "/api/v1/notes", `{
		"type":"task","title":"Fortnightly",
		"task":{"status":"pending","importance":3,"due_at":"2026-09-21T09:00:00Z",
			"recurrence":{"frequency":"fortnightly","interval":1}}
	}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_recurrence" {
		t.Fatalf("bogus frequency: %d %+v", rec.Code, resp)
	}

	// Materialize on an info note.
	info, _ := createNote(t, h, `{"type":"info","title":"Plain info"}`)
	rec, resp = do(t, h, "POST", "/api/v1/notes/"+info+"/instances/materialize", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_instance" {
		t.Fatalf("materialize info note: %d %+v", rec.Code, resp)
	}

	// Missing note / missing instance.
	rec, resp = do(t, h, "POST", "/api/v1/notes/nope/instances/materialize", "")
	if rec.Code != http.StatusNotFound || errCode(t, resp) != "not_found" {
		t.Fatalf("materialize missing note: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "POST", "/api/v1/instances/nope/complete", "")
	if rec.Code != http.StatusNotFound || errCode(t, resp) != "not_found" {
		t.Fatalf("complete missing instance: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "GET", "/api/v1/notes/nope/instances", "")
	if rec.Code != http.StatusNotFound || errCode(t, resp) != "not_found" {
		t.Fatalf("list instances of missing note: %d %+v", rec.Code, resp)
	}
}

func TestPromoteWithRecurrenceMaterializes(t *testing.T) {
	h := newServerFrozen(t)
	id, _ := createNote(t, h, `{"type":"info","title":"Promotable"}`)

	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/promote", `{
		"importance":3,"due_at":"2026-09-21T09:00:00Z",
		"recurrence":{"frequency":"weekly","interval":1}
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("promote: %d %+v", rec.Code, resp)
	}
	task, _ := resp["task"].(map[string]any)
	recObj, _ := task["recurrence"].(map[string]any)
	if recObj["frequency"] != "weekly" {
		t.Fatalf("promote must carry the recurrence: %+v", task)
	}

	_, resp = do(t, h, "GET", "/api/v1/notes/"+id+"/instances", "")
	if got := insts(t, resp); len(got) != 3 {
		t.Fatalf("promoting with a recurrence must materialize instances, got %d", len(got))
	}
}

func TestUpdateRecurrenceResyncsViaHTTP(t *testing.T) {
	h := newServerFrozen(t)
	id, _ := createRecurringTask(t, h)

	// Weekly -> daily anchored Sep 24. The old live instances are dropped and
	// the daily series materialized (Sep 25..Oct 9 minus the anchor skip: 15).
	rec, resp := do(t, h, "PATCH", "/api/v1/notes/"+id, `{
		"task":{"due_at":"2026-09-24T09:00:00Z",
			"recurrence":{"frequency":"daily","interval":1}}
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch recurrence: %d %+v", rec.Code, resp)
	}

	_, resp = do(t, h, "GET", "/api/v1/notes/"+id+"/instances", "")
	got := insts(t, resp)
	if len(got) != 15 {
		d, _ := json.Marshal(got)
		t.Fatalf("daily series must have 15 open instances, got %d: %s", len(got), d)
	}
	for _, in := range got {
		if in["status"] == "cancelled" {
			t.Fatalf("stale live instances must be deleted, not cancelled: %s", mustJSON(t, resp))
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, _ := json.Marshal(v)
	return string(b)
}

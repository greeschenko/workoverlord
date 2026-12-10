package httpapi

import (
	"net/http"
	"testing"
)

func TestPatchUpdatesTaskMerge(t *testing.T) {
	h := newServer(t)
	id, _ := createNote(t, h, `{"type":"task","title":"T","task":{"status":"pending","importance":3,"effort_min":30}}`)

	rec, resp := do(t, h, "PATCH", "/api/v1/notes/"+id, `{"task":{"importance":5}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	task := resp["task"].(map[string]any)
	if task["status"] != "pending" || task["importance"] != float64(5) || task["effort_min"] != float64(30) {
		t.Fatalf("partial merge wrong: %+v", task)
	}
}

func TestPatchMarksTaskDone(t *testing.T) {
	h := newServer(t)
	id, _ := createNote(t, h, `{"type":"task","title":"T","task":{"status":"pending","importance":4}}`)

	rec, resp := do(t, h, "PATCH", "/api/v1/notes/"+id, `{"task":{"status":"done"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	task := resp["task"].(map[string]any)
	if task["status"] != "done" || task["importance"] != float64(4) {
		t.Fatalf("marking done must keep other attributes: %+v", task)
	}
}

func TestPatchTaskOnInfoNoteRejected(t *testing.T) {
	h := newServer(t)
	id, _ := createNote(t, h, `{"type":"info","title":"Idea"}`)

	rec, resp := do(t, h, "PATCH", "/api/v1/notes/"+id, `{"task":{"importance":5}}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_task" {
		t.Fatalf("task on info note: expected 400 invalid_task, got %d %+v", rec.Code, resp)
	}
}

func TestPatchTaskValidation(t *testing.T) {
	h := newServer(t)
	id, _ := createNote(t, h, `{"type":"task","title":"T","task":{"status":"pending","importance":3}}`)

	rec, resp := do(t, h, "PATCH", "/api/v1/notes/"+id, `{"task":{"importance":9}}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_task" {
		t.Fatalf("invalid importance: expected 400 invalid_task, got %d %+v", rec.Code, resp)
	}
}

func TestPutReplacesTaskAndCanClearOptionalFields(t *testing.T) {
	h := newServer(t)
	id, _ := createNote(t, h, `{"type":"task","title":"T","task":{"status":"pending","importance":3,"effort_min":30,"due_at":"2026-10-05T12:00:00Z"}}`)

	rec, resp := do(t, h, "PUT", "/api/v1/notes/"+id+"/task", `{"status":"in_progress","importance":4,"effort_min":0}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	task := resp["task"].(map[string]any)
	if task["status"] != "in_progress" || task["importance"] != float64(4) ||
		task["effort_min"] != float64(0) || task["due_at"] != nil {
		t.Fatalf("full replacement wrong: %+v", task)
	}
}

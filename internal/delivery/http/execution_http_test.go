package httpapi

import (
	"net/http"
	"testing"
)

func createExecTask(t *testing.T, h http.Handler) string {
	t.Helper()
	id, resp := createNote(t, h, `{
		"type":"task","title":"Exec work",
		"task":{"status":"pending","importance":3}
	}`)
	if resp == nil {
		t.Fatalf("create task failed")
	}
	return id
}

func extStr(t *testing.T, obj map[string]any, key string) string {
	t.Helper()
	v, _ := obj[key].(string)
	return v
}

func TestExecutionStartAndList(t *testing.T) {
	h := newServerFrozen(t)
	id := createExecTask(t, h)

	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/executions", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("start: %d %+v", rec.Code, resp)
	}
	if extStr(t, resp, "note_id") != id || extStr(t, resp, "status") != "open" {
		t.Fatalf("bad started execution: %+v", resp)
	}

	rec, resp = do(t, h, "GET", "/api/v1/notes/"+id+"/executions", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %+v", rec.Code, resp)
	}
	execs, _ := resp["executions"].([]any)
	if len(execs) != 1 {
		t.Fatalf("expected one execution, got %d", len(execs))
	}
}

func TestExecutionStartRejectsSecondOpen(t *testing.T) {
	h := newServerFrozen(t)
	id := createExecTask(t, h)

	if rec, _ := do(t, h, "POST", "/api/v1/notes/"+id+"/executions", ""); rec.Code != http.StatusCreated {
		t.Fatalf("first start: %d", rec.Code)
	}
	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/executions", "")
	if rec.Code != http.StatusConflict || errCode(t, resp) != "execution_open" {
		t.Fatalf("second start: %d %+v", rec.Code, resp)
	}
}

func TestExecutionStartOnNonTask(t *testing.T) {
	h := newServerFrozen(t)
	infoID, _ := createNote(t, h, `{"type":"info","title":"Info"}`)

	rec, resp := do(t, h, "POST", "/api/v1/notes/"+infoID+"/executions", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_execution" {
		t.Fatalf("start on info: %d %+v", rec.Code, resp)
	}
}

func TestExecutionEndLifecycle(t *testing.T) {
	h := newServerFrozen(t)
	id := createExecTask(t, h)
	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/executions", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("start: %d", rec.Code)
	}
	execID := extStr(t, resp, "id")

	// End with the outcome.
	rec, resp = do(t, h, "POST", "/api/v1/notes/"+id+"/executions/end",
		`{"status":"done","effort_min":45}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("end: %d %+v", rec.Code, resp)
	}
	if extStr(t, resp, "id") != execID || extStr(t, resp, "status") != "done" {
		t.Fatalf("end not applied: %+v", resp)
	}
	if resp["effort_min"] != float64(45) {
		t.Fatalf("effort not recorded: %+v", resp)
	}

	// A new session can start after the old one closed.
	rec, _ = do(t, h, "POST", "/api/v1/notes/"+id+"/executions", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("start after end: %d", rec.Code)
	}
}

func TestExecutionEndNoOpenSession(t *testing.T) {
	h := newServerFrozen(t)
	id := createExecTask(t, h)

	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/executions/end",
		`{"status":"done","effort_min":0}`)
	if rec.Code != http.StatusConflict || errCode(t, resp) != "no_open_execution" {
		t.Fatalf("end without a session: %d %+v", rec.Code, resp)
	}
}

func TestExecutionEndInvalidOutcome(t *testing.T) {
	h := newServerFrozen(t)
	id := createExecTask(t, h)
	do(t, h, "POST", "/api/v1/notes/"+id+"/executions", "")

	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/executions/end",
		`{"status":"paused","effort_min":0}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_execution" {
		t.Fatalf("bogus outcome: %d %+v", rec.Code, resp)
	}
}

func TestExecutionDeferAndReopen(t *testing.T) {
	h := newServerFrozen(t)
	id := createExecTask(t, h)
	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/executions", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("start: %d", rec.Code)
	}
	execID := extStr(t, resp, "id")

	rec, resp = do(t, h, "POST", "/api/v1/notes/"+id+"/executions/end",
		`{"status":"deferred","effort_min":20}`)
	if rec.Code != http.StatusOK || extStr(t, resp, "status") != "deferred" {
		t.Fatalf("defer: %d %+v", rec.Code, resp)
	}

	rec, resp = do(t, h, "POST", "/api/v1/executions/"+execID+"/reopen", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("reopen: %d %+v", rec.Code, resp)
	}
	if extStr(t, resp, "status") != "open" {
		t.Fatalf("reopen must return to open: %+v", resp)
	}
}

func TestExecutionReopenTerminalRejected(t *testing.T) {
	h := newServerFrozen(t)
	id := createExecTask(t, h)
	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/executions", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("start: %d", rec.Code)
	}
	execID := extStr(t, resp, "id")
	do(t, h, "POST", "/api/v1/notes/"+id+"/executions/end", `{"status":"done","effort_min":10}`)

	rec, resp = do(t, h, "POST", "/api/v1/executions/"+execID+"/reopen", "")
	if rec.Code != http.StatusConflict || errCode(t, resp) != "execution_terminal" {
		t.Fatalf("reopen done: %d %+v", rec.Code, resp)
	}
}

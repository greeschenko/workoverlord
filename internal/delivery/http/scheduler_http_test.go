package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestNowEndpoint(t *testing.T) {
	h := newServer(t)
	highest, _ := createNote(t, h, `{"type":"task","title":"High","task":{"importance":5,"status":"pending"}}`)
	createNote(t, h, `{"type":"task","title":"Low","task":{"importance":1,"status":"pending"}}`)
	doneID, _ := createNote(t, h, `{"type":"task","title":"Done","task":{"importance":5,"status":"done"}}`)

	rec, resp := do(t, h, "GET", "/api/v1/now", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	cands, ok := resp["candidates"].([]any)
	if !ok || len(cands) != 2 {
		t.Fatalf("expected 2 candidates, got %+v", resp["candidates"])
	}
	first := cands[0].(map[string]any)
	if first["note"].(map[string]any)["id"] != highest {
		t.Fatalf("highest-importance task must rank first: %+v", first)
	}
	reasons, _ := first["reasons"].([]any)
	if len(reasons) == 0 {
		t.Fatalf("every candidate must carry a reason, got %+v", first)
	}
	excl, ok := resp["excluded"].([]any)
	if !ok || len(excl) != 1 {
		t.Fatalf("done task must be excluded, got %+v", resp["excluded"])
	}
	ex := excl[0].(map[string]any)
	if ex["note"].(map[string]any)["id"] != doneID || ex["reason"] != "not_actionable" {
		t.Fatalf("expected not_actionable exclusion, got %+v", ex)
	}
}

func TestNowLimitQuery(t *testing.T) {
	h := newServer(t)
	high, _ := createNote(t, h, `{"type":"task","title":"A","task":{"importance":5,"status":"pending"}}`)
	createNote(t, h, `{"type":"task","title":"B","task":{"importance":4,"status":"pending"}}`)
	createNote(t, h, `{"type":"task","title":"C","task":{"importance":3,"status":"pending"}}`)

	_, resp := do(t, h, "GET", "/api/v1/now?limit=1", "")
	cands, _ := resp["candidates"].([]any)
	if len(cands) != 1 {
		t.Fatalf("limit=1 must cap the set, got %d", len(cands))
	}
	if cands[0].(map[string]any)["note"].(map[string]any)["id"] != high {
		t.Fatalf("top candidate must be the importance-5 task")
	}
}

func TestNowTagsQuery(t *testing.T) {
	h := newServer(t)
	work, _ := createNote(t, h, `{"type":"task","title":"Work","tags":["work","backend"],"task":{"importance":5,"status":"pending"}}`)
	createNote(t, h, `{"type":"task","title":"Personal","tags":["personal"],"task":{"importance":5,"status":"pending"}}`)

	_, resp := do(t, h, "GET", "/api/v1/now?tags=work,backend", "")
	cands, _ := resp["candidates"].([]any)
	if len(cands) != 1 || cands[0].(map[string]any)["note"].(map[string]any)["id"] != work {
		t.Fatalf("tags filter must leave only the matching task: %+v", cands)
	}
	if len(resp["excluded"].([]any)) != 1 {
		t.Fatalf("non-matching task must be excluded")
	}
}

func TestNowAvailableMinutesQuery(t *testing.T) {
	h := newServer(t)
	fits, _ := createNote(t, h, `{"type":"task","title":"Fits","task":{"importance":3,"status":"pending","effort_min":30}}`)
	createNote(t, h, `{"type":"task","title":"Big","task":{"importance":3,"status":"pending","effort_min":240}}`)

	_, resp := do(t, h, "GET", "/api/v1/now?available_minutes=60", "")
	cands, _ := resp["candidates"].([]any)
	if cands[0].(map[string]any)["note"].(map[string]any)["id"] != fits {
		t.Fatalf("task fitting the window must rank first")
	}
	found := false
	for _, r := range cands[0].(map[string]any)["reasons"].([]any) {
		if r == "effort_fit" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected effort_fit reason: %+v", cands[0])
	}
}

func TestNowEmpty(t *testing.T) {
	h := newServer(t)
	rec, _ := do(t, h, "GET", "/api/v1/now", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"candidates":[]`) {
		t.Fatalf("empty now set must serialize as [], got %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"excluded":[]`) {
		t.Fatalf("empty exclusions must serialize as [], got %s", rec.Body.String())
	}
}

func TestNowBadQuery(t *testing.T) {
	h := newServer(t)
	for _, path := range []string{"/api/v1/now?limit=abc", "/api/v1/now?available_minutes=-5"} {
		rec, resp := do(t, h, "GET", path, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", path, rec.Code)
		}
		if code := errCode(t, resp); code != "bad_request" {
			t.Fatalf("%s: expected bad_request, got %q", path, code)
		}
	}
}

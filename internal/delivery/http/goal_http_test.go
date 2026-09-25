package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func seedGoalAndTask(t *testing.T, h http.Handler) (goalID, taskID string) {
	t.Helper()
	goalID, _ = createNote(t, h, `{"type":"goal","title":"Learn Go"}`)
	taskID, _ = createNote(t, h, `{"type":"task","title":"Read docs","task":{"importance":5,"status":"pending"}}`)
	rec, resp := do(t, h, "PUT", "/api/v1/relations",
		fmt.Sprintf(`{"from":%q,"to":%q,"kind":"part_of"}`, taskID, goalID))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("seed relation: %d %+v", rec.Code, resp)
	}
	return goalID, taskID
}

func TestGoalNextEndpoint(t *testing.T) {
	h := newServer(t)
	goalID, taskID := seedGoalAndTask(t, h)

	rec, resp := do(t, h, "GET", "/api/v1/goals/"+goalID+"/next", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	if resp["goal"].(map[string]any)["id"] != goalID {
		t.Fatalf("response must carry the goal: %+v", resp["goal"])
	}
	if resp["generated_at"] == nil {
		t.Fatalf("response must carry generated_at: %+v", resp)
	}
	cands, ok := resp["candidates"].([]any)
	if !ok || len(cands) != 1 {
		t.Fatalf("expected 1 candidate, got %+v", resp["candidates"])
	}
	if cands[0].(map[string]any)["note"].(map[string]any)["id"] != taskID {
		t.Fatalf("the goal's actionable descendant must be the next action: %+v", cands[0])
	}
	if len(cands[0].(map[string]any)["reasons"].([]any)) == 0 {
		t.Fatalf("every candidate must carry a reason: %+v", cands[0])
	}
	if excl, ok := resp["excluded"].([]any); !ok || len(excl) != 0 {
		t.Fatalf("no exclusions expected, got %+v", resp["excluded"])
	}
}

func TestGoalNextIgnoresUnrelatedTasks(t *testing.T) {
	h := newServer(t)
	goalID, _ := seedGoalAndTask(t, h)
	otherID, _ := createNote(t, h, `{"type":"task","title":"Unrelated","task":{"importance":5,"status":"pending"}}`)

	_, resp := do(t, h, "GET", "/api/v1/goals/"+goalID+"/next", "")
	cands, _ := resp["candidates"].([]any)
	for _, c := range cands {
		if c.(map[string]any)["note"].(map[string]any)["id"] == otherID {
			t.Fatalf("unrelated task must not rank for the goal: %+v", cands)
		}
	}
}

func TestGoalNextCapQuery(t *testing.T) {
	h := newServer(t)
	goalID, _ := createNote(t, h, `{"type":"goal","title":"Many"}`)
	topID, _ := createNote(t, h, `{"type":"task","title":"Top","task":{"importance":5,"status":"pending"}}`)
	midID, _ := createNote(t, h, `{"type":"task","title":"Second","task":{"importance":4,"status":"pending"}}`)
	lowID, _ := createNote(t, h, `{"type":"task","title":"Third","task":{"importance":3,"status":"pending"}}`)
	for _, id := range []string{topID, midID, lowID} {
		rec, resp := do(t, h, "PUT", "/api/v1/relations",
			fmt.Sprintf(`{"from":%q,"to":%q,"kind":"part_of"}`, id, goalID))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("seed relation: %d %+v", rec.Code, resp)
		}
	}

	_, resp := do(t, h, "GET", "/api/v1/goals/"+goalID+"/next?limit=2", "")
	cands, _ := resp["candidates"].([]any)
	if len(cands) != 2 {
		t.Fatalf("limit=2 must cap the projection, got %d", len(cands))
	}
	if cands[0].(map[string]any)["note"].(map[string]any)["id"] != topID {
		t.Fatalf("best next action must rank first: %+v", cands)
	}
}

func TestGoalNextErrors(t *testing.T) {
	h := newServer(t)
	goalID, _ := createNote(t, h, `{"type":"goal","title":"G"}`)
	taskID, _ := createNote(t, h, `{"type":"task","title":"T","task":{"status":"pending","importance":3}}`)

	// Missing goal.
	rec, resp := do(t, h, "GET", "/api/v1/goals/nope/next", "")
	if rec.Code != http.StatusNotFound || errCode(t, resp) != "not_found" {
		t.Fatalf("missing goal: %d %+v", rec.Code, resp)
	}
	// Deleted goal.
	rec, _ = do(t, h, "DELETE", "/api/v1/notes/"+goalID, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete goal: %d", rec.Code)
	}
	rec, resp = do(t, h, "GET", "/api/v1/goals/"+goalID+"/next", "")
	if rec.Code != http.StatusConflict || errCode(t, resp) != "note_deleted" {
		t.Fatalf("deleted goal: %d %+v", rec.Code, resp)
	}
	// Non-goal note.
	rec, resp = do(t, h, "GET", "/api/v1/goals/"+taskID+"/next", "")
	if rec.Code != http.StatusConflict || errCode(t, resp) != "not_goal" {
		t.Fatalf("non-goal: %d %+v", rec.Code, resp)
	}
	// Bad limit.
	rec, resp = do(t, h, "GET", "/api/v1/goals/"+goalID+"/next?limit=abc", "")
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "bad_request" {
		t.Fatalf("bad limit: %d %+v", rec.Code, resp)
	}
}

func TestGoalNextEmptyProjectionSerializesAsArrays(t *testing.T) {
	h := newServer(t)
	goalID, _ := createNote(t, h, `{"type":"goal","title":"Empty"}`)
	doneID, _ := createNote(t, h, `{"type":"task","title":"Done","task":{"importance":5,"status":"done"}}`)
	do(t, h, "PUT", "/api/v1/relations",
		fmt.Sprintf(`{"from":%q,"to":%q,"kind":"part_of"}`, doneID, goalID))

	rec, resp := do(t, h, "GET", "/api/v1/goals/"+goalID+"/next", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"candidates":[]`) {
		t.Fatalf("empty projection must serialize candidates as [], got %s", rec.Body.String())
	}
	// The done descendant is still in the goal's lineage: it must be excluded
	// with a reason, never silently dropped.
	excl, _ := resp["excluded"].([]any)
	if len(excl) != 1 {
		t.Fatalf("done lineage task must be excluded: %+v", resp["excluded"])
	}
	if excl[0].(map[string]any)["reason"] != "not_actionable" {
		t.Fatalf("expected not_actionable exclusion: %+v", excl[0])
	}
}

func TestGoalNextNoLineageSerializesAsArrays(t *testing.T) {
	h := newServer(t)
	goalID, _ := createNote(t, h, `{"type":"goal","title":"Orphan"}`)

	rec, _ := do(t, h, "GET", "/api/v1/goals/"+goalID+"/next", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"candidates":[]`) {
		t.Fatalf("orphan goal must serialize candidates as [], got %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"excluded":[]`) {
		t.Fatalf("orphan goal must serialize excluded as [], got %s", rec.Body.String())
	}
}

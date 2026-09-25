package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"workoverlord/internal/application"
	"workoverlord/internal/storage/memory"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	return NewHandler(application.New(memory.New(), memory.NewBlobStore()))
}

func do(t *testing.T, h http.Handler, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Body.Len() == 0 {
		return rec, nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("response is not JSON: %s", rec.Body.String())
	}
	return rec, parsed
}

func errCode(t *testing.T, resp map[string]any) string {
	t.Helper()
	obj, _ := resp["error"].(map[string]any)
	code, _ := obj["code"].(string)
	return code
}

func createNote(t *testing.T, h http.Handler, body string) (string, map[string]any) {
	t.Helper()
	rec, resp := do(t, h, "POST", "/api/v1/notes", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, body)
	}
	id, _ := resp["id"].(string)
	if id == "" {
		t.Fatalf("create must return an id")
	}
	return id, resp
}

func TestHealthz(t *testing.T) {
	h := newServer(t)
	rec, resp := do(t, h, "GET", "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status: %d", rec.Code)
	}
	if resp["status"] != "ok" {
		t.Fatalf("healthz body: %+v", resp)
	}
}

func TestCreateAndGetNote(t *testing.T) {
	h := newServer(t)
	id, resp := createNote(t, h, `{"type":"info","title":"Capture an idea","tags":["ideas"]}`)
	if resp["type"] != "info" || resp["title"] != "Capture an idea" || resp["privacy"] != "public" {
		t.Fatalf("create response: %+v", resp)
	}
	rec, got := do(t, h, "GET", "/api/v1/notes/"+id, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status: %d", rec.Code)
	}
	if got["id"] != id {
		t.Fatalf("get response: %+v", got)
	}
}

func TestCreateValidation(t *testing.T) {
	h := newServer(t)
	rec, resp := do(t, h, "POST", "/api/v1/notes", `{"type":"bogus","title":"x"}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_note_type" {
		t.Fatalf("bad type: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "POST", "/api/v1/notes", `{"type":"info","title":"  "}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "empty_title" {
		t.Fatalf("empty title: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "POST", "/api/v1/notes", `{"type":"info","title":"x","task":{"status":"pending","importance":3}}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_task" {
		t.Fatalf("task on info: %d %+v", rec.Code, resp)
	}
	// Malformed JSON.
	rec, resp = do(t, h, "POST", "/api/v1/notes", `{not json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed json: %d %+v", rec.Code, resp)
	}
}

func TestGetNoteMissing(t *testing.T) {
	h := newServer(t)
	rec, resp := do(t, h, "GET", "/api/v1/notes/nope", "")
	if rec.Code != http.StatusNotFound || errCode(t, resp) != "not_found" {
		t.Fatalf("missing note: %d %+v", rec.Code, resp)
	}
}

func TestUpdateNote(t *testing.T) {
	h := newServer(t)
	id, _ := createNote(t, h, `{"type":"info","title":"Before"}`)
	rec, resp := do(t, h, "PATCH", "/api/v1/notes/"+id, `{"title":"After","body":"some body"}`)
	if rec.Code != http.StatusOK || resp["title"] != "After" {
		t.Fatalf("update: %d %+v", rec.Code, resp)
	}
	// Invalid privacy scope.
	rec, resp = do(t, h, "PATCH", "/api/v1/notes/"+id, `{"privacy":"public-extreme"}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_privacy" {
		t.Fatalf("invalid privacy: %d %+v", rec.Code, resp)
	}
}

func TestPromoteNote(t *testing.T) {
	h := newServer(t)
	id, _ := createNote(t, h, `{"type":"info","title":"Idea"}`)
	rec, resp := do(t, h, "POST", "/api/v1/notes/"+id+"/promote", `{"importance":4,"effort_min":30}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("promote: %d %+v", rec.Code, resp)
	}
	task, _ := resp["task"].(map[string]any)
	if resp["type"] != "task" || task["importance"] != float64(4) || task["effort_min"] != float64(30) {
		t.Fatalf("promote response: %+v", resp)
	}
	rec, resp = do(t, h, "POST", "/api/v1/notes/"+id+"/promote", `{}`)
	if rec.Code != http.StatusConflict || errCode(t, resp) != "already_actionable" {
		t.Fatalf("double promote: %d %+v", rec.Code, resp)
	}
}

func TestDemoteBlockedByChild(t *testing.T) {
	h := newServer(t)
	parent, _ := createNote(t, h, `{"type":"task","title":"Parent"}`)
	child, _ := createNote(t, h, `{"type":"info","title":"Child"}`)
	rec, resp := do(t, h, "PUT", "/api/v1/relations",
		fmt.Sprintf(`{"from":%q,"to":%q,"kind":"part_of"}`, child, parent))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("add relation: %d %+v", rec.Code, resp)
	}
	rec, resp = do(t, h, "POST", "/api/v1/notes/"+parent+"/demote", "")
	if rec.Code != http.StatusConflict || errCode(t, resp) != "demote_blocked" {
		t.Fatalf("demote blocked: %d %+v", rec.Code, resp)
	}
}

func TestDeleteNote(t *testing.T) {
	h := newServer(t)
	id, _ := createNote(t, h, `{"type":"info","title":"Doomed"}`)
	rec, _ := do(t, h, "DELETE", "/api/v1/notes/"+id, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	// Soft-deleted notes are still retrievable (flagged), but not actionable.
	rec, resp := do(t, h, "GET", "/api/v1/notes/"+id, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get deleted: %d", rec.Code)
	}
	if resp["deleted_at"] == nil {
		t.Fatalf("deleted note must expose deleted_at")
	}
	rec, resp = do(t, h, "POST", "/api/v1/notes/"+id+"/promote", `{}`)
	if rec.Code != http.StatusConflict || errCode(t, resp) != "note_deleted" {
		t.Fatalf("promote deleted: %d %+v", rec.Code, resp)
	}
	// Missing delete.
	rec, resp = do(t, h, "DELETE", "/api/v1/notes/nope", "")
	if rec.Code != http.StatusNotFound || errCode(t, resp) != "not_found" {
		t.Fatalf("delete missing: %d %+v", rec.Code, resp)
	}
}

func TestRelationErrors(t *testing.T) {
	h := newServer(t)
	a, _ := createNote(t, h, `{"type":"task","title":"A"}`)
	b, _ := createNote(t, h, `{"type":"task","title":"B"}`)
	c, _ := createNote(t, h, `{"type":"task","title":"C"}`)

	put := func(body string) (*httptest.ResponseRecorder, map[string]any) {
		return do(t, h, "PUT", "/api/v1/relations", body)
	}

	// Self relation.
	if rec, resp := put(fmt.Sprintf(`{"from":%q,"to":%q,"kind":"depends_on"}`, a, a)); rec.Code != http.StatusConflict || errCode(t, resp) != "self_relation" {
		t.Fatalf("self: %d %+v", rec.Code, resp)
	}
	// Missing endpoint.
	if rec, resp := put(fmt.Sprintf(`{"from":%q,"to":%q,"kind":"depends_on"}`, a, "nope")); rec.Code != http.StatusNotFound {
		t.Fatalf("missing endpoint: %d %+v", rec.Code, resp)
	}
	// Chain a->b, b->c, then c->a is a cycle.
	if rec, _ := put(fmt.Sprintf(`{"from":%q,"to":%q,"kind":"depends_on"}`, a, b)); rec.Code != http.StatusNoContent {
		t.Fatalf("add a->b: %d", rec.Code)
	}
	if rec, _ := put(fmt.Sprintf(`{"from":%q,"to":%q,"kind":"depends_on"}`, b, c)); rec.Code != http.StatusNoContent {
		t.Fatalf("add b->c: %d", rec.Code)
	}
	if rec, resp := put(fmt.Sprintf(`{"from":%q,"to":%q,"kind":"depends_on"}`, c, a)); rec.Code != http.StatusConflict || errCode(t, resp) != "cycle" {
		t.Fatalf("cycle: %d %+v", rec.Code, resp)
	}
	// Duplicate.
	if rec, resp := put(fmt.Sprintf(`{"from":%q,"to":%q,"kind":"depends_on"}`, a, b)); rec.Code != http.StatusConflict || errCode(t, resp) != "duplicate_relation" {
		t.Fatalf("duplicate: %d %+v", rec.Code, resp)
	}

	// Remove, then remove again (idempotent).
	del := func() *httptest.ResponseRecorder {
		rec, _ := do(t, h, "DELETE", "/api/v1/relations?from="+a+"&to="+b+"&kind=depends_on", "")
		return rec
	}
	if rec := del(); rec.Code != http.StatusNoContent {
		t.Fatalf("delete relation: %d", rec.Code)
	}
	if rec := del(); rec.Code != http.StatusNoContent {
		t.Fatalf("delete relation again (idempotent): %d", rec.Code)
	}
}

func TestGraphEndpoints(t *testing.T) {
	h := newServer(t)
	root, _ := createNote(t, h, `{"type":"plan","title":"Root"}`)
	l1, _ := createNote(t, h, `{"type":"task","title":"Leaf 1"}`)
	l2, _ := createNote(t, h, `{"type":"task","title":"Leaf 2"}`)
	kid, _ := createNote(t, h, `{"type":"task","title":"Kid"}`)

	put := func(from, to, kind string) {
		rec, resp := do(t, h, "PUT", "/api/v1/relations",
			fmt.Sprintf(`{"from":%q,"to":%q,"kind":%q}`, from, to, kind))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("add %s->%s: %d %+v", from, to, rec.Code, resp)
		}
	}
	put(l1, root, "part_of")
	put(l2, root, "part_of")
	put(kid, l1, "part_of")

	// Depth 1: root + its two children, no grandchild.
	_, g1 := do(t, h, "GET", "/api/v1/notes/"+root+"/graph?depth=1", "")
	nodes := g1["nodes"].([]any)
	if len(nodes) != 3 {
		t.Fatalf("depth 1 nodes: %d", len(nodes))
	}

	// Depth 2 reaches the grandchild.
	_, g2 := do(t, h, "GET", "/api/v1/notes/"+root+"/graph?depth=2", "")
	if len(g2["nodes"].([]any)) != 4 {
		t.Fatalf("depth 2 nodes: %d", len(g2["nodes"].([]any)))
	}

	// Kind filter on traversal.
	_, g3 := do(t, h, "GET", "/api/v1/notes/"+root+"/graph?depth=2&kinds=related_to", "")
	if len(g3["nodes"].([]any)) != 1 {
		t.Fatalf("related_to filter must isolate the root: %d", len(g3["nodes"].([]any)))
	}
}

func TestStructuralEndpoints(t *testing.T) {
	h := newServer(t)
	root, _ := createNote(t, h, `{"type":"plan","title":"Root"}`)
	c1, _ := createNote(t, h, `{"type":"task","title":"C1"}`)
	c2, _ := createNote(t, h, `{"type":"task","title":"C2"}`)
	back, _ := createNote(t, h, `{"type":"info","title":"Back"}`)

	put := func(from, to, kind string) {
		rec, resp := do(t, h, "PUT", "/api/v1/relations",
			fmt.Sprintf(`{"from":%q,"to":%q,"kind":%q}`, from, to, kind))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("add: %d %+v", rec.Code, resp)
		}
	}
	put(c1, root, "part_of")
	put(c2, root, "part_of")
	put(back, c1, "related_to")

	// Roots: root is parentless; back has no parent either.
	_, roots := do(t, h, "GET", "/api/v1/notes/roots", "")
	if len(roots["nodes"].([]any)) != 2 {
		t.Fatalf("roots: %+v", roots)
	}

	// Children of root.
	_, kids := do(t, h, "GET", "/api/v1/notes/"+root+"/children", "")
	if len(kids["nodes"].([]any)) != 2 {
		t.Fatalf("children: %+v", kids)
	}

	// Parents of c1.
	_, parents := do(t, h, "GET", "/api/v1/notes/"+c1+"/parents", "")
	if len(parents["nodes"].([]any)) != 1 {
		t.Fatalf("parents: %+v", parents)
	}

	// Backlinks of c1: only `back` (related_to points at c1).
	_, bkl := do(t, h, "GET", "/api/v1/notes/"+c1+"/backlinks", "")
	if len(bkl["backlinks"].([]any)) != 1 {
		t.Fatalf("backlinks: %+v", bkl)
	}
}

func TestListNotesWithFilters(t *testing.T) {
	h := newServer(t)
	createNote(t, h, `{"type":"info","title":"Info","tags":["tag-a"]}`)
	createNote(t, h, `{"type":"task","title":"Task","tags":["tag-a"]}`)
	createNote(t, h, `{"type":"task","title":"Done task","tags":["tag-b"]}`)

	_, all := do(t, h, "GET", "/api/v1/notes", "")
	if len(all["notes"].([]any)) != 3 {
		t.Fatalf("all notes: %+v", all)
	}
	_, tasks := do(t, h, "GET", "/api/v1/notes?type=task", "")
	if len(tasks["notes"].([]any)) != 2 {
		t.Fatalf("type filter: %+v", tasks)
	}
	_, tagged := do(t, h, "GET", "/api/v1/notes?tag=tag-a", "")
	if len(tagged["notes"].([]any)) != 2 {
		t.Fatalf("tag filter: %+v", tagged)
	}
}

func TestListNotesEmptyStoreSerializesAsArray(t *testing.T) {
	// An empty list must serialize as [] — never null — so clients can
	// iterate unconditionally. (The sqlite adapter is guarded by the
	// storetest conformance suite; this pins the JSON shape at the edge.)
	h := newServer(t)
	rec, resp := do(t, h, "GET", "/api/v1/notes", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d", rec.Code)
	}
	if notes, ok := resp["notes"].([]any); !ok || len(notes) != 0 {
		t.Fatalf("empty notes list must be a JSON array, got %+v", resp)
	}
}

func TestListNotesMultiStatus(t *testing.T) {
	h := newServer(t)
	createNote(t, h, `{"type":"task","title":"Pending","task":{"status":"pending","importance":3}}`)
	createNote(t, h, `{"type":"task","title":"Done","task":{"status":"done","importance":3}}`)
	createNote(t, h, `{"type":"task","title":"Cancelled","task":{"status":"cancelled","importance":3}}`)
	createNote(t, h, `{"type":"info","title":"Just info"}`)

	// Repeated ?status= params act as OR and must exclude other statuses
	// and non-task notes.
	_, both := do(t, h, "GET", "/api/v1/notes?status=pending&status=done", "")
	if len(both["notes"].([]any)) != 2 {
		t.Fatalf("multi-status OR: %+v", both)
	}
	_, done := do(t, h, "GET", "/api/v1/notes?status=done", "")
	if len(done["notes"].([]any)) != 1 {
		t.Fatalf("single status: %+v", done)
	}
}

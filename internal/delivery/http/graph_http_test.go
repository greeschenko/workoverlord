package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func getJSON(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func putJSON(t *testing.T, h http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func postJSON(t *testing.T, h http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGraphSnapshotEndpoint(t *testing.T) {
	h := newAttachmentServer(t)
	noteA, _ := createNote(t, h, `{"type":"info","title":"Map root"}`)
	noteB, _ := createNote(t, h, `{"type":"task","title":"First child"}`)

	// Link the child under the root so the snapshot has a relation too.
	req := httptest.NewRequest(http.MethodPut, "/api/v1/relations", bytes.NewReader(
		[]byte(`{"from":"`+noteB+`","to":"`+noteA+`","kind":"part_of"}`)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent && rec.Code != http.StatusOK {
		t.Fatalf("add relation: %d %s", rec.Code, rec.Body.String())
	}

	got := getJSON(t, h, "/api/v1/graph")
	if got.Code != http.StatusOK {
		t.Fatalf("graph: %d %s", got.Code, got.Body.String())
	}
	body := parseJSONBody(t, got)
	for _, key := range []string{"notes", "relations", "attachments", "attachment_links", "canvas_nodes"} {
		if _, ok := body[key].([]any); !ok {
			t.Fatalf("%s must be a JSON array (never null): %s", key, got.Body.String())
		}
	}
	if len(body["notes"].([]any)) != 2 {
		t.Fatalf("expected 2 notes, got %v", body["notes"])
	}
	if len(body["relations"].([]any)) != 1 {
		t.Fatalf("expected 1 relation, got %v", body["relations"])
	}
	etag, _ := body["etag"].(string)
	if etag == "" {
		t.Fatalf("snapshot must carry an etag: %s", got.Body.String())
	}

	// A write changes the etag.
	_, _ = createNote(t, h, `{"type":"info","title":"Another"}`)
	again := parseJSONBody(t, getJSON(t, h, "/api/v1/graph"))
	if again["etag"] == etag {
		t.Fatalf("etag must change after a write: %v", again["etag"])
	}
}

func TestCanvasNodeEndpoints(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Canvas node"}`)

	put := putJSON(t, h, "/api/v1/canvas/nodes", map[string]any{
		"nodes": []map[string]any{
			{"kind": "note", "id": noteID, "x": 12.5, "y": -7.25, "pinned": true},
		},
	})
	if put.Code != http.StatusNoContent {
		t.Fatalf("put canvas: %d %s", put.Code, put.Body.String())
	}

	got := getJSON(t, h, "/api/v1/canvas/nodes")
	if got.Code != http.StatusOK {
		t.Fatalf("get canvas: %d %s", got.Code, got.Body.String())
	}
	var body struct {
		Nodes []struct {
			Kind   string  `json:"kind"`
			ID     string  `json:"id"`
			X      float64 `json:"x"`
			Y      float64 `json:"y"`
			Pinned bool    `json:"pinned"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatalf("canvas response is not a node list: %s", got.Body.String())
	}
	nodes := body.Nodes
	if len(nodes) != 1 || nodes[0].Kind != "note" || nodes[0].ID != noteID ||
		nodes[0].X != 12.5 || nodes[0].Y != -7.25 || !nodes[0].Pinned {
		t.Fatalf("position not roundtripped: %+v", nodes)
	}

	// Unknown kinds are rejected with the stable code.
	bad := putJSON(t, h, "/api/v1/canvas/nodes", map[string]any{
		"nodes": []map[string]any{{"kind": "bogus", "id": "x", "x": 0, "y": 0}},
	})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid kind: %d %s", bad.Code, bad.Body.String())
	}
	if code := errCode(t, parseJSONBody(t, bad)); code != "invalid_canvas_node" {
		t.Fatalf("expected invalid_canvas_node, got %q", code)
	}
}

func TestAttachmentLinkEndpoints(t *testing.T) {
	h := newAttachmentServer(t)
	owner, _ := createNote(t, h, `{"type":"info","title":"Owner"}`)
	reuser, _ := createNote(t, h, `{"type":"info","title":"Reuser"}`)

	up := uploadFile(t, h, owner, "clip.mp4", "video/mp4", []byte("raw-video"))
	if up.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", up.Code, up.Body.String())
	}
	attID, _ := parseJSONBody(t, up)["id"].(string)
	if attID == "" {
		t.Fatalf("upload response has no id: %s", up.Body.String())
	}

	link := postJSON(t, h, "/api/v1/attachments/"+attID+"/links", map[string]any{"note_id": reuser})
	if link.Code != http.StatusNoContent {
		t.Fatalf("link: %d %s", link.Code, link.Body.String())
	}

	// The reusing note now lists the attachment.
	list := getJSON(t, h, "/api/v1/notes/"+reuser+"/attachments")
	if list.Code != http.StatusOK {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	var listBody struct {
		Attachments []map[string]any `json:"attachments"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("attachments response: %s", list.Body.String())
	}
	if len(listBody.Attachments) != 1 || listBody.Attachments[0]["id"] != attID {
		t.Fatalf("linked attachment not listed: %s", list.Body.String())
	}

	// Missing endpoints are 404s.
	miss := postJSON(t, h, "/api/v1/attachments/"+attID+"/links", map[string]any{"note_id": "nope"})
	if miss.Code != http.StatusNotFound {
		t.Fatalf("missing note: %d %s", miss.Code, miss.Body.String())
	}

	// Unlink removes the reuse edge, idempotently.
	for i := 0; i < 2; i++ {
		del := httptest.NewRequest(http.MethodDelete, "/api/v1/attachments/"+attID+"/links/"+reuser, nil)
		drec := httptest.NewRecorder()
		h.ServeHTTP(drec, del)
		if drec.Code != http.StatusNoContent {
			t.Fatalf("unlink #%d: %d %s", i, drec.Code, drec.Body.String())
		}
	}
	list = getJSON(t, h, "/api/v1/notes/"+reuser+"/attachments")
	var after struct {
		Attachments []map[string]any `json:"attachments"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &after)
	if len(after.Attachments) != 0 {
		t.Fatalf("unlinked note must not list the attachment: %s", list.Body.String())
	}
}

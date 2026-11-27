package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func putNoteType(t *testing.T, h http.Handler, id, noteType string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"type": noteType})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/notes/"+id+"/type", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestConvertNoteTypeEndpoint(t *testing.T) {
	h := newAttachmentServer(t)
	id, _ := createNote(t, h, `{"type":"info","title":"Convert me"}`)

	rec := putNoteType(t, h, id, "goal")
	if rec.Code != http.StatusOK {
		t.Fatalf("convert: %d %s", rec.Code, rec.Body.String())
	}
	if got, _ := parseJSONBody(t, rec)["type"].(string); got != "goal" {
		t.Fatalf("type not converted: %s", rec.Body.String())
	}

	if rec := putNoteType(t, h, id, "bogus"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid type: %d %s", rec.Code, rec.Body.String())
	}
	if rec := putNoteType(t, h, "missing", "goal"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing note: %d %s", rec.Code, rec.Body.String())
	}
}

func TestConvertTaskTypeEndpointGuarded(t *testing.T) {
	h := newAttachmentServer(t)
	parent, _ := createNote(t, h, `{"type":"task","title":"Parent"}`)
	child, _ := createNote(t, h, `{"type":"info","title":"Child"}`)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/relations", bytes.NewReader(
		[]byte(`{"from":"`+child+`","to":"`+parent+`","kind":"part_of"}`)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("add relation: %d %s", rec.Code, rec.Body.String())
	}

	out := putNoteType(t, h, parent, "info")
	if out.Code != http.StatusConflict {
		t.Fatalf("guarded conversion: %d %s", out.Code, out.Body.String())
	}
	if code := errCode(t, parseJSONBody(t, out)); code != "demote_blocked" {
		t.Fatalf("expected demote_blocked, got %q", code)
	}
}

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRestoreNoteEndpoint(t *testing.T) {
	h := newAttachmentServer(t)
	id, _ := createNote(t, h, `{"type":"info","title":"Undo me"}`)

	del := httptest.NewRequest(http.MethodDelete, "/api/v1/notes/"+id, nil)
	drec := httptest.NewRecorder()
	h.ServeHTTP(drec, del)
	if drec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", drec.Code, drec.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/notes/"+id+"/restore", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}
	body := parseJSONBody(t, rec)
	if _, deleted := body["deleted_at"]; deleted {
		t.Fatalf("restored note must not carry deleted_at: %s", rec.Body.String())
	}
	if body["id"] != id {
		t.Fatalf("restore must return the same note: %s", rec.Body.String())
	}

	// The note is live again for reads.
	get := httptest.NewRequest(http.MethodGet, "/api/v1/notes/"+id, nil)
	grec := httptest.NewRecorder()
	h.ServeHTTP(grec, get)
	if grec.Code != http.StatusOK {
		t.Fatalf("get after restore: %d %s", grec.Code, grec.Body.String())
	}

	miss := httptest.NewRequest(http.MethodPost, "/api/v1/notes/nope/restore", nil)
	mrec := httptest.NewRecorder()
	h.ServeHTTP(mrec, miss)
	if mrec.Code != http.StatusNotFound {
		t.Fatalf("missing restore: %d %s", mrec.Code, mrec.Body.String())
	}
}

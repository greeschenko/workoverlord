package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTrashHTTPListsAndRestores(t *testing.T) {
	h := newAttachmentServer(t)
	liveID, _ := createNote(t, h, `{"type":"info","title":"Live"}`)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Deleted note"}`)
	up := uploadFile(t, h, liveID, "trash.txt", "text/plain", []byte("trash me"))
	if up.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", up.Code, up.Body.String())
	}
	attID, _ := parseJSONBody(t, up)["id"].(string)

	if rec, _ := do(t, h, "DELETE", "/api/v1/notes/"+noteID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete note: %d", rec.Code)
	}
	if rec, _ := do(t, h, "DELETE", "/api/v1/attachments/"+attID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete attachment: %d", rec.Code)
	}

	rec, body := do(t, h, "GET", "/api/v1/trash", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("trash status: %d body=%s", rec.Code, rec.Body.String())
	}
	notes, _ := body["notes"].([]any)
	atts, _ := body["attachments"].([]any)
	if len(notes) != 1 || notes[0].(map[string]any)["id"] != noteID {
		t.Fatalf("trash notes: %+v", body["notes"])
	}
	if len(atts) != 1 {
		t.Fatalf("trash attachments: %+v", body["attachments"])
	}
	att := atts[0].(map[string]any)
	if att["id"] != attID || att["owner_title"] != "Live" || att["owner_deleted"] != false {
		t.Fatalf("trash attachment: %+v", att)
	}

	// Restore via the existing endpoints; Trash must clear.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/notes/"+noteID+"/restore", nil)
	rrec := httptest.NewRecorder()
	h.ServeHTTP(rrec, req)
	if rrec.Code != http.StatusOK {
		t.Fatalf("restore note: %d %s", rrec.Code, rrec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/attachments/"+attID+"/restore", nil)
	rrec = httptest.NewRecorder()
	h.ServeHTTP(rrec, req)
	if rrec.Code != http.StatusOK {
		t.Fatalf("restore attachment: %d %s", rrec.Code, rrec.Body.String())
	}
	_, body = do(t, h, "GET", "/api/v1/trash", "")
	if len(body["notes"].([]any)) != 0 || len(body["attachments"].([]any)) != 0 {
		t.Fatalf("trash after restore: %+v", body)
	}
}

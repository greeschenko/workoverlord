package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"workoverlord/internal/application"
	"workoverlord/internal/linkpreview"
	"workoverlord/internal/storage/memory"
)

var testPNG = []byte("\x89PNG\r\n\x1a\n" + "drawing-bytes")

func newRichServer(t *testing.T) http.Handler {
	t.Helper()
	return NewHandler(application.New(memory.New(), memory.NewBlobStore(),
		application.WithLinkPreviewer(linkpreview.Stub{})))
}

func TestCreateLinkAndPreview(t *testing.T) {
	h := newRichServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Links"}`)

	rec, resp := do(t, h, "POST", "/api/v1/notes/"+noteID+"/links", `{"url":"https://example.com/article"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create link: %d %s", rec.Code, rec.Body.String())
	}
	if resp["kind"] != "link" || resp["provider"] != "generic" {
		t.Fatalf("link response: %+v", resp)
	}
	if resp["preview_key"] == "" {
		t.Fatalf("preview key missing: %+v", resp)
	}
	id := resp["id"].(string)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+id+"/preview", nil)
	preview := httptest.NewRecorder()
	h.ServeHTTP(preview, req)
	if preview.Code != http.StatusOK || preview.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("preview: %d %q", preview.Code, preview.Header().Get("Content-Type"))
	}
	if !bytes.Equal(preview.Body.Bytes(), linkpreview.TinyPNG()) {
		t.Fatalf("preview bytes mismatch")
	}

	// Links have no content bytes.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+id+"/content", nil)
	content := httptest.NewRecorder()
	h.ServeHTTP(content, req)
	if content.Code != http.StatusBadRequest {
		t.Fatalf("link content status: %d %s", content.Code, content.Body.String())
	}

	refreshed, rresp := do(t, h, "POST", "/api/v1/attachments/"+id+"/refresh", "")
	if refreshed.Code != http.StatusOK || rresp["kind"] != "link" {
		t.Fatalf("refresh: %d %+v", refreshed.Code, rresp)
	}
}

func TestCreateLinkValidatesURL(t *testing.T) {
	h := newRichServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Links"}`)
	rec, resp := do(t, h, "POST", "/api/v1/notes/"+noteID+"/links", `{"url":"javascript:alert(1)"}`)
	if rec.Code != http.StatusBadRequest || errCode(t, resp) != "invalid_attachment" {
		t.Fatalf("bad url: %d %+v", rec.Code, resp)
	}
}

func multipartDrawing(t *testing.T, image []byte, source string) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("image", "drawing.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(image)
	if err := w.WriteField("source", source); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	return &buf, w.FormDataContentType()
}

func TestDrawingCreateUpdateAndSource(t *testing.T) {
	h := newRichServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Drawings"}`)

	body, contentType := multipartDrawing(t, testPNG, `{"version":1,"strokes":[]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/notes/"+noteID+"/drawings", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create drawing: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created["kind"] != "drawing" || created["source_mime"] != "application/json" {
		t.Fatalf("drawing response: %+v", created)
	}
	id := created["id"].(string)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+id+"/source", nil)
	src := httptest.NewRecorder()
	h.ServeHTTP(src, req)
	if src.Code != http.StatusOK || !strings.Contains(src.Body.String(), `"strokes"`) {
		t.Fatalf("source: %d %q", src.Code, src.Body.String())
	}

	body, contentType = multipartDrawing(t, testPNG, `{"version":1,"strokes":[{"color":"#000"}]}`)
	req = httptest.NewRequest(http.MethodPut, "/api/v1/attachments/"+id+"/drawing", body)
	req.Header.Set("Content-Type", contentType)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update drawing: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+id+"/content", nil)
	content := httptest.NewRecorder()
	h.ServeHTTP(content, req)
	if content.Code != http.StatusOK || !bytes.Equal(content.Body.Bytes(), testPNG) {
		t.Fatalf("drawing content: %d len=%d", content.Code, content.Body.Len())
	}
}

func TestDrawingRejectsNonPNG(t *testing.T) {
	h := newRichServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Drawings"}`)
	body, contentType := multipartDrawing(t, []byte("not a png"), `{"version":1}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/notes/"+noteID+"/drawings", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || errCode(t, parseJSONBody(t, rec)) != "invalid_attachment" {
		t.Fatalf("non-png: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDrawingSourceMissing(t *testing.T) {
	h := newRichServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/nope/source", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing source: %d", rec.Code)
	}
	_, _ = io.Copy(io.Discard, rec.Body)
}

func TestAttachmentDeleteAndRestore(t *testing.T) {
	h := newRichServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Restore"}`)
	rec := uploadFile(t, h, noteID, "file.txt", "text/plain", []byte("keep me"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	id := parseJSONBody(t, rec)["id"].(string)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/attachments/"+id, nil)
	del := httptest.NewRecorder()
	h.ServeHTTP(del, req)
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", del.Code, del.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/attachments/"+id+"/restore", nil)
	restore := httptest.NewRecorder()
	h.ServeHTTP(restore, req)
	if restore.Code != http.StatusOK {
		t.Fatalf("restore: %d %s", restore.Code, restore.Body.String())
	}
	var restored map[string]any
	_ = json.Unmarshal(restore.Body.Bytes(), &restored)
	if restored["deleted_at"] != nil {
		t.Fatalf("restored attachment still deleted: %+v", restored)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+id+"/content", nil)
	content := httptest.NewRecorder()
	h.ServeHTTP(content, req)
	if content.Code != http.StatusOK || content.Body.String() != "keep me" {
		t.Fatalf("restored content: %d %q", content.Code, content.Body.String())
	}
}

package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"workoverlord/internal/application"
	"workoverlord/internal/storage/memory"
)

func newAttachmentServer(t *testing.T, opts ...application.Option) http.Handler {
	t.Helper()
	return NewHandler(application.New(memory.New(), memory.NewBlobStore(), opts...))
}

// uploadFile posts a multipart file to POST /api/v1/notes/{noteID}/attachments.
func uploadFile(t *testing.T, h http.Handler, noteID, filename, contentType string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
	hdr.Set("Content-Type", contentType)
	pw, err := mw.CreatePart(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pw.Write(content); err != nil {
		t.Fatal(err)
	}
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/notes/"+noteID+"/attachments", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func parseJSONBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("response is not JSON: %s", rec.Body.String())
	}
	return out
}

func TestUploadAttachment(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Media"}`)

	rec := uploadFile(t, h, noteID, "photo.png", "image/png", []byte("PNGDATA"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status: %d body=%s", rec.Code, rec.Body.String())
	}
	body := parseJSONBody(t, rec)
	if body["filename"] != "photo.png" || body["mime"] != "image/png" ||
		body["size"] != float64(len("PNGDATA")) || body["note_id"] != noteID {
		t.Fatalf("upload response: %+v", body)
	}
	sum, _ := body["checksum"].(string)
	if len(sum) != 64 {
		t.Fatalf("checksum must be a 64-char hex digest, got %q", sum)
	}
	if body["privacy"] != "public" {
		t.Fatalf("privacy: %+v", body)
	}
}

func TestUploadKeepsNotePrivacy(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Private","privacy":"local-ai"}`)
	rec := uploadFile(t, h, noteID, "secret.mp4", "video/mp4", []byte("video"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	body := parseJSONBody(t, rec)
	if body["privacy"] != "local-ai" {
		t.Fatalf("attachment must inherit note privacy, got %+v", body)
	}
}

func TestUploadRejectsUnsafeFilename(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Safe"}`)
	// The multipart parser already strips directory components, but a dotfile
	// survives it: the domain guard must still reject it through delivery.
	rec := uploadFile(t, h, noteID, ".hidden.png", "image/png", []byte("x"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	if code := errCode(t, parseJSONBody(t, rec)); code != "unsafe_filename" {
		t.Fatalf("expected unsafe_filename code, got %q", code)
	}
}

func TestMultipartParserStripsPathComponents(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Safe"}`)
	rec := uploadFile(t, h, noteID, "../../etc/passwd.png", "image/png", []byte("x"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("parser must sanitize to a safe basename before the domain guard: %d %s", rec.Code, rec.Body.String())
	}
	if name := parseJSONBody(t, rec)["filename"]; name != "passwd.png" {
		t.Fatalf("expected sanitized basename, got %v", name)
	}
}

func TestUploadMissingNote(t *testing.T) {
	h := newAttachmentServer(t)
	rec := uploadFile(t, h, "nope", "x.png", "image/png", []byte("x"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status: %d", rec.Code)
	}
}

func TestUploadDeletedNote(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Doomed"}`)
	if rec, _ := do(t, h, "DELETE", "/api/v1/notes/"+noteID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete note first: %d", rec.Code)
	}
	rec := uploadFile(t, h, noteID, "x.png", "image/png", []byte("x"))
	if rec.Code != http.StatusConflict || errCode(t, parseJSONBody(t, rec)) != "note_deleted" {
		t.Fatalf("deleted note upload must be note_deleted, got %d", rec.Code)
	}
}

func TestUploadMissingFileField(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"No file"}`)
	rec, resp := do(t, h, "POST", "/api/v1/notes/"+noteID+"/attachments", `{"not":"a file"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: %d", rec.Code)
	}
	code, _ := resp["error"].(map[string]any)["code"].(string)
	if code != "bad_request" {
		t.Fatalf("expected bad_request, got %+v", resp)
	}
}

func TestUploadTooLarge(t *testing.T) {
	h := newAttachmentServer(t, application.WithMaxUploadBytes(16))
	noteID, _ := createNote(t, h, `{"type":"info","title":"Small cap"}`)
	rec := uploadFile(t, h, noteID, "big.bin", "application/octet-stream", bytes.Repeat([]byte("A"), 100))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	if code := errCode(t, parseJSONBody(t, rec)); code != "file_too_large" {
		t.Fatalf("expected file_too_large, got %q", code)
	}
}

func TestListAttachments(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Gallery"}`)
	uploadFile(t, h, noteID, "one.png", "image/png", []byte("one"))
	uploadFile(t, h, noteID, "two.png", "image/png", []byte("two"))

	rec, resp := do(t, h, "GET", "/api/v1/notes/"+noteID+"/attachments", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status: %d", rec.Code)
	}
	atts, ok := resp["attachments"].([]any)
	if !ok || len(atts) != 2 {
		t.Fatalf("expected 2 attachments, got %+v", resp)
	}

	// Empty list must serialize as [] not null.
	clean, _ := createNote(t, h, `{"type":"info","title":"Empty"}`)
	rec2, _ := do(t, h, "GET", "/api/v1/notes/"+clean+"/attachments", "")
	if rec2.Code != http.StatusOK {
		t.Fatalf("list empty status: %d", rec2.Code)
	}
	raw := rec2.Body.String()
	if !strings.Contains(raw, `"attachments":[]`) {
		t.Fatalf("empty list must be [], got %s", raw)
	}
}

func TestUploadListBadNote(t *testing.T) {
	h := newAttachmentServer(t)
	rec, _ := do(t, h, "GET", "/api/v1/notes/nope/attachments", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status: %d", rec.Code)
	}
}

func TestAttachmentContent(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Media"}`)
	rec := uploadFile(t, h, noteID, "hello.txt", "text/plain", []byte("hello world"))
	attID := parseJSONBody(t, rec)["id"].(string)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+attID+"/content", nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("content status: %d", rec2.Code)
	}
	if ct := rec2.Header().Get("Content-Type"); ct != "text/plain" {
		t.Fatalf("content-type: %q", ct)
	}
	if rec2.Body.String() != "hello world" {
		t.Fatalf("content: %q", rec2.Body.String())
	}
}

func TestAttachmentContentRange(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Vid"}`)
	rec := uploadFile(t, h, noteID, "clip.mp4", "video/mp4", []byte("hello world"))
	attID := parseJSONBody(t, rec)["id"].(string)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+attID+"/content", nil)
	req.Header.Set("Range", "bytes=0-2")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusPartialContent {
		t.Fatalf("range status: %d", rec2.Code)
	}
	if rec2.Body.String() != "hel" {
		t.Fatalf("range body: %q", rec2.Body.String())
	}
	if cr := rec2.Header().Get("Content-Range"); cr != "bytes 0-2/11" {
		t.Fatalf("content-range: %q", cr)
	}
}

func TestAttachmentContentBadRange(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Vid"}`)
	rec := uploadFile(t, h, noteID, "clip.mp4", "video/mp4", []byte("hello world"))
	attID := parseJSONBody(t, rec)["id"].(string)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+attID+"/content", nil)
	req.Header.Set("Range", "bytes=999-1000")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("bad range status: %d", rec2.Code)
	}
}

func TestAttachmentContentMissing(t *testing.T) {
	h := newAttachmentServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/nope/content", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status: %d", rec.Code)
	}
}

func TestAttachmentDelete(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Del"}`)
	rec := uploadFile(t, h, noteID, "x.png", "image/png", []byte("x"))
	attID := parseJSONBody(t, rec)["id"].(string)

	del := func() int {
		drec, _ := do(t, h, "DELETE", "/api/v1/attachments/"+attID, "")
		return drec.Code
	}
	if code := del(); code != http.StatusNoContent {
		t.Fatalf("delete: %d", code)
	}
	if code := del(); code != http.StatusNoContent {
		t.Fatalf("repeat delete must be idempotent: %d", code)
	}
	// Deleted attachment: content hidden, list excludes it.
	creq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+attID+"/content", nil)
	crec := httptest.NewRecorder()
	h.ServeHTTP(crec, creq)
	if crec.Code != http.StatusNotFound {
		t.Fatalf("content after delete: %d", crec.Code)
	}
	_, resp := do(t, h, "GET", "/api/v1/notes/"+noteID+"/attachments", "")
	if len(resp["attachments"].([]any)) != 0 {
		t.Fatalf("deleted attachment must not be listed: %+v", resp)
	}
	// Missing delete.
	if drec, _ := do(t, h, "DELETE", "/api/v1/attachments/missing", ""); drec.Code != http.StatusNotFound {
		t.Fatalf("delete missing: %d", drec.Code)
	}
	if rec, _ := do(t, h, "GET", "/api/v1/attachments/missing/content", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("content missing: %d", rec.Code)
	}
}

func TestAttachmentContentInlinePDFAndAudio(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Docs"}`)
	for _, tc := range []struct {
		name    string
		mime    string
		content []byte
	}{
		{"paper.pdf", "application/pdf", []byte("%PDF-1.4\n%%EOF\n")},
		{"clip.mp3", "audio/mpeg", []byte("ID3audio")},
	} {
		up := uploadFile(t, h, noteID, tc.name, tc.mime, tc.content)
		if up.Code != http.StatusCreated {
			t.Fatalf("upload %s: %d %s", tc.name, up.Code, up.Body.String())
		}
		id := parseJSONBody(t, up)["id"].(string)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+id+"/content", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s content status: %d", tc.name, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != tc.mime {
			t.Fatalf("%s content-type: got %q want %q", tc.name, ct, tc.mime)
		}
		if cd := rec.Header().Get("Content-Disposition"); strings.Contains(strings.ToLower(cd), "attachment") {
			t.Fatalf("%s must stay inline, got Content-Disposition %q", tc.name, cd)
		}
		if rec.Body.String() != string(tc.content) {
			t.Fatalf("%s body mismatch", tc.name)
		}
	}
}

package httpapi

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

func postAdminGC(t *testing.T, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/gc", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAdminGCOnEmptyStore(t *testing.T) {
	h := newAttachmentServer(t)
	rec := postAdminGC(t, h)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	body := parseJSONBody(t, rec)
	for _, k := range []string{"purged_attachments", "deleted_blobs", "freed_bytes"} {
		v, ok := body[k].(float64)
		if !ok || v != 0 {
			t.Fatalf("%s must be numeric zero (not null, not absent): %+v", k, body)
		}
	}
}

func TestAdminGCSparesLiveAttachments(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"GC"}`)
	up := uploadFile(t, h, noteID, "clip.mp4", "video/mp4", []byte("video-bytes"))
	if up.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", up.Code, up.Body.String())
	}
	attID, _ := parseJSONBody(t, up)["id"].(string)
	if attID == "" {
		t.Fatalf("upload response has no id: %s", up.Body.String())
	}

	rec := postAdminGC(t, h)
	if rec.Code != http.StatusOK {
		t.Fatalf("gc: %d %s", rec.Code, rec.Body.String())
	}
	body := parseJSONBody(t, rec)
	if body["purged_attachments"] != float64(0) || body["deleted_blobs"] != float64(0) {
		t.Fatalf("a live attachment inside the grace period must be untouched: %+v", body)
	}

	// The bytes are still served afterwards.
	get := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+attID+"/content", nil)
	grec := httptest.NewRecorder()
	h.ServeHTTP(grec, get)
	if grec.Code != http.StatusOK || grec.Body.String() != "video-bytes" {
		t.Fatalf("content after gc: %d %q", grec.Code, grec.Body.String())
	}
}

func TestUploadReportsScrubbedFlag(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Flags"}`)

	// A real PNG passes the scrubber → scrubbed=true in the response.
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	rec := uploadFile(t, h, noteID, "photo.png", "image/png", pngBuf.Bytes())
	if rec.Code != http.StatusCreated {
		t.Fatalf("png upload: %d %s", rec.Code, rec.Body.String())
	}
	if v := parseJSONBody(t, rec)["scrubbed"]; v != true {
		t.Fatalf("scrubbed must be true for a scrubbed png, got %v", v)
	}

	// Unrecognized media passes through → the field is present and false.
	rec = uploadFile(t, h, noteID, "clip.mp4", "video/mp4", []byte("raw-video"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("video upload: %d %s", rec.Code, rec.Body.String())
	}
	v, ok := parseJSONBody(t, rec)["scrubbed"]
	if !ok || v != false {
		t.Fatalf("scrubbed must be present and false for passthrough media, got %v (present=%v)", v, ok)
	}
}

func TestUploadMalformedJPEGIsInvalidAttachment(t *testing.T) {
	h := newAttachmentServer(t)
	noteID, _ := createNote(t, h, `{"type":"info","title":"Broken"}`)
	rec := uploadFile(t, h, noteID, "bad.jpg", "image/jpeg",
		[]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x20, 'E', 'x', 'i', 'f'})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: %d body=%s", rec.Code, rec.Body.String())
	}
	if code := errCode(t, parseJSONBody(t, rec)); code != "invalid_attachment" {
		t.Fatalf("expected invalid_attachment, got %q", code)
	}
}

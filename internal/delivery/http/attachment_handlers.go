package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"strings"

	"workoverlord/internal/application"
)

// createAttachment handles multipart upload: POST /api/v1/notes/{id}/attachments.
// The size cap is enforced here (transport concern) before streaming the bytes
// through to the blob store. Multipart framing gets a fixed slack on top of
// the file cap; the actual file size is checked against the cap precisely.
func (s *Server) createAttachment(w http.ResponseWriter, r *http.Request) {
	max := s.svc.Attachments.MaxUploadBytes()
	r.Body = http.MaxBytesReader(w, r.Body, max+int64(1<<20)) // framing slack
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge,
				errorEnvelope("file_too_large", "upload exceeds the maximum allowed size"))
			return
		}
		writeJSON(w, http.StatusBadRequest,
			errorEnvelope("bad_request", "invalid multipart body: "+err.Error()))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, fh, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest,
			errorEnvelope("bad_request", `multipart field "file" is required`))
		return
	}
	defer file.Close()

	if fh.Size > max {
		writeJSON(w, http.StatusRequestEntityTooLarge,
			errorEnvelope("file_too_large", "file exceeds the maximum allowed size"))
		return
	}

	a, err := s.svc.Attachments.Upload(r.Context(), application.UploadInput{
		NoteID:   r.PathValue("id"),
		Filename: fh.Filename,
		MIME:     fh.Header.Get("Content-Type"),
		Content:  file,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

// listAttachments returns a note's attachments: GET /api/v1/notes/{id}/attachments.
func (s *Server) listAttachments(w http.ResponseWriter, r *http.Request) {
	atts, err := s.svc.Attachments.List(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attachments": atts})
}

// getAttachmentContent streams an attachment's bytes with Range support
// (video/audio seeking depends on it): GET /api/v1/attachments/{id}/content.
// http.ServeContent handles Range → 206, Content-Type, and HEAD for free.
func (s *Server) getAttachmentContent(w http.ResponseWriter, r *http.Request) {
	a, rc, err := s.svc.Attachments.Content(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", a.MIME)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if unsafeInlineMIME(a.MIME) {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Filename}))
	}
	http.ServeContent(w, r, a.Filename, a.CreatedAt, rc)
}

// deleteAttachment soft-deletes an attachment: DELETE /api/v1/attachments/{id}.
// unsafeInlineMIME forces active content to download instead of rendering in
// the app's origin. Images/video/audio/PDF stay inline; HTML, SVG and XML do
// not execute a script with access to the local API.
func unsafeInlineMIME(value string) bool {
	mimeType := strings.ToLower(strings.TrimSpace(strings.Split(value, ";")[0]))
	switch mimeType {
	case "text/html", "application/xhtml+xml", "image/svg+xml", "application/xml", "text/xml":
		return true
	}
	return false
}

func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Attachments.Delete(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// restoreAttachment clears a soft delete (client undo).
func (s *Server) restoreAttachment(w http.ResponseWriter, r *http.Request) {
	a, err := s.svc.Attachments.Restore(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// adminGC runs one attachment garbage-collection pass and reports what it
// destroyed: POST /api/v1/admin/gc.
//
// Purges tombstone rows past the grace period, then deletes blobs no
// surviving row references (crash-orphans included). It is explicit — an
// admin endpoint, never a background ticker — so run it while no uploads are
// in flight.
func (s *Server) adminGC(w http.ResponseWriter, r *http.Request) {
	report, err := s.svc.Attachments.GarbageCollect(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

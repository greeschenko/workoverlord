package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
)

// createLink adds an external reference (YouTube, maps, generic URL).
func (s *Server) createLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeError(w, invalidRichBody(err))
		return
	}
	a, err := s.svc.Attachments.CreateLink(r.Context(), application.LinkInput{
		NoteID: r.PathValue("id"),
		URL:    in.URL,
		Title:  in.Title,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

// refreshLink refetches external metadata for an existing link.
func (s *Server) refreshLink(w http.ResponseWriter, r *http.Request) {
	a, err := s.svc.Attachments.RefreshLink(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// getLinkPreview streams the cached preview image.
func (s *Server) getLinkPreview(w http.ResponseWriter, r *http.Request) {
	a, rc, err := s.svc.Attachments.Preview(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", a.PreviewMIME)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "preview", a.UpdatedAt, rc)
}

func (s *Server) createDrawing(w http.ResponseWriter, r *http.Request) {
	in, cleanup, err := s.drawingInput(w, r, r.PathValue("id"))
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		writeError(w, err)
		return
	}
	a, err := s.svc.Attachments.CreateDrawing(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) updateDrawing(w http.ResponseWriter, r *http.Request) {
	in, cleanup, err := s.drawingInput(w, r, "")
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		writeError(w, err)
		return
	}
	a, err := s.svc.Attachments.UpdateDrawing(r.Context(), r.PathValue("id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) getDrawingSource(w http.ResponseWriter, r *http.Request) {
	a, rc, err := s.svc.Attachments.Source(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", a.SourceMIME)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline; filename=\"drawing.json\"")
	_, _ = io.Copy(w, rc)
}

func (s *Server) drawingInput(w http.ResponseWriter, r *http.Request, noteID string) (application.DrawingInput, func(), error) {
	limit := s.svc.Attachments.MaxUploadBytes() + 8<<20
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return application.DrawingInput{}, nil, invalidRichBody(err)
	}
	image, header, err := r.FormFile("image")
	if err != nil {
		return application.DrawingInput{}, nil, invalidRichBody(errors.New("image field is required"))
	}
	source := r.FormValue("source")
	if strings.TrimSpace(source) == "" {
		image.Close()
		return application.DrawingInput{}, nil, invalidRichBody(errors.New("source field is required"))
	}
	in := application.DrawingInput{
		NoteID:   noteID,
		Filename: header.Filename,
		Image:    image,
		Source:   strings.NewReader(source),
	}
	return in, func() { _ = image.Close() }, nil
}

func invalidRichBody(err error) error {
	return fmt.Errorf("%w: %v", domain.ErrInvalidAttachment, err)
}

package httpapi

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"time"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
)

// maxImportBytes bounds an uploaded portable archive before it reaches the
// application limit. The app is local-first; this is a guard against a bad
// client reading forever, not an auth boundary.
const maxImportBytes = 1 << 30 // 1 GiB

// adminExport streams a portable graph export:
//
//	?format=json      one JSON document (metadata + bodies, no blobs)
//	?format=markdown  human-readable zip (manifest + notes/*.md + blobs)
//
// Markdown is the default because it is the complete, self-contained copy.
func (s *Server) adminExport(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "markdown"
	}
	stamp := time.Now().UTC().Format("20060102-150405")

	switch format {
	case "json":
		var buf bytes.Buffer
		if err := s.svc.Export.WriteJSON(r.Context(), &buf); err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="workoverlord-export-%s.json"`, stamp))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
	case "markdown":
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="workoverlord-export-%s.zip"`, stamp))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_ = s.svc.Export.WriteMarkdown(r.Context(), w)
	default:
		writeError(w, fmt.Errorf("%w: %q (want json or markdown)", domain.ErrInvalidExport, format))
	}
}

// adminImport accepts either the JSON document or the Markdown zip. ?mode=
// merge (default) keeps existing ids; overwrite replaces notes and positions.
func (s *Server) adminImport(w http.ResponseWriter, r *http.Request) {
	mode := application.ImportMode(r.URL.Query().Get("mode"))
	if mode == "" {
		mode = application.ImportMerge
	}
	body := http.MaxBytesReader(w, r.Body, maxImportBytes)
	data, err := io.ReadAll(body)
	if err != nil {
		writeError(w, fmt.Errorf("%w: read archive: %v", domain.ErrInvalidImport, err))
		return
	}
	result, err := s.svc.Export.Import(r.Context(), data, mode)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

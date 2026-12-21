package httpapi

import "net/http"

// trash lists soft-deleted notes and attachments with owner context.
// Restoring reuses POST /notes/{id}/restore and /attachments/{id}/restore.
func (s *Server) trash(w http.ResponseWriter, r *http.Request) {
	view, err := s.svc.Graph.Trash(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

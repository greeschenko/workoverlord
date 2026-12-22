package httpapi

import (
	"net/http"
	"strconv"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
)

// search implements GET /api/v1/search — full-text recall (store) followed by
// deterministic ranking (domain). The query is required and validated
// (400 invalid_search_query when empty). A pure read: searching never writes.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := application.SearchInput{Query: q.Get("q"), Tags: q["tag"]}
	for _, t := range q["type"] {
		in.Types = append(in.Types, domain.NoteType(t))
	}
	for _, st := range q["status"] {
		in.Statuses = append(in.Statuses, domain.TaskStatus(st))
	}
	for _, p := range q["privacy"] {
		in.Privacies = append(in.Privacies, domain.PrivacyScope(p))
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("bad_request", "limit must be a non-negative number"))
			return
		}
		in.Limit = n
	}

	res, err := s.svc.Search.Search(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

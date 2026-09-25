package httpapi

import (
	"net/http"
	"strconv"
)

// goalNext implements GET /api/v1/goals/{id}/next — the derived next-action
// projection for one goal: its ranked actionable descendants plus the excluded
// lineage tasks. Like /now it is a pure read: nothing here writes task state.
func (s *Server) goalNext(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("bad_request", "limit must be a non-negative number"))
			return
		}
		limit = n
	}

	res, err := s.svc.Goals.Next(r.Context(), r.PathValue("id"), limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

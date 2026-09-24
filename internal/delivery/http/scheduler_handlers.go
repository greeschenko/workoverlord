package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"workoverlord/internal/application"
)

// now implements GET /api/v1/now — the ranked, capped "what should I do now"
// projection. It is a pure read: the scheduler never writes task state.
func (s *Server) now(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := application.NowInput{}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("bad_request", "limit must be a non-negative number"))
			return
		}
		in.Limit = n
	}
	if v := q.Get("tags"); v != "" {
		for _, t := range strings.Split(v, ",") {
			if t = strings.TrimSpace(t); t != "" {
				in.ContextTags = append(in.ContextTags, t)
			}
		}
	}
	if v := q.Get("available_minutes"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("bad_request", "available_minutes must be a non-negative number"))
			return
		}
		in.AvailableMinutes = n
	}

	res, err := s.svc.Scheduler.Now(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

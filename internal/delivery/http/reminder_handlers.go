package httpapi

import (
	"net/http"
	"strconv"

	"workoverlord/internal/application"
)

// reminders implements GET /api/v1/reminders — a pure derived projection of
// overdue and upcoming task due dates. No notification state is stored here;
// the client dedupes/snoozes locally.
func (s *Server) reminders(w http.ResponseWriter, r *http.Request) {
	in := application.ReminderInput{}
	if v := r.URL.Query().Get("within"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("bad_request", "within must be a non-negative number of minutes"))
			return
		}
		in.WithinMinutes = n
	}
	res, err := s.svc.Scheduler.Reminders(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

package httpapi

import (
	"net/http"
	"time"

	"workoverlord/internal/domain"
)

// materializeInstances generates a task template's missing occurrences:
// POST /api/v1/notes/{id}/instances/materialize?horizon=168h. Recurring
// templates fill the window [now-period, now+horizon]; one-off tasks get their
// single copy. This is an explicit, write-path endpoint — the scheduler never
// materializes on the read path.
func (s *Server) materializeInstances(w http.ResponseWriter, r *http.Request) {
	var horizon time.Duration
	if h := r.URL.Query().Get("horizon"); h != "" {
		d, err := time.ParseDuration(h)
		if err != nil {
			writeJSON(w, http.StatusBadRequest,
				errorEnvelope("invalid_horizon", "horizon must be a duration like 168h"))
			return
		}
		horizon = d
	}
	insts, err := s.svc.Instances.Materialize(r.Context(), r.PathValue("id"), horizon)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if len(insts) > 0 {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"instances": insts})
}

// listInstances returns a template's occurrences, terminal ones included:
// GET /api/v1/notes/{id}/instances.
func (s *Server) listInstances(w http.ResponseWriter, r *http.Request) {
	insts, err := s.svc.Instances.List(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"instances": insts})
}

type updateInstanceRequest struct {
	Status   *domain.TaskStatus `json:"status"`
	Override *bool              `json:"override"`
}

// updateInstance applies a partial update to one occurrence:
// PATCH /api/v1/instances/{id}. Terminal instances reject a status change.
func (s *Server) updateInstance(w http.ResponseWriter, r *http.Request) {
	var in updateInstanceRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	inst, err := s.svc.Instances.Update(r.Context(), r.PathValue("id"), in.Status, in.Override)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inst)
}

// completeInstance marks an occurrence done; a recurring template continues
// with its next occurrence: POST /api/v1/instances/{id}/complete.
func (s *Server) completeInstance(w http.ResponseWriter, r *http.Request) {
	inst, err := s.svc.Instances.Complete(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inst)
}

// cancelInstance marks an occurrence cancelled (terminal):
// POST /api/v1/instances/{id}/cancel.
func (s *Server) cancelInstance(w http.ResponseWriter, r *http.Request) {
	inst, err := s.svc.Instances.Cancel(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inst)
}

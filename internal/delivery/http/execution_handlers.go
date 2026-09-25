package httpapi

import (
	"net/http"

	"workoverlord/internal/domain"
)

// startExecution opens a work session on a task note:
// POST /api/v1/notes/{id}/executions. A note holds at most one open session;
// starting a second returns 409 execution_open.
func (s *Server) startExecution(w http.ResponseWriter, r *http.Request) {
	ex, err := s.svc.Executions.Start(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ex)
}

// listExecutions returns a note's work-session history, oldest first:
// GET /api/v1/notes/{id}/executions.
func (s *Server) listExecutions(w http.ResponseWriter, r *http.Request) {
	execs, err := s.svc.Executions.List(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"executions": execs})
}

type endExecutionRequest struct {
	Status    domain.ExecutionStatus `json:"status"`     // done | cancelled | deferred
	EffortMin int                    `json:"effort_min"` // actual minutes spent
}

// endExecution closes a note's open session with an outcome:
// POST /api/v1/notes/{id}/executions/end. Ending with no open session returns
// 409 no_open_execution; a bogus outcome returns 400 invalid_execution.
func (s *Server) endExecution(w http.ResponseWriter, r *http.Request) {
	var in endExecutionRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	ex, err := s.svc.Executions.End(r.Context(), r.PathValue("id"), in.Status, in.EffortMin)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ex)
}

// reopenExecution restarts a deferred session:
// POST /api/v1/executions/{id}/reopen. Done/cancelled sessions are terminal
// and return 409 execution_terminal.
func (s *Server) reopenExecution(w http.ResponseWriter, r *http.Request) {
	ex, err := s.svc.Executions.Reopen(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ex)
}

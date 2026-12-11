package httpapi

import (
	"errors"
	"net/http"

	"workoverlord/internal/domain"
)

// errorBody is the uniform error envelope every client can rely on:
//
//	{"error": {"code": "cycle", "message": "relation would create a cycle"}}
type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, err error) {
	status, code, message := mapError(err)
	b := errorBody{}
	b.Error.Code = code
	b.Error.Message = message
	writeJSON(w, status, b)
}

// mapError translates domain sentinels into HTTP status + stable API code.
// Codes are part of the public contract; clients switch on them, not on
// message text.
func mapError(err error) (int, string, string) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "not_found", err.Error()
	case errors.Is(err, domain.ErrEmptyTitle):
		return http.StatusBadRequest, "empty_title", err.Error()
	case errors.Is(err, domain.ErrInvalidNoteType):
		return http.StatusBadRequest, "invalid_note_type", err.Error()
	case errors.Is(err, domain.ErrInvalidTaskStatus):
		return http.StatusBadRequest, "invalid_task_status", err.Error()
	case errors.Is(err, domain.ErrInvalidPrivacy):
		return http.StatusBadRequest, "invalid_privacy", err.Error()
	case errors.Is(err, domain.ErrInvalidTask):
		return http.StatusBadRequest, "invalid_task", err.Error()
	case errors.Is(err, domain.ErrInvalidRelation):
		return http.StatusBadRequest, "invalid_relation", err.Error()
	case errors.Is(err, domain.ErrDerivedRelation):
		return http.StatusBadRequest, "derived_relation", err.Error()
	case errors.Is(err, domain.ErrNoteDeleted):
		return http.StatusConflict, "note_deleted", err.Error()
	case errors.Is(err, domain.ErrNotActionable):
		return http.StatusConflict, "not_actionable", err.Error()
	case errors.Is(err, domain.ErrAlreadyActionable):
		return http.StatusConflict, "already_actionable", err.Error()
	case errors.Is(err, domain.ErrInvalidPromote):
		return http.StatusConflict, "invalid_promote", err.Error()
	case errors.Is(err, domain.ErrDuplicateNote):
		return http.StatusConflict, "duplicate_note", err.Error()
	case errors.Is(err, domain.ErrSelfRelation):
		return http.StatusConflict, "self_relation", err.Error()
	case errors.Is(err, domain.ErrDuplicateRelation):
		return http.StatusConflict, "duplicate_relation", err.Error()
	case errors.Is(err, domain.ErrCycle):
		return http.StatusConflict, "cycle", err.Error()
	case errors.Is(err, domain.ErrDemoteBlocked):
		return http.StatusConflict, "demote_blocked", err.Error()
	case errors.Is(err, domain.ErrInvalidAttachment):
		return http.StatusBadRequest, "invalid_attachment", err.Error()
	case errors.Is(err, domain.ErrUnsafeFilename):
		return http.StatusBadRequest, "unsafe_filename", err.Error()
	case errors.Is(err, domain.ErrInvalidRecurrence):
		return http.StatusBadRequest, "invalid_recurrence", err.Error()
	case errors.Is(err, domain.ErrInvalidInstance):
		return http.StatusBadRequest, "invalid_instance", err.Error()
	case errors.Is(err, domain.ErrInstanceTerminal):
		return http.StatusConflict, "instance_terminal", err.Error()
	case errors.Is(err, domain.ErrInvalidExecution):
		return http.StatusBadRequest, "invalid_execution", err.Error()
	case errors.Is(err, domain.ErrExecutionTerminal):
		return http.StatusConflict, "execution_terminal", err.Error()
	case errors.Is(err, domain.ErrExecutionOpen):
		return http.StatusConflict, "execution_open", err.Error()
	case errors.Is(err, domain.ErrNoOpenExecution):
		return http.StatusConflict, "no_open_execution", err.Error()
	case errors.Is(err, domain.ErrInvalidProposal):
		return http.StatusBadRequest, "invalid_proposal", err.Error()
	case errors.Is(err, domain.ErrInvalidAITier):
		return http.StatusBadRequest, "invalid_ai_tier", err.Error()
	case errors.Is(err, domain.ErrAIUnavailable):
		return http.StatusServiceUnavailable, "ai_unavailable", err.Error()
	case errors.Is(err, domain.ErrInvalidSearchQuery):
		return http.StatusBadRequest, "invalid_search_query", err.Error()
	case errors.Is(err, domain.ErrNotGoal):
		return http.StatusConflict, "not_goal", err.Error()
	case errors.Is(err, domain.ErrInvalidCanvasNode):
		return http.StatusBadRequest, "invalid_canvas_node", err.Error()
	case errors.Is(err, domain.ErrInvalidImport):
		return http.StatusBadRequest, "invalid_import", err.Error()
	case errors.Is(err, domain.ErrImportConflict):
		return http.StatusConflict, "import_conflict", err.Error()
	case errors.Is(err, domain.ErrInvalidExport):
		return http.StatusBadRequest, "invalid_export", err.Error()
	case errors.Is(err, domain.ErrPreviewUnavailable):
		return http.StatusConflict, "preview_unavailable", err.Error()
	default:
		return http.StatusInternalServerError, "internal", err.Error()
	}
}

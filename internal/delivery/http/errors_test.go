package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"workoverlord/internal/domain"
)

// mapError is the public error contract: every domain sentinel maps to a
// stable HTTP status + API code. Clients switch on the code, never on message
// text, so this table locks the whole mapping — not just the paths that happen
// to be reachable through an endpoint.
func TestMapError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
		api  string
	}{
		{"not_found", domain.ErrNotFound, http.StatusNotFound, "not_found"},
		{"empty_title", domain.ErrEmptyTitle, http.StatusBadRequest, "empty_title"},
		{"invalid_note_type", domain.ErrInvalidNoteType, http.StatusBadRequest, "invalid_note_type"},
		{"invalid_task_status", domain.ErrInvalidTaskStatus, http.StatusBadRequest, "invalid_task_status"},
		{"invalid_privacy", domain.ErrInvalidPrivacy, http.StatusBadRequest, "invalid_privacy"},
		{"invalid_task", domain.ErrInvalidTask, http.StatusBadRequest, "invalid_task"},
		{"invalid_relation", domain.ErrInvalidRelation, http.StatusBadRequest, "invalid_relation"},
		{"derived_relation", domain.ErrDerivedRelation, http.StatusBadRequest, "derived_relation"},
		{"note_deleted", domain.ErrNoteDeleted, http.StatusConflict, "note_deleted"},
		{"not_actionable", domain.ErrNotActionable, http.StatusConflict, "not_actionable"},
		{"already_actionable", domain.ErrAlreadyActionable, http.StatusConflict, "already_actionable"},
		{"invalid_promote", domain.ErrInvalidPromote, http.StatusConflict, "invalid_promote"},
		{"duplicate_note", domain.ErrDuplicateNote, http.StatusConflict, "duplicate_note"},
		{"self_relation", domain.ErrSelfRelation, http.StatusConflict, "self_relation"},
		{"duplicate_relation", domain.ErrDuplicateRelation, http.StatusConflict, "duplicate_relation"},
		{"cycle", domain.ErrCycle, http.StatusConflict, "cycle"},
		{"demote_blocked", domain.ErrDemoteBlocked, http.StatusConflict, "demote_blocked"},
		{"invalid_attachment", domain.ErrInvalidAttachment, http.StatusBadRequest, "invalid_attachment"},
		{"unsafe_filename", domain.ErrUnsafeFilename, http.StatusBadRequest, "unsafe_filename"},
		{"invalid_recurrence", domain.ErrInvalidRecurrence, http.StatusBadRequest, "invalid_recurrence"},
		{"invalid_instance", domain.ErrInvalidInstance, http.StatusBadRequest, "invalid_instance"},
		{"instance_terminal", domain.ErrInstanceTerminal, http.StatusConflict, "instance_terminal"},
		{"invalid_execution", domain.ErrInvalidExecution, http.StatusBadRequest, "invalid_execution"},
		{"execution_terminal", domain.ErrExecutionTerminal, http.StatusConflict, "execution_terminal"},
		{"execution_open", domain.ErrExecutionOpen, http.StatusConflict, "execution_open"},
		{"no_open_execution", domain.ErrNoOpenExecution, http.StatusConflict, "no_open_execution"},
		{"invalid_proposal", domain.ErrInvalidProposal, http.StatusBadRequest, "invalid_proposal"},
		{"invalid_ai_tier", domain.ErrInvalidAITier, http.StatusBadRequest, "invalid_ai_tier"},
		{"ai_unavailable", domain.ErrAIUnavailable, http.StatusServiceUnavailable, "ai_unavailable"},
		{"invalid_search_query", domain.ErrInvalidSearchQuery, http.StatusBadRequest, "invalid_search_query"},
		{"not_goal", domain.ErrNotGoal, http.StatusConflict, "not_goal"},
		{"invalid_canvas_node", domain.ErrInvalidCanvasNode, http.StatusBadRequest, "invalid_canvas_node"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Wrap the bare sentinel so errors.Is must match through a chain.
			status, code, msg := mapError(fmt.Errorf("%w: wrapped %s", tc.err, tc.name))
			if status != tc.code {
				t.Fatalf("expected HTTP %d, got %d", tc.code, status)
			}
			if code != tc.api {
				t.Fatalf("expected code %q, got %q", tc.api, code)
			}
			if msg == "" {
				t.Fatalf("message must not be empty")
			}
		})
	}
}

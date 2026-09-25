package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"workoverlord/internal/domain"
)

// Duplicate IDs are unreachable through the create endpoint (ids are generated
// server-side), but the storage contract returns ErrDuplicateNote on a
// duplicate create, and the mapping is part of the public API contract.
func TestMapErrorDuplicateNote(t *testing.T) {
	status, code, _ := mapError(fmt.Errorf("%w: note-1", domain.ErrDuplicateNote))
	if status != http.StatusConflict {
		t.Fatalf("expected 409, got %d", status)
	}
	if code != "duplicate_note" {
		t.Fatalf("expected duplicate_note, got %q", code)
	}
}

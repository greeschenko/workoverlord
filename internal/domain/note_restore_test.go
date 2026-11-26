package domain

import (
	"testing"
	"time"
)

// TestNoteRestore pins the inverse of soft delete: restoring clears the
// tombstone and stamps UpdatedAt, keeping the stable id (and therefore every
// surviving relation) intact.
func TestNoteRestore(t *testing.T) {
	n, err := NewNote("note-restore-1", NoteTypeInfo, "Doomed")
	if err != nil {
		t.Fatalf("new note: %v", err)
	}
	deletedAt := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)
	n.SoftDelete(deletedAt)
	if !n.IsDeleted() || !n.DeletedAt.Equal(deletedAt) {
		t.Fatalf("soft delete not applied: %+v", n.DeletedAt)
	}

	restoredAt := deletedAt.Add(time.Hour)
	n.Restore(restoredAt)
	if n.IsDeleted() {
		t.Fatal("restore must clear deleted_at")
	}
	if !n.UpdatedAt.Equal(restoredAt) {
		t.Fatalf("restore must stamp updated_at: got %v want %v", n.UpdatedAt, restoredAt)
	}
	if err := n.Validate(); err != nil {
		t.Fatalf("restored note must validate: %v", err)
	}
}

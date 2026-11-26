package application

import (
	"context"
	"errors"
	"testing"

	"workoverlord/internal/domain"
)

// TestRestoreNote is the undo path for deletion: the use case restores the
// tombstone and returns the live note, keeping the id and every relation.
func TestRestoreNote(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()

	n, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Undo me"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.Notes.SoftDeleteNote(ctx, n.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}

	restored, err := svc.Notes.RestoreNote(ctx, n.ID)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if restored.IsDeleted() {
		t.Fatalf("restored note must be live: %+v", restored)
	}
	if restored.ID != n.ID {
		t.Fatalf("restore must keep the stable id: got %s want %s", restored.ID, n.ID)
	}

	// Idempotent on a live note.
	if _, err := svc.Notes.RestoreNote(ctx, n.ID); err != nil {
		t.Fatalf("restore of a live note must be idempotent: %v", err)
	}

	if _, err := svc.Notes.RestoreNote(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing restore: expected ErrNotFound, got %v", err)
	}
}

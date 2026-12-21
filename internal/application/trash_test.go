package application

import (
	"context"
	"strings"
	"testing"

	"workoverlord/internal/domain"
	"workoverlord/internal/storage/memory"
)

func TestTrashListsOnlyDeletedRowsWithOwner(t *testing.T) {
	ctx := context.Background()
	svc := New(memory.New(), memory.NewBlobStore())
	live, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Live"})
	if err != nil {
		t.Fatal(err)
	}
	gone, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeGoal, Title: "Gone note"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Notes.SoftDeleteNote(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	att, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: live.ID, Filename: "old.txt", MIME: "text/plain", Content: strings.NewReader("old bytes"),
	})
	if err != nil {
		t.Fatal(err)
	}
	keepAtt, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: live.ID, Filename: "keep.txt", MIME: "text/plain", Content: strings.NewReader("keep bytes"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Attachments.Delete(ctx, att.ID); err != nil {
		t.Fatal(err)
	}

	view, err := svc.Graph.Trash(ctx)
	if err != nil {
		t.Fatalf("trash: %v", err)
	}
	if len(view.Notes) != 1 || view.Notes[0].ID != gone.ID || view.Notes[0].DeletedAt == nil {
		t.Fatalf("trash notes: %+v", view.Notes)
	}
	if len(view.Attachments) != 1 {
		t.Fatalf("trash attachments: %+v", view.Attachments)
	}
	if view.Attachments[0].ID != att.ID || view.Attachments[0].OwnerTitle != "Live" || view.Attachments[0].OwnerDeleted {
		t.Fatalf("trash attachment metadata: %+v", view.Attachments[0])
	}
	_ = keepAtt

	// Restoring removes rows from Trash; live rows never enter it.
	if _, err := svc.Notes.RestoreNote(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Attachments.Restore(ctx, att.ID); err != nil {
		t.Fatal(err)
	}
	view, err = svc.Graph.Trash(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Notes) != 0 || len(view.Attachments) != 0 {
		t.Fatalf("trash after restore: %+v", view)
	}
}

func TestTrashMarksDeletedOwner(t *testing.T) {
	ctx := context.Background()
	svc := New(memory.New(), memory.NewBlobStore())
	note, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Owner"})
	att, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: note.ID, Filename: "f.txt", MIME: "text/plain", Content: strings.NewReader("x"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Notes.SoftDeleteNote(ctx, note.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Attachments.Delete(ctx, att.ID); err != nil {
		t.Fatal(err)
	}
	view, err := svc.Graph.Trash(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Attachments) != 1 || !view.Attachments[0].OwnerDeleted {
		t.Fatalf("expected deleted owner marker: %+v", view.Attachments)
	}
}

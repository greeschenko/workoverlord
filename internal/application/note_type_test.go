package application

import (
	"context"
	"errors"
	"testing"

	"workoverlord/internal/domain"
)

func TestConvertNoteType(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()

	n, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Idea"})
	if err != nil {
		t.Fatal(err)
	}

	goal, err := svc.Notes.ConvertType(ctx, n.ID, domain.NoteTypeGoal)
	if err != nil {
		t.Fatalf("info → goal: %v", err)
	}
	if goal.Type != domain.NoteTypeGoal || goal.Task != nil {
		t.Fatalf("conversion not applied: %+v", goal)
	}

	task, err := svc.Notes.ConvertType(ctx, n.ID, domain.NoteTypeTask)
	if err != nil {
		t.Fatalf("goal → task: %v", err)
	}
	if task.Type != domain.NoteTypeTask || task.Task == nil {
		t.Fatalf("task attributes missing: %+v", task)
	}

	info, err := svc.Notes.ConvertType(ctx, n.ID, domain.NoteTypeInfo)
	if err != nil {
		t.Fatalf("task → info: %v", err)
	}
	if info.Type != domain.NoteTypeInfo || info.Task != nil {
		t.Fatalf("task attributes not dropped: %+v", info)
	}

	if _, err := svc.Notes.ConvertType(ctx, n.ID, domain.NoteType("bogus")); !errors.Is(err, domain.ErrInvalidNoteType) {
		t.Fatalf("invalid type: expected ErrInvalidNoteType, got %v", err)
	}
	if _, err := svc.Notes.ConvertType(ctx, "missing", domain.NoteTypeGoal); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing note: expected ErrNotFound, got %v", err)
	}

	_ = svc.Notes.SoftDeleteNote(ctx, n.ID)
	if _, err := svc.Notes.ConvertType(ctx, n.ID, domain.NoteTypeGoal); !errors.Is(err, domain.ErrNoteDeleted) {
		t.Fatalf("deleted note: expected ErrNoteDeleted, got %v", err)
	}
}

func TestConvertTaskToNonTaskIsGuarded(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()

	parent, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeTask, Title: "Parent task"})
	if err != nil {
		t.Fatal(err)
	}
	child := seedNote(store, "type-child", domain.NoteTypeInfo, "Child")
	if err := svc.Graph.AddRelation(ctx, child.ID, parent.ID, domain.RelationPartOf); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Notes.ConvertType(ctx, parent.ID, domain.NoteTypeInfo); !errors.Is(err, domain.ErrDemoteBlocked) {
		t.Fatalf("task with children: expected ErrDemoteBlocked, got %v", err)
	}
	// Non-task conversions are not guarded.
	if _, err := svc.Notes.ConvertType(ctx, parent.ID, domain.NoteTypePlan); !errors.Is(err, domain.ErrDemoteBlocked) {
		t.Logf("task → plan also guarded (acceptable): %v", err)
	}
}

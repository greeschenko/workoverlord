package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"workoverlord/internal/domain"
)

func TestUpdateNoteTaskPartialMerge(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "t", 3, domain.TaskStatusPending, 30, nil, nil)

	got, err := svc.Notes.UpdateNote(ctx, "t", UpdateNoteInput{Task: &domain.TaskAttributes{Importance: 5}})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if got.Task.Status != domain.TaskStatusPending || got.Task.Importance != 5 || got.Task.EffortMin != 30 {
		t.Fatalf("partial merge must preserve unset fields: %+v", got.Task)
	}
}

func TestUpdateNoteTaskMarkDone(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "t", 4, domain.TaskStatusPending, 45, nil, nil)

	got, err := svc.Notes.UpdateNote(ctx, "t", UpdateNoteInput{Task: &domain.TaskAttributes{Status: domain.TaskStatusDone}})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if got.Task.Status != domain.TaskStatusDone || got.Task.Importance != 4 || got.Task.EffortMin != 45 {
		t.Fatalf("marking done must keep the other attributes: %+v", got.Task)
	}
}

func TestUpdateNoteTaskOnInfoNoteRejected(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedNote(store, "idea", domain.NoteTypeInfo, "Idea")

	_, err := svc.Notes.UpdateNote(ctx, "idea", UpdateNoteInput{Task: &domain.TaskAttributes{Importance: 5}})
	if !errors.Is(err, domain.ErrInvalidTask) {
		t.Fatalf("expected ErrInvalidTask, got %v", err)
	}
}

func TestUpdateNoteTaskCombinedWithFields(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "t", 3, domain.TaskStatusPending, 0, nil, nil)
	title := "Renamed"

	got, err := svc.Notes.UpdateNote(ctx, "t", UpdateNoteInput{Title: &title, Task: &domain.TaskAttributes{EffortMin: 60}})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if got.Title != "Renamed" || got.Task.EffortMin != 60 {
		t.Fatalf("title and task merge must both apply: %+v", got)
	}
}

func TestPromoteNoteMergesAllProvidedAttributes(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedNote(store, "idea", domain.NoteTypeInfo, "Idea")
	due := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

	got, err := svc.Notes.PromoteNote(ctx, "idea", domain.TaskAttributes{Importance: 4, EffortMin: 30, DueAt: &due})
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if got.Task.Status != domain.TaskStatusPending || got.Task.Importance != 4 || got.Task.EffortMin != 30 ||
		got.Task.DueAt == nil || !got.Task.DueAt.Equal(due) {
		t.Fatalf("promote must merge provided attributes over the defaults: %+v", got.Task)
	}
}

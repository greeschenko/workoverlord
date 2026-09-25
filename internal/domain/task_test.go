package domain

import (
	"errors"
	"testing"
	"time"
)

func TestMergeTaskAttributesKeepsUnsetFields(t *testing.T) {
	due := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	base := TaskAttributes{Status: TaskStatusPending, Importance: 3, EffortMin: 30, DueAt: &due}
	got, err := MergeTaskAttributes(base, TaskAttributes{Status: TaskStatusInProgress})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != TaskStatusInProgress || got.Importance != 3 || got.EffortMin != 30 ||
		got.DueAt == nil || !got.DueAt.Equal(due) {
		t.Fatalf("merge must only touch provided fields: %+v", got)
	}
	if base.Status != TaskStatusPending {
		t.Fatalf("merge must not mutate the base value")
	}
}

func TestMergeTaskAttributesAppliesProvided(t *testing.T) {
	due := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	base := TaskAttributes{Status: TaskStatusPending, Importance: 3}
	got, err := MergeTaskAttributes(base, TaskAttributes{Importance: 5, EffortMin: 45, DueAt: &due})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != TaskStatusPending || got.Importance != 5 || got.EffortMin != 45 || got.DueAt == nil {
		t.Fatalf("merge must apply all provided fields: %+v", got)
	}
}

func TestMergeTaskAttributesEmptyPatchIsNoop(t *testing.T) {
	base := TaskAttributes{Status: TaskStatusInProgress, Importance: 2, EffortMin: 15}
	got, err := MergeTaskAttributes(base, TaskAttributes{})
	if err != nil {
		t.Fatal(err)
	}
	if got != base {
		t.Fatalf("empty patch must return the base unchanged: %+v", got)
	}
}

func TestMergeTaskAttributesRejectsInvalidPatch(t *testing.T) {
	base := TaskAttributes{Status: TaskStatusPending, Importance: 3}
	if _, err := MergeTaskAttributes(base, TaskAttributes{Importance: 9}); !errors.Is(err, ErrInvalidTask) {
		t.Fatalf("expected ErrInvalidTask, got %v", err)
	}
	if _, err := MergeTaskAttributes(base, TaskAttributes{Status: TaskStatus("bogus")}); !errors.Is(err, ErrInvalidTaskStatus) {
		t.Fatalf("expected ErrInvalidTaskStatus, got %v", err)
	}
}

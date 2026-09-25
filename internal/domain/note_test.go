package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNewNoteValid(t *testing.T) {
	n, err := NewNote("n1", NoteTypeInfo, "Capture: learn Go")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n.ID != "n1" || n.Type != NoteTypeInfo || n.Title != "Capture: learn Go" {
		t.Fatalf("note fields not set: %+v", n)
	}
	if n.Privacy != PrivacyPublic {
		t.Fatalf("default privacy should be public, got %s", n.Privacy)
	}
	if n.Task != nil {
		t.Fatalf("info note must not carry task attributes")
	}
	if n.CreatedAt.IsZero() || n.UpdatedAt.IsZero() {
		t.Fatalf("timestamps must be set")
	}
}

func TestNewNoteInvalidType(t *testing.T) {
	if _, err := NewNote("n1", NoteType("bogus"), "x"); err == nil {
		t.Fatalf("expected error for invalid note type")
	}
}

func TestNewNoteEmptyTitle(t *testing.T) {
	if _, err := NewNote("n1", NoteTypeInfo, "  "); err == nil {
		t.Fatalf("expected error for empty title")
	}
}

func TestPromoteTransformsInfoToTask(t *testing.T) {
	n, err := NewNote("n1", NoteTypeInfo, "Read the docs")
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Promote(); err != nil {
		t.Fatalf("promote failed: %v", err)
	}
	if n.Type != NoteTypeTask {
		t.Fatalf("expected type task, got %s", n.Type)
	}
	if n.Task == nil {
		t.Fatalf("expected task attributes after promote")
	}
	if n.Task.Status != TaskStatusPending {
		t.Fatalf("expected default status pending, got %s", n.Task.Status)
	}
	if n.Task.Importance != 3 {
		t.Fatalf("expected default importance 3, got %d", n.Task.Importance)
	}
	if n.Task.EffortMin != 0 {
		t.Fatalf("expected default effort 0, got %d", n.Task.EffortMin)
	}
}

func TestPromoteAlreadyActionableFails(t *testing.T) {
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	_ = n.Promote()
	if err := n.Promote(); err == nil {
		t.Fatalf("second promote must fail: note is already actionable")
	}
}

func TestPromoteOnlyFromInfo(t *testing.T) {
	for _, nt := range []NoteType{NoteTypeGoal, NoteTypePlan, NoteTypeIntent, NoteTypeTask} {
		n, err := NewNote("n1", nt, "x")
		if err != nil {
			t.Fatal(err)
		}
		if err := n.Promote(); err == nil {
			t.Fatalf("promote of %s note must fail", nt)
		}
	}
}

func TestDemoteRevertsToInfo(t *testing.T) {
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	_ = n.Promote()
	if err := n.Demote(); err != nil {
		t.Fatalf("demote failed: %v", err)
	}
	if n.Type != NoteTypeInfo || n.Task != nil {
		t.Fatalf("demote must revert to pure info note: %+v", n)
	}
}

func TestDemoteOnInfoNoteFails(t *testing.T) {
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	if err := n.Demote(); err == nil {
		t.Fatalf("demote of a pure info note must fail")
	}
}

func TestOperationsOnDeletedNoteFail(t *testing.T) {
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	now := time.Now()
	n.SoftDelete(now)
	if !n.IsDeleted() {
		t.Fatalf("note must be marked deleted")
	}
	if err := n.Promote(); err == nil {
		t.Fatalf("promote of deleted note must fail")
	}
	if err := n.Demote(); err == nil {
		t.Fatalf("demote of deleted note must fail")
	}
}

func TestUpdateTaskValidatesAttributes(t *testing.T) {
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	_ = n.Promote()

	if err := n.UpdateTask(TaskAttributes{Status: TaskStatusPending, Importance: 0}); !errors.Is(err, ErrInvalidTask) {
		t.Fatalf("importance 0 must be rejected with ErrInvalidTask, got %v", err)
	}
	if err := n.UpdateTask(TaskAttributes{Status: TaskStatusPending, Importance: 6}); !errors.Is(err, ErrInvalidTask) {
		t.Fatalf("importance 6 must be rejected with ErrInvalidTask, got %v", err)
	}
	if err := n.UpdateTask(TaskAttributes{Status: TaskStatusPending, Importance: 4, EffortMin: 30}); err != nil {
		t.Fatalf("valid attributes rejected: %v", err)
	}
	if n.Task.Importance != 4 || n.Task.EffortMin != 30 {
		t.Fatalf("attributes not applied: %+v", n.Task)
	}
	if err := n.UpdateTask(TaskAttributes{Status: TaskStatus("bogus")}); !errors.Is(err, ErrInvalidTaskStatus) {
		t.Fatalf("bogus status must be rejected with ErrInvalidTaskStatus, got %v", err)
	}
}

func TestTaskfulConsistencyInvariant(t *testing.T) {
	// Task != nil must imply Type == task and vice versa.
	n, _ := NewNote("n1", NoteTypeTask, "x")
	if n.Task == nil {
		t.Fatalf("task note must carry task attributes")
	}
	if err := n.Validate(); err != nil {
		t.Fatalf("task note with attributes must validate: %v", err)
	}
	// Break the invariant manually: Validate must catch it.
	n.Task = nil
	if err := n.Validate(); err == nil {
		t.Fatalf("Validate must reject task-type note without attributes")
	}
}

func TestValidateRejectsTaskAttributesOnNonTaskNote(t *testing.T) {
	// Taskness iff: Type == task <=> Task != nil. TestTaskfulConsistencyInvariant
	// pins the forward half; pin the reverse direction here.
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	n.Task = &TaskAttributes{Status: TaskStatusPending, Importance: 3}
	if err := n.Validate(); !errors.Is(err, ErrInvalidTask) {
		t.Fatalf("Validate must reject task attributes on a non-task note (ErrInvalidTask), got %v", err)
	}
}

func TestUpdateTaskOnInfoNoteFails(t *testing.T) {
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	err := n.UpdateTask(TaskAttributes{Status: TaskStatusPending, Importance: 3})
	if !errors.Is(err, ErrNotActionable) {
		t.Fatalf("UpdateTask on a non-actionable note must return ErrNotActionable, got %v", err)
	}
}

func TestValidateRejectsInvalidPrivacy(t *testing.T) {
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	n.Privacy = PrivacyScope("public-extreme")
	if err := n.Validate(); err == nil {
		t.Fatalf("bogus privacy scope must be rejected")
	}
}

func TestSoftDeleteSetsDeletedAt(t *testing.T) {
	now := time.Now()
	n, _ := NewNote("n1", NoteTypeInfo, "x")
	n.SoftDelete(now)
	if n.DeletedAt == nil || !n.DeletedAt.Equal(now) {
		t.Fatalf("DeletedAt not set correctly")
	}
}

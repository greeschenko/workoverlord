package domain

import (
	"errors"
	"testing"
	"time"
)

// TestMergeTaskProposal locks the delta semantics: a proposal carries pointer
// fields so "leave unchanged" is distinct from "set to zero", and the merged
// result must pass the same validation as a human PATCH.
func TestMergeTaskProposal(t *testing.T) {
	due := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	base := TaskAttributes{
		Status:     TaskStatusPending,
		Importance: 2,
		EffortMin:  15,
		DueAt:      &due,
		Recurrence: &Recurrence{Frequency: FrequencyWeekly, Interval: 1},
	}

	// Empty proposal leaves everything untouched.
	merged, err := MergeTaskProposal(base, TaskProposal{})
	if err != nil {
		t.Fatalf("empty proposal: %v", err)
	}
	if merged.Status != base.Status || merged.Importance != base.Importance ||
		merged.EffortMin != base.EffortMin || merged.DueAt == nil ||
		merged.Recurrence == nil {
		t.Fatalf("empty proposal changed state: %+v", merged)
	}

	// Deltas replace only the named fields.
	imp := 5
	eff := 45
	merged, err = MergeTaskProposal(base, TaskProposal{Importance: &imp, EffortMin: &eff})
	if err != nil {
		t.Fatalf("delta merge: %v", err)
	}
	if merged.Importance != 5 || merged.EffortMin != 45 {
		t.Fatalf("delta not applied: %+v", merged)
	}
	if merged.Status != TaskStatusPending || merged.DueAt == nil || merged.Recurrence == nil {
		t.Fatalf("untouched fields leaked: %+v", merged)
	}

	// A proposed recurrence without a due anchor must fail like a human PATCH.
	rec := &Recurrence{Frequency: FrequencyDaily, Interval: 1}
	noDue := base
	noDue.DueAt = nil
	if _, err := MergeTaskProposal(noDue, TaskProposal{Recurrence: rec}); !errors.Is(err, ErrInvalidTask) {
		t.Fatalf("recurrence without anchor: want ErrInvalidTask, got %v", err)
	}

	// Invalid delta values are rejected (same sentinels as human input).
	bad := TaskStatus("paused")
	if _, err := MergeTaskProposal(base, TaskProposal{Status: &bad}); !errors.Is(err, ErrInvalidTaskStatus) {
		t.Fatalf("invalid status: want ErrInvalidTaskStatus, got %v", err)
	}
}

func taskNote(id string) *Note {
	n, err := NewNote(id, NoteTypeTask, "Task "+id)
	if err != nil {
		panic(err)
	}
	return n
}

// TestValidateTaskProposal locks the guardrail set for task proposals: they
// must pass the same invariants as a human PATCH on the target note.
func TestValidateTaskProposal(t *testing.T) {
	target := taskNote("p-note")
	imp := 5

	cases := []struct {
		name string
		note *Note
		p    TaskProposal
		want error
	}{
		{
			name: "valid delta",
			note: target,
			p:    TaskProposal{ID: "p1", NoteID: "p-note", Importance: &imp},
			want: nil,
		},
		{"missing proposal id", target, TaskProposal{NoteID: "p-note"}, ErrInvalidProposal},
		{"missing note id", target, TaskProposal{ID: "p1"}, ErrInvalidProposal},
		{"missing note", nil, TaskProposal{ID: "p1", NoteID: "p-missing"}, ErrNotFound},
		{
			"deleted note",
			func() *Note {
				n := taskNote("p-del")
				n.DeletedAt = &time.Time{}
				return n
			}(),
			TaskProposal{ID: "p1", NoteID: "p-del"},
			ErrNoteDeleted,
		},
		{
			"non-task note",
			mkTestNote("p-info", NoteTypeInfo, "info", PrivacyPublic),
			TaskProposal{ID: "p1", NoteID: "p-info"},
			ErrInvalidTask,
		},
		{
			"invalid status delta",
			target,
			TaskProposal{ID: "p1", NoteID: "p-note", Status: ptrStatus("paused")},
			ErrInvalidTaskStatus,
		},
		{
			"recurrence without due anchor",
			target, // default task has no DueAt
			TaskProposal{ID: "p1", NoteID: "p-note",
				Recurrence: &Recurrence{Frequency: FrequencyWeekly, Interval: 1}},
			ErrInvalidTask,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateTaskProposal(tc.note, tc.p)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("expected nil, got %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}

// TestValidateTaskProposalRecurrenceWithAnchor accepts a valid task proposal
// that adds both the recurrence rule and the due anchor in one go.
func TestValidateTaskProposalRecurrenceWithAnchor(t *testing.T) {
	due := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	p := TaskProposal{
		ID:         "p1",
		NoteID:     "p-note",
		DueAt:      &due,
		Recurrence: &Recurrence{Frequency: FrequencyDaily, Interval: 2},
	}
	if err := ValidateTaskProposal(taskNote("p-note"), p); err != nil {
		t.Fatalf("anchor+recurrence proposal: %v", err)
	}
}

// TestValidatePlanProposal locks the guardrails for creating a note from an
// AI plan: identical invariants to note creation, plus parent constraints.
func TestValidatePlanProposal(t *testing.T) {
	parent := mkTestNote("plan-parent", NoteTypeGoal, "Quarter", PrivacyPublic)
	deleted := mkTestNote("plan-del", NoteTypeInfo, "gone", PrivacyPublic)
	deleted.DeletedAt = &time.Time{}
	existing := []Note{*parent, *deleted}

	cases := []struct {
		name  string
		notes []Note
		p     PlanProposal
		want  error
	}{
		{
			"valid plan under parent",
			existing,
			PlanProposal{ID: "p1", Title: "Break down quarter", Type: NoteTypeTask, ParentID: "plan-parent"},
			nil,
		},
		{"missing proposal id", existing, PlanProposal{Title: "x"}, ErrInvalidProposal},
		{"empty title", existing, PlanProposal{ID: "p1", Title: "  "}, ErrEmptyTitle},
		{"bogus type", existing, PlanProposal{ID: "p1", Title: "x", Type: NoteType("bogus")}, ErrInvalidNoteType},
		{
			"task attributes on info",
			existing,
			PlanProposal{ID: "p1", Title: "x", Type: NoteTypeInfo,
				Task: &TaskAttributes{Status: TaskStatusPending, Importance: 3}},
			ErrInvalidTask,
		},
		{
			"invalid task attributes",
			existing,
			PlanProposal{ID: "p1", Title: "x", Type: NoteTypeTask,
				Task: &TaskAttributes{Status: TaskStatusPending, Importance: 9}},
			ErrInvalidTask,
		},
		{
			"parent missing",
			existing,
			PlanProposal{ID: "p1", Title: "x", ParentID: "nope"},
			ErrNotFound,
		},
		{
			"parent deleted",
			existing,
			PlanProposal{ID: "p1", Title: "x", ParentID: "plan-del"},
			ErrNoteDeleted,
		},
		{
			"no parent",
			existing,
			PlanProposal{ID: "p1", Title: "Standalone"},
			nil,
		},
		{
			"empty type defaults to info",
			existing,
			PlanProposal{ID: "p1", Title: "Reference note"},
			nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePlanProposal(tc.notes, tc.p)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("expected nil, got %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}

// TestValidatePlanProposalRecurringTask accepts a task plan whose proposed
// attributes anchor the recurrence with a due date.
func TestValidatePlanProposalRecurringTask(t *testing.T) {
	due := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	p := PlanProposal{
		ID:    "p1",
		Title: "Weekly review",
		Type:  NoteTypeTask,
		Task: &TaskAttributes{
			Status:     TaskStatusPending,
			Importance: 3,
			DueAt:      &due,
			Recurrence: &Recurrence{Frequency: FrequencyWeekly, Interval: 1},
		},
	}
	if err := ValidatePlanProposal(nil, p); err != nil {
		t.Fatalf("recurring task plan: %v", err)
	}
}

func ptrStatus(s TaskStatus) *TaskStatus { return &s }

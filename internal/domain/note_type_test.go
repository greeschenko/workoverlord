package domain

import (
	"errors"
	"testing"
)

// TestNoteConvertType pins the full type conversion matrix: any non-task type
// may become any other, task installs default task attributes, and leaving the
// task type drops them. Relation guards for task → non-task live in the
// application (CheckDemote).
func TestNoteConvertType(t *testing.T) {
	cases := []struct {
		name     string
		from     NoteType
		to       NoteType
		wantTask bool
	}{
		{"info to goal", NoteTypeInfo, NoteTypeGoal, false},
		{"goal to plan", NoteTypeGoal, NoteTypePlan, false},
		{"plan to intent", NoteTypePlan, NoteTypeIntent, false},
		{"info to task", NoteTypeInfo, NoteTypeTask, true},
		{"goal to task", NoteTypeGoal, NoteTypeTask, true},
		{"task to info", NoteTypeTask, NoteTypeInfo, false},
		{"task to goal", NoteTypeTask, NoteTypeGoal, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, err := NewNote("note-1", tc.from, "Title")
			if err != nil {
				t.Fatalf("new note: %v", err)
			}
			if err := n.ConvertType(tc.to); err != nil {
				t.Fatalf("convert: %v", err)
			}
			if n.Type != tc.to {
				t.Fatalf("type: got %s want %s", n.Type, tc.to)
			}
			if (n.Task != nil) != tc.wantTask {
				t.Fatalf("task presence: got %v want %v", n.Task != nil, tc.wantTask)
			}
			if tc.wantTask && (n.Task.Status != TaskStatusPending || n.Task.Importance != 3) {
				t.Fatalf("task defaults not installed: %+v", n.Task)
			}
			if err := n.Validate(); err != nil {
				t.Fatalf("converted note must validate: %v", err)
			}
		})
	}
}

func TestNoteConvertTypeSameTypeIsNoOp(t *testing.T) {
	n, _ := NewNote("note-1", NoteTypeInfo, "Title")
	before := n.UpdatedAt
	if err := n.ConvertType(NoteTypeInfo); err != nil {
		t.Fatalf("same type: %v", err)
	}
	if !n.UpdatedAt.Equal(before) {
		t.Fatal("same-type conversion must not touch the note")
	}
}

func TestNoteConvertTypeRejectsInvalidTarget(t *testing.T) {
	n, _ := NewNote("note-1", NoteTypeInfo, "Title")
	if err := n.ConvertType(NoteType("bogus")); !errors.Is(err, ErrInvalidNoteType) {
		t.Fatalf("expected ErrInvalidNoteType, got %v", err)
	}
}

func TestNoteConvertTypeRejectsDeletedNote(t *testing.T) {
	n, _ := NewNote("note-1", NoteTypeInfo, "Title")
	n.SoftDelete(n.UpdatedAt)
	if err := n.ConvertType(NoteTypeGoal); !errors.Is(err, ErrNoteDeleted) {
		t.Fatalf("expected ErrNoteDeleted, got %v", err)
	}
}

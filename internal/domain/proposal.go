package domain

import (
	"fmt"
	"strings"
	"time"
)

// ProposalKind distinguishes the structural changes an AI can suggest.
type ProposalKind string

const (
	// ProposalKindTask suggests a partial change to one existing task note.
	ProposalKindTask ProposalKind = "task"
	// ProposalKindPlan suggests creating a new note (an AI plan item),
	// optionally attached under an existing parent via part_of.
	ProposalKindPlan ProposalKind = "plan"
)

// Valid reports whether k is a known proposal kind.
func (k ProposalKind) Valid() bool { return k == ProposalKindTask || k == ProposalKindPlan }

// TaskProposal suggests changes to one task note. Pointer fields mirror the
// human PATCH merge (domain.MergeTaskAttributes): nil = leave untouched, so
// the AI proposes deltas, never a full rewrite it cannot know about.
type TaskProposal struct {
	ID         string      `json:"id"`
	NoteID     string      `json:"note_id"`
	Reason     string      `json:"reason,omitempty"`
	Status     *TaskStatus `json:"status,omitempty"`
	Importance *int        `json:"importance,omitempty"`
	EffortMin  *int        `json:"effort_min,omitempty"`
	DueAt      *time.Time  `json:"due_at,omitempty"`
	Recurrence *Recurrence `json:"recurrence,omitempty"`
}

// PlanProposal suggests creating a new note — an AI breakdown item — with the
// same invariants as note creation, optionally attached under an existing
// parent (reusing the part_of DAG edge).
type PlanProposal struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Type     NoteType        `json:"type"` // empty = info, like human create
	Task     *TaskAttributes `json:"task,omitempty"`
	ParentID string          `json:"parent_id,omitempty"`
	Reason   string          `json:"reason,omitempty"`
}

// MergeTaskProposal applies a task proposal's deltas over the current task
// attributes using the exact human PATCH merge and validates the result. Pure:
// the returned attributes are the proposed new state, nothing is persisted.
func MergeTaskProposal(current TaskAttributes, p TaskProposal) (TaskAttributes, error) {
	patch := TaskAttributes{}
	if p.Status != nil {
		patch.Status = *p.Status
	}
	if p.Importance != nil {
		patch.Importance = *p.Importance
	}
	if p.EffortMin != nil {
		patch.EffortMin = *p.EffortMin
	}
	if p.DueAt != nil {
		patch.DueAt = p.DueAt
	}
	if p.Recurrence != nil {
		patch.Recurrence = p.Recurrence
	}
	return MergeTaskAttributes(current, patch)
}

// ValidateTaskProposal enforces the same invariants as a human PATCH on the
// target note: the note must exist, not be deleted, be actionable, and the
// merged attributes must validate. It is a pure function over the note
// snapshot, so a rejected proposal never touches state.
func ValidateTaskProposal(note *Note, p TaskProposal) error {
	if p.ID == "" || p.NoteID == "" {
		return fmt.Errorf("%w: proposal id and note_id are required", ErrInvalidProposal)
	}
	if note == nil {
		return fmt.Errorf("%w: note %s", ErrNotFound, p.NoteID)
	}
	if note.IsDeleted() {
		return fmt.Errorf("%w: note %s", ErrNoteDeleted, p.NoteID)
	}
	if note.Type != NoteTypeTask || note.Task == nil {
		return fmt.Errorf("%w: note %s is not a task", ErrInvalidTask, p.NoteID)
	}
	if _, err := MergeTaskProposal(*note.Task, p); err != nil {
		return err
	}
	return nil
}

// ValidatePlanProposal enforces the invariants of creating a note from an AI
// plan: the same title/type/task-attributes rules as note creation, and —
// when a parent is named — the parent must exist and not be deleted. Pure over
// the current note snapshot; rejected proposals never touch state.
func ValidatePlanProposal(notes []Note, p PlanProposal) error {
	if p.ID == "" {
		return fmt.Errorf("%w: proposal id is required", ErrInvalidProposal)
	}
	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("%w", ErrEmptyTitle)
	}
	nt := p.Type
	if nt == "" {
		nt = NoteTypeInfo
	}
	if !nt.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidNoteType, p.Type)
	}
	if p.Task != nil {
		if nt != NoteTypeTask {
			return fmt.Errorf("%w: task attributes on %s note", ErrInvalidTask, nt)
		}
		if err := p.Task.Validate(); err != nil {
			return err
		}
	}
	if p.ParentID != "" {
		for i := range notes {
			if notes[i].ID != p.ParentID {
				continue
			}
			if notes[i].IsDeleted() {
				return fmt.Errorf("%w: parent %s is deleted", ErrNoteDeleted, p.ParentID)
			}
			return nil
		}
		return fmt.Errorf("%w: parent %s", ErrNotFound, p.ParentID)
	}
	return nil
}

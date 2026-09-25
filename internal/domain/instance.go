package domain

import (
	"fmt"
	"time"
)

// TaskInstance is one concrete occurrence of a task note template. A task
// note with a Recurrence generates one instance per occurrence; a one-off task
// generates exactly one copy (the only place the two models meet). Instances
// are their own aggregate referencing the note by id — like Attachments — so
// the template note keeps its identity while occurrences live their own life.
type TaskInstance struct {
	ID        string     `json:"id"`
	NoteID    string     `json:"note_id"`
	DueAt     time.Time  `json:"due_at"`
	Status    TaskStatus `json:"status"`
	Override  bool       `json:"override"` // manually owned; materialization leaves it in place
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// NewTaskInstance builds a pending instance for an occurrence of the template
// note. The occurrence time is the due time of this concrete copy.
func NewTaskInstance(id, noteID string, dueAt time.Time) (*TaskInstance, error) {
	if id == "" {
		return nil, fmt.Errorf("%w: instance id is required", ErrInvalidInstance)
	}
	if noteID == "" {
		return nil, fmt.Errorf("%w: note id is required", ErrInvalidInstance)
	}
	if dueAt.IsZero() {
		return nil, fmt.Errorf("%w: due_at is required", ErrInvalidInstance)
	}
	now := time.Now().UTC()
	return &TaskInstance{
		ID:        id,
		NoteID:    noteID,
		DueAt:     dueAt.UTC(),
		Status:    TaskStatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// Validate enforces the instance invariants.
func (in *TaskInstance) Validate() error {
	if in.ID == "" || in.NoteID == "" {
		return fmt.Errorf("%w: id and note_id are required", ErrInvalidInstance)
	}
	if in.DueAt.IsZero() {
		return fmt.Errorf("%w: due_at is required", ErrInvalidInstance)
	}
	if !in.Status.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidTaskStatus, in.Status)
	}
	return nil
}

// IsTerminal reports whether the instance is done or cancelled. Terminal
// instances are immutable: their status cannot change.
func (in *TaskInstance) IsTerminal() bool {
	return in.Status == TaskStatusDone || in.Status == TaskStatusCancelled
}

// SetStatus applies a status transition. Terminal instances are immutable:
// changing them to a different status is rejected (a same-status update is a
// harmless no-op).
func (in *TaskInstance) SetStatus(st TaskStatus, at time.Time) error {
	if !st.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidTaskStatus, st)
	}
	if in.IsTerminal() && st != in.Status {
		return fmt.Errorf("%w: instance %s is %s", ErrInstanceTerminal, in.ID, in.Status)
	}
	in.Status = st
	in.UpdatedAt = at
	return nil
}

// Complete marks the instance done (terminal).
func (in *TaskInstance) Complete(at time.Time) error { return in.SetStatus(TaskStatusDone, at) }

// Cancel marks the instance cancelled (terminal).
func (in *TaskInstance) Cancel(at time.Time) error { return in.SetStatus(TaskStatusCancelled, at) }

// SetOverride flags the instance as manually owned. Overridden instances are
// never regenerated or replaced by materialization.
func (in *TaskInstance) SetOverride(v bool, at time.Time) {
	in.Override = v
	in.UpdatedAt = at
}

// InstanceTemplate is the read-only input describing the series to materialize.
type InstanceTemplate struct {
	NoteID     string
	DueAt      *time.Time  // series anchor; nil means "no occurrences"
	Recurrence *Recurrence // nil = one-off
}

// MaterializeOptions shapes the generated window.
type MaterializeOptions struct {
	// Now anchors the window. Zero means time.Now.
	Now time.Time
	// Horizon bounds how far ahead recurrence generates occurrences. Zero
	// falls back to defaultMaterializeHorizon.
	Horizon time.Duration
	// Existing are the occurrences already materialized for this template.
	// Materialization never regenerates an occupied slot.
	Existing []TaskInstance
}

// defaultMaterializeHorizon is how far ahead a recurring series is generated
// from the materialization point.
const defaultMaterializeHorizon = 14 * 24 * time.Hour

// Materialize computes the occurrence schedule for a task template — the pure
// rule behind instance materialization:
//
//   - one-off (no recurrence): exactly one copy at the due anchor, and only
//     when the note does not already have an instance (a task has one copy).
//   - recurring: every occurrence of the series within
//     [Now - one period, Now + Horizon]. The single-period back-window keeps
//     an immediately-missed occurrence actionable instead of silently
//     skipping it. Occurrences beyond that are never back-filled.
//   - an occurrence slot already occupied by an existing instance (any status,
//     including Override) is not regenerated, so repeated calls are
//     idempotent and manual edits are respected.
//
// Occurrences are returned in ascending order. A template without an anchor
// (or a one-off with no due date) yields nothing.
func Materialize(tpl InstanceTemplate, opts MaterializeOptions) ([]time.Time, error) {
	if tpl.Recurrence != nil {
		if err := tpl.Recurrence.Validate(); err != nil {
			return nil, err
		}
	}
	if tpl.DueAt == nil {
		return nil, nil
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	if opts.Horizon <= 0 {
		opts.Horizon = defaultMaterializeHorizon
	}

	if tpl.Recurrence == nil {
		if hasAnyInstance(tpl, opts.Existing) {
			return nil, nil // one-off — the single copy already exists
		}
		return []time.Time{tpl.DueAt.UTC()}, nil
	}

	period := periodOf(tpl.Recurrence)
	start := opts.Now.Add(-period)
	end := opts.Now.Add(opts.Horizon)
	step := tpl.Recurrence.Interval
	anchor := tpl.DueAt.UTC()

	var out []time.Time
	for k := 0; ; k++ {
		occ := addFrequency(anchor, tpl.Recurrence.Frequency, k*step)
		if occ.Before(start) {
			continue // skip distant past occurrences (never back-fill history)
		}
		if occ.After(end) {
			break
		}
		if !slotOccupied(tpl, opts.Existing, occ) {
			out = append(out, occ)
		}
	}
	return out, nil
}

// hasAnyInstance reports whether the note already has any instance — the
// one-off "exactly one copy" guard.
func hasAnyInstance(tpl InstanceTemplate, existing []TaskInstance) bool {
	for _, ex := range existing {
		if ex.NoteID == tpl.NoteID {
			return true
		}
	}
	return false
}

// slotOccupied reports whether an occurrence time already has an instance.
func slotOccupied(tpl InstanceTemplate, existing []TaskInstance, occ time.Time) bool {
	for _, ex := range existing {
		if ex.NoteID == tpl.NoteID && ex.DueAt.Equal(occ) {
			return true
		}
	}
	return false
}

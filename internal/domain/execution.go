package domain

import (
	"fmt"
	"time"
)

// ExecutionStatus is the lifecycle state of an Execution record.
type ExecutionStatus string

const (
	// ExecutionStatusOpen is a live work session on a task note.
	ExecutionStatusOpen ExecutionStatus = "open"
	// ExecutionStatusDone marks the session completed (terminal).
	ExecutionStatusDone ExecutionStatus = "done"
	// ExecutionStatusCancelled marks the session abandoned (terminal).
	ExecutionStatusCancelled ExecutionStatus = "cancelled"
	// ExecutionStatusDeferred parks the session; it can later reopen to open.
	ExecutionStatusDeferred ExecutionStatus = "deferred"
)

// Valid reports whether the status is a known ExecutionStatus.
func (s ExecutionStatus) Valid() bool {
	switch s {
	case ExecutionStatusOpen, ExecutionStatusDone, ExecutionStatusCancelled, ExecutionStatusDeferred:
		return true
	}
	return false
}

// Execution is a record of one work session on a task note. A note has at most
// one open execution at a time; terminal records (done, cancelled) are
// immutable; deferred records may reopen. Sessions are note-level (not
// instance-level), so the same history feeds every view of the task.
type Execution struct {
	ID        string          `json:"id"`
	NoteID    string          `json:"note_id"`
	Status    ExecutionStatus `json:"status"`
	EffortMin int             `json:"effort_min"` // actual minutes recorded when the session closes
	StartedAt time.Time       `json:"started_at"`
	EndedAt   *time.Time      `json:"ended_at,omitempty"` // nil while open
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// NewExecution opens a work session for a note. at is the session start; a
// zero value falls back to the current UTC time.
func NewExecution(id, noteID string, at time.Time) (*Execution, error) {
	if id == "" {
		return nil, fmt.Errorf("%w: execution id is required", ErrInvalidExecution)
	}
	if noteID == "" {
		return nil, fmt.Errorf("%w: note id is required", ErrInvalidExecution)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return &Execution{
		ID:        id,
		NoteID:    noteID,
		Status:    ExecutionStatusOpen,
		StartedAt: at.UTC(),
		CreatedAt: at.UTC(),
		UpdatedAt: at.UTC(),
	}, nil
}

// Validate enforces the Execution invariants.
func (ex *Execution) Validate() error {
	if ex.ID == "" || ex.NoteID == "" {
		return fmt.Errorf("%w: id and note_id are required", ErrInvalidExecution)
	}
	if !ex.Status.Valid() {
		return fmt.Errorf("%w: unknown status %q", ErrInvalidExecution, ex.Status)
	}
	if ex.StartedAt.IsZero() {
		return fmt.Errorf("%w: started_at is required", ErrInvalidExecution)
	}
	if ex.EffortMin < 0 {
		return fmt.Errorf("%w: effort_min cannot be negative", ErrInvalidExecution)
	}
	return nil
}

// IsTerminal reports whether the record is closed for good.
func (ex *Execution) IsTerminal() bool {
	return ex.Status == ExecutionStatusDone || ex.Status == ExecutionStatusCancelled
}

// Close ends a session with an outcome (done, cancelled or deferred) and
// records the actual effort in minutes. Terminal records are immutable: any
// different outcome is rejected with ErrExecutionTerminal (a same-status
// close stays a harmless no-op).
func (ex *Execution) Close(outcome ExecutionStatus, effortMin int, at time.Time) error {
	if !outcome.Valid() {
		return fmt.Errorf("%w: unknown outcome %q", ErrInvalidExecution, outcome)
	}
	if outcome == ExecutionStatusOpen {
		return fmt.Errorf("%w: closing must target done, cancelled or deferred", ErrInvalidExecution)
	}
	if effortMin < 0 {
		return fmt.Errorf("%w: effort_min cannot be negative", ErrInvalidExecution)
	}
	if ex.IsTerminal() {
		if outcome == ex.Status {
			return nil // no-op
		}
		return fmt.Errorf("%w: execution %s is %s", ErrExecutionTerminal, ex.ID, ex.Status)
	}
	ex.Status = outcome
	ex.EffortMin = effortMin
	ended := at.UTC()
	ex.EndedAt = &ended
	ex.UpdatedAt = at.UTC()
	return nil
}

// Reopen restarts a deferred session — the only way back to open. The stale
// end time is cleared so a reopened session is treated as a fresh one.
func (ex *Execution) Reopen(at time.Time) error {
	if ex.IsTerminal() {
		return fmt.Errorf("%w: execution %s is %s", ErrExecutionTerminal, ex.ID, ex.Status)
	}
	if ex.Status != ExecutionStatusDeferred {
		return fmt.Errorf("%w: only a deferred execution can reopen", ErrInvalidExecution)
	}
	ex.Status = ExecutionStatusOpen
	ex.EndedAt = nil
	ex.UpdatedAt = at.UTC()
	return nil
}

// EffortStats aggregates one note's execution history for the scheduler.
type EffortStats struct {
	// ObservedEffortMin is the effort of the most recent done execution; 0
	// means there is no history to trust yet.
	ObservedEffortMin int
	// DeferralCount is how many sessions the note has deferred.
	DeferralCount int
}

// FoldExecutionStats is a pure fold over an execution snapshot: per note it
// counts deferred sessions and keeps the most recent done session's effort.
// Input order does not matter — the newest StartedAt wins, so ties resolve to
// the first occurrence in the input.
func FoldExecutionStats(execs []Execution) map[string]EffortStats {
	type fold struct {
		effort    int
		doneSince time.Time
		deferrals int
	}
	byNote := make(map[string]*fold)
	for i := range execs {
		ex := &execs[i]
		f := byNote[ex.NoteID]
		if f == nil {
			f = &fold{}
			byNote[ex.NoteID] = f
		}
		if ex.Status == ExecutionStatusDeferred {
			f.deferrals++
		}
		if ex.Status == ExecutionStatusDone && ex.StartedAt.After(f.doneSince) {
			f.effort = ex.EffortMin
			f.doneSince = ex.StartedAt
		}
	}
	out := make(map[string]EffortStats, len(byNote))
	for noteID, f := range byNote {
		if f.deferrals > 0 || f.effort > 0 {
			out[noteID] = EffortStats{ObservedEffortMin: f.effort, DeferralCount: f.deferrals}
		}
	}
	return out
}

package domain

import (
	"errors"
	"testing"
	"time"
)

var execStart = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
var execEnd = execStart.Add(time.Hour)

func mustExec(t *testing.T, id, noteID string, at time.Time) *Execution {
	t.Helper()
	ex, err := NewExecution(id, noteID, at)
	if err != nil {
		t.Fatalf("new execution: %v", err)
	}
	return ex
}

func TestNewExecutionDefaultsOpen(t *testing.T) {
	ex, err := NewExecution("e1", "n1", execStart)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if ex.ID != "e1" || ex.NoteID != "n1" {
		t.Fatalf("ids not applied: %+v", ex)
	}
	if ex.Status != ExecutionStatusOpen {
		t.Fatalf("new executions must be open: %+v", ex)
	}
	if !ex.StartedAt.Equal(execStart) || !ex.CreatedAt.Equal(execStart) || !ex.UpdatedAt.Equal(execStart) {
		t.Fatalf("timestamps not applied: %+v", ex)
	}
	if ex.EndedAt != nil {
		t.Fatalf("an open execution has no ended_at: %+v", ex)
	}
	if ex.IsTerminal() {
		t.Fatalf("open must not be terminal: %+v", ex)
	}
}

func TestNewExecutionRequiresFields(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		noteID string
	}{
		{"empty id", "", "n1"},
		{"empty note id", "e1", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := NewExecution(c.id, c.noteID, execStart); !errors.Is(err, ErrInvalidExecution) {
				t.Fatalf("expected ErrInvalidExecution, got %v", err)
			}
		})
	}
}

func TestExecutionValidate(t *testing.T) {
	ex := mustExec(t, "e1", "n1", execStart)
	if err := ex.Validate(); err != nil {
		t.Fatalf("valid execution must validate, got %v", err)
	}
	bad := *ex
	bad.Status = ExecutionStatus("paused")
	if err := bad.Validate(); !errors.Is(err, ErrInvalidExecution) {
		t.Fatalf("bogus status must be rejected, got %v", err)
	}
	neg := *ex
	neg.EffortMin = -5
	if err := neg.Validate(); !errors.Is(err, ErrInvalidExecution) {
		t.Fatalf("negative effort must be rejected, got %v", err)
	}
}

func TestExecutionCloseRecordsOutcome(t *testing.T) {
	ex := mustExec(t, "e1", "n1", execStart)
	if err := ex.Close(ExecutionStatusDone, 45, execEnd); err != nil {
		t.Fatalf("close done: %v", err)
	}
	if ex.Status != ExecutionStatusDone || ex.EffortMin != 45 {
		t.Fatalf("close not applied: %+v", ex)
	}
	if ex.EndedAt == nil || !ex.EndedAt.Equal(execEnd) {
		t.Fatalf("close must record ended_at: %+v", ex)
	}
	if !ex.IsTerminal() {
		t.Fatalf("done must be terminal: %+v", ex)
	}

	// cancelled is equally terminal.
	ex2 := mustExec(t, "e2", "n1", execStart)
	if err := ex2.Close(ExecutionStatusCancelled, 0, execEnd); err != nil {
		t.Fatalf("close cancelled: %v", err)
	}
	if !ex2.IsTerminal() {
		t.Fatalf("cancelled must be terminal: %+v", ex2)
	}
}

func TestExecutionTerminalImmutability(t *testing.T) {
	ex := mustExec(t, "e1", "n1", execStart)
	if err := ex.Close(ExecutionStatusDone, 20, execEnd); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := ex.Close(ExecutionStatusCancelled, 0, execEnd.Add(time.Minute)); !errors.Is(err, ErrExecutionTerminal) {
		t.Fatalf("terminal execution must reject other outcomes, got %v", err)
	}
	// Same-status close stays a harmless no-op.
	if err := ex.Close(ExecutionStatusDone, 0, execEnd); err != nil {
		t.Fatalf("same-status close must be a no-op, got %v", err)
	}
}

func TestExecutionDeferAndReopen(t *testing.T) {
	ex := mustExec(t, "e1", "n1", execStart)
	if err := ex.Close(ExecutionStatusDeferred, 30, execEnd); err != nil {
		t.Fatalf("defer: %v", err)
	}
	if ex.IsTerminal() {
		t.Fatalf("deferred must not be terminal: %+v", ex)
	}
	if ex.EndedAt == nil {
		t.Fatalf("deferred records its end: %+v", ex)
	}
	// Deferred -> open restarts the session.
	if err := ex.Reopen(execEnd.Add(24 * time.Hour)); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if ex.Status != ExecutionStatusOpen || ex.EndedAt != nil {
		t.Fatalf("reopen must restart the session: %+v", ex)
	}
}

func TestExecutionReopenOnlyFromDeferred(t *testing.T) {
	ex := mustExec(t, "e1", "n1", execStart) // open
	if err := ex.Reopen(execEnd); !errors.Is(err, ErrInvalidExecution) {
		t.Fatalf("an open execution cannot reopen, got %v", err)
	}
	done := mustExec(t, "e2", "n1", execStart)
	if err := done.Close(ExecutionStatusDone, 10, execEnd); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := done.Reopen(execEnd); !errors.Is(err, ErrExecutionTerminal) {
		t.Fatalf("a done execution cannot reopen, got %v", err)
	}
}

func TestExecutionCloseValidation(t *testing.T) {
	ex := mustExec(t, "e1", "n1", execStart)
	if err := ex.Close(ExecutionStatus("paused"), 0, execEnd); !errors.Is(err, ErrInvalidExecution) {
		t.Fatalf("bogus outcome must be rejected, got %v", err)
	}
	if err := ex.Close(ExecutionStatusOpen, 0, execEnd); !errors.Is(err, ErrInvalidExecution) {
		t.Fatalf("closing to open must be rejected, got %v", err)
	}
	if err := ex.Close(ExecutionStatusDone, -1, execEnd); !errors.Is(err, ErrInvalidExecution) {
		t.Fatalf("negative effort must be rejected, got %v", err)
	}
}

func TestFoldExecutionStats(t *testing.T) {
	t1 := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(2 * time.Hour)
	t3 := t1.Add(5 * time.Hour)
	execs := []Execution{
		{NoteID: "n1", Status: ExecutionStatusDeferred, StartedAt: t1, EffortMin: 30},
		{NoteID: "n1", Status: ExecutionStatusDone, StartedAt: t2, EffortMin: 25},
		{NoteID: "n1", Status: ExecutionStatusDeferred, StartedAt: t3, EffortMin: 40},
		{NoteID: "n2", Status: ExecutionStatusDone, StartedAt: t1, EffortMin: 10},
		{NoteID: "n3", Status: ExecutionStatusOpen, StartedAt: t1, EffortMin: 0},
	}
	stats := FoldExecutionStats(execs)
	n1, ok := stats["n1"]
	if !ok {
		t.Fatalf("n1 must be present: %+v", stats)
	}
	// Two deferreds -> count 2; the most recent done carries 25.
	if n1.DeferralCount != 2 || n1.ObservedEffortMin != 25 {
		t.Fatalf("n1 stats: got deferrals=%d observed=%d want 2/25", n1.DeferralCount, n1.ObservedEffortMin)
	}
	n2, ok := stats["n2"]
	if !ok || n2.DeferralCount != 0 || n2.ObservedEffortMin != 10 {
		t.Fatalf("n2 stats: %+v", stats)
	}
	// An open execution contributes nothing (no deferral, no observed effort).
	if _, ok := stats["n3"]; ok {
		t.Fatalf("open executions must not produce stats: %+v", stats)
	}
	if len(stats) != 2 {
		t.Fatalf("expected only notes with signal, got %+v", stats)
	}
}

func TestFoldExecutionStatsOrderIndependent(t *testing.T) {
	// The rule is "the most recent done execution wins", regardless of input
	// order — the pure function must not rely on the store's ordering.
	t1 := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	shuffled := []Execution{
		{NoteID: "n1", Status: ExecutionStatusDone, StartedAt: t1, EffortMin: 5},
		{NoteID: "n1", Status: ExecutionStatusDone, StartedAt: t2, EffortMin: 60},
	}
	stats := FoldExecutionStats(shuffled)
	if got := stats["n1"].ObservedEffortMin; got != 60 {
		t.Fatalf("most recent done must win regardless of order, got %d", got)
	}
}

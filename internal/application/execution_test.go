package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/storage/memory"
)

// mutableClock lets tests advance time between sessions so ordering and
// stats assertions stay deterministic.
type mutableClock struct{ t time.Time }

func (c *mutableClock) now() time.Time          { return c.t }
func (c *mutableClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newAppWithClock(t *testing.T, now func() time.Time) *Services {
	t.Helper()
	return New(memory.New(), memory.NewBlobStore(), WithClock(now))
}

func execTask(t *testing.T, svc *Services, title string) *domain.Note {
	t.Helper()
	n, err := svc.Notes.CreateNote(context.Background(), CreateNoteInput{
		Type:  domain.NoteTypeTask,
		Title: title,
		Task:  &domain.TaskAttributes{Status: domain.TaskStatusPending, Importance: 3},
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	return n
}

func TestExecutionStartOpensSession(t *testing.T) {
	svc := newAppFrozen(t)
	n := execTask(t, svc, "Work")

	ex, err := svc.Executions.Start(context.Background(), n.ID)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if ex.NoteID != n.ID || ex.Status != domain.ExecutionStatusOpen {
		t.Fatalf("bad execution: %+v", ex)
	}
	if !ex.StartedAt.Equal(fixedNow) {
		t.Fatalf("started_at must use the injected clock, got %v", ex.StartedAt)
	}
}

func TestExecutionStartOneOpenPerNote(t *testing.T) {
	svc := newAppFrozen(t)
	n := execTask(t, svc, "Work")

	if _, err := svc.Executions.Start(context.Background(), n.ID); err != nil {
		t.Fatalf("first start: %v", err)
	}
	if _, err := svc.Executions.Start(context.Background(), n.ID); !errors.Is(err, domain.ErrExecutionOpen) {
		t.Fatalf("a second open session must fail with ErrExecutionOpen, got %v", err)
	}
}

func TestExecutionStartGuards(t *testing.T) {
	svc := newAppFrozen(t)

	if _, err := svc.Executions.Start(context.Background(), "ghost"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("start on a missing note must be ErrNotFound, got %v", err)
	}

	info, err := svc.Notes.CreateNote(context.Background(), CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Info"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Executions.Start(context.Background(), info.ID); !errors.Is(err, domain.ErrInvalidExecution) {
		t.Fatalf("start on a non-task note must be ErrInvalidExecution, got %v", err)
	}
}

func TestExecutionEndRecordsOutcome(t *testing.T) {
	svc := newAppFrozen(t)
	n := execTask(t, svc, "Work")
	ex, err := svc.Executions.Start(context.Background(), n.ID)
	if err != nil {
		t.Fatal(err)
	}

	done, err := svc.Executions.End(context.Background(), n.ID, domain.ExecutionStatusDone, 45)
	if err != nil {
		t.Fatalf("end: %v", err)
	}
	if done.ID != ex.ID || done.Status != domain.ExecutionStatusDone || done.EffortMin != 45 {
		t.Fatalf("end not applied: %+v", done)
	}
	if done.EndedAt == nil || !done.EndedAt.Equal(fixedNow) {
		t.Fatalf("end must record the clock: %+v", done)
	}
}

func TestExecutionEndNoOpenSession(t *testing.T) {
	svc := newAppFrozen(t)
	n := execTask(t, svc, "Work")

	if _, err := svc.Executions.End(context.Background(), n.ID, domain.ExecutionStatusDone, 0); !errors.Is(err, domain.ErrNoOpenExecution) {
		t.Fatalf("ending with no open session must fail with ErrNoOpenExecution, got %v", err)
	}
}

func TestExecutionEndIncorrectOutcomeRejected(t *testing.T) {
	svc := newAppFrozen(t)
	n := execTask(t, svc, "Work")
	if _, err := svc.Executions.Start(context.Background(), n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Executions.End(context.Background(), n.ID, domain.ExecutionStatus("paused"), 0); !errors.Is(err, domain.ErrInvalidExecution) {
		t.Fatalf("bogus outcome must be rejected, got %v", err)
	}
}

func TestExecutionDeferAndReopen(t *testing.T) {
	clock := &mutableClock{t: fixedNow}
	svc := newAppWithClock(t, clock.now)
	n := execTask(t, svc, "Work")

	ex, err := svc.Executions.Start(context.Background(), n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Executions.End(context.Background(), n.ID, domain.ExecutionStatusDeferred, 20); err != nil {
		t.Fatalf("defer: %v", err)
	}
	clock.advance(time.Hour)

	re, err := svc.Executions.Reopen(context.Background(), ex.ID)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if re.Status != domain.ExecutionStatusOpen || re.EndedAt != nil {
		t.Fatalf("reopen must restart the session: %+v", re)
	}

	// The reopened session can be ended normally afterwards.
	clock.advance(time.Hour)
	done, err := svc.Executions.End(context.Background(), n.ID, domain.ExecutionStatusDone, 30)
	if err != nil {
		t.Fatalf("end after reopen: %v", err)
	}
	if done.Status != domain.ExecutionStatusDone || done.EffortMin != 30 {
		t.Fatalf("end after reopen: %+v", done)
	}
}

func TestExecutionReopenTerminalRejected(t *testing.T) {
	svc := newAppFrozen(t)
	n := execTask(t, svc, "Work")
	ex, err := svc.Executions.Start(context.Background(), n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Executions.End(context.Background(), n.ID, domain.ExecutionStatusDone, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Executions.Reopen(context.Background(), ex.ID); !errors.Is(err, domain.ErrExecutionTerminal) {
		t.Fatalf("a done session cannot reopen, got %v", err)
	}
}

func TestExecutionReopenMissing(t *testing.T) {
	svc := newAppFrozen(t)
	if _, err := svc.Executions.Reopen(context.Background(), "ghost"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecutionListOldestFirst(t *testing.T) {
	clock := &mutableClock{t: fixedNow}
	svc := newAppWithClock(t, clock.now)
	n := execTask(t, svc, "Work")

	first, err := svc.Executions.Start(context.Background(), n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Executions.End(context.Background(), n.ID, domain.ExecutionStatusDeferred, 15); err != nil {
		t.Fatal(err)
	}
	clock.advance(time.Hour)
	second, err := svc.Executions.Start(context.Background(), n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Executions.End(context.Background(), n.ID, domain.ExecutionStatusDone, 40); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Executions.List(context.Background(), n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != first.ID || got[1].ID != second.ID {
		t.Fatalf("history must be oldest-first: %v", idsOf(got))
	}
	if got[0].Status != domain.ExecutionStatusDeferred || got[1].Status != domain.ExecutionStatusDone {
		t.Fatalf("statuses not recorded: %+v", got)
	}
}

func TestExecutionListGuards(t *testing.T) {
	svc := newAppFrozen(t)
	if _, err := svc.Executions.List(context.Background(), "ghost"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func idsOf(execs []*domain.Execution) []string {
	out := make([]string, len(execs))
	for i, e := range execs {
		out[i] = e.ID
	}
	return out
}

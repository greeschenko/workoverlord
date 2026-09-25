package application

import (
	"context"
	"fmt"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// ExecutionService records work sessions on task notes: starting one session
// per note, ending it with an outcome (done/cancelled/deferred) and reopening
// a deferred session. History is note-level and feeds the scheduler's
// observed-effort and deferral statistics through the read-only stats port.
type ExecutionService struct {
	store repository.Store
	now   func() time.Time
}

// Start opens a work session on a task note. A note has at most one open
// session: starting another one while a session is open fails with
// ErrExecutionOpen.
func (s *ExecutionService) Start(ctx context.Context, noteID string) (*domain.Execution, error) {
	n, err := s.store.Get(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s is deleted", domain.ErrNoteDeleted, noteID)
	}
	if n.Type != domain.NoteTypeTask || n.Task == nil {
		return nil, fmt.Errorf("%w: note %s is not a task", domain.ErrInvalidExecution, noteID)
	}

	existing, err := s.store.ListExecutions(ctx, noteID)
	if err != nil {
		return nil, err
	}
	for _, ex := range existing {
		if ex.Status == domain.ExecutionStatusOpen {
			return nil, fmt.Errorf("%w: note %s", domain.ErrExecutionOpen, noteID)
		}
	}

	ex, err := domain.NewExecution(NewID(), noteID, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.store.CreateExecution(ctx, ex); err != nil {
		return nil, err
	}
	return ex, nil
}

// End closes the note's open session with an outcome (done, cancelled or
// deferred) and records the actual effort in minutes. Ending with no open
// session fails with ErrNoOpenExecution.
func (s *ExecutionService) End(ctx context.Context, noteID string, outcome domain.ExecutionStatus, effortMin int) (*domain.Execution, error) {
	existing, err := s.store.ListExecutions(ctx, noteID)
	if err != nil {
		return nil, err
	}
	var open *domain.Execution
	for _, ex := range existing {
		if ex.Status == domain.ExecutionStatusOpen {
			open = ex
			break
		}
	}
	if open == nil {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNoOpenExecution, noteID)
	}

	if err := open.Close(outcome, effortMin, s.now()); err != nil {
		return nil, err
	}
	if err := open.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.UpdateExecution(ctx, open); err != nil {
		return nil, err
	}
	return open, nil
}

// Reopen restarts a deferred session — the only way back to open. Done and
// cancelled sessions are terminal and reject a reopen with
// ErrExecutionTerminal.
func (s *ExecutionService) Reopen(ctx context.Context, id string) (*domain.Execution, error) {
	ex, err := s.store.GetExecution(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := ex.Reopen(s.now()); err != nil {
		return nil, err
	}
	if err := s.store.UpdateExecution(ctx, ex); err != nil {
		return nil, err
	}
	return ex, nil
}

// List returns a task note's execution history, oldest session first.
func (s *ExecutionService) List(ctx context.Context, noteID string) ([]*domain.Execution, error) {
	n, err := s.store.Get(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s is deleted", domain.ErrNoteDeleted, noteID)
	}
	return s.store.ListExecutions(ctx, noteID)
}

// observedStats loads every execution and folds per-note effort statistics
// for the scheduler snapshot. Read path only: nothing is written.
func observedStats(ctx context.Context, store repository.Store) (map[string]domain.EffortStats, error) {
	all, err := store.ListAllExecutions(ctx)
	if err != nil {
		return nil, err
	}
	execs := make([]domain.Execution, 0, len(all))
	for _, ex := range all {
		execs = append(execs, *ex)
	}
	return domain.FoldExecutionStats(execs), nil
}

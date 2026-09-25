package application

import (
	"context"
	"fmt"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// InstanceService materializes and manages task instances — the concrete
// occurrences of a task note template. Recurring templates generate a new
// occurrence when their current one completes; one-off templates materialize
// a single copy on demand. Materialization is idempotent.
type InstanceService struct {
	store repository.Store
	now   func() time.Time
}

// Materialize generates the missing instances for a task note template:
// recurrence occurrences within the horizon, or the single one-off copy.
// Horizon <= 0 falls back to the domain default. Pass the note id of an
// actionable task template.
func (s *InstanceService) Materialize(ctx context.Context, noteID string, horizon time.Duration) ([]*domain.TaskInstance, error) {
	n, err := s.store.Get(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s is deleted", domain.ErrNoteDeleted, noteID)
	}
	if n.Type != domain.NoteTypeTask || n.Task == nil {
		return nil, fmt.Errorf("%w: note %s is not a task template", domain.ErrInvalidInstance, noteID)
	}

	existing, err := s.store.ListInstances(ctx, noteID)
	if err != nil {
		return nil, err
	}
	existingValues := make([]domain.TaskInstance, 0, len(existing))
	for _, inst := range existing {
		existingValues = append(existingValues, *inst)
	}
	dues, err := domain.Materialize(domain.InstanceTemplate{
		NoteID:     noteID,
		DueAt:      n.Task.DueAt,
		Recurrence: n.Task.Recurrence,
	}, domain.MaterializeOptions{
		Now:      s.now(),
		Horizon:  horizon,
		Existing: existingValues,
	})
	if err != nil {
		return nil, err
	}
	created := make([]*domain.TaskInstance, 0, len(dues))
	for _, due := range dues {
		inst, err := domain.NewTaskInstance(NewID(), noteID, due)
		if err != nil {
			return nil, err
		}
		if err := s.store.CreateInstance(ctx, inst); err != nil {
			return nil, err
		}
		created = append(created, inst)
	}
	return created, nil
}

// List returns a task note's instances (terminal ones included — they hold
// their slot in the series history).
func (s *InstanceService) List(ctx context.Context, noteID string) ([]*domain.TaskInstance, error) {
	n, err := s.store.Get(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s is deleted", domain.ErrNoteDeleted, noteID)
	}
	return s.store.ListInstances(ctx, noteID)
}

// Update applies a partial instance update: status transition and/or the
// override flag. Terminal instances reject a status change.
func (s *InstanceService) Update(ctx context.Context, id string, status *domain.TaskStatus, override *bool) (*domain.TaskInstance, error) {
	inst, err := s.store.GetInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if status != nil {
		if err := inst.SetStatus(*status, now); err != nil {
			return nil, err
		}
	}
	if override != nil {
		inst.SetOverride(*override, now)
	}
	if err := inst.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.UpdateInstance(ctx, inst); err != nil {
		return nil, err
	}
	return inst, nil
}

// Complete marks the current occurrence done and, when the template is a
// still-open recurring series, materializes the next occurrence so the series
// continues without further calls.
func (s *InstanceService) Complete(ctx context.Context, id string) (*domain.TaskInstance, error) {
	inst, err := s.store.GetInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := inst.Complete(s.now()); err != nil {
		return nil, err
	}
	if err := s.store.UpdateInstance(ctx, inst); err != nil {
		return nil, err
	}
	if err := s.materializeSeriesContinuation(ctx, inst.NoteID); err != nil {
		return nil, err
	}
	return inst, nil
}

// Cancel marks the current occurrence cancelled (terminal).
func (s *InstanceService) Cancel(ctx context.Context, id string) (*domain.TaskInstance, error) {
	inst, err := s.store.GetInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := inst.Cancel(s.now()); err != nil {
		return nil, err
	}
	if err := s.store.UpdateInstance(ctx, inst); err != nil {
		return nil, err
	}
	if err := s.materializeSeriesContinuation(ctx, inst.NoteID); err != nil {
		return nil, err
	}
	return inst, nil
}

// Resync aligns a task template's instances with its current recurrence rule:
// live instances from a stale schedule are hard-deleted (they are derivative
// artifacts of the old rule — terminal history is execution provenance and is
// never touched), then the new schedule is materialized. It is a no-op for
// non-templates. Shared by the human PATCH path and the AI proposal apply path
// so a task that changes its series behaves identically whichever way the
// change arrived.
func (s *InstanceService) Resync(ctx context.Context, noteID string) error {
	existing, err := s.store.ListInstances(ctx, noteID)
	if err != nil {
		return err
	}
	for _, inst := range existing {
		if !inst.IsTerminal() {
			if err := s.store.DeleteInstance(ctx, inst.ID); err != nil {
				return err
			}
		}
	}
	n, err := s.store.Get(ctx, noteID)
	if err != nil {
		return err
	}
	if n.Task != nil && n.Task.Recurrence != nil {
		_, err = s.Materialize(ctx, noteID, 0)
	}
	return err
}

// materializeSeriesContinuation keeps a recurring template's series alive: a
// completed/cancelled occurrence is followed by the next one within the
// horizon — unless the template itself was closed.
func (s *InstanceService) materializeSeriesContinuation(ctx context.Context, noteID string) error {
	n, err := s.store.Get(ctx, noteID)
	if err != nil {
		return err
	}
	if n.Task == nil || n.Task.Recurrence == nil {
		return nil
	}
	if n.Task.Status != domain.TaskStatusPending && n.Task.Status != domain.TaskStatusInProgress {
		return nil // the series itself is closed
	}
	_, err = s.Materialize(ctx, noteID, 0)
	return err
}

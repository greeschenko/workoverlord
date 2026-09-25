package repository

import (
	"context"

	"workoverlord/internal/domain"
)

// ExecutionRepository persists work-session records. Like
// AttachmentRepository and InstanceRepository, method names are prefixed
// because the combined Store interface also exposes note CRUD.
type ExecutionRepository interface {
	// CreateExecution stores a new execution.
	CreateExecution(ctx context.Context, ex *domain.Execution) error
	// GetExecution returns an execution by id. Returns domain.ErrNotFound
	// when absent.
	GetExecution(ctx context.Context, id string) (*domain.Execution, error)
	// ListExecutions returns a note's executions ordered by StartedAt asc
	// (ties broken by id), including terminal ones — history is kept.
	ListExecutions(ctx context.Context, noteID string) ([]*domain.Execution, error)
	// UpdateExecution overwrites the execution (status transitions,
	// recorded effort). Returns domain.ErrNotFound when absent.
	UpdateExecution(ctx context.Context, ex *domain.Execution) error
}

// EffortStatsRepository feeds the scheduler snapshot builder. It is a
// separate, read-only port: the scheduler never writes task state, and the
// statistics stay on the read path.
type EffortStatsRepository interface {
	// ListAllExecutions returns every execution across all notes, ordered by
	// StartedAt asc (ties broken by id). The snapshot builder folds them into
	// per-note effort statistics via domain.FoldExecutionStats.
	ListAllExecutions(ctx context.Context) ([]*domain.Execution, error)
}

package repository

import (
	"context"

	"workoverlord/internal/domain"
)

// InstanceRepository persists task instances — the materialized occurrences of
// a task note template. Like AttachmentRepository, method names are prefixed
// because the combined Store interface also exposes note CRUD.
type InstanceRepository interface {
	// CreateInstance stores a new instance.
	CreateInstance(ctx context.Context, in *domain.TaskInstance) error
	// GetInstance returns an instance by id. Returns domain.ErrNotFound when
	// absent.
	GetInstance(ctx context.Context, id string) (*domain.TaskInstance, error)
	// ListInstances returns a note's instances ordered by DueAt asc (ties
	// broken by id), including terminal ones — they are part of the series
	// history and hold their slot.
	ListInstances(ctx context.Context, noteID string) ([]*domain.TaskInstance, error)
	// ListActiveInstances returns every non-terminal instance across notes,
	// ordered by DueAt asc (ties broken by id). The scheduler groups them by
	// note to find each recurring template's current occurrence.
	ListActiveInstances(ctx context.Context) ([]*domain.TaskInstance, error)
	// UpdateInstance overwrites the instance. Returns domain.ErrNotFound when
	// absent.
	UpdateInstance(ctx context.Context, in *domain.TaskInstance) error
	// DeleteInstance removes an instance outright. Used when a template's
	// recurrence rule changes: live instances of the old schedule are
	// derivative artifacts and are dropped (terminal history is never
	// touched). Returns domain.ErrNotFound when absent.
	DeleteInstance(ctx context.Context, id string) error
}

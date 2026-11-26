// Package repository defines the storage ports. The domain never touches them;
// application services depend on these interfaces, and adapters (memory,
// SQLite, later Postgres/graph stores) implement them. This is what keeps
// storage technology swappable.
package repository

import (
	"context"
	"time"

	"workoverlord/internal/domain"
)

// NoteFilter narrows List results. Empty fields mean "no filter on this axis".
type NoteFilter struct {
	Types          []domain.NoteType   // restrict to these note types
	Tag            string              // notes having this exact tag
	Statuses       []domain.TaskStatus // task notes with these statuses
	IncludeDeleted bool                // return soft-deleted notes too
	Limit          int                 // 0 = no limit
}

// NoteRepository persists notes (the aggregate root).
type NoteRepository interface {
	// Create stores a new note. Returns domain.ErrDuplicateNote when a note
	// with the same id already exists.
	Create(ctx context.Context, n *domain.Note) error
	// Get returns a note by id, including soft-deleted ones (the caller
	// decides what deletion means). Returns domain.ErrNotFound when absent.
	Get(ctx context.Context, id string) (*domain.Note, error)
	// List returns notes matching the filter, ordered by CreatedAt asc
	// (ties broken by id). Soft-deleted notes are excluded unless
	// IncludeDeleted is set.
	List(ctx context.Context, f NoteFilter) ([]*domain.Note, error)
	// Update overwrites the note. Returns domain.ErrNotFound when absent.
	Update(ctx context.Context, n *domain.Note) error
	// SoftDelete marks a note deleted at `at`. Returns domain.ErrNotFound
	// when absent. Relations to the note are intentionally kept.
	SoftDelete(ctx context.Context, id string, at time.Time) error
	// Restore clears a soft delete at `at` — the inverse of SoftDelete, used
	// by undo. Returns domain.ErrNotFound when absent; restoring a live note
	// is a no-op. Relations were never removed, so they become live again.
	Restore(ctx context.Context, id string, at time.Time) error
}

// RelationRepository persists edges between notes.
type RelationRepository interface {
	// Add stores a relation. Storage-level guard: a duplicate triple
	// (from, to, kind) returns domain.ErrDuplicateRelation.
	Add(ctx context.Context, r domain.Relation) error
	// Remove deletes a relation. Idempotent: removing a missing relation
	// succeeds silently so HTTP DELETE repeats are safe.
	Remove(ctx context.Context, from, to string, kind domain.RelationKind) error
	// ListAll returns every relation, ordered by (from, kind, to) for
	// deterministic results.
	ListAll(ctx context.Context) ([]domain.Relation, error)
}

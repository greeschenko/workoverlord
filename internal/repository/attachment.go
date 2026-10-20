package repository

import (
	"context"
	"io"
	"time"

	"workoverlord/internal/domain"
)

// AttachmentFilter narrows attachment queries.
type AttachmentFilter struct {
	IncludeDeleted bool // include soft-deleted attachments
}

// AttachmentRepository persists attachment metadata. The bytes themselves
// live in a BlobStore; this port only tracks the aggregate rows so notes can
// reference their media and deletions remain soft (blob GC runs later).
//
// Method names are prefixed (CreateAttachment, not Create) because the
// combined Store interface also exposes the note CRUD that shares the same
// noun — Go has no overloading.
type AttachmentRepository interface {
	// CreateAttachment stores a new attachment.
	CreateAttachment(ctx context.Context, a *domain.Attachment) error
	// GetAttachment returns an attachment by id, including soft-deleted
	// ones. Returns domain.ErrNotFound when absent.
	GetAttachment(ctx context.Context, id string) (*domain.Attachment, error)
	// ListAttachments returns the note's attachments ordered by CreatedAt
	// asc (ties broken by id). Soft-deleted attachments are excluded unless
	// IncludeDeleted is set.
	ListAttachments(ctx context.Context, noteID string, f AttachmentFilter) ([]*domain.Attachment, error)
	// DeleteAttachment softly deletes an attachment at `at`. Returns
	// domain.ErrNotFound when absent; deleting twice is idempotent.
	DeleteAttachment(ctx context.Context, id string, at time.Time) error
	// ListAllAttachments returns every attachment row — live and
	// soft-deleted — ordered by id ascending. Garbage collection plans over
	// this snapshot. An empty store yields an empty, non-nil slice.
	ListAllAttachments(ctx context.Context) ([]*domain.Attachment, error)
	// PurgeAttachments hard-deletes the rows with the given ids, skipping
	// ids that do not exist (idempotent). This is the raw purge mechanism;
	// *which* rows may be purged is decided by domain.GarbageCollect — the
	// port carries no grace policy of its own.
	PurgeAttachments(ctx context.Context, ids []string) error
}

// BlobStore stores raw attachment bytes, content-addressed by their SHA-256
// checksum. The key returned by Put is a plain hex digest of the content:
// identical files share one blob, so deduplication is structural. This port
// exists so local disk (stage) and object storage (later) are interchangeable.
type BlobStore interface {
	// Put streams r into the store and returns the content-addressed key
	// (lowercase hex SHA-256) and the byte length. Putting identical content
	// again is idempotent: the same key is returned and exactly one copy is
	// kept.
	Put(ctx context.Context, r io.Reader) (key string, size int64, err error)
	// Open opens a stored blob for random-access reading (used for Range /
	// streaming responses). Returns domain.ErrNotFound when the key is
	// absent.
	Open(ctx context.Context, key string) (io.ReadSeekCloser, int64, error)
	// Delete removes a blob. Idempotent: deleting a missing blob succeeds.
	Delete(ctx context.Context, key string) error
	// List returns the keys of every blob currently stored, sorted. Garbage
	// collection needs it to see crash-orphans: blobs written between Put
	// and CreateAttachment that no attachment row references.
	List(ctx context.Context) ([]string, error)
}

// Store is the combined storage contract for note metadata (notes, relations,
// attachment rows, task instances, executions). Blob bytes are NOT part of
// this interface — they live in a BlobStore.
type Store interface {
	NoteRepository
	RelationRepository
	AttachmentRepository
	InstanceRepository
	ExecutionRepository
	EffortStatsRepository
	SearchRepository
	Close() error
}

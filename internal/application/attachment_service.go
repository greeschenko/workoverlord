package application

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// defaultMaxUploadBytes caps a single upload when no option overrides it.
const defaultMaxUploadBytes = 512 << 20 // 512 MiB

// UploadInput describes a new attachment upload.
type UploadInput struct {
	NoteID   string
	Filename string
	MIME     string
	Content  io.Reader
}

// AttachmentService implements the media-attachment use cases. Metadata goes
// to the note store (repository.Store); the bytes go to a BlobStore,
// content-addressed so the same file attached to many notes is stored once.
type AttachmentService struct {
	store          repository.Store
	blobs          repository.BlobStore
	maxUploadBytes int64
	now            func() time.Time
}

func newAttachmentService(store repository.Store, blobs repository.BlobStore, maxUploadBytes int64) *AttachmentService {
	if maxUploadBytes <= 0 {
		maxUploadBytes = defaultMaxUploadBytes
	}
	return &AttachmentService{
		store:          store,
		blobs:          blobs,
		maxUploadBytes: maxUploadBytes,
		now:            func() time.Time { return time.Now().UTC() },
	}
}

// MaxUploadBytes returns the per-upload size cap. Delivery (HTTP multipart)
// enforces it, keeping content streaming all the way to the blob store.
func (s *AttachmentService) MaxUploadBytes() int64 { return s.maxUploadBytes }

// Upload validates the filename and note, streams Content into the blob store
// under its content address, then persists the metadata. Privacy is inherited
// from the note at upload time, so a cloud-forbidden note's media can never be
// treated as public later.
func (s *AttachmentService) Upload(ctx context.Context, in UploadInput) (*domain.Attachment, error) {
	if err := domain.ValidateFilename(in.Filename); err != nil {
		return nil, err
	}
	if in.Content == nil {
		return nil, fmt.Errorf("%w: content is required", domain.ErrInvalidAttachment)
	}
	n, err := s.store.Get(ctx, in.NoteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNoteDeleted, in.NoteID)
	}
	key, size, err := s.blobs.Put(ctx, in.Content)
	if err != nil {
		return nil, err
	}
	mime := strings.TrimSpace(in.MIME)
	if mime == "" {
		mime = "application/octet-stream"
	}
	a, err := domain.NewAttachment(NewID(), in.NoteID, in.Filename, mime, size, key, key, n.Privacy)
	if err != nil {
		return nil, err
	}
	if err := s.store.CreateAttachment(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// List returns the live attachments of a note (soft-deleted excluded).
func (s *AttachmentService) List(ctx context.Context, noteID string) ([]*domain.Attachment, error) {
	n, err := s.store.Get(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNoteDeleted, noteID)
	}
	return s.store.ListAttachments(ctx, noteID, repository.AttachmentFilter{})
}

// Content opens the attachment's bytes for streaming. A soft-deleted
// attachment is treated as not found: its bytes are never served.
func (s *AttachmentService) Content(ctx context.Context, id string) (*domain.Attachment, io.ReadSeekCloser, error) {
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if a.IsDeleted() {
		return nil, nil, fmt.Errorf("%w: attachment %s", domain.ErrNotFound, id)
	}
	rc, _, err := s.blobs.Open(ctx, a.StorageKey)
	if err != nil {
		return nil, nil, err
	}
	return a, rc, nil
}

// Delete soft-deletes an attachment. The blob bytes are kept for a later
// garbage-collection pass (which needs reference counting), so delete is
// cheap, reversible, and idempotent.
func (s *AttachmentService) Delete(ctx context.Context, id string) error {
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return err
	}
	if a.IsDeleted() {
		return nil // idempotent repeat delete
	}
	return s.store.DeleteAttachment(ctx, id, s.now())
}

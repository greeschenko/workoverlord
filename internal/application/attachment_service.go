package application

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/media"
	"workoverlord/internal/repository"
)

// defaultMaxUploadBytes caps a single upload when no option overrides it.
const defaultMaxUploadBytes = 512 << 20 // 512 MiB

// defaultPurgeGrace is how long a soft-deleted attachment keeps its row (and
// its blob) before garbage collection purges it. Zero is configured
// explicitly via WithAttachmentPurgeGrace (orphan-only mode).
const defaultPurgeGrace = 30 * 24 * time.Hour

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
	previews       repository.LinkPreviewer
	maxUploadBytes int64
	purgeGrace     time.Duration
	now            func() time.Time
}

// LinkInput adds an external reference to a note.
type LinkInput struct {
	NoteID string
	URL    string
	Title  string
}

// DrawingInput is a rendered PNG plus its editable stroke source.
type DrawingInput struct {
	NoteID   string
	Filename string
	Image    io.Reader
	Source   io.Reader
}

const maxDrawingSourceBytes = 4 << 20 // 4 MiB of stroke JSON is plenty

func newAttachmentService(store repository.Store, blobs repository.BlobStore, maxUploadBytes int64) *AttachmentService {
	if maxUploadBytes <= 0 {
		maxUploadBytes = defaultMaxUploadBytes
	}
	return &AttachmentService{
		store:          store,
		blobs:          blobs,
		maxUploadBytes: maxUploadBytes,
		purgeGrace:     defaultPurgeGrace,
		now:            func() time.Time { return time.Now().UTC() },
	}
}

// MaxUploadBytes returns the per-upload size cap. Delivery (HTTP multipart)
// enforces it, keeping content streaming all the way to the blob store.
func (s *AttachmentService) MaxUploadBytes() int64 { return s.maxUploadBytes }

// Upload validates the filename and note, scrubs identifying metadata out of
// recognized image formats (GPS dies at this boundary — the transform runs
// before the blob store, so the content address covers exactly the scrubbed
// bytes), streams Content into the blob store under its content address, then
// persists the metadata. Privacy is inherited from the note at upload time,
// so a cloud-forbidden note's media can never be treated as public later.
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
	// Buffer the head once: pixel dimensions are read from the same bytes the
	// scrubber then streams, so nothing is consumed twice and memory stays
	// bounded at dimensionProbeBytes.
	probe := bufio.NewReaderSize(in.Content, dimensionProbeBytes)
	head, _ := probe.Peek(dimensionProbeBytes) // short reads (EOF) are fine
	width, height := imageDimensions(head)

	r, scrubbed := media.Scrub(probe) // scrub first: only scrubbed bytes are stored
	key, size, err := s.blobs.Put(ctx, r)
	if err != nil {
		if errors.Is(err, media.ErrMalformed) {
			// A recognized image we cannot walk safely is never stored:
			// fail closed as invalid content rather than leak unscrubbed.
			return nil, fmt.Errorf("%w: %v", domain.ErrInvalidAttachment, err)
		}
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
	a.Scrubbed = scrubbed
	a.Width, a.Height = width, height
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
	if a.Kind == domain.AttachmentKindLink {
		return nil, nil, fmt.Errorf("%w: link attachments have no content bytes", domain.ErrInvalidAttachment)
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

// Restore clears a soft delete, used by client undo. The blob was never
// removed, so the content becomes available again immediately.
func (s *AttachmentService) Restore(ctx context.Context, id string) (*domain.Attachment, error) {
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.IsDeleted() {
		return a, nil
	}
	a.DeletedAt = nil
	a.UpdatedAt = s.now()
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.UpdateAttachment(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// Link records explicit reuse: a stored attachment appears on a further note
// without duplicating rows or bytes. The attachment's own note stays its
// origin (privacy inheritance); the store rejects missing endpoints and
// deleted notes/attachments.
func (s *AttachmentService) Link(ctx context.Context, attachmentID, noteID string) error {
	l, err := domain.NewAttachmentLink(attachmentID, noteID)
	if err != nil {
		return err
	}
	return s.store.LinkAttachment(ctx, l)
}

// Unlink removes an explicit reuse edge. Idempotent.
func (s *AttachmentService) Unlink(ctx context.Context, attachmentID, noteID string) error {
	return s.store.UnlinkAttachment(ctx, attachmentID, noteID)
}

// GCReport summarizes one garbage-collection pass.
type GCReport struct {
	PurgedAttachments int   `json:"purged_attachments"`
	DeletedBlobs      int   `json:"deleted_blobs"`
	FreedBytes        int64 `json:"freed_bytes"`
}

// CreateLink resolves metadata (unless the note forbids external context) and
// stores a link attachment. A preview failure is non-fatal: the card falls
// back to the URL/domain.
func (s *AttachmentService) CreateLink(ctx context.Context, in LinkInput) (*domain.Attachment, error) {
	n, err := s.store.Get(ctx, in.NoteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNoteDeleted, in.NoteID)
	}
	rawURL := strings.TrimSpace(in.URL)
	provider, geo := domain.ClassifyLink(rawURL)
	title := strings.TrimSpace(in.Title)
	description, siteName := "", hostLabel(rawURL)
	var preview *repository.LinkPreview
	if s.previews != nil && n.Privacy != domain.PrivacyCloudForbidden {
		if got, err := s.previews.Preview(ctx, rawURL); err == nil && got != nil {
			preview = got
			if got.Provider.Valid() {
				provider = got.Provider
			}
			if title == "" {
				title = got.Title
			}
			description = got.Description
			if got.SiteName != "" {
				siteName = got.SiteName
			}
			if got.URL != "" {
				rawURL = got.URL
			}
		}
	}
	if title == "" {
		title = hostLabel(rawURL)
	}
	a, err := domain.NewLinkAttachment(NewID(), n.ID, provider, rawURL, title, description, siteName, n.Privacy)
	if err != nil {
		return nil, err
	}
	a.Geo = geo
	if preview != nil {
		if preview.Geo != nil {
			a.Geo = preview.Geo
		}
		if len(preview.Image) > 0 {
			key, _, err := s.blobs.Put(ctx, bytes.NewReader(preview.Image))
			if err != nil {
				return nil, err
			}
			a.PreviewKey = key
			a.PreviewMIME = preview.ImageMIME
		}
	}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.CreateAttachment(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// RefreshLink refetches metadata and replaces the cached preview.
func (s *AttachmentService) RefreshLink(ctx context.Context, id string) (*domain.Attachment, error) {
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.IsDeleted() {
		return nil, fmt.Errorf("%w: attachment %s", domain.ErrNotFound, id)
	}
	if a.Kind != domain.AttachmentKindLink {
		return nil, fmt.Errorf("%w: not a link attachment", domain.ErrInvalidAttachment)
	}
	n, err := s.store.Get(ctx, a.NoteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNoteDeleted, a.NoteID)
	}
	if s.previews == nil || n.Privacy == domain.PrivacyCloudForbidden {
		return nil, fmt.Errorf("%w: external metadata is disabled for this note", domain.ErrPreviewUnavailable)
	}
	preview, err := s.previews.Preview(ctx, a.URL)
	if err != nil || preview == nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrPreviewUnavailable, err)
	}
	if preview.Provider.Valid() {
		a.Provider = preview.Provider
	}
	if preview.URL != "" {
		a.URL = preview.URL
	}
	a.Title = preview.Title
	a.Description = preview.Description
	a.SiteName = preview.SiteName
	if preview.Geo != nil {
		a.Geo = preview.Geo
	} else if provider, geo := domain.ClassifyLink(a.URL); geo != nil {
		_ = provider
		a.Geo = geo
	}
	if len(preview.Image) > 0 && preview.ImageMIME != "" {
		key, _, err := s.blobs.Put(ctx, bytes.NewReader(preview.Image))
		if err != nil {
			return nil, err
		}
		a.PreviewKey = key
		a.PreviewMIME = preview.ImageMIME
	}
	a.UpdatedAt = s.now()
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.UpdateAttachment(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// Preview streams the cached link preview image.
func (s *AttachmentService) Preview(ctx context.Context, id string) (*domain.Attachment, io.ReadSeekCloser, error) {
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if a.IsDeleted() || a.Kind != domain.AttachmentKindLink || a.PreviewKey == "" {
		return nil, nil, fmt.Errorf("%w: attachment %s", domain.ErrNotFound, id)
	}
	rc, _, err := s.blobs.Open(ctx, a.PreviewKey)
	if err != nil {
		return nil, nil, err
	}
	return a, rc, nil
}

// CreateDrawing stores a rendered PNG and the editable stroke JSON.
func (s *AttachmentService) CreateDrawing(ctx context.Context, in DrawingInput) (*domain.Attachment, error) {
	n, err := s.store.Get(ctx, in.NoteID)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNoteDeleted, in.NoteID)
	}
	if in.Image == nil || in.Source == nil {
		return nil, fmt.Errorf("%w: image and source are required", domain.ErrInvalidAttachment)
	}
	image, err := verifyPNG(in.Image)
	if err != nil {
		return nil, err
	}
	key, size, err := s.blobs.Put(ctx, image)
	if err != nil {
		return nil, err
	}
	sourceKey, err := s.putSource(ctx, in.Source)
	if err != nil {
		return nil, err
	}
	filename := strings.TrimSpace(in.Filename)
	if filename == "" {
		filename = fmt.Sprintf("drawing-%d.png", s.now().Unix())
	}
	a, err := domain.NewDrawingAttachment(NewID(), n.ID, filename, size, key, sourceKey, n.Privacy)
	if err != nil {
		return nil, err
	}
	if err := s.store.CreateAttachment(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// UpdateDrawing replaces an existing drawing's PNG and strokes in place.
func (s *AttachmentService) UpdateDrawing(ctx context.Context, id string, in DrawingInput) (*domain.Attachment, error) {
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.IsDeleted() {
		return nil, fmt.Errorf("%w: attachment %s", domain.ErrNotFound, id)
	}
	if a.Kind != domain.AttachmentKindDrawing {
		return nil, fmt.Errorf("%w: not a drawing", domain.ErrInvalidAttachment)
	}
	note, err := s.store.Get(ctx, a.NoteID)
	if err != nil {
		return nil, err
	}
	if note.IsDeleted() {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNoteDeleted, a.NoteID)
	}
	if in.Image == nil || in.Source == nil {
		return nil, fmt.Errorf("%w: image and source are required", domain.ErrInvalidAttachment)
	}
	image, err := verifyPNG(in.Image)
	if err != nil {
		return nil, err
	}
	key, size, err := s.blobs.Put(ctx, image)
	if err != nil {
		return nil, err
	}
	sourceKey, err := s.putSource(ctx, in.Source)
	if err != nil {
		return nil, err
	}
	a.Size = size
	a.Checksum = key
	a.StorageKey = key
	a.SourceKey = sourceKey
	a.SourceMIME = "application/json"
	a.UpdatedAt = s.now()
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.UpdateAttachment(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// Source streams the editable stroke JSON of a drawing.
func (s *AttachmentService) Source(ctx context.Context, id string) (*domain.Attachment, io.ReadSeekCloser, error) {
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if a.IsDeleted() || a.Kind != domain.AttachmentKindDrawing || a.SourceKey == "" {
		return nil, nil, fmt.Errorf("%w: attachment %s", domain.ErrNotFound, id)
	}
	rc, _, err := s.blobs.Open(ctx, a.SourceKey)
	if err != nil {
		return nil, nil, err
	}
	return a, rc, nil
}

func (s *AttachmentService) putSource(ctx context.Context, r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxDrawingSourceBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxDrawingSourceBytes {
		return "", fmt.Errorf("%w: drawing source is too large", domain.ErrInvalidAttachment)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return "", fmt.Errorf("%w: drawing source must be a JSON object", domain.ErrInvalidAttachment)
	}
	key, _, err := s.blobs.Put(ctx, bytes.NewReader(trimmed))
	return key, err
}

func verifyPNG(r io.Reader) (io.Reader, error) {
	br := bufio.NewReader(r)
	head, err := br.Peek(8)
	if err != nil || !bytes.Equal(head, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
		return nil, fmt.Errorf("%w: drawing image must be a PNG", domain.ErrInvalidAttachment)
	}
	return br, nil
}

func hostLabel(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return raw
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// GarbageCollect runs one explicit maintenance pass: tombstone rows older
// than the grace period are purged, then every blob that no surviving row
// references — crash-orphans included — is deleted. Order is deliberate: rows
// go first, so the reference set computed from the snapshot stays valid while
// blobs disappear.
//
// The pass is triggered explicitly (an admin endpoint), never by a
// background ticker. Because an in-flight upload writes its blob before its
// row exists, run it while no uploads are in flight — that race is the
// accepted trade for keeping v1 machinery-free.
func (s *AttachmentService) GarbageCollect(ctx context.Context) (*GCReport, error) {
	rows, err := s.store.ListAllAttachments(ctx)
	if err != nil {
		return nil, err
	}
	blobKeys, err := s.blobs.List(ctx)
	if err != nil {
		return nil, err
	}
	var cutoff *time.Time
	if s.purgeGrace > 0 {
		c := s.now().Add(-s.purgeGrace)
		cutoff = &c
	}
	plan := domain.GarbageCollect(rows, blobKeys, cutoff)
	if len(plan.PurgeIDs) > 0 {
		if err := s.store.PurgeAttachments(ctx, plan.PurgeIDs); err != nil {
			return nil, err
		}
	}
	report := &GCReport{PurgedAttachments: len(plan.PurgeIDs)}
	for _, key := range plan.FreeKeys {
		rc, size, err := s.blobs.Open(ctx, key)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				continue // vanished between listing and this pass: nothing to free
			}
			return nil, err
		}
		rc.Close()
		if err := s.blobs.Delete(ctx, key); err != nil {
			return nil, err
		}
		report.DeletedBlobs++
		report.FreedBytes += size
	}
	return report, nil
}

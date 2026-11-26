package domain

import (
	"encoding/hex"
	"fmt"
	"path"
	"strings"
	"time"
)

// Attachment is a binary payload (image, video, audio, document) attached to
// a note. The bytes live in a BlobStore (repository.BlobStore), content-
// addressed by their SHA-256 checksum: StorageKey is the checksum, so
// identical files are stored once and deduplicated across notes. Only the
// metadata lives in this aggregate.
type Attachment struct {
	ID         string       `json:"id"`
	NoteID     string       `json:"note_id"`
	Filename   string       `json:"filename"`    // safe basename only
	MIME       string       `json:"mime"`        // e.g. image/png; defaults to application/octet-stream
	Size       int64        `json:"size"`        // bytes
	Checksum   string       `json:"checksum"`    // SHA-256 hex digest of the content
	StorageKey string       `json:"storage_key"` // content-addressed blob key (== Checksum)
	Privacy    PrivacyScope `json:"privacy"`     // inherited from the note at upload time
	Scrubbed   bool         `json:"scrubbed"`    // bytes passed through the media scrubber before storage (Stage 8); false = pass-through format or pre-Stage-8 upload
	Width      int          `json:"width"`       // pixel width for images; 0 = unknown or not an image
	Height     int          `json:"height"`      // pixel height for images; 0 = unknown or not an image
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
	DeletedAt  *time.Time   `json:"deleted_at,omitempty"` // soft delete; blob survives for GC later
}

// NewAttachment builds and validates an attachment. The empty MIME means
// application/octet-stream. StorageKey must equal Checksum: attachments are
// content-addressed so deduplication is structural.
func NewAttachment(id, noteID, filename, mime string, size int64, checksum, storageKey string, privacy PrivacyScope) (*Attachment, error) {
	if id == "" || noteID == "" {
		return nil, fmt.Errorf("%w: id and note_id are required", ErrInvalidAttachment)
	}
	if err := ValidateFilename(filename); err != nil {
		return nil, err
	}
	if size < 0 {
		return nil, fmt.Errorf("%w: size cannot be negative, got %d", ErrInvalidAttachment, size)
	}
	if !isSHA256Hex(checksum) {
		return nil, fmt.Errorf("%w: checksum must be a SHA-256 hex digest", ErrInvalidAttachment)
	}
	if storageKey != checksum {
		return nil, fmt.Errorf("%w: storage key must equal content checksum", ErrInvalidAttachment)
	}
	if !privacy.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidPrivacy, privacy)
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	now := time.Now().UTC()
	return &Attachment{
		ID: id, NoteID: noteID, Filename: filename, MIME: mime, Size: size,
		Checksum: checksum, StorageKey: storageKey, Privacy: privacy,
		CreatedAt: now, UpdatedAt: now,
	}, nil
}

// Validate enforces the attachment invariants:
//   - ids present, safe basename filename, non-negative size
//   - checksum is a SHA-256 hex digest and equals the storage key
//   - known privacy scope, non-zero timestamps
func (a *Attachment) Validate() error {
	if a.ID == "" || a.NoteID == "" {
		return fmt.Errorf("%w: id and note_id are required", ErrInvalidAttachment)
	}
	if err := ValidateFilename(a.Filename); err != nil {
		return err
	}
	if a.Size < 0 {
		return fmt.Errorf("%w: size cannot be negative, got %d", ErrInvalidAttachment, a.Size)
	}
	if a.Width < 0 || a.Height < 0 {
		return fmt.Errorf("%w: dimensions cannot be negative, got %d×%d", ErrInvalidAttachment, a.Width, a.Height)
	}
	if !isSHA256Hex(a.Checksum) {
		return fmt.Errorf("%w: checksum must be a SHA-256 hex digest", ErrInvalidAttachment)
	}
	if a.Checksum != a.StorageKey {
		return fmt.Errorf("%w: storage key must equal content checksum", ErrInvalidAttachment)
	}
	if !a.Privacy.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidPrivacy, a.Privacy)
	}
	if a.MIME == "" {
		a.MIME = "application/octet-stream"
	}
	if a.CreatedAt.IsZero() || a.UpdatedAt.IsZero() {
		return fmt.Errorf("%w: timestamps must be set", ErrInvalidAttachment)
	}
	return nil
}

// IsDeleted reports whether the attachment is soft-deleted.
func (a *Attachment) IsDeleted() bool { return a.DeletedAt != nil }

// Touch updates UpdatedAt. Called by every mutating operation.
func (a *Attachment) Touch(t time.Time) { a.UpdatedAt = t }

// SoftDelete marks the attachment deleted. The blob bytes are intentionally
// kept: garbage collection runs later and needs reference counting.
func (a *Attachment) SoftDelete(t time.Time) {
	a.DeletedAt = &t
	a.Touch(t)
}

// ValidateFilename rejects anything that is not a plain file basename:
// path separators, NUL bytes, "." / ".." and dotfiles. Client-provided file
// names are never trusted to be used as a path.
func ValidateFilename(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: filename is required", ErrInvalidAttachment)
	}
	if name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return fmt.Errorf("%w: %q", ErrUnsafeFilename, name)
	}
	if strings.ContainsRune(name, 0) || strings.ContainsRune(name, '\\') || name != path.Base(name) {
		return fmt.Errorf("%w: %q", ErrUnsafeFilename, name)
	}
	return nil
}

// isSHA256Hex reports whether s is a lowercase hex digest of 32 bytes.
func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return false
	}
	// Either decode succeeded with the right length. hex.DecodeString
	// rejects uppercase and non-hex characters.
	return true
}

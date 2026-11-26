package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const validSHA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestNewAttachmentValid(t *testing.T) {
	a, err := NewAttachment("att-1", "note-1", "photo.png", "image/png", 1234, validSHA, validSHA, PrivacyPublic)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.ID != "att-1" || a.NoteID != "note-1" || a.Filename != "photo.png" || a.MIME != "image/png" {
		t.Fatalf("fields not set: %+v", a)
	}
	if a.Size != 1234 || a.Checksum != validSHA || a.StorageKey != validSHA {
		t.Fatalf("size/checksum/key not set: %+v", a)
	}
	if a.Privacy != PrivacyPublic {
		t.Fatalf("privacy not set: %s", a.Privacy)
	}
	if a.CreatedAt.IsZero() || a.UpdatedAt.IsZero() {
		t.Fatalf("timestamps must be set")
	}
	if a.IsDeleted() {
		t.Fatalf("new attachment must not be deleted")
	}
}

func TestNewAttachmentDefaultsMIME(t *testing.T) {
	a, err := NewAttachment("att-1", "note-1", "file.bin", "", 10, validSHA, validSHA, PrivacyPublic)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.MIME != "application/octet-stream" {
		t.Fatalf("expected default MIME, got %q", a.MIME)
	}
}

func TestNewAttachmentEmptyNoteID(t *testing.T) {
	if _, err := NewAttachment("att-1", "", "photo.png", "image/png", 10, validSHA, validSHA, PrivacyPublic); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("expected ErrInvalidAttachment, got %v", err)
	}
}

func TestNewAttachmentEmptyID(t *testing.T) {
	if _, err := NewAttachment("", "note-1", "photo.png", "image/png", 10, validSHA, validSHA, PrivacyPublic); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("expected ErrInvalidAttachment, got %v", err)
	}
}

func TestNewAttachmentUnsafeFilename(t *testing.T) {
	for _, name := range []string{"", "  ", "/etc/passwd", "a/b", "a\\b", "..", "../evil", ".hidden"} {
		_, err := NewAttachment("att-1", "note-1", name, "image/png", 10, validSHA, validSHA, PrivacyPublic)
		if !errors.Is(err, ErrInvalidAttachment) && !errors.Is(err, ErrUnsafeFilename) {
			t.Fatalf("filename %q: expected invalid/unsafe error, got %v", name, err)
		}
	}
}

func TestNewAttachmentNegativeSize(t *testing.T) {
	if _, err := NewAttachment("att-1", "note-1", "photo.png", "image/png", -1, validSHA, validSHA, PrivacyPublic); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("expected ErrInvalidAttachment, got %v", err)
	}
}

func TestNewAttachmentBadChecksum(t *testing.T) {
	for _, cs := range []string{"", "abc", "xyz", strings.Repeat("z", 64)} {
		if _, err := NewAttachment("att-1", "note-1", "photo.png", "image/png", 10, cs, cs, PrivacyPublic); !errors.Is(err, ErrInvalidAttachment) {
			t.Fatalf("checksum %q: expected ErrInvalidAttachment, got %v", cs, err)
		}
	}
}

func TestNewAttachmentBadStorageKey(t *testing.T) {
	// Checksum valid but storage key mismatched/missing must be rejected.
	if _, err := NewAttachment("att-1", "note-1", "photo.png", "image/png", 10, validSHA, "", PrivacyPublic); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("expected ErrInvalidAttachment for missing storage key, got %v", err)
	}
	if _, err := NewAttachment("att-1", "note-1", "photo.png", "image/png", 10, validSHA, "not-a-key", PrivacyPublic); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("expected ErrInvalidAttachment for mismatched storage key, got %v", err)
	}
}

func TestNewAttachmentBadPrivacy(t *testing.T) {
	if _, err := NewAttachment("att-1", "note-1", "photo.png", "image/png", 10, validSHA, validSHA, PrivacyScope("bogus")); !errors.Is(err, ErrInvalidPrivacy) {
		t.Fatalf("expected ErrInvalidPrivacy, got %v", err)
	}
}

func TestAttachmentSoftDelete(t *testing.T) {
	a, _ := NewAttachment("att-1", "note-1", "photo.png", "image/png", 10, validSHA, validSHA, PrivacyPublic)
	a.SoftDelete(a.CreatedAt.Add(time.Hour))
	if !a.IsDeleted() || a.DeletedAt == nil {
		t.Fatalf("attachment must be soft-deleted")
	}
	if a.UpdatedAt.Equal(a.CreatedAt) {
		t.Fatalf("soft delete must touch updated_at")
	}
}

func TestAttachmentValidateRejectsDeleted(t *testing.T) {
	// A deleted attachment is still a coherent persisted object, but the
	// aggregate must reject operations building one with a zero timestamps.
	a := &Attachment{ID: "att-1", NoteID: "note-1", Filename: "x.png", MIME: "image/png", Size: 1, Checksum: validSHA, StorageKey: validSHA, Privacy: PrivacyPublic, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := a.Validate(); err != nil {
		t.Fatalf("minimal valid attachment should validate: %v", err)
	}
	a.CreatedAt = time.Time{}
	if err := a.Validate(); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("zero created_at must be rejected, got %v", err)
	}
}

func TestValidateFilename(t *testing.T) {
	safe := []string{"photo.png", "a b.png", "archive.tar.gz", "my-file_v2.txt", "café.jpg", "中文名.png"}
	unsafe := []string{"", "   ", "/etc/passwd", "a/b", "a\\b", "..", ".", "../evil", "a/../b", ".hidden", "a\x00b"}

	for _, name := range safe {
		if err := ValidateFilename(name); err != nil {
			t.Errorf("expected safe filename %q, got error %v", name, err)
		}
	}
	for _, name := range unsafe {
		if err := ValidateFilename(name); err == nil {
			t.Errorf("expected unsafe filename %q to be rejected", name)
		}
	}
}

// TestAttachmentDimensions pins the render metadata: uploaded images record
// their pixel size so the mind map can reserve the right aspect ratio before
// the client decodes a thumbnail. Non-images stay 0×0, negative sizes are
// invalid.
func TestAttachmentDimensions(t *testing.T) {
	a, err := NewAttachment("att-1", "note-1", "photo.jpg", "image/jpeg", 10, validSHA, validSHA, PrivacyPublic)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.Width != 0 || a.Height != 0 {
		t.Fatalf("unknown dimensions must default to 0×0, got %d×%d", a.Width, a.Height)
	}
	a.Width, a.Height = 1920, 1080
	if err := a.Validate(); err != nil {
		t.Fatalf("known dimensions must validate: %v", err)
	}
	a.Width = -1
	if err := a.Validate(); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("negative width must be rejected, got %v", err)
	}
	a.Width, a.Height = 0, -5
	if err := a.Validate(); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("negative height must be rejected, got %v", err)
	}
}

// TestAttachmentScrubbedFlag pins the metadata field: attachments default to
// scrubbed=false (pass-through formats and pre-Stage-8 rows), the upload path
// flips it to true for scrubbed image bytes, and it carries no validation
// invariant — the byte transform happens before storage, the flag only
// records that it did.
func TestAttachmentScrubbedFlag(t *testing.T) {
	a, err := NewAttachment("att-1", "note-1", "photo.jpg", "image/jpeg", 10, validSHA, validSHA, PrivacyPublic)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.Scrubbed {
		t.Fatalf("new attachments must default to scrubbed=false")
	}
	a.Scrubbed = true
	if err := a.Validate(); err != nil {
		t.Fatalf("scrubbed flag must not affect validity: %v", err)
	}
}

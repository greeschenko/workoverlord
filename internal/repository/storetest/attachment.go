package storetest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// CheckAttachments runs the attachment-metadata contract against s.
func CheckAttachments(t *testing.T, s repository.Store) {
	ctx := context.Background()
	t.Helper()

	mkAtt := func(id, noteID, filename string, size int64, at time.Time) *domain.Attachment {
		sum := sha256.Sum256([]byte(filename))
		key := hex.EncodeToString(sum[:])
		a, err := domain.NewAttachment(id, noteID, filename, "image/png", size, key, key, domain.PrivacyLocalAI)
		if err != nil {
			t.Fatalf("new attachment: %v", err)
		}
		a.CreatedAt = at
		a.UpdatedAt = at
		return a
	}

	t.Run("AttachmentCreateAndGet", func(t *testing.T) {
		a := mkAtt("att-a1", "note-a", "photo.png", 42, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC))
		if err := s.CreateAttachment(ctx, a); err != nil {
			t.Fatalf("create: %v", err)
		}
		got, err := s.GetAttachment(ctx, "att-a1")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.NoteID != "note-a" || got.Filename != "photo.png" || got.MIME != "image/png" ||
			got.Size != 42 || got.Checksum != a.Checksum || got.StorageKey != a.StorageKey ||
			got.Privacy != domain.PrivacyLocalAI || got.IsDeleted() {
			t.Fatalf("roundtrip mismatch: %+v", got)
		}
	})

	t.Run("AttachmentGetMissing", func(t *testing.T) {
		if _, err := s.GetAttachment(ctx, "no-such-attachment"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("AttachmentListByNote", func(t *testing.T) {
		notes := []*domain.Note{
			mkNote("att-note-a", domain.NoteTypeInfo, "Note A"),
			mkNote("att-note-b", domain.NoteTypeInfo, "Note B"),
		}
		for _, n := range notes {
			if err := s.Create(ctx, n); err != nil {
				t.Fatal(err)
			}
		}
		t0 := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
		attachments := []*domain.Attachment{
			mkAtt("att-b1", "att-note-a", "one.png", 1, t0.Add(time.Minute)),
			mkAtt("att-b2", "att-note-a", "two.png", 2, t0.Add(2*time.Minute)),
			mkAtt("att-b3", "att-note-a", "three.png", 3, t0.Add(3*time.Minute)),
			mkAtt("att-b4", "att-note-b", "other.png", 4, t0.Add(4*time.Minute)),
		}
		for _, a := range attachments {
			if err := s.CreateAttachment(ctx, a); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.DeleteAttachment(ctx, "att-b2", t0.Add(5*time.Minute)); err != nil {
			t.Fatalf("soft delete attachment: %v", err)
		}

		live, err := s.ListAttachments(ctx, "att-note-a", repository.AttachmentFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if len(live) != 2 || live[0].ID != "att-b1" || live[1].ID != "att-b3" {
			t.Fatalf("live list for note-a wrong: %v", idsOfAttachments(live))
		}

		withDeleted, _ := s.ListAttachments(ctx, "att-note-a", repository.AttachmentFilter{IncludeDeleted: true})
		if len(withDeleted) != 3 {
			t.Fatalf("include_deleted must return soft-deleted rows: %v", idsOfAttachments(withDeleted))
		}

		other, _ := s.ListAttachments(ctx, "att-note-b", repository.AttachmentFilter{})
		if len(other) != 1 || other[0].ID != "att-b4" {
			t.Fatalf("list for note-b wrong: %v", idsOfAttachments(other))
		}

		none, _ := s.ListAttachments(ctx, "att-note-missing", repository.AttachmentFilter{})
		if len(none) != 0 {
			t.Fatalf("unknown note must yield an empty list")
		}
	})

	t.Run("AttachmentSoftDelete", func(t *testing.T) {
		a := mkAtt("att-c1", "note-c", "video.mp4", 100, time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC))
		if err := s.CreateAttachment(ctx, a); err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
		if err := s.DeleteAttachment(ctx, "att-c1", at); err != nil {
			t.Fatalf("delete: %v", err)
		}
		got, err := s.GetAttachment(ctx, "att-c1")
		if err != nil || !got.IsDeleted() {
			t.Fatalf("soft-deleted attachment must stay retrievable: %v", err)
		}
		if !got.DeletedAt.Equal(at) {
			t.Fatalf("deleted_at not persisted")
		}
		// Idempotent repeat delete.
		if err := s.DeleteAttachment(ctx, "att-c1", at); err != nil {
			t.Fatalf("repeat delete must be idempotent, got %v", err)
		}
		// Missing delete.
		if err := s.DeleteAttachment(ctx, "att-c-missing", at); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})
}

// CheckBlobStore runs the BlobStore contract against b.
func CheckBlobStore(t *testing.T, b repository.BlobStore) {
	ctx := context.Background()
	t.Helper()

	// Well-known digests pin the content-addressing contract.
	const helloWorldKey = "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9"
	const emptyKey = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	t.Run("PutAndOpenRoundtrip", func(t *testing.T) {
		content := []byte("hello world")
		key, size, err := b.Put(ctx, bytes.NewReader(content))
		if err != nil {
			t.Fatalf("put: %v", err)
		}
		if key != helloWorldKey {
			t.Fatalf("content-addressed key mismatch: got %q want %q", key, helloWorldKey)
		}
		if size != int64(len(content)) {
			t.Fatalf("size mismatch: %d", size)
		}
		rc, gotSize, err := b.Open(ctx, key)
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		defer rc.Close()
		if gotSize != int64(len(content)) {
			t.Fatalf("open size mismatch: %d", gotSize)
		}
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, content) {
			t.Fatalf("bytes mismatch: %q", data)
		}
	})

	t.Run("PutIsIdempotentForSameContent", func(t *testing.T) {
		content := []byte("dedupe me")
		key1, _, err := b.Put(ctx, bytes.NewReader(content))
		if err != nil {
			t.Fatal(err)
		}
		key2, _, err := b.Put(ctx, bytes.NewReader(content))
		if err != nil {
			t.Fatal(err)
		}
		if key1 != key2 {
			t.Fatalf("same content must dedupe to the same key: %q vs %q", key1, key2)
		}
	})

	t.Run("PutDistinctContentsGetDistinctKeys", func(t *testing.T) {
		k1, _, _ := b.Put(ctx, bytes.NewReader([]byte("alpha")))
		k2, _, _ := b.Put(ctx, bytes.NewReader([]byte("beta")))
		if k1 == k2 {
			t.Fatalf("distinct contents must not share a key")
		}
	})

	t.Run("OpenMissing", func(t *testing.T) {
		if _, _, err := b.Open(ctx, "deadbeef"+helloWorldKey[:56]); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("DeleteRemovesBlob", func(t *testing.T) {
		key, _, _ := b.Put(ctx, bytes.NewReader([]byte("to delete")))
		if err := b.Delete(ctx, key); err != nil {
			t.Fatalf("delete: %v", err)
		}
		if _, _, err := b.Open(ctx, key); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound after delete, got %v", err)
		}
		// Idempotent delete.
		if err := b.Delete(ctx, key); err != nil {
			t.Fatalf("repeat delete must be idempotent, got %v", err)
		}
	})

	t.Run("EmptyContent", func(t *testing.T) {
		key, size, err := b.Put(ctx, bytes.NewReader(nil))
		if err != nil {
			t.Fatal(err)
		}
		if key != emptyKey || size != 0 {
			t.Fatalf("empty content: key %q size %d", key, size)
		}
		rc, gotSize, err := b.Open(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		if gotSize != 0 {
			t.Fatalf("empty blob size: %d", gotSize)
		}
	})

	t.Run("LargeContentRoundtrip", func(t *testing.T) {
		content := make([]byte, 1<<20) // 1 MiB
		for i := range content {
			content[i] = byte(i * 31)
		}
		key, size, err := b.Put(ctx, bytes.NewReader(content))
		if err != nil {
			t.Fatal(err)
		}
		if size != int64(len(content)) {
			t.Fatalf("size: %d", size)
		}
		rc, _, err := b.Open(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, content) {
			t.Fatalf("large content mismatch")
		}
	})
}

func idsOfAttachments(as []*domain.Attachment) []string {
	out := make([]string, 0, len(as))
	for _, a := range as {
		out = append(out, a.ID)
	}
	return out
}

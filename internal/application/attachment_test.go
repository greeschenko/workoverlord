package application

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
	"workoverlord/internal/storage/memory"
)

func newAppWithBlobs(t *testing.T) (*Services, repository.Store) {
	t.Helper()
	store := memory.New()
	return New(store, memory.NewBlobStore()), store
}

func uploadBytes(t *testing.T, svc *Services, noteID, filename, mime string, content []byte) *domain.Attachment {
	t.Helper()
	a, err := svc.Attachments.Upload(context.Background(), UploadInput{
		NoteID: noteID, Filename: filename, MIME: mime, Content: bytes.NewReader(content),
	})
	if err != nil {
		t.Fatalf("upload %q: %v", filename, err)
	}
	return a
}

func TestUploadAttachment(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	ctx := context.Background()
	n := seedNote(store, "note-1", domain.NoteTypeInfo, "With media")

	content := []byte("hello world")
	sum := sha256.Sum256(content)
	key := hex.EncodeToString(sum[:])

	a, err := svc.Attachments.Upload(ctx, UploadInput{NoteID: "note-1", Filename: "photo.png", MIME: "image/png", Content: bytes.NewReader(content)})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if a.ID == "" || a.NoteID != "note-1" || a.Filename != "photo.png" || a.MIME != "image/png" {
		t.Fatalf("attachment fields: %+v", a)
	}
	if a.Size != int64(len(content)) || a.Checksum != key || a.StorageKey != key {
		t.Fatalf("content addressing: size=%d checksum=%s key=%s", a.Size, a.Checksum, a.StorageKey)
	}
	if a.Privacy != domain.PrivacyPublic || n.Privacy != domain.PrivacyPublic {
		t.Fatalf("privacy mismatch: %+v / %+v", a, n)
	}
	// Persisted metadata.
	got, err := store.GetAttachment(ctx, a.ID)
	if err != nil {
		t.Fatalf("get attachment: %v", err)
	}
	if got.Filename != "photo.png" || got.Checksum != key {
		t.Fatalf("metadata not persisted: %+v", got)
	}
	// The bytes landed in the blob store under the content address.
	rc, size, err := svc.Attachments.blobs.Open(ctx, key)
	if err != nil {
		t.Fatalf("open blob: %v", err)
	}
	defer rc.Close()
	if size != int64(len(content)) {
		t.Fatalf("blob size: %d", size)
	}
	gotBytes, _ := io.ReadAll(rc)
	if !bytes.Equal(gotBytes, content) {
		t.Fatalf("blob bytes mismatch")
	}
}

func TestUploadDefaultMIME(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Raw")
	a := uploadBytes(t, svc, "note-1", "data.bin", "", []byte("x"))
	if a.MIME != "application/octet-stream" {
		t.Fatalf("default mime expected, got %q", a.MIME)
	}
}

func TestUploadRequiresNote(t *testing.T) {
	svc, _ := newAppWithBlobs(t)
	_, err := svc.Attachments.Upload(context.Background(), UploadInput{NoteID: "missing", Filename: "x.png", Content: bytes.NewReader([]byte("x"))})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestUploadRejectsDeletedNote(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	store.SoftDelete(context.Background(), seedNote(store, "note-1", domain.NoteTypeInfo, "Doomed").ID, time.Now().UTC())
	_, err := svc.Attachments.Upload(context.Background(), UploadInput{NoteID: "note-1", Filename: "x.png", Content: bytes.NewReader([]byte("x"))})
	if !errors.Is(err, domain.ErrNoteDeleted) {
		t.Fatalf("expected ErrNoteDeleted, got %v", err)
	}
}

func TestUploadRejectsUnsafeFilename(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Safe")
	_, err := svc.Attachments.Upload(context.Background(), UploadInput{NoteID: "note-1", Filename: "../evil.png", Content: bytes.NewReader([]byte("x"))})
	if !errors.Is(err, domain.ErrUnsafeFilename) {
		t.Fatalf("expected ErrUnsafeFilename, got %v", err)
	}
}

func TestUploadInheritsPrivacy(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	n := seedNote(store, "note-1", domain.NoteTypeInfo, "Private")
	n.SetPrivacy(domain.PrivacyLocalAI)
	store.Update(context.Background(), n)

	a := uploadBytes(t, svc, "note-1", "secret.mp4", "video/mp4", []byte("bytes"))
	if a.Privacy != domain.PrivacyLocalAI {
		t.Fatalf("attachment must inherit note privacy, got %s", a.Privacy)
	}
}

func TestUploadDeduplicatesBlobs(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	seedNote(store, "note-a", domain.NoteTypeInfo, "A")
	seedNote(store, "note-b", domain.NoteTypeInfo, "B")
	content := []byte("same file across notes")

	a1 := uploadBytes(t, svc, "note-a", "x.bin", "", content)
	a2 := uploadBytes(t, svc, "note-b", "x copy.bin", "", content)

	if a1.ID == a2.ID {
		t.Fatalf("attachments must be distinct rows")
	}
	if a1.StorageKey != a2.StorageKey {
		t.Fatalf("dedupe failed: keys %s vs %s", a1.StorageKey, a2.StorageKey)
	}
	// Exactly one blob for the shared content.
	rc, _, err := svc.Attachments.blobs.Open(context.Background(), a1.StorageKey)
	if err != nil {
		t.Fatalf("shared blob must exist: %v", err)
	}
	rc.Close()
}

func TestContentRoundtrip(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Vid")
	content := []byte("stream these bytes")
	a := uploadBytes(t, svc, "note-1", "clip.mp4", "video/mp4", content)

	got, rc, err := svc.Attachments.Content(context.Background(), a.ID)
	if err != nil {
		t.Fatalf("content: %v", err)
	}
	defer rc.Close()
	if got.ID != a.ID {
		t.Fatalf("content returned wrong attachment")
	}
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, content) {
		t.Fatalf("content mismatch")
	}
}

func TestContentMissingAttachment(t *testing.T) {
	svc, _ := newAppWithBlobs(t)
	if _, _, err := svc.Attachments.Content(context.Background(), "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestContentDeletedAttachmentHidden(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Gone")
	a := uploadBytes(t, svc, "note-1", "x.png", "image/png", []byte("x"))
	if err := svc.Attachments.Delete(context.Background(), a.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, _, err := svc.Attachments.Content(context.Background(), a.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for deleted attachment, got %v", err)
	}
}

func TestDeleteAttachment(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Del")
	a := uploadBytes(t, svc, "note-1", "x.png", "image/png", []byte("x"))

	if err := svc.Attachments.Delete(context.Background(), a.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	got, _ := store.GetAttachment(context.Background(), a.ID)
	if !got.IsDeleted() {
		t.Fatalf("attachment must be soft-deleted")
	}
	// Idempotent.
	if err := svc.Attachments.Delete(context.Background(), a.ID); err != nil {
		t.Fatalf("repeat delete must be idempotent: %v", err)
	}
	// Missing.
	if err := svc.Attachments.Delete(context.Background(), "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListAttachments(t *testing.T) {
	svc, store := newAppWithBlobs(t)
	seedNote(store, "note-a", domain.NoteTypeInfo, "A")
	seedNote(store, "note-b", domain.NoteTypeInfo, "B")
	uploadBytes(t, svc, "note-a", "one.png", "image/png", []byte("one"))
	uploadBytes(t, svc, "note-a", "two.png", "image/png", []byte("two"))
	a3 := uploadBytes(t, svc, "note-b", "three.png", "image/png", []byte("three"))

	listA, err := svc.Attachments.List(context.Background(), "note-a")
	if err != nil {
		t.Fatalf("list A: %v", err)
	}
	if len(listA) != 2 {
		t.Fatalf("note-a must have 2 attachments, got %d", len(listA))
	}
	listB, _ := svc.Attachments.List(context.Background(), "note-b")
	if len(listB) != 1 || listB[0].ID != a3.ID {
		t.Fatalf("note-b list wrong: %+v", listB)
	}
	// Deleting one hides it from the list.
	svc.Attachments.Delete(context.Background(), listA[0].ID)
	listA2, _ := svc.Attachments.List(context.Background(), "note-a")
	if len(listA2) != 1 {
		t.Fatalf("deleted attachment must disappear from list, got %d", len(listA2))
	}
}

func TestListAttachmentsRequiresNote(t *testing.T) {
	svc, _ := newAppWithBlobs(t)
	if _, err := svc.Attachments.List(context.Background(), "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

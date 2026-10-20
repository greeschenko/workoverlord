package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/memory"
)

// ---- fixtures -------------------------------------------------------------

// gpsExifJPEG builds a structurally sound JPEG carrying the privacy leak the
// scrubber must close: an Exif APP1 with a GPS-pointer IFD entry, no
// Orientation. After the scrub the segment must be gone entirely.
func gpsExifJPEG() []byte {
	// TIFF (little-endian): header, IFD0 with one GPS-pointer entry, no
	// actual GPS IFD needed — the scrubber drops the segment before it ever
	// follows that pointer.
	tiff := []byte{'I', 'I'}
	tiff = binary.LittleEndian.AppendUint16(tiff, 42)
	tiff = binary.LittleEndian.AppendUint32(tiff, 8)
	tiff = binary.LittleEndian.AppendUint16(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, 0x8825) // GPS pointer
	tiff = binary.LittleEndian.AppendUint16(tiff, 4)
	tiff = binary.LittleEndian.AppendUint32(tiff, 1)
	tiff = binary.LittleEndian.AppendUint32(tiff, 30)
	tiff = binary.LittleEndian.AppendUint32(tiff, 0)

	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1}
	seg = binary.BigEndian.AppendUint16(seg, uint16(len(payload)+2))
	seg = append(seg, payload...)
	out := []byte{0xFF, 0xD8}
	out = append(out, seg...)
	return append(out, 0xFF, 0xD9) // EOI
}

// pngWithSecretText is a decodable PNG with a private tEXt chunk injected
// before IDAT — metadata that must not reach the blob store.
func pngWithSecretText() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 17)
	}
	var enc bytes.Buffer
	if err := png.Encode(&enc, img); err != nil {
		panic(err)
	}
	chunk := func(typ string, data []byte) []byte {
		var out bytes.Buffer
		out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(data))))
		out.WriteString(typ)
		out.Write(data)
		crc := crc32.NewIEEE()
		crc.Write([]byte(typ))
		crc.Write(data)
		out.Write(binary.BigEndian.AppendUint32(nil, crc.Sum32()))
		return out.Bytes()
	}

	out := append([]byte{}, 0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A)
	b := enc.Bytes()[8:]
	for {
		n := binary.BigEndian.Uint32(b[:4])
		typ := string(b[4:8])
		if typ == "IDAT" {
			out = append(out, chunk("tEXt", []byte("Comment\x00SECRET-UPLOAD-TEXT"))...)
		}
		out = append(out, b[:12+n]...)
		if typ == "IEND" {
			break
		}
		b = b[12+n:]
	}
	return out
}

// videoBytes mimics an MP4 (ftyp box) — a format the scrubber must leave
// alone byte for byte.
func videoBytes() []byte {
	b := []byte{0x00, 0x00, 0x00, 0x20, 'f', 't', 'y', 'p'}
	return append(b, make([]byte, 32)...)
}

func blobBytes(t *testing.T, blobs *memory.BlobStore, key string) []byte {
	t.Helper()
	rc, _, err := blobs.Open(context.Background(), key)
	if err != nil {
		t.Fatalf("open blob %s: %v", key, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read blob %s: %v", key, err)
	}
	return data
}

// seedGCRow writes content to the blob store and persists a matching
// attachment row, optionally tombstoned at deletedAt.
func seedGCRow(t *testing.T, store repository.Store, blobs *memory.BlobStore, id, noteID string, content []byte, deletedAt *time.Time) *domain.Attachment {
	t.Helper()
	ctx := context.Background()
	key, _, err := blobs.Put(ctx, bytes.NewReader(content))
	if err != nil {
		t.Fatalf("put blob for %s: %v", id, err)
	}
	a, err := domain.NewAttachment(id, noteID, "f.bin", "application/octet-stream",
		int64(len(content)), key, key, domain.PrivacyPublic)
	if err != nil {
		t.Fatalf("new attachment %s: %v", id, err)
	}
	a.DeletedAt = deletedAt
	if err := store.CreateAttachment(ctx, a); err != nil {
		t.Fatalf("create attachment %s: %v", id, err)
	}
	return a
}

// ---- upload scrubbing -----------------------------------------------------

func TestUploadScrubsGPSFromJPEG(t *testing.T) {
	store := memory.New()
	blobs := memory.NewBlobStore()
	svc := New(store, blobs)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Camera roll")
	ctx := context.Background()

	input := gpsExifJPEG()
	a, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: "note-1", Filename: "shot.jpg", MIME: "image/jpeg",
		Content: bytes.NewReader(input),
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if !a.Scrubbed {
		t.Fatalf("jpeg upload must be marked scrubbed: %+v", a)
	}
	stored := blobBytes(t, blobs, a.StorageKey)
	if bytes.Equal(stored, input) {
		t.Fatal("stored bytes identical to input: GPS would have survived")
	}
	if bytes.Contains(stored, []byte("Exif")) {
		t.Fatal("stored bytes still contain Exif (GPS carrier)")
	}
	// Content addressing must hold over the *scrubbed* bytes: the key the
	// metadata advertises is the hash of what actually landed in the store.
	sum := sha256.Sum256(stored)
	if a.StorageKey != hex.EncodeToString(sum[:]) || a.Checksum != a.StorageKey {
		t.Fatalf("checksum/key mismatch: key=%s checksum=%s actual=%s",
			a.StorageKey, a.Checksum, hex.EncodeToString(sum[:]))
	}
	if a.Size != int64(len(stored)) {
		t.Fatalf("size %d != stored %d", a.Size, len(stored))
	}
	if err := a.Validate(); err != nil {
		t.Fatalf("scrubbed attachment must validate: %v", err)
	}
	// The flag survives persistence.
	got, err := store.GetAttachment(ctx, a.ID)
	if err != nil || !got.Scrubbed {
		t.Fatalf("scrubbed flag not persisted: got=%v err=%v", got, err)
	}
}

func TestUploadScrubsPrivateChunksFromPNG(t *testing.T) {
	store := memory.New()
	blobs := memory.NewBlobStore()
	svc := New(store, blobs)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Diagrams")
	ctx := context.Background()

	input := pngWithSecretText()
	a, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: "note-1", Filename: "diagram.png", MIME: "image/png",
		Content: bytes.NewReader(input),
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if !a.Scrubbed {
		t.Fatal("png upload must be marked scrubbed")
	}
	stored := blobBytes(t, blobs, a.StorageKey)
	if bytes.Contains(stored, []byte("SECRET-UPLOAD-TEXT")) {
		t.Fatal("private tEXt chunk survived into the blob store")
	}
	if _, err := png.DecodeConfig(bytes.NewReader(stored)); err != nil {
		t.Fatalf("scrubbed png must still decode: %v", err)
	}
	sum := sha256.Sum256(stored)
	if a.StorageKey != hex.EncodeToString(sum[:]) {
		t.Fatal("key must address the scrubbed bytes")
	}
}

func TestUploadPassesVideoThroughUntouched(t *testing.T) {
	store := memory.New()
	blobs := memory.NewBlobStore()
	svc := New(store, blobs)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Clips")
	ctx := context.Background()

	input := videoBytes()
	a, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: "note-1", Filename: "clip.mp4", MIME: "video/mp4",
		Content: bytes.NewReader(input),
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if a.Scrubbed {
		t.Fatal("unrecognized media must not claim to be scrubbed")
	}
	if stored := blobBytes(t, blobs, a.StorageKey); !bytes.Equal(stored, input) {
		t.Fatal("pass-through content must be byte-identical")
	}
}

func TestUploadMalformedJPEGFailsClosed(t *testing.T) {
	store := memory.New()
	blobs := memory.NewBlobStore()
	svc := New(store, blobs)
	seedNote(store, "note-1", domain.NoteTypeInfo, "Broken")
	ctx := context.Background()

	// Sniffs as JPEG (FF D8 FF) but the APP1 ends before its declared
	// length: the scrubber cannot walk it, so the upload must be rejected —
	// and no partial blob may be left behind.
	input := []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x20, 'E', 'x', 'i', 'f'}
	_, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: "note-1", Filename: "broken.jpg", MIME: "image/jpeg",
		Content: bytes.NewReader(input),
	})
	if !errors.Is(err, domain.ErrInvalidAttachment) {
		t.Fatalf("expected ErrInvalidAttachment, got %v", err)
	}
	keys, err := blobs.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 0 {
		t.Fatalf("failed scrub must leave no blob behind, found %v", keys)
	}
}

// ---- garbage collection ---------------------------------------------------

func TestGarbageCollectUseCase(t *testing.T) {
	store := memory.New()
	blobs := memory.NewBlobStore()
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	svc := New(store, blobs, WithClock(func() time.Time { return now }))
	ctx := context.Background()

	old := now.Add(-40 * 24 * time.Hour)  // beyond the 30-day grace
	young := now.Add(-5 * 24 * time.Hour) // inside the grace

	// 1. live row                → untouched
	seedGCRow(t, store, blobs, "att-live", "note-gc", []byte("live-bytes"), nil)
	// 2. old tombstone, sole ref → purged, blob freed
	seedGCRow(t, store, blobs, "att-old", "note-gc", []byte("old-tomb-bytes"), &old)
	// 3. young tombstone         → kept (grace), blob kept
	seedGCRow(t, store, blobs, "att-young", "note-gc", []byte("young-tomb-bytes"), &young)
	// 4. crash-orphan blob       → freed (no row at all)
	if _, _, err := blobs.Put(ctx, bytes.NewReader([]byte("orphan-bytes"))); err != nil {
		t.Fatal(err)
	}
	// 5. shared key: old tombstone + live twin → tombstone purged, blob kept
	shared := []byte("shared-bytes")
	seedGCRow(t, store, blobs, "att-share-old", "note-gc", shared, &old)
	seedGCRow(t, store, blobs, "att-share-live", "note-gc", shared, nil)

	report, err := svc.Attachments.GarbageCollect(ctx)
	if err != nil {
		t.Fatalf("gc: %v", err)
	}
	if report.PurgedAttachments != 2 || report.DeletedBlobs != 2 {
		t.Fatalf("report: %+v (want purged=2 deleted=2)", report)
	}
	wantFreed := int64(len("old-tomb-bytes") + len("orphan-bytes"))
	if report.FreedBytes != wantFreed {
		t.Fatalf("freed bytes: got %d want %d", report.FreedBytes, wantFreed)
	}

	// Rows.
	for _, id := range []string{"att-old", "att-share-old"} {
		if _, err := store.GetAttachment(ctx, id); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s should be purged, got %v", id, err)
		}
	}
	for _, id := range []string{"att-live", "att-young", "att-share-live"} {
		if _, err := store.GetAttachment(ctx, id); err != nil {
			t.Fatalf("%s must survive: %v", id, err)
		}
	}
	// Blobs.
	kept := map[string]bool{"live-bytes": true, "young-tomb-bytes": true, "shared-bytes": true}
	for content := range kept {
		sum := sha256.Sum256([]byte(content))
		if _, _, err := blobs.Open(ctx, hex.EncodeToString(sum[:])); err != nil {
			t.Fatalf("blob %q must survive: %v", content, err)
		}
	}
	for _, content := range []string{"old-tomb-bytes", "orphan-bytes"} {
		sum := sha256.Sum256([]byte(content))
		if _, _, err := blobs.Open(ctx, hex.EncodeToString(sum[:])); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("blob %q must be freed: %v", content, err)
		}
	}
}

func TestGarbageCollectOrphanOnlyMode(t *testing.T) {
	store := memory.New()
	blobs := memory.NewBlobStore()
	svc := New(store, blobs, WithAttachmentPurgeGrace(0))
	ctx := context.Background()

	year := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	seedGCRow(t, store, blobs, "att-tomb", "note-gc", []byte("kept-tomb-bytes"), &year)
	if _, _, err := blobs.Put(ctx, bytes.NewReader([]byte("orphan-bytes"))); err != nil {
		t.Fatal(err)
	}

	report, err := svc.Attachments.GarbageCollect(ctx)
	if err != nil {
		t.Fatalf("gc: %v", err)
	}
	if report.PurgedAttachments != 0 {
		t.Fatalf("grace=0 must never purge rows: %+v", report)
	}
	if report.DeletedBlobs != 1 || report.FreedBytes != int64(len("orphan-bytes")) {
		t.Fatalf("only the orphan may be freed: %+v", report)
	}
	if _, err := store.GetAttachment(ctx, "att-tomb"); err != nil {
		t.Fatalf("tombstone must survive orphan-only mode: %v", err)
	}
	sum := sha256.Sum256([]byte("kept-tomb-bytes"))
	if _, _, err := blobs.Open(ctx, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("tombstoned row's blob must survive: %v", err)
	}
}

func TestDefaultPurgeGraceIsThirtyDays(t *testing.T) {
	svc := New(memory.New(), memory.NewBlobStore())
	if svc.Attachments.purgeGrace != 30*24*time.Hour {
		t.Fatalf("default purge grace: got %v want %v", svc.Attachments.purgeGrace, 30*24*time.Hour)
	}
}

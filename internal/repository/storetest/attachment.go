package storetest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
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

	t.Run("AttachmentPurge", func(t *testing.T) {
		deletedAt := time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC)
		pLive := mkAtt("att-p1", "note-p", "live.bin", 10, time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC))
		pTomb := mkAtt("att-p2", "note-p", "tomb.bin", 11, time.Date(2026, 9, 5, 1, 0, 0, 0, time.UTC))
		pKeep := mkAtt("att-p3", "note-p", "keep.bin", 12, time.Date(2026, 9, 5, 2, 0, 0, 0, time.UTC))
		for _, a := range []*domain.Attachment{pLive, pTomb, pKeep} {
			if err := s.CreateAttachment(ctx, a); err != nil {
				t.Fatalf("create %s: %v", a.ID, err)
			}
		}
		if err := s.DeleteAttachment(ctx, "att-p2", deletedAt); err != nil {
			t.Fatalf("soft delete: %v", err)
		}

		// Purge one tombstone plus a missing id: missing must be skipped.
		if err := s.PurgeAttachments(ctx, []string{"att-p2", "att-p-missing"}); err != nil {
			t.Fatalf("purge: %v", err)
		}
		if _, err := s.GetAttachment(ctx, "att-p2"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("purged row must be gone, got %v", err)
		}
		if got, err := s.GetAttachment(ctx, "att-p3"); err != nil || got.IsDeleted() {
			t.Fatalf("unrelated rows must survive: %v", err)
		}
		// Empty purge is a no-op.
		if err := s.PurgeAttachments(ctx, nil); err != nil {
			t.Fatalf("empty purge: %v", err)
		}
		// The port is the raw mechanism: policy lives in the domain, so a
		// live id passed in is purged like any other.
		if err := s.PurgeAttachments(ctx, []string{"att-p1"}); err != nil {
			t.Fatalf("purge live row: %v", err)
		}
		if _, err := s.GetAttachment(ctx, "att-p1"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("purged live row must be gone, got %v", err)
		}
		// Repeat purge of already-gone ids is idempotent.
		if err := s.PurgeAttachments(ctx, []string{"att-p1", "att-p2"}); err != nil {
			t.Fatalf("repeat purge must be idempotent: %v", err)
		}
		if got, err := s.GetAttachment(ctx, "att-p3"); err != nil || got == nil {
			t.Fatalf("surviving row damaged by purge: %v", err)
		}
	})

	t.Run("AttachmentScrubbedRoundtrip", func(t *testing.T) {
		plain := mkAtt("att-s1", "note-s", "clip.mp4", 20, time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC))
		if plain.Scrubbed {
			t.Fatalf("fresh attachments must default to scrubbed=false")
		}
		scrubbed := mkAtt("att-s2", "note-s", "photo.jpg", 21, time.Date(2026, 9, 7, 1, 0, 0, 0, time.UTC))
		scrubbed.Scrubbed = true
		for _, a := range []*domain.Attachment{plain, scrubbed} {
			if err := s.CreateAttachment(ctx, a); err != nil {
				t.Fatalf("create %s: %v", a.ID, err)
			}
		}
		if got, err := s.GetAttachment(ctx, "att-s1"); err != nil || got.Scrubbed {
			t.Fatalf("scrubbed=false must roundtrip: %+v err=%v", got, err)
		}
		if got, err := s.GetAttachment(ctx, "att-s2"); err != nil || !got.Scrubbed {
			t.Fatalf("scrubbed=true must roundtrip: got=%v err=%v", got, err)
		}
	})

	t.Run("AttachmentListAll", func(t *testing.T) {
		live := mkAtt("att-l1", "note-l", "a.bin", 1, time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC))
		tomb := mkAtt("att-l2", "note-l", "b.bin", 2, time.Date(2026, 9, 8, 1, 0, 0, 0, time.UTC))
		for _, a := range []*domain.Attachment{live, tomb} {
			if err := s.CreateAttachment(ctx, a); err != nil {
				t.Fatalf("create %s: %v", a.ID, err)
			}
		}
		if err := s.DeleteAttachment(ctx, "att-l2", time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}

		all, err := s.ListAllAttachments(ctx)
		if err != nil {
			t.Fatalf("list all: %v", err)
		}
		ids := idsOfAttachments(all)
		seen := map[string]bool{}
		prev := ""
		for i, id := range ids {
			seen[id] = true
			if i > 0 && id <= prev {
				t.Fatalf("ListAllAttachments must be ordered by id ascending: %v", ids)
			}
			prev = id
		}
		for _, want := range []string{"att-l1", "att-l2"} {
			if !seen[want] {
				t.Fatalf("ListAllAttachments missing %s: %v", want, ids)
			}
		}
	})

	t.Run("AttachmentDimensionsRoundtrip", func(t *testing.T) {
		t0 := time.Date(2026, 9, 8, 2, 0, 0, 0, time.UTC)
		withDims := mkAtt("att-d1", "note-d", "wide.png", 30, t0)
		withDims.Width, withDims.Height = 640, 480
		plain := mkAtt("att-d2", "note-d", "clip.mp4", 31, t0.Add(time.Minute))
		for _, a := range []*domain.Attachment{withDims, plain} {
			if err := s.CreateAttachment(ctx, a); err != nil {
				t.Fatalf("create %s: %v", a.ID, err)
			}
		}
		if got, err := s.GetAttachment(ctx, "att-d1"); err != nil || got.Width != 640 || got.Height != 480 {
			t.Fatalf("dimensions must roundtrip: got=%+v err=%v", got, err)
		}
		if got, err := s.GetAttachment(ctx, "att-d2"); err != nil || got.Width != 0 || got.Height != 0 {
			t.Fatalf("unknown dimensions must roundtrip as 0x0: got=%+v err=%v", got, err)
		}
	})

	t.Run("AttachmentLinkReuse", func(t *testing.T) {
		t0 := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
		for _, n := range []*domain.Note{
			mkNote("att-link-a", domain.NoteTypeInfo, "Owner"),
			mkNote("att-link-b", domain.NoteTypeInfo, "Reuser"),
		} {
			if err := s.Create(ctx, n); err != nil {
				t.Fatal(err)
			}
		}
		att := mkAtt("att-link-1", "att-link-a", "shared.png", 50, t0)
		if err := s.CreateAttachment(ctx, att); err != nil {
			t.Fatal(err)
		}

		link, err := domain.NewAttachmentLink("att-link-1", "att-link-b")
		if err != nil {
			t.Fatalf("new link: %v", err)
		}
		if err := s.LinkAttachment(ctx, link); err != nil {
			t.Fatalf("link: %v", err)
		}
		// Idempotent repeat.
		if err := s.LinkAttachment(ctx, link); err != nil {
			t.Fatalf("repeat link must be idempotent: %v", err)
		}

		links, err := s.ListAttachmentLinks(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var mine []domain.AttachmentLink
		for _, l := range links {
			if l.AttachmentID == "att-link-1" {
				mine = append(mine, l)
			}
		}
		if len(mine) != 1 || mine[0].NoteID != "att-link-b" {
			t.Fatalf("link listing: got %+v", mine)
		}
		if mine[0].CreatedAt.IsZero() {
			t.Fatal("link created_at must persist")
		}

		// A linked note sees the attachment; the owner still sees it once.
		reuse, _ := s.ListAttachments(ctx, "att-link-b", repository.AttachmentFilter{})
		if len(reuse) != 1 || reuse[0].ID != "att-link-1" {
			t.Fatalf("linked note must list the attachment: %v", idsOfAttachments(reuse))
		}
		owned, _ := s.ListAttachments(ctx, "att-link-a", repository.AttachmentFilter{})
		if len(owned) != 1 || owned[0].ID != "att-link-1" {
			t.Fatalf("owner must list it once: %v", idsOfAttachments(owned))
		}

		// A link to the owner note itself must not duplicate the row.
		selfLink, _ := domain.NewAttachmentLink("att-link-1", "att-link-a")
		if err := s.LinkAttachment(ctx, selfLink); err != nil {
			t.Fatalf("self link: %v", err)
		}
		owned, _ = s.ListAttachments(ctx, "att-link-a", repository.AttachmentFilter{})
		if len(owned) != 1 {
			t.Fatalf("owner list must dedupe ownership + link: %v", idsOfAttachments(owned))
		}

		// Guards: missing endpoints, deleted note, deleted attachment.
		if err := s.LinkAttachment(ctx, domain.AttachmentLink{
			AttachmentID: "att-link-missing", NoteID: "att-link-b", CreatedAt: t0,
		}); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("missing attachment: expected ErrNotFound, got %v", err)
		}
		if err := s.LinkAttachment(ctx, domain.AttachmentLink{
			AttachmentID: "att-link-1", NoteID: "att-link-missing", CreatedAt: t0,
		}); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("missing note: expected ErrNotFound, got %v", err)
		}

		gone := mkNote("att-link-gone", domain.NoteTypeInfo, "Deleted")
		if err := s.Create(ctx, gone); err != nil {
			t.Fatal(err)
		}
		if err := s.SoftDelete(ctx, "att-link-gone", t0); err != nil {
			t.Fatal(err)
		}
		goneLink, _ := domain.NewAttachmentLink("att-link-1", "att-link-gone")
		if err := s.LinkAttachment(ctx, goneLink); !errors.Is(err, domain.ErrNoteDeleted) {
			t.Fatalf("deleted note: expected ErrNoteDeleted, got %v", err)
		}

		tomb := mkAtt("att-link-tomb", "att-link-a", "gone.png", 5, t0)
		if err := s.CreateAttachment(ctx, tomb); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteAttachment(ctx, "att-link-tomb", t0); err != nil {
			t.Fatal(err)
		}
		tombLink, _ := domain.NewAttachmentLink("att-link-tomb", "att-link-b")
		if err := s.LinkAttachment(ctx, tombLink); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("deleted attachment: expected ErrNotFound, got %v", err)
		}

		// Unlink is idempotent.
		if err := s.UnlinkAttachment(ctx, "att-link-1", "att-link-b"); err != nil {
			t.Fatalf("unlink: %v", err)
		}
		if err := s.UnlinkAttachment(ctx, "att-link-1", "att-link-b"); err != nil {
			t.Fatalf("repeat unlink must be idempotent: %v", err)
		}
		reuse, _ = s.ListAttachments(ctx, "att-link-b", repository.AttachmentFilter{})
		if len(reuse) != 0 {
			t.Fatalf("unlinked note must not list the attachment: %v", idsOfAttachments(reuse))
		}

		// Purging the attachment removes its links with it.
		if err := s.LinkAttachment(ctx, link); err != nil {
			t.Fatal(err)
		}
		if err := s.PurgeAttachments(ctx, []string{"att-link-1"}); err != nil {
			t.Fatalf("purge: %v", err)
		}
		links, _ = s.ListAttachmentLinks(ctx)
		for _, l := range links {
			if l.AttachmentID == "att-link-1" {
				t.Fatalf("links of a purged attachment must be removed: %+v", l)
			}
		}
		reuse, _ = s.ListAttachments(ctx, "att-link-b", repository.AttachmentFilter{})
		if len(reuse) != 0 {
			t.Fatalf("purged attachment must disappear from linked notes: %v", idsOfAttachments(reuse))
		}
	})

	t.Run("AttachmentKindsRoundtripAndUpdate", func(t *testing.T) {
		t0 := time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC)
		link, err := domain.NewLinkAttachment("att-kind-link", "note-kind", domain.LinkProviderYouTube,
			"https://www.youtube.com/watch?v=abc", "Video", "desc", "YouTube", domain.PrivacyPublic)
		if err != nil {
			t.Fatal(err)
		}
		link.CreatedAt, link.UpdatedAt = t0, t0
		link.PreviewKey = strings.Repeat("b", 64)
		link.PreviewMIME = "image/jpeg"
		link.Geo = &domain.GeoPoint{Lat: 50.45, Lng: 30.52, Zoom: 15}
		if err := s.CreateAttachment(ctx, link); err != nil {
			t.Fatalf("create link: %v", err)
		}
		got, err := s.GetAttachment(ctx, link.ID)
		if err != nil {
			t.Fatalf("get link: %v", err)
		}
		if got.Kind != domain.AttachmentKindLink || got.URL != link.URL ||
			got.Provider != domain.LinkProviderYouTube || got.Title != "Video" ||
			got.PreviewKey != link.PreviewKey || got.Geo == nil || got.Geo.Lat != 50.45 {
			t.Fatalf("link metadata mismatch: %+v", got)
		}

		draw, err := domain.NewDrawingAttachment("att-kind-draw", "note-kind", "drawing.png",
			12, strings.Repeat("c", 64), strings.Repeat("d", 64), domain.PrivacyPublic)
		if err != nil {
			t.Fatal(err)
		}
		draw.CreatedAt, draw.UpdatedAt = t0, t0
		if err := s.CreateAttachment(ctx, draw); err != nil {
			t.Fatalf("create drawing: %v", err)
		}
		gotDraw, err := s.GetAttachment(ctx, draw.ID)
		if err != nil || gotDraw.Kind != domain.AttachmentKindDrawing ||
			gotDraw.SourceKey != draw.SourceKey || gotDraw.MIME != "image/png" {
			t.Fatalf("drawing mismatch: %+v err=%v", gotDraw, err)
		}

		got.Title = "Renamed video"
		got.UpdatedAt = t0.Add(time.Hour)
		if err := s.UpdateAttachment(ctx, got); err != nil {
			t.Fatalf("update: %v", err)
		}
		again, _ := s.GetAttachment(ctx, link.ID)
		if again.Title != "Renamed video" || !again.UpdatedAt.Equal(got.UpdatedAt) {
			t.Fatalf("update not persisted: %+v", again)
		}
		if err := s.UpdateAttachment(ctx, &domain.Attachment{ID: "missing"}); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("update missing: expected ErrNotFound, got %v", err)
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

	t.Run("ListEmptyStore", func(t *testing.T) {
		keys, err := b.List(ctx)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if keys == nil || len(keys) != 0 {
			t.Fatalf("empty store must yield a non-nil empty list, got %v", keys)
		}
	})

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
	t.Run("ListReturnsStoredKeys", func(t *testing.T) {
		kGamma, _, _ := b.Put(ctx, bytes.NewReader([]byte("gamma content")))
		kDelta, _, _ := b.Put(ctx, bytes.NewReader([]byte("delta content")))

		keys, err := b.List(ctx)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		have := map[string]bool{}
		prev := ""
		for i, k := range keys {
			if have[k] {
				t.Fatalf("duplicate key in listing: %s", k)
			}
			if i > 0 && k <= prev {
				t.Fatalf("listing must be sorted ascending: %v", keys)
			}
			have[k] = true
			prev = k
		}
		for _, want := range []string{kGamma, kDelta, helloWorldKey} {
			if !have[want] {
				t.Fatalf("listing missing %s: %v", want, keys)
			}
		}

		// A deleted blob disappears from the listing (GC must see removals).
		if err := b.Delete(ctx, kGamma); err != nil {
			t.Fatal(err)
		}
		keys, err = b.List(ctx)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		for _, k := range keys {
			if k == kGamma {
				t.Fatalf("deleted key %s still listed", k)
			}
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

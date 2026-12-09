package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// seedAttachment persists attachment metadata directly (no blob needed) so
// read-path tests stay focused on the projection.
func seedAttachment(t *testing.T, store repository.Store, id, noteID, filename string, content []byte) *domain.Attachment {
	t.Helper()
	sum := sha256.Sum256(content)
	key := hex.EncodeToString(sum[:])
	a, err := domain.NewAttachment(id, noteID, filename, "image/png", int64(len(content)), key, key, domain.PrivacyPublic)
	if err != nil {
		t.Fatalf("new attachment: %v", err)
	}
	if err := store.CreateAttachment(context.Background(), a); err != nil {
		t.Fatalf("create attachment: %v", err)
	}
	return a
}

func TestGraphSnapshot(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()

	n1 := seedNote(store, "snap-a", domain.NoteTypeTask, "Alpha")
	n2 := seedNote(store, "snap-b", domain.NoteTypeInfo, "Beta")
	gone := seedNote(store, "snap-gone", domain.NoteTypeInfo, "Deleted")
	if err := store.SoftDelete(ctx, gone.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := svc.Graph.AddRelation(ctx, n1.ID, n2.ID, domain.RelationPartOf); err != nil {
		t.Fatal(err)
	}
	att := seedAttachment(t, store, "snap-att", n1.ID, "photo.png", []byte("png-bytes"))
	if err := svc.Canvas.Upsert(ctx, []domain.CanvasNode{
		{Kind: domain.CanvasNodeNote, NodeID: n1.ID, X: 10, Y: 20},
		{Kind: domain.CanvasNodeAttachment, NodeID: att.ID, X: 30, Y: 40},
	}); err != nil {
		t.Fatalf("canvas upsert: %v", err)
	}

	snap, err := svc.Graph.Snapshot(ctx, false)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Notes == nil || snap.Relations == nil || snap.Attachments == nil ||
		snap.AttachmentLinks == nil || snap.CanvasNodes == nil {
		t.Fatalf("snapshot slices must be non-nil for JSON: %+v", snap)
	}
	if len(snap.Notes) != 2 {
		t.Fatalf("soft-deleted notes must be excluded by default, got %d", len(snap.Notes))
	}
	if len(snap.Relations) != 1 {
		t.Fatalf("relation missing from snapshot: %+v", snap.Relations)
	}
	if len(snap.Attachments) != 1 || snap.Attachments[0].ID != att.ID {
		t.Fatalf("attachment missing from snapshot: %+v", snap.Attachments)
	}
	if len(snap.CanvasNodes) != 2 {
		t.Fatalf("canvas positions missing: %+v", snap.CanvasNodes)
	}
	if snap.ETag == "" {
		t.Fatal("snapshot must carry an etag")
	}

	// Stable across identical reads.
	again, err := svc.Graph.Snapshot(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if again.ETag != snap.ETag {
		t.Fatalf("etag must be stable across reads: %q vs %q", snap.ETag, again.ETag)
	}

	// include_deleted exposes tombstones (stable IDs keep graph clients intact).
	withDeleted, err := svc.Graph.Snapshot(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range withDeleted.Notes {
		if n.ID == gone.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("include_deleted must include tombstones, got %d notes", len(withDeleted.Notes))
	}

	// A write changes the etag.
	if _, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Gamma"}); err != nil {
		t.Fatal(err)
	}
	after, err := svc.Graph.Snapshot(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if after.ETag == snap.ETag {
		t.Fatal("etag must change after a write")
	}
}

func TestGraphSnapshotEmpty(t *testing.T) {
	svc, _ := newApp(t)
	snap, err := svc.Graph.Snapshot(context.Background(), false)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(snap.Notes) != 0 || len(snap.Relations) != 0 || len(snap.Attachments) != 0 ||
		len(snap.AttachmentLinks) != 0 || len(snap.CanvasNodes) != 0 {
		t.Fatalf("empty store must project empty slices: %+v", snap)
	}
	if snap.ETag == "" {
		t.Fatal("even an empty snapshot carries an etag")
	}
}

func TestCanvasUpsertAndList(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	n := seedNote(store, "canvas-n", domain.NoteTypeInfo, "Node")

	if err := svc.Canvas.Upsert(ctx, []domain.CanvasNode{
		{Kind: domain.CanvasNodeNote, NodeID: n.ID, X: -5, Y: 7.5, Pinned: true},
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	nodes, err := svc.Canvas.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(nodes) != 1 || nodes[0].X != -5 || nodes[0].Y != 7.5 || !nodes[0].Pinned {
		t.Fatalf("position not stored: %+v", nodes)
	}
	if nodes[0].UpdatedAt.IsZero() {
		t.Fatal("application must stamp UpdatedAt")
	}

	// Drag again: same row, new coordinates.
	if err := svc.Canvas.Upsert(ctx, []domain.CanvasNode{
		{Kind: domain.CanvasNodeNote, NodeID: n.ID, X: 1, Y: 2},
	}); err != nil {
		t.Fatal(err)
	}
	nodes, _ = svc.Canvas.List(ctx)
	if len(nodes) != 1 || nodes[0].X != 1 || nodes[0].Y != 2 || nodes[0].Pinned {
		t.Fatalf("upsert must overwrite: %+v", nodes)
	}

	// Invalid nodes are rejected before touching storage.
	if err := svc.Canvas.Upsert(ctx, []domain.CanvasNode{
		{Kind: domain.CanvasNodeKind("bogus"), NodeID: "x"},
	}); !errors.Is(err, domain.ErrInvalidCanvasNode) {
		t.Fatalf("expected ErrInvalidCanvasNode, got %v", err)
	}
	if err := svc.Canvas.Upsert(ctx, nil); err != nil {
		t.Fatalf("empty batch must be a no-op: %v", err)
	}
}

func TestAttachmentLinkReuse(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	owner := seedNote(store, "link-owner", domain.NoteTypeInfo, "Owner")
	reuser := seedNote(store, "link-reuser", domain.NoteTypeInfo, "Reuser")
	att := seedAttachment(t, store, "link-att", owner.ID, "shared.png", []byte("shared-bytes"))

	if err := svc.Attachments.Link(ctx, att.ID, reuser.ID); err != nil {
		t.Fatalf("link: %v", err)
	}
	// The reusing note now lists the attachment.
	list, err := svc.Attachments.List(ctx, reuser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != att.ID {
		t.Fatalf("reusing note must list the attachment: %+v", list)
	}
	// Owner still sees exactly one.
	own, _ := svc.Attachments.List(ctx, owner.ID)
	if len(own) != 1 {
		t.Fatalf("owner list must dedupe: %+v", own)
	}

	// Guards.
	if err := svc.Attachments.Link(ctx, "missing-att", reuser.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing attachment: expected ErrNotFound, got %v", err)
	}
	if err := svc.Attachments.Link(ctx, att.ID, "missing-note"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing note: expected ErrNotFound, got %v", err)
	}
	if err := svc.Notes.SoftDeleteNote(ctx, reuser.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Attachments.Link(ctx, att.ID, reuser.ID); !errors.Is(err, domain.ErrNoteDeleted) {
		t.Fatalf("deleted note: expected ErrNoteDeleted, got %v", err)
	}

	// Unlink is idempotent.
	if err := svc.Attachments.Unlink(ctx, att.ID, owner.ID); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if err := svc.Attachments.Unlink(ctx, att.ID, owner.ID); err != nil {
		t.Fatalf("repeat unlink must be idempotent: %v", err)
	}
}

func TestUploadCapturesImageDimensions(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedNote(store, "dims-note", domain.NoteTypeInfo, "Pictures")

	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 5, 3))); err != nil {
		t.Fatal(err)
	}
	a, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: "dims-note", Filename: "tiny.png", MIME: "image/png",
		Content: bytes.NewReader(buf.Bytes()),
	})
	if err != nil {
		t.Fatalf("upload png: %v", err)
	}
	if a.Width != 5 || a.Height != 3 {
		t.Fatalf("png dimensions: got %d×%d want 5×3", a.Width, a.Height)
	}
	if got, err := store.GetAttachment(ctx, a.ID); err != nil || got.Width != 5 || got.Height != 3 {
		t.Fatalf("dimensions must persist: got=%+v err=%v", got, err)
	}

	// Non-image media has no dimensions and still passes through.
	video := append([]byte{0x00, 0x00, 0x00, 0x20, 'f', 't', 'y', 'p'}, make([]byte, 16)...)
	v, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: "dims-note", Filename: "clip.mp4", MIME: "video/mp4",
		Content: bytes.NewReader(video),
	})
	if err != nil {
		t.Fatalf("upload video: %v", err)
	}
	if v.Width != 0 || v.Height != 0 {
		t.Fatalf("non-image must have 0×0 dimensions, got %d×%d", v.Width, v.Height)
	}
}

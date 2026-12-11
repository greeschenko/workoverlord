package domain

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// mkGCRow builds an attachment row for garbage-collection snapshots: distinct
// content-addressed key per call, optionally tombstoned at time at.
func mkGCRow(i int, key string, at *time.Time) *Attachment {
	a, err := NewAttachment(
		fmt.Sprintf("att-%03d", i), fmt.Sprintf("note-%03d", i),
		fmt.Sprintf("file-%03d.bin", i), "application/octet-stream",
		100, key, key, PrivacyPublic,
	)
	if err != nil {
		panic(err)
	}
	a.DeletedAt = at
	return a
}

func key(n int) string { return fmt.Sprintf("%064x", n) }

// keysOf returns the storage keys of the rows — the referenced-key set a
// caller derives from its own snapshot when listing the blob store.
func keysOf(rows ...*Attachment) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.StorageKey)
	}
	return out
}

func TestGarbageCollectEmptySnapshot(t *testing.T) {
	plan := GarbageCollect(nil, nil, nil)
	if len(plan.PurgeIDs) != 0 || len(plan.FreeKeys) != 0 {
		t.Fatalf("empty snapshot must yield an empty plan: %+v", plan)
	}
	if plan.PurgeIDs == nil || plan.FreeKeys == nil {
		t.Fatalf("plan slices must be non-nil for iteration/JSON: %+v", plan)
	}
}

func TestGarbageCollectLiveRowsNeverFreed(t *testing.T) {
	rows := []*Attachment{mkGCRow(1, key(1), nil)}
	plan := GarbageCollect(rows, keysOf(rows...), nil)
	if len(plan.PurgeIDs) != 0 || len(plan.FreeKeys) != 0 {
		t.Fatalf("live rows must survive: %+v", plan)
	}
}

func TestGarbageCollectOrphanKeysFreed(t *testing.T) {
	// Orphan = blob on disk with no attachment row (crash between
	// blobs.Put and CreateAttachment). It shows up in the blob listing and
	// in nothing else — and it must be collected even in orphan-only mode.
	live := []*Attachment{mkGCRow(1, key(1), nil)}
	orphan := key(2)
	blobs := append(keysOf(live...), orphan)

	plan := GarbageCollect(live, blobs, nil)
	if want := []string{orphan}; !reflect.DeepEqual(plan.FreeKeys, want) {
		t.Fatalf("free keys: got %v want %v", plan.FreeKeys, want)
	}
	if len(plan.PurgeIDs) != 0 {
		t.Fatalf("no tombstones to purge: %v", plan.PurgeIDs)
	}
}

func TestGarbageCollectGracePeriod(t *testing.T) {
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	old := now.Add(-40 * 24 * time.Hour) // older than the 30-day grace
	young := now.Add(-5 * 24 * time.Hour)
	cutoff := now.Add(-30 * 24 * time.Hour)

	rows := []*Attachment{
		mkGCRow(1, key(1), &old),
		mkGCRow(2, key(2), &young),
	}
	plan := GarbageCollect(rows, keysOf(rows...), &cutoff)
	if want := []string{"att-001"}; !reflect.DeepEqual(plan.PurgeIDs, want) {
		t.Fatalf("purge ids: got %v want %v", plan.PurgeIDs, want)
	}
	// The young tombstone's row survives → its key must not be freed.
	if want := []string{key(1)}; !reflect.DeepEqual(plan.FreeKeys, want) {
		t.Fatalf("free keys: got %v want %v", plan.FreeKeys, want)
	}
	// Snapshot rows are read-only: the plan must not mutate them.
	if rows[0].DeletedAt == nil || rows[1].DeletedAt == nil {
		t.Fatal("GarbageCollect must not mutate the snapshot")
	}
}

func TestGarbageCollectSharedKeyProtection(t *testing.T) {
	// Core invariant: a purgeable tombstone shares its key with a live row
	// (content addressing means identical bytes share a blob). The row is
	// purged, but the blob stays: a surviving row still references it.
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	old := now.Add(-90 * 24 * time.Hour)
	cutoff := now.Add(-30 * 24 * time.Hour)

	k := key(7)
	rows := []*Attachment{
		mkGCRow(1, k, &old), // old tombstone → purged
		mkGCRow(2, k, nil),  // live twin → keeps the blob alive
	}
	plan := GarbageCollect(rows, keysOf(rows...), &cutoff)
	if want := []string{"att-001"}; !reflect.DeepEqual(plan.PurgeIDs, want) {
		t.Fatalf("purge ids: got %v want %v", plan.PurgeIDs, want)
	}
	if len(plan.FreeKeys) != 0 {
		t.Fatalf("key referenced by a surviving row must never be freed: %v", plan.FreeKeys)
	}
}

func TestGarbageCollectPurgedSharedKeyFreedOnce(t *testing.T) {
	// Several old tombstones share a key; once all are purged nothing
	// references it → freed exactly once (deduped).
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	old := now.Add(-60 * 24 * time.Hour)
	cutoff := now.Add(-30 * 24 * time.Hour)

	k := key(9)
	rows := []*Attachment{
		mkGCRow(3, k, &old),
		mkGCRow(1, k, &old),
		mkGCRow(2, k, &old),
	}
	plan := GarbageCollect(rows, keysOf(rows...), &cutoff)
	if want := []string{"att-001", "att-002", "att-003"}; !reflect.DeepEqual(plan.PurgeIDs, want) {
		t.Fatalf("purge ids: got %v want %v", plan.PurgeIDs, want)
	}
	if want := []string{k}; !reflect.DeepEqual(plan.FreeKeys, want) {
		t.Fatalf("free keys: got %v want %v", plan.FreeKeys, want)
	}
}

func TestGarbageCollectOrphanOnlyMode(t *testing.T) {
	// cutoff == nil (ATTACHMENT_PURGE_GRACE_DAYS=0): tombstones are never
	// purged — rows survive, so their keys survive with them; orphans (no
	// row) are still collected.
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	old := now.Add(-365 * 24 * time.Hour)
	rows := []*Attachment{mkGCRow(1, key(1), &old)}
	blobs := append(keysOf(rows...), key(2)) // key(2) is an orphan

	plan := GarbageCollect(rows, blobs, nil)
	if len(plan.PurgeIDs) != 0 {
		t.Fatalf("orphan-only mode must never purge: %v", plan.PurgeIDs)
	}
	if want := []string{key(2)}; !reflect.DeepEqual(plan.FreeKeys, want) {
		t.Fatalf("only the orphan may be freed: got %v want %v", plan.FreeKeys, want)
	}
}

func TestGarbageCollectDeterministicOrder(t *testing.T) {
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	old := now.Add(-60 * 24 * time.Hour)
	cutoff := now.Add(-30 * 24 * time.Hour)
	rows := []*Attachment{
		mkGCRow(30, key(30), &old),
		mkGCRow(10, key(10), &old),
		mkGCRow(20, key(20), nil),
	}
	// Blob listing arrives in arbitrary order — the plan must not.
	blobs := []string{key(30), key(10), key(20)}
	plan := GarbageCollect(rows, blobs, &cutoff)
	want := []string{"att-010", "att-030"}
	if !reflect.DeepEqual(plan.PurgeIDs, want) {
		t.Fatalf("purge ids must be sorted: got %v want %v", plan.PurgeIDs, want)
	}
	if want := []string{key(10), key(30)}; !reflect.DeepEqual(plan.FreeKeys, want) {
		t.Fatalf("free keys must be sorted: got %v want %v", plan.FreeKeys, want)
	}
}

func TestGarbageCollectKeepsPreviewAndSourceBlobs(t *testing.T) {
	rows := []*Attachment{
		{ID: "link", Kind: AttachmentKindLink, PreviewKey: "preview"},
		{ID: "draw", Kind: AttachmentKindDrawing, StorageKey: "png", SourceKey: "strokes"},
	}
	plan := GarbageCollect(rows, []string{"preview", "png", "strokes", "orphan"}, nil)
	if len(plan.FreeKeys) != 1 || plan.FreeKeys[0] != "orphan" {
		t.Fatalf("preview/source blobs must be retained: %+v", plan.FreeKeys)
	}
}

package application

import (
	"bytes"
	"context"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/storage/memory"
)

func waitSignal(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for change signal")
	}
}

func TestChangeHubCoalescesAndStops(t *testing.T) {
	hub := NewChangeHub()
	ch, cancel := hub.Subscribe()
	defer cancel()
	hub.Publish()
	hub.Publish()
	hub.Publish()
	waitSignal(t, ch)
	select {
	case <-ch:
		t.Fatal("bursts must coalesce into one pending signal")
	default:
	}
	hub.Close()
	select {
	case <-hub.Done():
	default:
		t.Fatal("Done must close after Close")
	}
	hub.Publish() // no panic after close
}

func TestNotifyingStorePublishesOnWritesOnly(t *testing.T) {
	hub := NewChangeHub()
	base := memory.New()
	wrapped := WithChangeNotifications(base, hub)
	svc := New(wrapped, memory.NewBlobStore())
	ctx := context.Background()
	ch, cancel := hub.Subscribe()
	defer cancel()

	n, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Live note"})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, ch)

	// Reads must not publish.
	if _, err := svc.Notes.GetNote(ctx, n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Graph.Snapshot(ctx, false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ch:
		t.Fatal("reads must not publish change events")
	default:
	}

	// Canvas writes publish.
	if err := svc.Canvas.Upsert(ctx, []domain.CanvasNode{{Kind: domain.CanvasNodeNote, NodeID: n.ID, X: 1, Y: 2}}); err != nil {
		t.Fatal(err)
	}
	waitSignal(t, ch)

	// Backup still reports the historical unsupported-store error instead of
	// panicking through the wrapper.
	var buf bytes.Buffer
	if err := svc.Backup.Write(ctx, &buf); err == nil {
		t.Fatal("memory store backup through wrapper must fail cleanly")
	}
}

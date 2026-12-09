package storetest

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// CheckCanvasNodes runs the manually-owned position contract against s.
// Positions are user state: upserts must be idempotent, bulk, and ordered
// deterministically, and invalid coordinates must never reach storage.
func CheckCanvasNodes(t *testing.T, s repository.Store) {
	ctx := context.Background()
	t.Helper()

	t.Run("CanvasNodesEmpty", func(t *testing.T) {
		nodes, err := s.ListCanvasNodes(ctx)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if nodes == nil || len(nodes) != 0 {
			t.Fatalf("empty store must yield a non-nil empty list, got %v", nodes)
		}
	})

	t.Run("CanvasNodeUpsert", func(t *testing.T) {
		t0 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
		t1 := t0.Add(time.Hour)
		c1 := domain.CanvasNode{Kind: domain.CanvasNodeNote, NodeID: "canvas-n1", X: 1.5, Y: -2.5, Pinned: true, UpdatedAt: t0}
		if err := s.UpsertCanvasNodes(ctx, []domain.CanvasNode{c1}); err != nil {
			t.Fatalf("upsert: %v", err)
		}
		got := findCanvasNode(t, s, domain.CanvasNodeNote, "canvas-n1")
		if got.X != 1.5 || got.Y != -2.5 || !got.Pinned || !got.UpdatedAt.Equal(t0) {
			t.Fatalf("insert roundtrip mismatch: %+v", got)
		}

		c2 := c1
		c2.X, c2.Y, c2.Pinned, c2.UpdatedAt = 10, 20.5, false, t1
		if err := s.UpsertCanvasNodes(ctx, []domain.CanvasNode{c2}); err != nil {
			t.Fatalf("overwrite: %v", err)
		}
		got = findCanvasNode(t, s, domain.CanvasNodeNote, "canvas-n1")
		if got.X != 10 || got.Y != 20.5 || got.Pinned || !got.UpdatedAt.Equal(t1) {
			t.Fatalf("upsert must overwrite in place: %+v", got)
		}
	})

	t.Run("CanvasNodeBulkKindsAndOrdering", func(t *testing.T) {
		t0 := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
		batch := []domain.CanvasNode{
			{Kind: domain.CanvasNodeNote, NodeID: "canvas-b2", X: 2, Y: 2, UpdatedAt: t0},
			{Kind: domain.CanvasNodeAttachment, NodeID: "canvas-b1", X: 3, Y: 3, Pinned: true, UpdatedAt: t0},
			{Kind: domain.CanvasNodeNote, NodeID: "canvas-b1", X: 4, Y: 4, UpdatedAt: t0},
		}
		if err := s.UpsertCanvasNodes(ctx, batch); err != nil {
			t.Fatalf("bulk upsert: %v", err)
		}

		all, err := s.ListCanvasNodes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// The full listing must be sorted by (kind, id).
		for i := 1; i < len(all); i++ {
			prev, cur := all[i-1], all[i]
			if string(prev.Kind) > string(cur.Kind) ||
				(prev.Kind == cur.Kind && prev.NodeID >= cur.NodeID) {
				t.Fatalf("listing must be ordered by (kind, id): %+v", all)
			}
		}
		// A note and an attachment with the same id are distinct rows.
		var seq []string
		for _, n := range all {
			if strings.HasPrefix(n.NodeID, "canvas-b") {
				seq = append(seq, string(n.Kind)+"/"+n.NodeID)
			}
		}
		want := []string{"attachment/canvas-b1", "note/canvas-b1", "note/canvas-b2"}
		if len(seq) != len(want) {
			t.Fatalf("bulk rows: got %v want %v", seq, want)
		}
		for i := range want {
			if seq[i] != want[i] {
				t.Fatalf("bulk rows: got %v want %v", seq, want)
			}
		}
	})

	t.Run("CanvasNodeRejectsInvalid", func(t *testing.T) {
		t0 := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
		bad := []domain.CanvasNode{
			{Kind: domain.CanvasNodeNote, NodeID: "canvas-bad-nan", X: math.NaN(), Y: 0, UpdatedAt: t0},
		}
		if err := s.UpsertCanvasNodes(ctx, bad); !errors.Is(err, domain.ErrInvalidCanvasNode) {
			t.Fatalf("NaN coordinate: expected ErrInvalidCanvasNode, got %v", err)
		}
		if err := s.UpsertCanvasNodes(ctx, []domain.CanvasNode{
			{Kind: domain.CanvasNodeKind("bogus"), NodeID: "canvas-bad-kind", UpdatedAt: t0},
		}); !errors.Is(err, domain.ErrInvalidCanvasNode) {
			t.Fatalf("unknown kind: expected ErrInvalidCanvasNode, got %v", err)
		}
		// A rejected batch writes nothing.
		all, err := s.ListCanvasNodes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range all {
			if strings.HasPrefix(n.NodeID, "canvas-bad") {
				t.Fatalf("invalid node leaked into storage: %+v", n)
			}
		}
	})

	t.Run("CanvasNodeEmptyBatch", func(t *testing.T) {
		if err := s.UpsertCanvasNodes(ctx, nil); err != nil {
			t.Fatalf("empty batch must be a no-op, got %v", err)
		}
	})
}

func findCanvasNode(t *testing.T, s repository.Store, kind domain.CanvasNodeKind, id string) domain.CanvasNode {
	t.Helper()
	all, err := s.ListCanvasNodes(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, n := range all {
		if n.Kind == kind && n.NodeID == id {
			return n
		}
	}
	t.Fatalf("canvas node %s/%s not found in %+v", kind, id, all)
	return domain.CanvasNode{}
}

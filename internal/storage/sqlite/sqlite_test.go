package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository/storetest"
)

func TestSQLiteStore(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	storetest.Check(t, s)
	storetest.CheckSearch(t, s)
	storetest.CheckCanvasNodes(t, s)
	storetest.CheckAttachments(t, s)
	storetest.CheckInstances(t, s)
	storetest.CheckExecutions(t, s)
}

func TestSQLiteInMemory(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	storetest.Check(t, s)
	storetest.CheckSearch(t, s)
	storetest.CheckCanvasNodes(t, s)
	storetest.CheckAttachments(t, s)
	storetest.CheckInstances(t, s)
	storetest.CheckExecutions(t, s)
}

// TestCanvasPinnedMigration simulates a database created before pinned
// positions existed and proves reopening adds the column without losing rows.
func TestCanvasPinnedMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-canvas.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	if _, err := db.Exec(`
		CREATE TABLE canvas_nodes (
			kind TEXT NOT NULL, node_id TEXT NOT NULL,
			x REAL NOT NULL, y REAL NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (kind, node_id)
		)`); err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO canvas_nodes (kind, node_id, x, y, updated_at)
		VALUES ('note', 'legacy-node', 3, 4, '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("seed legacy row: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close raw: %v", err)
	}

	s, err := Open(path)
	if err != nil {
		t.Fatalf("reopen with migration: %v", err)
	}
	defer s.Close()
	nodes, err := s.ListCanvasNodes(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(nodes) != 1 || nodes[0].NodeID != "legacy-node" || nodes[0].Pinned {
		t.Fatalf("legacy row must survive with pinned=false: %+v", nodes)
	}
	if err := s.UpsertCanvasNodes(context.Background(), []domain.CanvasNode{
		{Kind: domain.CanvasNodeNote, NodeID: "legacy-node", X: 3, Y: 4, Pinned: true, UpdatedAt: time.Now().UTC()},
	}); err != nil {
		t.Fatalf("upsert pinned: %v", err)
	}
	nodes, _ = s.ListCanvasNodes(context.Background())
	if len(nodes) != 1 || !nodes[0].Pinned {
		t.Fatalf("pinned column not writable after migration: %+v", nodes)
	}
}

// TestSearchIndexBackfillOnReopen simulates a database written before
// full-text search existed (index empty) and proves reopening indexes it —
// legacy files become searchable without manual migration.
func TestSearchIndexBackfillOnReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	now := time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	// Insert straight into the table, bypassing the adapter, so no index row
	// is created — exactly what a pre-Stage-6 database looks like.
	if _, err := s.db.Exec(`
		INSERT INTO notes (id, type, title, body, tags, task_status,
			task_importance, task_effort_min, privacy, preferred_parent,
			created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, NULL, NULL, NULL, 'public', '', ?, ?, NULL)`,
		"legacy-1", string(domain.NoteTypeInfo), "Legacy shipping note", "old body", "[]",
		timeRFC3339(now), timeRFC3339(now)); err != nil {
		t.Fatalf("seed legacy note: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	got, err := s2.Search(context.Background(), domain.SearchQuery{Raw: "shipping", Terms: []string{"shipping"}})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	found := false
	for _, n := range got {
		if n.ID == "legacy-1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reopen must backfill the search index, got %+v", got)
	}
}

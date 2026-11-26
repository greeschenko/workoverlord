package sqlite

import (
	"context"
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

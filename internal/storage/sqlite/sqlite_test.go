package sqlite

import (
	"path/filepath"
	"testing"

	"workoverlord/internal/repository/storetest"
)

func TestSQLiteStore(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	storetest.Check(t, s)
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
	storetest.CheckAttachments(t, s)
	storetest.CheckInstances(t, s)
	storetest.CheckExecutions(t, s)
}

package memory

import (
	"testing"

	"workoverlord/internal/repository/storetest"
)

func TestMemoryStore(t *testing.T) {
	s := New()
	defer s.Close()
	storetest.Check(t, s)
	storetest.CheckSearch(t, s)
	storetest.CheckCanvasNodes(t, s)
	storetest.CheckAttachments(t, s)
	storetest.CheckInstances(t, s)
	storetest.CheckExecutions(t, s)
}

func TestMemoryBlobStore(t *testing.T) {
	storetest.CheckBlobStore(t, NewBlobStore())
}

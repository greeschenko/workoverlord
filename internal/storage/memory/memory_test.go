package memory

import "testing"

import "workoverlord/internal/repository/storetest"

func TestMemoryStore(t *testing.T) {
	s := New()
	defer s.Close()
	storetest.Check(t, s)
}

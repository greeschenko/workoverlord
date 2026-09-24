package disk

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"workoverlord/internal/repository"
	"workoverlord/internal/repository/storetest"
)

func TestDiskBlobStore(t *testing.T) {
	storetest.CheckBlobStore(t, New(t.TempDir()))
}

func TestDiskBlobStorePersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	b := New(dir)
	ctx := context.Background()
	key, _, err := b.Put(ctx, bytes.NewReader([]byte("persistent bytes")))
	if err != nil {
		t.Fatalf("put: %v", err)
	}

	// A second instance over the same directory must still see the blob.
	b2 := New(dir)
	rc, size, err := b2.Open(ctx, key)
	if err != nil {
		t.Fatalf("open after reopen: %v", err)
	}
	defer rc.Close()
	if size != int64(len("persistent bytes")) {
		t.Fatalf("size after reopen: %d", size)
	}
}

func TestDiskBlobStoreRejectsTraversalPath(t *testing.T) {
	// Content-addressed keys are hex digests; a path-like key must never
	// resolve (it could escape the root directory).
	b := New(t.TempDir())
	if _, _, err := b.Open(context.Background(), "../../etc/passwd"); err == nil {
		t.Fatalf("path-traversal key must not resolve")
	}
}

var _ repository.BlobStore = (*store)(nil)

func TestBlobDirIsCreated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "blobs")
	b := New(dir)
	defer b.Close()
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		t.Fatalf("blob directory must be created, err=%v", err)
	}
}

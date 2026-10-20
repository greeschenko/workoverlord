package memory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"sync"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// BlobStore is an in-memory repository.BlobStore: the same content-addressed
// contract as the disk adapter but with no filesystem, used in tests and as
// the reference behavior for the BlobStore conformance suite.
type BlobStore struct {
	mu    sync.RWMutex
	blobs map[string][]byte
}

var _ repository.BlobStore = (*BlobStore)(nil)

// NewBlobStore creates an empty in-memory blob store.
func NewBlobStore() *BlobStore {
	return &BlobStore{blobs: make(map[string][]byte)}
}

func (b *BlobStore) Put(_ context.Context, r io.Reader) (string, int64, error) {
	h := sha256.New()
	data, err := io.ReadAll(io.TeeReader(r, h))
	if err != nil {
		return "", 0, err
	}
	key := hex.EncodeToString(h.Sum(nil))
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.blobs[key]; !ok { // dedupe: first write wins
		b.blobs[key] = data
	}
	return key, int64(len(data)), nil
}

func (b *BlobStore) Open(_ context.Context, key string) (io.ReadSeekCloser, int64, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	data, ok := b.blobs[key]
	if !ok {
		return nil, 0, fmt.Errorf("%w: blob %s", domain.ErrNotFound, key)
	}
	return &nopReadSeekCloser{bytes.NewReader(data)}, int64(len(data)), nil
}

func (b *BlobStore) Delete(_ context.Context, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.blobs, key)
	return nil
}

// List returns every blob key sorted ascending — garbage collection's view
// of what is stored, including crash-orphans no attachment row references.
func (b *BlobStore) List(_ context.Context) ([]string, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	keys := make([]string, 0, len(b.blobs))
	for k := range b.blobs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}

// nopReadSeekCloser wraps bytes.Reader with the io.ReadSeekCloser shape
// http.ServeContent expects (random access for Range requests).
type nopReadSeekCloser struct{ *bytes.Reader }

func (n *nopReadSeekCloser) Close() error { return nil }

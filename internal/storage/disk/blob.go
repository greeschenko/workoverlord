// Package disk stores attachment bytes on the local filesystem: one file per
// blob, named by its content-addressed SHA-256 key. It is the stage-1
// BlobStore adapter — S3-compatible object storage later implements the same
// port, so nothing above this package changes.
package disk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// store is a local-directory BlobStore.
type store struct {
	dir string
}

var _ repository.BlobStore = (*store)(nil)

// New creates the root directory (recursively) and returns a BlobStore over
// it. The directory is intentionally not part of the Store interface: blob
// bytes are outside the metadata database.
func New(dir string) *store {
	_ = os.MkdirAll(dir, 0o755)
	return &store{dir: dir}
}

// Close conforms with the Store lifecycle pattern; there is nothing to close.
func (s *store) Close() error { return nil }

// Put streams r to a temp file (hashing as it goes), then atomically renames
// it to its content-address: any client-supplied filename can never influence
// the on-disk path. If the blob already exists the temp file is discarded and
// the existing key returned — deduplication is the default behavior.
func (s *store) Put(_ context.Context, r io.Reader) (string, int64, error) {
	tmp, err := os.CreateTemp(s.dir, ".upload-*")
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename below

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), r)
	if err != nil {
		tmp.Close()
		return "", 0, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", 0, err
	}
	if err := tmp.Close(); err != nil {
		return "", 0, err
	}
	key := hex.EncodeToString(h.Sum(nil))
	final := filepath.Join(s.dir, key)
	if _, err := os.Stat(final); err == nil {
		return key, n, nil // already stored: dedupe
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", 0, err
	}
	return key, n, nil
}

// Open returns a random-access reader over the blob (enables Range / 206
// streaming responses). Keys are validated to be hex digests so a caller can
// never escape the blob directory.
func (s *store) Open(_ context.Context, key string) (io.ReadSeekCloser, int64, error) {
	if !validKey(key) {
		return nil, 0, fmt.Errorf("%w: blob %s", domain.ErrNotFound, key)
	}
	f, err := os.Open(filepath.Join(s.dir, key))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, fmt.Errorf("%w: blob %s", domain.ErrNotFound, key)
		}
		return nil, 0, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, fi.Size(), nil
}

// Delete removes a blob. Idempotent: a missing blob is not an error.
func (s *store) Delete(_ context.Context, key string) error {
	if !validKey(key) {
		return fmt.Errorf("%w: blob %s", domain.ErrNotFound, key)
	}
	err := os.Remove(filepath.Join(s.dir, key))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// List returns every blob key in the store directory, sorted ascending —
// garbage collection's view of what is stored. In-flight upload temp files
// (.upload-*) and anything else that is not a content-addressed key are
// skipped: they are not blobs, and only keys may reach Delete.
func (s *store) List(_ context.Context) ([]string, error) {
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	keys := make([]string, 0, len(ents))
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".upload-") || !validKey(name) {
			continue
		}
		keys = append(keys, name)
	}
	sort.Strings(keys)
	return keys, nil
}

// validKey reports whether key is a lowercase 64-char hex digest — the only
// values Put ever produces. Anything else (paths, case variants) is rejected
// before touching the filesystem.
func validKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	for _, c := range key {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

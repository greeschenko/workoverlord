package application

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"workoverlord/internal/repository"
)

// BackupService produces one downloadable archive containing a consistent
// SQLite snapshot plus every content-addressed blob. It is intentionally
// read-only: the backup path never mutates notes, positions or media.
type BackupService struct {
	store repository.Store
	blobs repository.BlobStore
	now   func() time.Time

	autoMu         sync.Mutex
	autoDir        string
	autoInterval   time.Duration
	autoKeep       int
	lastBackupAt   *time.Time
	lastAttemptAt  time.Time
	lastBackupFile string
	lastBackupSize int64
	nextBackupAt   *time.Time
	lastError      string
}

type backupManifest struct {
	Format    string    `json:"format"`
	CreatedAt time.Time `json:"created_at"`
	BlobCount int       `json:"blob_count"`
}

// Write streams a gzip-compressed tar archive:
//
//	workoverlord.db      SQLite snapshot
//	blobs/<sha256>       attachment bytes
//	manifest.json        format/time/count metadata
//
// The database snapshot is taken through repository.DatabaseBackup
// (SQLite VACUUM INTO), so WAL sidecars and in-flight writes cannot produce a
// torn copy. Blobs are immutable content-addressed files.
func (s *BackupService) Write(ctx context.Context, w io.Writer) error {
	snapshotter, ok := s.store.(repository.DatabaseBackup)
	if !ok {
		return fmt.Errorf("backup: this store does not support database snapshots")
	}

	tmp, err := os.CreateTemp("", "workoverlord-backup-db-*.sqlite")
	if err != nil {
		return fmt.Errorf("backup: temp db: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := snapshotter.BackupDatabase(ctx, tmp); err != nil {
		tmp.Close()
		return err
	}
	info, err := tmp.Stat()
	if err != nil {
		tmp.Close()
		return fmt.Errorf("backup: stat db: %w", err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		tmp.Close()
		return fmt.Errorf("backup: rewind db: %w", err)
	}
	defer tmp.Close()

	keys, err := s.blobs.List(ctx)
	if err != nil {
		return fmt.Errorf("backup: list blobs: %w", err)
	}

	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	fail := func(err error) error {
		_ = tw.Close()
		_ = gz.Close()
		return err
	}

	manifest, _ := json.MarshalIndent(backupManifest{
		Format:    "workoverlord-backup-v1",
		CreatedAt: s.now().UTC(),
		BlobCount: len(keys),
	}, "", "  ")
	if err := writeTarEntry(tw, "manifest.json", int64(len(manifest)), s.now(), func(dst io.Writer) error {
		_, err := dst.Write(manifest)
		return err
	}); err != nil {
		return fail(err)
	}

	if err := writeTarEntry(tw, "workoverlord.db", info.Size(), info.ModTime(), func(dst io.Writer) error {
		_, err := io.Copy(dst, tmp)
		return err
	}); err != nil {
		return fail(err)
	}

	for _, key := range keys {
		rc, size, err := s.blobs.Open(ctx, key)
		if err != nil {
			return fail(fmt.Errorf("backup: open blob %s: %w", key, err))
		}
		err = writeTarEntry(tw, "blobs/"+key, size, s.now(), func(dst io.Writer) error {
			_, copyErr := io.Copy(dst, rc)
			return copyErr
		})
		closeErr := rc.Close()
		if err != nil {
			return fail(err)
		}
		if closeErr != nil {
			return fail(closeErr)
		}
	}

	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return err
	}
	return gz.Close()
}

func writeTarEntry(
	tw *tar.Writer,
	name string,
	size int64,
	modTime time.Time,
	body func(io.Writer) error,
) error {
	if err := tw.WriteHeader(&tar.Header{
		Name:     name,
		Mode:     0o600,
		Size:     size,
		ModTime:  modTime,
		Typeflag: tar.TypeReg,
	}); err != nil {
		return fmt.Errorf("backup: header %s: %w", name, err)
	}
	if err := body(tw); err != nil {
		return fmt.Errorf("backup: write %s: %w", name, err)
	}
	return nil
}

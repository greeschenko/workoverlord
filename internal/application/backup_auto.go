package application

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

const backupFilePrefix = "workoverlord-backup-"
const backupFileSuffix = ".tar.gz"

// BackupFileInfo describes one completed archive on disk.
type BackupFileInfo struct {
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// BackupStatus is the read-only view exposed at GET /api/v1/admin/backup/status.
type BackupStatus struct {
	Enabled        bool       `json:"enabled"`
	Directory      string     `json:"directory"`
	IntervalHours  int        `json:"interval_hours"`
	Keep           int        `json:"keep"`
	LastBackupAt   *time.Time `json:"last_backup_at,omitempty"`
	LastBackupFile string     `json:"last_backup_file,omitempty"`
	LastBackupSize int64      `json:"last_backup_size,omitempty"`
	NextBackupAt   *time.Time `json:"next_backup_at,omitempty"`
	LastError      string     `json:"last_error,omitempty"`
}

type backupDiskFile struct {
	name    string
	path    string
	size    int64
	modTime time.Time
}

func (s *BackupService) autoDirLocked() string {
	if s.autoDir != "" {
		return s.autoDir
	}
	return "backups"
}

func listBackupFiles(dir string) ([]backupDiskFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]backupDiskFile, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, backupFilePrefix) || !strings.HasSuffix(name, backupFileSuffix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, backupDiskFile{
			name:    name,
			path:    filepath.Join(dir, name),
			size:    info.Size(),
			modTime: info.ModTime().UTC(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].modTime.Equal(out[j].modTime) {
			return out[i].modTime.After(out[j].modTime)
		}
		return out[i].name > out[j].name
	})
	return out, nil
}

func safeBackupName(name string) bool {
	if name == "" || name != filepath.Base(name) {
		return false
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return false
	}
	return strings.HasPrefix(name, backupFilePrefix) && strings.HasSuffix(name, backupFileSuffix)
}

func (s *BackupService) refreshStatusFromDiskLocked() {
	files, err := listBackupFiles(s.autoDirLocked())
	if err != nil {
		s.lastError = err.Error()
		return
	}
	s.lastBackupAt = nil
	s.lastBackupFile = ""
	s.lastBackupSize = 0
	s.nextBackupAt = nil
	if len(files) == 0 {
		return
	}
	latest := files[0]
	at := latest.modTime
	s.lastBackupAt = &at
	s.lastBackupFile = latest.name
	s.lastBackupSize = latest.size
	if s.autoInterval > 0 {
		next := at.Add(s.autoInterval)
		s.nextBackupAt = &next
	}
}

// ConfigureAutoBackups sets the automatic archive directory, interval and
// retention. Interval 0 disables the scheduler; keep 0 disables pruning.
// Existing archives are scanned so status survives restarts.
func (s *BackupService) ConfigureAutoBackups(dir string, interval time.Duration, keep int) {
	if interval < 0 {
		interval = 0
	}
	if keep < 0 {
		keep = 0
	}
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	s.autoDir = dir
	s.autoInterval = interval
	s.autoKeep = keep
	s.lastError = ""
	s.lastAttemptAt = time.Time{}
	s.refreshStatusFromDiskLocked()
}

// Status returns a snapshot of automatic-backup configuration and last run.
func (s *BackupService) Status() BackupStatus {
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	status := BackupStatus{
		Enabled:        s.autoInterval > 0,
		Directory:      s.autoDirLocked(),
		IntervalHours:  int(s.autoInterval / time.Hour),
		Keep:           s.autoKeep,
		LastBackupFile: s.lastBackupFile,
		LastBackupSize: s.lastBackupSize,
		LastError:      s.lastError,
	}
	if s.lastBackupAt != nil {
		at := *s.lastBackupAt
		status.LastBackupAt = &at
	}
	if s.nextBackupAt != nil {
		next := *s.nextBackupAt
		status.NextBackupAt = &next
	}
	return status
}

// CreateBackupFile writes one complete archive into the configured directory
// using a temporary file + atomic rename. It does not mutate notes or blobs.
func (s *BackupService) CreateBackupFile(ctx context.Context) (*BackupFileInfo, error) {
	s.autoMu.Lock()
	dir := s.autoDirLocked()
	s.autoMu.Unlock()
	if dir == "" {
		return nil, fmt.Errorf("backup: no backup directory configured")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("backup: create dir: %w", err)
	}
	now := s.now().UTC()
	base := backupFilePrefix + now.Format("20060102-150405")
	name := base + backupFileSuffix
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			break
		} else if err != nil {
			return nil, err
		}
		name = fmt.Sprintf("%s-%d%s", base, i, backupFileSuffix)
	}
	finalPath := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, ".tmp-backup-*")
	if err != nil {
		return nil, fmt.Errorf("backup: temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := s.Write(ctx, tmp); err != nil {
		cleanup()
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return nil, fmt.Errorf("backup: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("backup: close: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("backup: rename: %w", err)
	}
	info, err := os.Stat(finalPath)
	if err != nil {
		return nil, err
	}
	return &BackupFileInfo{
		Path:      finalPath,
		Name:      name,
		Size:      info.Size(),
		CreatedAt: now,
	}, nil
}

// PruneBackups deletes the oldest archives beyond keep. keep <= 0 keeps all.
func (s *BackupService) PruneBackups(keep int) (int, error) {
	s.autoMu.Lock()
	dir := s.autoDirLocked()
	s.autoMu.Unlock()
	return pruneBackupDir(dir, keep)
}

func pruneBackupDir(dir string, keep int) (int, error) {
	if keep <= 0 {
		return 0, nil
	}
	files, err := listBackupFiles(dir)
	if err != nil {
		return 0, err
	}
	if len(files) <= keep {
		return 0, nil
	}
	removed := 0
	for _, file := range files[keep:] {
		if err := os.Remove(file.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// RunBackupNow writes an archive, prunes old ones and updates status.
func (s *BackupService) RunBackupNow(ctx context.Context) (*BackupFileInfo, error) {
	info, err := s.CreateBackupFile(ctx)
	s.autoMu.Lock()
	now := s.now().UTC()
	s.lastAttemptAt = now
	if err != nil {
		s.lastError = err.Error()
		if s.autoInterval > 0 {
			next := now.Add(s.autoInterval)
			s.nextBackupAt = &next
		}
		s.autoMu.Unlock()
		return nil, err
	}
	s.lastBackupAt = &info.CreatedAt
	s.lastBackupFile = info.Name
	s.lastBackupSize = info.Size
	s.lastError = ""
	keep := s.autoKeep
	if s.autoInterval > 0 {
		next := info.CreatedAt.Add(s.autoInterval)
		s.nextBackupAt = &next
	}
	s.autoMu.Unlock()
	if keep > 0 {
		if _, err := s.PruneBackups(keep); err != nil {
			s.autoMu.Lock()
			s.lastError = err.Error()
			s.autoMu.Unlock()
		}
	}
	return info, nil
}

func (s *BackupService) autoDelay(now time.Time) time.Duration {
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	if s.autoInterval <= 0 {
		return 0
	}
	var anchor time.Time
	if s.lastBackupAt != nil {
		anchor = *s.lastBackupAt
	}
	if s.lastAttemptAt.After(anchor) {
		anchor = s.lastAttemptAt
	}
	if anchor.IsZero() {
		return 0
	}
	delay := anchor.Add(s.autoInterval).Sub(now)
	if delay < 0 {
		return 0
	}
	return delay
}

// StartAutoBackups launches the background archival loop. It returns a stop
// function that cancels and waits for the goroutine so callers can shut down
// before closing the store/blobs. Calling Start on a store without
// DatabaseBackup returns an error (no snapshot possible).
func (s *BackupService) StartAutoBackups(
	ctx context.Context,
	logf func(format string, args ...any),
) (func(), error) {
	if _, ok := s.store.(repository.DatabaseBackup); !ok {
		return nil, fmt.Errorf("automatic backups require a store with database snapshots")
	}
	s.autoMu.Lock()
	interval := s.autoInterval
	dir := s.autoDirLocked()
	s.autoMu.Unlock()
	if interval <= 0 {
		return nil, fmt.Errorf("automatic backups are disabled (interval 0)")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("backup: create dir: %w", err)
	}
	// Refresh status from existing archives before the loop starts (also
	// covers configs set before WithClock in tests).
	files, err := listBackupFiles(dir)
	if err == nil && len(files) > 0 {
		s.autoMu.Lock()
		if s.lastBackupAt == nil {
			latest := files[0]
			at := latest.modTime
			s.lastBackupAt = &at
			s.lastBackupFile = latest.name
			s.lastBackupSize = latest.size
			next := at.Add(interval)
			s.nextBackupAt = &next
		}
		s.autoMu.Unlock()
	}

	runCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	log := func(format string, args ...any) {
		if logf != nil {
			logf(format, args...)
		}
	}
	go func() {
		defer wg.Done()
		for {
			delay := s.autoDelay(s.now().UTC())
			timer := time.NewTimer(delay)
			select {
			case <-runCtx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			info, err := s.RunBackupNow(runCtx)
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					log("backup: automatic archive failed: %v", err)
				}
				continue
			}
			log("backup: wrote %s (%d bytes)", info.Name, info.Size)
		}
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			wg.Wait()
		})
	}
	return stop, nil
}

// ListBackups returns every complete archive in the configured directory,
// newest modification first. Missing directories yield an empty slice.
func (s *BackupService) ListBackups() ([]BackupFileInfo, error) {
	s.autoMu.Lock()
	dir := s.autoDirLocked()
	s.autoMu.Unlock()
	files, err := listBackupFiles(dir)
	if err != nil {
		return nil, err
	}
	out := make([]BackupFileInfo, 0, len(files))
	for _, file := range files {
		out = append(out, BackupFileInfo{
			Path:      file.path,
			Name:      file.name,
			Size:      file.size,
			CreatedAt: file.modTime,
		})
	}
	return out, nil
}

// BackupFilePath resolves a safe archive name to its existing path; it rejects
// traversal and unknown names as ErrNotFound.
func (s *BackupService) BackupFilePath(name string) (string, error) {
	if !safeBackupName(name) {
		return "", fmt.Errorf("%w: backup archive %q", domain.ErrNotFound, name)
	}
	s.autoMu.Lock()
	dir := s.autoDirLocked()
	s.autoMu.Unlock()
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: backup archive %q", domain.ErrNotFound, name)
		}
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("%w: backup archive %q", domain.ErrNotFound, name)
	}
	return path, nil
}

// DeleteBackup removes one archive by safe name and refreshes status.
func (s *BackupService) DeleteBackup(name string) error {
	if !safeBackupName(name) {
		return fmt.Errorf("%w: backup archive %q", domain.ErrNotFound, name)
	}
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	path := filepath.Join(s.autoDirLocked(), name)
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: backup archive %q", domain.ErrNotFound, name)
		}
		return err
	}
	s.lastError = ""
	s.refreshStatusFromDiskLocked()
	return nil
}

package application

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/storage/disk"
	"workoverlord/internal/storage/memory"
	"workoverlord/internal/storage/sqlite"
)

func testBackupService(t *testing.T) (*Services, string) {
	t.Helper()
	root := t.TempDir()
	store, err := sqlite.Open(filepath.Join(root, "workoverlord.db"))
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	blobs := disk.New(filepath.Join(root, "blobs"))
	t.Cleanup(func() { blobs.Close() })
	fixed := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	svc := New(store, blobs, WithClock(func() time.Time { return fixed }))
	return svc, filepath.Join(root, "backups")
}

func TestAutoBackupCreatesArchiveAndStatus(t *testing.T) {
	svc, dir := testBackupService(t)
	ctx := context.Background()
	if _, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Auto backup"}); err != nil {
		t.Fatal(err)
	}
	svc.Backup.ConfigureAutoBackups(dir, time.Hour, 3)
	status := svc.Backup.Status()
	if !status.Enabled || status.Directory != dir || status.Keep != 3 || status.IntervalHours != 1 {
		t.Fatalf("configured status: %+v", status)
	}
	if status.NextBackupAt != nil || status.LastBackupAt != nil {
		t.Fatalf("fresh status: %+v", status)
	}

	stop, err := svc.Backup.StartAutoBackups(ctx, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer stop()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		status = svc.Backup.Status()
		if status.LastBackupAt != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.LastBackupAt == nil || status.LastBackupFile == "" {
		t.Fatalf("scheduler did not create a backup: %+v", status)
	}
	if status.LastBackupFile != filepath.Base(status.LastBackupFile) {
		t.Fatalf("status file should be a basename: %q", status.LastBackupFile)
	}
	path := filepath.Join(dir, status.LastBackupFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if len(raw) < 2 || raw[0] != 0x1f || raw[1] != 0x8b {
		t.Fatalf("backup is not gzip: %q", raw[:2])
	}
	if status.LastBackupSize != int64(len(raw)) || status.NextBackupAt == nil {
		t.Fatalf("status after backup: %+v", status)
	}
	if !status.NextBackupAt.After(*status.LastBackupAt) {
		t.Fatalf("next backup must be after last: %+v", status)
	}
}

func TestRunBackupNowPrunesToKeep(t *testing.T) {
	root := t.TempDir()
	store, err := sqlite.Open(filepath.Join(root, "workoverlord.db"))
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	blobs := disk.New(filepath.Join(root, "blobs"))
	t.Cleanup(func() { blobs.Close() })
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	svc := New(store, blobs, WithClock(func() time.Time { return now }))
	dir := filepath.Join(root, "backups")
	svc.Backup.ConfigureAutoBackups(dir, time.Hour, 1)
	if _, err := svc.Backup.RunBackupNow(context.Background()); err != nil {
		t.Fatalf("first backup: %v", err)
	}
	now = now.Add(time.Second)
	if _, err := svc.Backup.RunBackupNow(context.Background()); err != nil {
		t.Fatalf("second backup: %v", err)
	}
	files, err := listBackupFiles(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("keep=1 must retain one archive: files=%v err=%v", files, err)
	}
	if svc.Backup.Status().LastBackupFile != files[0].name {
		t.Fatalf("status must point at retained archive: %+v", svc.Backup.Status())
	}
}

func TestPruneBackupsKeepsNewestAndIgnoresOtherFiles(t *testing.T) {
	svc, dir := testBackupService(t)
	svc.Backup.ConfigureAutoBackups(dir, time.Hour, 2)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"workoverlord-backup-20260101-000001.tar.gz",
		"workoverlord-backup-20260102-000001.tar.gz",
		"workoverlord-backup-20260103-000001.tar.gz",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "keep-me.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err := svc.Backup.PruneBackups(2)
	if err != nil || removed != 1 {
		t.Fatalf("prune: removed=%d err=%v", removed, err)
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	want := []string{
		"keep-me.txt",
		"workoverlord-backup-20260102-000001.tar.gz",
		"workoverlord-backup-20260103-000001.tar.gz",
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("remaining files: got %v want %v", names, want)
	}
	if removed, err := svc.Backup.PruneBackups(0); err != nil || removed != 0 {
		t.Fatalf("keep=0 must keep all: removed=%d err=%v", removed, err)
	}
	// Existing files determine the latest status before the scheduler starts.
	svc.Backup.ConfigureAutoBackups(dir, 0, 2)
	status := svc.Backup.Status()
	if status.Enabled || status.IntervalHours != 0 || status.NextBackupAt != nil {
		t.Fatalf("disabled status: %+v", status)
	}
	if status.LastBackupFile != "workoverlord-backup-20260103-000001.tar.gz" {
		t.Fatalf("status should scan existing backups: %+v", status)
	}
}

func TestStartAutoBackupsRejectsStoreWithoutSnapshot(t *testing.T) {
	svc := New(memory.New(), memory.NewBlobStore())
	svc.Backup.ConfigureAutoBackups(t.TempDir(), time.Hour, 2)
	if _, err := svc.Backup.StartAutoBackups(context.Background(), nil); err == nil {
		t.Fatal("expected error for store without DatabaseBackup")
	}
}

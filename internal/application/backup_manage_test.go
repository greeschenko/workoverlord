package application

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupListVerifyDelete(t *testing.T) {
	svc, dir := testBackupService(t)
	ctx := context.Background()
	note, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: "info", Title: "Backup manage"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: note.ID, Filename: "data.txt", MIME: "text/plain", Content: strings.NewReader("backup payload"),
	}); err != nil {
		t.Fatal(err)
	}
	svc.Backup.ConfigureAutoBackups(dir, 0, 0)
	info, err := svc.Backup.RunBackupNow(ctx)
	if err != nil {
		t.Fatalf("create backup: %v", err)
	}
	list, err := svc.Backup.ListBackups()
	if err != nil || len(list) != 1 || list[0].Name != info.Name || list[0].Size != info.Size {
		t.Fatalf("list backups: %+v err=%v", list, err)
	}
	report, err := svc.Backup.VerifyBackup(info.Name)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !report.Valid || report.BlobCount != 1 || report.CheckedBlobs != 1 || len(report.Errors) != 0 {
		t.Fatalf("verification report: %+v", report)
	}

	// Corrupt a copy with the right name pattern; verification must report it
	// invalid without panicking.
	bad := "workoverlord-backup-20200101-000001.tar.gz"
	if err := os.WriteFile(filepath.Join(dir, bad), []byte("not-gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	badReport, err := svc.Backup.VerifyBackup(bad)
	if err != nil {
		t.Fatalf("verify corrupt: %v", err)
	}
	if badReport.Valid || len(badReport.Errors) == 0 {
		t.Fatalf("corrupt archive must be invalid: %+v", badReport)
	}

	if err := svc.Backup.DeleteBackup(info.Name); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := svc.Backup.DeleteBackup(info.Name); err == nil {
		t.Fatal("deleting a missing archive must fail")
	}
	if _, err := svc.Backup.VerifyBackup(info.Name); err == nil {
		t.Fatal("verifying a missing archive must fail")
	}
	if _, err := svc.Backup.BackupFilePath("../outside.tar.gz"); err == nil {
		t.Fatal("path traversal must be rejected")
	}
	if err := svc.Backup.DeleteBackup("../outside.tar.gz"); err == nil {
		t.Fatal("path traversal delete must be rejected")
	}
	list, err = svc.Backup.ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != bad {
		t.Fatalf("remaining backups: %+v", list)
	}
	if status := svc.Backup.Status(); status.LastBackupFile != bad {
		t.Fatalf("status must rescan after delete: %+v", status)
	}
}

func TestBackupVerifyDetectsTamperedBlob(t *testing.T) {
	// A well-formed gzip/tar whose blob bytes do not match the key name.
	dir := t.TempDir()
	svc := New(nil, nil)
	svc.Backup.ConfigureAutoBackups(dir, 0, 0)
	name := "workoverlord-backup-20260101-000001.tar.gz"
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	write := func(entry string, data []byte) {
		t.Helper()
		if err := tw.WriteHeader(&tar.Header{Name: entry, Mode: 0o600, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	key := strings.Repeat("a", 64)
	write("manifest.json", []byte(`{"format":"workoverlord-backup-v1","blob_count":1}`))
	write("workoverlord.db", append([]byte("SQLite format 3\x00"), make([]byte, 16)...))
	write("blobs/"+key, []byte("tampered bytes"))
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	report, err := svc.Backup.VerifyBackup(name)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Valid || report.CheckedBlobs != 0 || report.BlobCount != 1 {
		t.Fatalf("tampered blob must be reported: %+v", report)
	}
	found := false
	for _, e := range report.Errors {
		if strings.Contains(e, "checksum mismatch") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected checksum mismatch error: %+v", report.Errors)
	}
}

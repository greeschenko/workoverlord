package application

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/storage/disk"
	"workoverlord/internal/storage/sqlite"
)

func TestBackupArchiveContainsDatabaseManifestAndBlobs(t *testing.T) {
	root := t.TempDir()
	store, err := sqlite.Open(filepath.Join(root, "workoverlord.db"))
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	defer store.Close()
	blobs := disk.New(filepath.Join(root, "blobs"))
	defer blobs.Close()

	fixed := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	svc := New(store, blobs, WithClock(func() time.Time { return fixed }))
	ctx := context.Background()
	note, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Backup me"})
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	att, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID: note.ID, Filename: "clip.txt", MIME: "text/plain",
		Content: strings.NewReader("backup bytes"),
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	var buf bytes.Buffer
	if err := svc.Backup.Write(ctx, &buf); err != nil {
		t.Fatalf("backup: %v", err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	found := map[string][]byte{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar: %v", err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatalf("tar read %s: %v", hdr.Name, err)
		}
		found[hdr.Name] = data
	}

	manifestRaw, ok := found["manifest.json"]
	if !ok {
		t.Fatalf("manifest missing; entries=%v", keys(found))
	}
	var manifest backupManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("manifest json: %v", err)
	}
	if manifest.Format != "workoverlord-backup-v1" || manifest.BlobCount != 1 {
		t.Fatalf("manifest: %+v", manifest)
	}
	if !bytes.HasPrefix(found["workoverlord.db"], []byte("SQLite format 3\x00")) {
		t.Fatalf("database snapshot is not a SQLite file")
	}
	blob, ok := found["blobs/"+att.StorageKey]
	if !ok || string(blob) != "backup bytes" {
		t.Fatalf("blob entry missing/wrong: %v", keys(found))
	}
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

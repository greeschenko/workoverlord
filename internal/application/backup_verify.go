package application

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// BackupVerification reports whether a stored archive is complete and its
// blob contents still match their content-addressed names.
type BackupVerification struct {
	Valid        bool     `json:"valid"`
	Name         string   `json:"name"`
	Size         int64    `json:"size"`
	BlobCount    int      `json:"blob_count"`
	CheckedBlobs int      `json:"checked_blobs"`
	Errors       []string `json:"errors"`
}

// VerifyBackup streams through an archive and checks gzip/tar framing,
// manifest format/count, SQLite header and each blob's SHA-256 vs its key.
// Missing/invalid archive names return an error; a corrupt archive body is a
// report with Valid=false and Errors populated.
func (s *BackupService) VerifyBackup(name string) (*BackupVerification, error) {
	path, err := s.BackupFilePath(name)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	report := &BackupVerification{
		Name:   name,
		Size:   info.Size(),
		Errors: []string{},
	}
	addErr := func(format string, args ...any) {
		report.Errors = append(report.Errors, fmt.Sprintf(format, args...))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		addErr("open gzip: %v", err)
		report.Valid = false
		return report, nil
	}
	defer gz.Close()

	manifestFound := false
	var manifest backupManifest
	dbFound := false
	checkedEntries := 0
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			addErr("read archive: %v", err)
			report.Valid = false
			return report, nil
		}
		checkedEntries++
		switch {
		case hdr.Name == "manifest.json":
			raw, readErr := io.ReadAll(io.LimitReader(tr, 1<<20))
			if readErr != nil {
				addErr("read manifest.json: %v", readErr)
				continue
			}
			if jsonErr := json.Unmarshal(raw, &manifest); jsonErr != nil {
				addErr("parse manifest.json: %v", jsonErr)
				continue
			}
			if manifest.Format != "workoverlord-backup-v1" {
				addErr("unexpected manifest format %q", manifest.Format)
			}
			manifestFound = true
		case hdr.Name == "workoverlord.db":
			header := make([]byte, 16)
			if _, readErr := io.ReadFull(tr, header); readErr != nil {
				addErr("read database header: %v", readErr)
			} else if string(header) != "SQLite format 3\x00" {
				addErr("workoverlord.db is not a SQLite database")
			}
			if _, copyErr := io.Copy(io.Discard, tr); copyErr != nil {
				addErr("read database snapshot: %v", copyErr)
			}
			dbFound = true
		case strings.HasPrefix(hdr.Name, "blobs/"):
			key := strings.TrimPrefix(hdr.Name, "blobs/")
			report.BlobCount++
			h := sha256.New()
			if _, copyErr := io.Copy(h, tr); copyErr != nil {
				addErr("read blob %s: %v", key, copyErr)
				continue
			}
			sum := hex.EncodeToString(h.Sum(nil))
			if key != sum {
				addErr("blob %s checksum mismatch (got %s)", key, sum)
			} else {
				report.CheckedBlobs++
			}
		default:
			addErr("unexpected archive entry %q", hdr.Name)
		}
	}
	if _, err := io.Copy(io.Discard, gz); err != nil {
		addErr("gzip trailer: %v", err)
	}
	if !manifestFound {
		addErr("manifest.json is missing")
	} else if manifest.BlobCount != report.BlobCount {
		addErr("manifest blob_count=%d but archive has %d", manifest.BlobCount, report.BlobCount)
	}
	if !dbFound {
		addErr("workoverlord.db is missing")
	}
	if checkedEntries == 0 {
		addErr("archive is empty")
	}
	report.Valid = len(report.Errors) == 0
	return report, nil
}

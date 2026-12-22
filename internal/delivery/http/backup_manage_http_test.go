package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"workoverlord/internal/application"
	"workoverlord/internal/storage/disk"
	"workoverlord/internal/storage/sqlite"
)

func newBackupManageServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	root := t.TempDir()
	store, err := sqlite.Open(filepath.Join(root, "workoverlord.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	blobs := disk.New(filepath.Join(root, "blobs"))
	t.Cleanup(func() { blobs.Close() })
	dir := filepath.Join(root, "backups")
	svc := application.New(store, blobs, application.WithAutoBackups(dir, 0, 5))
	return NewHandler(svc), dir
}

func TestBackupManageHTTP(t *testing.T) {
	h, _ := newBackupManageServer(t)
	rec, body := do(t, h, "POST", "/api/v1/admin/backups", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create now: %d %s", rec.Code, rec.Body.String())
	}
	name, _ := body["name"].(string)
	if name == "" {
		t.Fatalf("create now must return archive name: %+v", body)
	}

	rec, list := do(t, h, "GET", "/api/v1/admin/backups", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	arr, _ := list["backups"].([]any)
	if len(arr) != 1 || arr[0].(map[string]any)["name"] != name {
		t.Fatalf("list body: %+v", list)
	}

	rec, verify := do(t, h, "POST", "/api/v1/admin/backups/"+name+"/verify", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body.String())
	}
	if verify["valid"] != true || verify["name"] != name {
		t.Fatalf("verify body: %+v", verify)
	}

	dl := httptest.NewRequest(http.MethodGet, "/api/v1/admin/backups/"+name, nil)
	drec := httptest.NewRecorder()
	h.ServeHTTP(drec, dl)
	if drec.Code != http.StatusOK || drec.Header().Get("Content-Type") != "application/gzip" {
		t.Fatalf("download: %d content-type=%q", drec.Code, drec.Header().Get("Content-Type"))
	}
	raw, _ := io.ReadAll(drec.Body)
	if len(raw) < 2 || raw[0] != 0x1f || raw[1] != 0x8b {
		t.Fatalf("download is not gzip")
	}

	rec, _ = do(t, h, "DELETE", "/api/v1/admin/backups/"+name, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = do(t, h, "DELETE", "/api/v1/admin/backups/"+name, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing: %d", rec.Code)
	}
	rec, _ = do(t, h, "POST", "/api/v1/admin/backups/nope/verify", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("verify missing: %d", rec.Code)
	}
	rec, _ = do(t, h, "POST", "/api/v1/admin/backups/..%2Fevil/verify", "")
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusMovedPermanently {
		t.Fatalf("path traversal must not succeed: %d", rec.Code)
	}
}

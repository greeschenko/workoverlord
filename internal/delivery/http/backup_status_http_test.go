package httpapi

import (
	"net/http"
	"testing"
	"time"

	"workoverlord/internal/application"
)

func TestBackupStatusHTTP(t *testing.T) {
	dir := t.TempDir()
	h := newAttachmentServer(t, application.WithAutoBackups(dir, 0, 5))
	rec, body := do(t, h, "GET", "/api/v1/admin/backup/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status endpoint: %d %s", rec.Code, rec.Body.String())
	}
	if body["enabled"] != false || body["directory"] != dir ||
		body["keep"] != float64(5) || body["interval_hours"] != float64(0) {
		t.Fatalf("disabled status body: %+v", body)
	}
	if body["last_backup_at"] != nil || body["next_backup_at"] != nil {
		t.Fatalf("fresh status should omit last/next: %+v", body)
	}

	enabled := newAttachmentServer(t, application.WithAutoBackups(dir, 6*time.Hour, 7))
	rec, body = do(t, enabled, "GET", "/api/v1/admin/backup/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("enabled status endpoint: %d %s", rec.Code, rec.Body.String())
	}
	if body["enabled"] != true || body["interval_hours"] != float64(6) || body["keep"] != float64(7) {
		t.Fatalf("enabled status body: %+v", body)
	}
}

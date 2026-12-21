package httpapi

import (
	"fmt"
	"net/http"
	"time"
)

// adminBackup streams one download containing a consistent SQLite snapshot
// and all content-addressed blobs. It is an admin read: no state is mutated.
func (s *Server) adminBackup(w http.ResponseWriter, r *http.Request) {
	filename := fmt.Sprintf("workoverlord-backup-%s.tar.gz", time.Now().UTC().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	if err := s.svc.Backup.Write(r.Context(), w); err != nil {
		// Headers may already be sent; a truncated gzip download is the only
		// possible signal at this point. The server log remains the authority.
		return
	}
}

// adminBackupStatus reports automatic rolling-backup configuration and
// the last run without exposing filesystem paths outside the backup dir.
func (s *Server) adminBackupStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Backup.Status())
}

package httpapi

import (
	"fmt"
	"net/http"
	"os"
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

func (s *Server) adminBackupsList(w http.ResponseWriter, _ *http.Request) {
	backups, err := s.svc.Backup.ListBackups()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backups": backups})
}

func (s *Server) adminBackupsCreate(w http.ResponseWriter, r *http.Request) {
	info, err := s.svc.Backup.RunBackupNow(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

func (s *Server) adminBackupDownload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	path, err := s.svc.Backup.BackupFilePath(name)
	if err != nil {
		writeError(w, err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeError(w, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, info.ModTime(), file)
}

func (s *Server) adminBackupVerify(w http.ResponseWriter, r *http.Request) {
	report, err := s.svc.Backup.VerifyBackup(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) adminBackupDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Backup.DeleteBackup(r.PathValue("name")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Command api runs the WorkOverlord HTTP API as a single binary process,
// deployable as a local service, inside Docker, or on a VPS.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"workoverlord/config"
	"workoverlord/internal/application"
	httpapi "workoverlord/internal/delivery/http"
	"workoverlord/internal/storage/disk"
	"workoverlord/internal/storage/sqlite"
)

func main() {
	cfg := config.Load()

	store, err := sqlite.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("storage: %v", err)
	}
	defer store.Close()
	log.Printf("storage: sqlite at %s", cfg.DBPath)

	blobs := disk.New(cfg.BlobDir)
	defer blobs.Close()
	log.Printf("blobs: disk dir %s", cfg.BlobDir)

	svc := application.New(store, blobs,
		application.WithMaxUploadBytes(cfg.MaxUploadBytes),
		application.WithAttachmentPurgeGrace(time.Duration(cfg.AttachmentPurgeGraceDays)*24*time.Hour))
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.NewHandler(svc),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("api listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	// Graceful shutdown on SIGINT/SIGTERM (Docker stop, Ctrl+C, systemd).
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Printf("shutting down…")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

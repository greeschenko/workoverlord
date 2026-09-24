// Package application holds the use cases. These services orchestrate the
// domain and the storage ports: they load state, ask the domain to validate
// and mutate, and persist. They know nothing about HTTP or transport.
package application

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"workoverlord/internal/repository"
)

// Services bundles the application use cases.
type Services struct {
	Notes       *NoteService
	Graph       *GraphService
	Attachments *AttachmentService
	Scheduler   *SchedulerService
}

// Option customizes the Services bundle after construction.
type Option func(*Services)

// WithMaxUploadBytes overrides the per-upload size cap (default 512 MiB).
func WithMaxUploadBytes(n int64) Option {
	return func(s *Services) { s.Attachments.maxUploadBytes = n }
}

// New wires the services onto a store (any repository.Store implementation)
// and a blob store (any repository.BlobStore implementation — typically a
// local directory; object storage later implements the same port). Blob
// bytes are deliberately not part of the note store: media lives its own
// life on disk/S3 while metadata lives with the aggregate.
func New(store repository.Store, blobs repository.BlobStore, opts ...Option) *Services {
	svc := &Services{
		Notes:       &NoteService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Graph:       &GraphService{store: store},
		Attachments: newAttachmentService(store, blobs, 0),
		Scheduler:   &SchedulerService{store: store, now: func() time.Time { return time.Now().UTC() }},
	}
	for _, o := range opts {
		o(svc)
	}
	return svc
}

// NewID returns a random 128-bit hex identifier (no external dependency).
func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("unable to read randomness: " + err.Error())
	}
	return hex.EncodeToString(b)
}

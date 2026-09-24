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
	Notes *NoteService
	Graph *GraphService
}

// New wires the services onto a store (any repository.Store implementation).
func New(store repository.Store) *Services {
	return &Services{
		Notes: &NoteService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Graph: &GraphService{store: store},
	}
}

// NewID returns a random 128-bit hex identifier (no external dependency).
func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("unable to read randomness: " + err.Error())
	}
	return hex.EncodeToString(b)
}

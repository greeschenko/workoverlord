package application

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// ChangeHub fan-outs a lightweight "graph changed" signal to live UI
// subscribers. Events are coalesced per subscriber: a slow reader only learns
// that something changed, never a backlog.
type ChangeHub struct {
	mu     sync.Mutex
	subs   map[chan struct{}]struct{}
	done   chan struct{}
	closed bool
}

// NewChangeHub creates a hub. Call Close during shutdown so SSE handlers exit.
func NewChangeHub() *ChangeHub {
	return &ChangeHub{
		subs: make(map[chan struct{}]struct{}),
		done: make(chan struct{}),
	}
}

// Subscribe returns a coalescing signal channel and a cancel function.
func (h *ChangeHub) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if !h.closed {
		h.subs[ch] = struct{}{}
	}
	h.mu.Unlock()
	cancel := func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
	return ch, cancel
}

// Publish wakes every subscriber without blocking writers.
func (h *ChangeHub) Publish() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	for ch := range h.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Done closes when the hub shuts down.
func (h *ChangeHub) Done() <-chan struct{} { return h.done }

// Close ends all subscriptions and makes later Publish calls no-ops.
func (h *ChangeHub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	close(h.done)
	h.mu.Unlock()
}

// WithChangeNotifications wraps a store so every successful mutation wakes the
// hub. Reads pass through untouched. This catches HTTP, MCP and background use
// cases uniformly because they all share the same store.
func WithChangeNotifications(store repository.Store, hub *ChangeHub) repository.Store {
	if hub == nil {
		return store
	}
	return &notifyingStore{Store: store, hub: hub}
}

type notifyingStore struct {
	repository.Store
	hub *ChangeHub
}

var _ repository.Store = (*notifyingStore)(nil)

func (s *notifyingStore) changed() { s.hub.Publish() }

func (s *notifyingStore) Create(ctx context.Context, n *domain.Note) error {
	if err := s.Store.Create(ctx, n); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) Update(ctx context.Context, n *domain.Note) error {
	if err := s.Store.Update(ctx, n); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) SoftDelete(ctx context.Context, id string, at time.Time) error {
	if err := s.Store.SoftDelete(ctx, id, at); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) Restore(ctx context.Context, id string, at time.Time) error {
	if err := s.Store.Restore(ctx, id, at); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) Add(ctx context.Context, r domain.Relation) error {
	if err := s.Store.Add(ctx, r); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) Remove(ctx context.Context, from, to string, kind domain.RelationKind) error {
	if err := s.Store.Remove(ctx, from, to, kind); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) CreateAttachment(ctx context.Context, a *domain.Attachment) error {
	if err := s.Store.CreateAttachment(ctx, a); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) UpdateAttachment(ctx context.Context, a *domain.Attachment) error {
	if err := s.Store.UpdateAttachment(ctx, a); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) DeleteAttachment(ctx context.Context, id string, at time.Time) error {
	if err := s.Store.DeleteAttachment(ctx, id, at); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) PurgeAttachments(ctx context.Context, ids []string) error {
	if err := s.Store.PurgeAttachments(ctx, ids); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) LinkAttachment(ctx context.Context, l domain.AttachmentLink) error {
	if err := s.Store.LinkAttachment(ctx, l); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) UnlinkAttachment(ctx context.Context, attachmentID, noteID string) error {
	if err := s.Store.UnlinkAttachment(ctx, attachmentID, noteID); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) UpsertCanvasNodes(ctx context.Context, nodes []domain.CanvasNode) error {
	if err := s.Store.UpsertCanvasNodes(ctx, nodes); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) CreateInstance(ctx context.Context, in *domain.TaskInstance) error {
	if err := s.Store.CreateInstance(ctx, in); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) UpdateInstance(ctx context.Context, in *domain.TaskInstance) error {
	if err := s.Store.UpdateInstance(ctx, in); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) DeleteInstance(ctx context.Context, id string) error {
	if err := s.Store.DeleteInstance(ctx, id); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) CreateExecution(ctx context.Context, ex *domain.Execution) error {
	if err := s.Store.CreateExecution(ctx, ex); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *notifyingStore) UpdateExecution(ctx context.Context, ex *domain.Execution) error {
	if err := s.Store.UpdateExecution(ctx, ex); err != nil {
		return err
	}
	s.changed()
	return nil
}

// BackupDatabase preserves the optional DatabaseBackup port for stores that
// implement it (SQLite); unsupported stores keep the historical error.
func (s *notifyingStore) BackupDatabase(ctx context.Context, w io.Writer) error {
	backup, ok := s.Store.(repository.DatabaseBackup)
	if !ok {
		return errors.New("backup: this store does not support database snapshots")
	}
	return backup.BackupDatabase(ctx, w)
}

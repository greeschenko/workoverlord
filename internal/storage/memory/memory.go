// Package memory provides an in-memory Store implementation used by tests and
// as a reference for the storage contract.
package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// Store is a thread-safe, in-memory implementation of repository.Store.
type Store struct {
	mu          sync.RWMutex
	notes       map[string]*domain.Note
	rels        map[string]domain.Relation
	attachments map[string]*domain.Attachment
}

var _ repository.Store = (*Store)(nil)

// New creates an empty in-memory store.
func New() *Store {
	return &Store{
		notes:       make(map[string]*domain.Note),
		rels:        make(map[string]domain.Relation),
		attachments: make(map[string]*domain.Attachment),
	}
}

func cloneNote(n *domain.Note) *domain.Note {
	c := *n
	if n.Tags != nil {
		c.Tags = append([]string(nil), n.Tags...)
	}
	if n.Task != nil {
		ta := *n.Task
		if n.Task.DueAt != nil {
			d := *n.Task.DueAt
			ta.DueAt = &d
		}
		c.Task = &ta
	}
	if n.DeletedAt != nil {
		d := *n.DeletedAt
		c.DeletedAt = &d
	}
	return &c
}

func (s *Store) Create(_ context.Context, n *domain.Note) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.notes[n.ID]; ok {
		return fmt.Errorf("%w: %s", domain.ErrDuplicateNote, n.ID)
	}
	s.notes[n.ID] = cloneNote(n)
	return nil
}

func (s *Store) Get(_ context.Context, id string) (*domain.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n, ok := s.notes[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return cloneNote(n), nil
}

func (s *Store) Update(_ context.Context, n *domain.Note) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.notes[n.ID]; !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, n.ID)
	}
	s.notes[n.ID] = cloneNote(n)
	return nil
}

func (s *Store) SoftDelete(_ context.Context, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.notes[id]
	if !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	n.SoftDelete(at)
	s.notes[id] = n
	return nil
}

func (s *Store) List(_ context.Context, f repository.NoteFilter) ([]*domain.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*domain.Note, 0, len(s.notes))
	for _, n := range s.notes {
		if !f.IncludeDeleted && n.IsDeleted() {
			continue
		}
		if len(f.Types) > 0 && !containsType(f.Types, n.Type) {
			continue
		}
		if f.Tag != "" && !containsString(n.Tags, f.Tag) {
			continue
		}
		if len(f.Statuses) > 0 {
			if n.Task == nil || !containsStatus(f.Statuses, n.Task.Status) {
				continue
			}
		}
		out = append(out, cloneNote(n))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (s *Store) Add(_ context.Context, r domain.Relation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := relKey(r)
	if _, ok := s.rels[key]; ok {
		return fmt.Errorf("%w: %s %s %s", domain.ErrDuplicateRelation, r.FromID, r.Kind, r.ToID)
	}
	s.rels[key] = r
	return nil
}

func (s *Store) Remove(_ context.Context, from, to string, kind domain.RelationKind) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rels, fmt.Sprintf("%s|%s|%s", from, kind, to))
	return nil
}

func (s *Store) ListAll(_ context.Context) ([]domain.Relation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Relation, 0, len(s.rels))
	for _, r := range s.rels {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FromID != out[j].FromID {
			return out[i].FromID < out[j].FromID
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ToID < out[j].ToID
	})
	return out, nil
}

func (s *Store) Close() error { return nil }

func cloneAttachment(a *domain.Attachment) *domain.Attachment {
	c := *a
	if a.DeletedAt != nil {
		d := *a.DeletedAt
		c.DeletedAt = &d
	}
	return &c
}

func (s *Store) CreateAttachment(_ context.Context, a *domain.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.attachments[a.ID]; ok {
		return fmt.Errorf("attachment %s already exists", a.ID)
	}
	s.attachments[a.ID] = cloneAttachment(a)
	return nil
}

func (s *Store) GetAttachment(_ context.Context, id string) (*domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.attachments[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return cloneAttachment(a), nil
}

func (s *Store) ListAttachments(_ context.Context, noteID string, f repository.AttachmentFilter) ([]*domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*domain.Attachment, 0)
	for _, a := range s.attachments {
		if a.NoteID != noteID {
			continue
		}
		if !f.IncludeDeleted && a.IsDeleted() {
			continue
		}
		out = append(out, cloneAttachment(a))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (s *Store) DeleteAttachment(_ context.Context, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.attachments[id]
	if !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	a.SoftDelete(at)
	s.attachments[id] = a
	return nil
}

func relKey(r domain.Relation) string {
	if !r.Kind.IsDirected() && r.FromID > r.ToID {
		return fmt.Sprintf("%s|%s|%s", r.ToID, r.Kind, r.FromID)
	}
	return fmt.Sprintf("%s|%s|%s", r.FromID, r.Kind, r.ToID)
}

func containsType(ts []domain.NoteType, t domain.NoteType) bool {
	for _, x := range ts {
		if x == t {
			return true
		}
	}
	return false
}

func containsString(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func containsStatus(ss []domain.TaskStatus, s domain.TaskStatus) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

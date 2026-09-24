package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// CreateNoteInput is the application-level input for creating a note.
type CreateNoteInput struct {
	Type            domain.NoteType
	Title           string
	Body            string
	Tags            []string
	Privacy         domain.PrivacyScope // empty = public
	Task            *domain.TaskAttributes
	PreferredParent string
}

// UpdateNoteInput uses pointer fields so "leave unchanged" is distinct from
// "set to zero".
type UpdateNoteInput struct {
	Title           *string
	Body            *string
	Tags            *[]string
	Privacy         *domain.PrivacyScope
	PreferredParent *string
}

// NoteService implements the note aggregate use cases.
type NoteService struct {
	store repository.Store
	now   func() time.Time
}

// CreateNote creates and persists a note.
func (s *NoteService) CreateNote(ctx context.Context, in CreateNoteInput) (*domain.Note, error) {
	nt := in.Type
	if nt == "" {
		nt = domain.NoteTypeInfo
	}
	n, err := domain.NewNote(NewID(), nt, in.Title)
	if err != nil {
		return nil, err
	}
	if in.Body != "" {
		n.SetBody(in.Body)
	}
	if len(in.Tags) > 0 {
		n.SetTags(in.Tags)
	}
	if in.Privacy != "" {
		if err := n.SetPrivacy(in.Privacy); err != nil {
			return nil, err
		}
	}
	if in.PreferredParent != "" {
		n.SetPreferredParent(in.PreferredParent)
	}
	if in.Task != nil {
		if nt != domain.NoteTypeTask {
			return nil, fmt.Errorf("%w: task attributes on %s note", domain.ErrInvalidTask, nt)
		}
		if err := n.UpdateTask(*in.Task); err != nil {
			return nil, err
		}
	}
	if err := n.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.Create(ctx, n); err != nil {
		return nil, err
	}
	return n, nil
}

// GetNote returns a note by id (soft-deleted included; operations decide).
func (s *NoteService) GetNote(ctx context.Context, id string) (*domain.Note, error) {
	return s.store.Get(ctx, id)
}

// ListNotes delegates to the storage filter.
func (s *NoteService) ListNotes(ctx context.Context, f repository.NoteFilter) ([]*domain.Note, error) {
	return s.store.List(ctx, f)
}

// UpdateNote applies the provided fields and persists.
func (s *NoteService) UpdateNote(ctx context.Context, id string, in UpdateNoteInput) (*domain.Note, error) {
	n, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" {
			return nil, fmt.Errorf("%w", domain.ErrEmptyTitle)
		}
		n.Title = strings.TrimSpace(*in.Title)
	}
	if in.Body != nil {
		n.SetBody(*in.Body)
	}
	if in.Tags != nil {
		n.SetTags(*in.Tags)
	}
	if in.Privacy != nil {
		if err := n.SetPrivacy(*in.Privacy); err != nil {
			return nil, err
		}
	}
	if in.PreferredParent != nil {
		n.SetPreferredParent(*in.PreferredParent)
	}
	if err := n.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, n); err != nil {
		return nil, err
	}
	return n, nil
}

// SoftDeleteNote marks a note deleted; its relations survive.
func (s *NoteService) SoftDeleteNote(ctx context.Context, id string) error {
	return s.store.SoftDelete(ctx, id, s.now())
}

// PromoteNote turns an info note into a task note, optionally merging
// provided task attributes over the defaults.
func (s *NoteService) PromoteNote(ctx context.Context, id string, ta domain.TaskAttributes) (*domain.Note, error) {
	n, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := n.Promote(); err != nil {
		return nil, err
	}
	if ta.Status != "" {
		n.Task.Status = ta.Status
	}
	if ta.Importance != 0 {
		n.Task.Importance = ta.Importance
	}
	if ta.EffortMin != 0 {
		n.Task.EffortMin = ta.EffortMin
	}
	if ta.DueAt != nil {
		n.Task.DueAt = ta.DueAt
	}
	if err := n.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, n); err != nil {
		return nil, err
	}
	return n, nil
}

// DemoteNote reverts a task note to an info note. The graph guard (no
// children, no dependents) is enforced with the full relation snapshot before
// the domain mutation runs.
func (s *NoteService) DemoteNote(ctx context.Context, id string) (*domain.Note, error) {
	n, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	if err := domain.CheckDemote(rels, id); err != nil {
		return nil, err
	}
	if err := n.Demote(); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, n); err != nil {
		return nil, err
	}
	return n, nil
}

// UpdateTaskNote replaces a task note's attributes wholesale (via the domain
// value-object validation).
func (s *NoteService) UpdateTaskNote(ctx context.Context, id string, ta domain.TaskAttributes) (*domain.Note, error) {
	n, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := n.UpdateTask(ta); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, n); err != nil {
		return nil, err
	}
	return n, nil
}

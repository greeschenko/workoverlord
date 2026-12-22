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
	// Task is a partial merge over the current task attributes (see
	// domain.MergeTaskAttributes): nil = leave the task untouched.
	Task *domain.TaskAttributes
}

// NoteService implements the note aggregate use cases.
type NoteService struct {
	store repository.Store
	now   func() time.Time
	// instances materializes and resyncs task instances when a template's
	// recurrence changes. It is wired by New(); nil keeps the service pure
	// (unit tests without instance concerns).
	instances *InstanceService
}

// CreateNote creates and persists a note. When the note is a task template
// with a recurrence, its initial instances are materialized.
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
	if in.Body != "" {
		if err := s.ensureWikiLinkTargets(ctx, n); err != nil {
			return nil, err
		}
	}
	if s.instances != nil && n.Task != nil && n.Task.Recurrence != nil {
		if _, err := s.instances.Materialize(ctx, n.ID, 0); err != nil {
			return nil, err
		}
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
	oldTitle := n.Title
	oldBody := n.Body
	titleChanging := in.Title != nil && strings.TrimSpace(*in.Title) != oldTitle
	var oldNotes []*domain.Note
	if titleChanging {
		oldNotes, err = s.store.List(ctx, repository.NoteFilter{})
		if err != nil {
			return nil, err
		}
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
	var resyncID string
	if in.Task != nil {
		if n.Task == nil {
			return nil, fmt.Errorf("%w: task attributes on %s note", domain.ErrInvalidTask, n.Type)
		}
		oldRec, oldDue := n.Task.Recurrence, n.Task.DueAt
		merged, err := domain.MergeTaskAttributes(*n.Task, *in.Task)
		if err != nil {
			return nil, err
		}
		n.Task = &merged
		// The recurrence series is anchored on the task's due time. Changing
		// either the rule or the anchor invalidates the materialized schedule,
		// so it must be resynced after persisting.
		if (oldRec != nil || merged.Recurrence != nil) &&
			(!recurrencesEqual(oldRec, merged.Recurrence) || !dueTimesEqual(oldDue, merged.DueAt)) {
			resyncID = id
		}
	}
	if err := n.Validate(); err != nil {
		return nil, err
	}
	if titleChanging {
		// Self-links in the renamed note follow the new title too. When the
		// body was provided in this same request, rewrite the new body; when
		// it was not, rewrite the old body before saving.
		sourceBody := n.Body
		if in.Body == nil {
			sourceBody = oldBody
		}
		var matching []domain.WikiLinkRef
		for _, ref := range domain.ParseWikiLinks(sourceBody) {
			if resolved, status := domain.ResolveWikiTarget(ref.Target, oldNotes); status == domain.WikiLinkResolved && resolved == n.ID {
				matching = append(matching, ref)
			}
		}
		if len(matching) > 0 {
			n.SetBody(domain.RewriteWikiLinks(sourceBody, matching, n.Title))
			if err := n.Validate(); err != nil {
				return nil, err
			}
		}
	}
	if err := s.store.Update(ctx, n); err != nil {
		return nil, err
	}
	if titleChanging {
		if err := s.rewriteWikiLinksForRename(ctx, oldNotes, id, n.Title); err != nil {
			return nil, err
		}
	}
	if in.Body != nil {
		if err := s.ensureWikiLinkTargets(ctx, n); err != nil {
			return nil, err
		}
	}
	if resyncID != "" {
		if err := s.resyncInstances(ctx, resyncID); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// ReplaceTask applies a wholesale new set of task attributes, including
// clearing optional fields (due date, recurrence) that PATCH's merge semantics
// cannot target. A recurrence/due change resyncs materialized instances.
func (s *NoteService) ReplaceTask(ctx context.Context, id string, ta domain.TaskAttributes) (*domain.Note, error) {
	n, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w", domain.ErrNoteDeleted)
	}
	if n.Task == nil {
		return nil, fmt.Errorf("%w", domain.ErrNotActionable)
	}
	oldRec, oldDue := n.Task.Recurrence, n.Task.DueAt
	if err := n.UpdateTask(ta); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, n); err != nil {
		return nil, err
	}
	if (oldRec != nil || n.Task.Recurrence != nil) &&
		(!recurrencesEqual(oldRec, n.Task.Recurrence) || !dueTimesEqual(oldDue, n.Task.DueAt)) {
		if err := s.resyncInstances(ctx, id); err != nil {
			return nil, err
		}
	}
	return n, nil
}

func (s *NoteService) SoftDeleteNote(ctx context.Context, id string) error {
	return s.store.SoftDelete(ctx, id, s.now())
}

// RestoreNote clears a soft delete (undo). The id never changed, so every
// relation that survived deletion is live again with the note.
func (s *NoteService) RestoreNote(ctx context.Context, id string) (*domain.Note, error) {
	if err := s.store.Restore(ctx, id, s.now()); err != nil {
		return nil, err
	}
	return s.store.Get(ctx, id)
}

// resyncInstances aligns a task template's instances with its current
// recurrence rule. The logic lives on InstanceService.Resync so every write
// path behaves identically.
func (s *NoteService) resyncInstances(ctx context.Context, id string) error {
	if s.instances == nil {
		return nil
	}
	return s.instances.Resync(ctx, id)
}

// recurrencesEqual compares two recurrence rules by value; nil-nil is equal.
func recurrencesEqual(a, b *domain.Recurrence) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Frequency == b.Frequency && a.Interval == b.Interval
}

// dueTimesEqual compares two due delegations by instant; nil-nil is equal.
func dueTimesEqual(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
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
	merged, err := domain.MergeTaskAttributes(*n.Task, ta)
	if err != nil {
		return nil, err
	}
	n.Task = &merged
	if err := n.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, n); err != nil {
		return nil, err
	}
	if s.instances != nil && n.Task.Recurrence != nil {
		if _, err := s.instances.Materialize(ctx, n.ID, 0); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// ConvertType changes a note's type across the full closed set. Leaving the
// task type is guarded exactly like demote (no children, no dependents), since
// the note stops being actionable while its graph edges stay.
func (s *NoteService) ConvertType(ctx context.Context, id string, target domain.NoteType) (*domain.Note, error) {
	n, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if n.IsDeleted() {
		return nil, fmt.Errorf("%w", domain.ErrNoteDeleted)
	}
	if n.Type == target {
		return n, nil
	}
	if n.Type == domain.NoteTypeTask && target != domain.NoteTypeTask {
		rels, err := s.store.ListAll(ctx)
		if err != nil {
			return nil, err
		}
		if err := domain.CheckDemote(rels, id); err != nil {
			return nil, err
		}
	}
	if err := n.ConvertType(target); err != nil {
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

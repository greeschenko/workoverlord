package application

import (
	"context"
	"strings"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// ensureWikiLinkTargets creates any live-missing wiki-link targets referenced
// by source.Body. The new note is always an info note and inherits the source
// note's privacy scope. Existing, ambiguous, deleted-only and self targets are
// never duplicated; repeated links to the same title create one note.
func (s *NoteService) ensureWikiLinkTargets(ctx context.Context, source *domain.Note) error {
	refs := domain.ParseWikiLinks(source.Body)
	if len(refs) == 0 {
		return nil
	}
	notes, err := s.store.List(ctx, repository.NoteFilter{})
	if err != nil {
		return err
	}
	handled := make(map[string]bool)
	for _, ref := range refs {
		key := strings.ToLower(domain.NormalizeWikiTarget(ref.Target))
		if key == "" || handled[key] {
			continue
		}
		handled[key] = true
		if _, status := domain.ResolveWikiTarget(ref.Target, notes); status != domain.WikiLinkMissing {
			continue
		}
		title := domain.NormalizeWikiTarget(ref.Target)
		n, err := domain.NewNote(NewID(), domain.NoteTypeInfo, title)
		if err != nil {
			return err
		}
		if err := n.SetPrivacy(source.Privacy); err != nil {
			return err
		}
		if err := s.store.Create(ctx, n); err != nil {
			return err
		}
		notes = append(notes, n)
	}
	return nil
}

// rewriteWikiLinksForRename updates wiki links resolving to renamedID in
// every other live note. Resolution uses the pre-rename note snapshot so
// case variants and exact-case priority behave exactly as before the rename.
func (s *NoteService) rewriteWikiLinksForRename(
	ctx context.Context,
	oldNotes []*domain.Note,
	renamedID string,
	newTitle string,
) error {
	for _, old := range oldNotes {
		if old == nil || old.IsDeleted() || old.ID == renamedID {
			continue
		}
		resolvedToID := func(body string) bool {
			for _, ref := range domain.ParseWikiLinks(body) {
				if id, status := domain.ResolveWikiTarget(ref.Target, oldNotes); status == domain.WikiLinkResolved && id == renamedID {
					return true
				}
			}
			return false
		}
		if !resolvedToID(old.Body) {
			continue
		}
		current, err := s.store.Get(ctx, old.ID)
		if err != nil {
			return err
		}
		var matching []domain.WikiLinkRef
		for _, ref := range domain.ParseWikiLinks(current.Body) {
			if id, status := domain.ResolveWikiTarget(ref.Target, oldNotes); status == domain.WikiLinkResolved && id == renamedID {
				matching = append(matching, ref)
			}
		}
		if len(matching) == 0 {
			continue
		}
		updated := domain.RewriteWikiLinks(current.Body, matching, newTitle)
		if updated == current.Body {
			continue
		}
		current.SetBody(updated)
		if err := current.Validate(); err != nil {
			return err
		}
		if err := s.store.Update(ctx, current); err != nil {
			return err
		}
	}
	return nil
}

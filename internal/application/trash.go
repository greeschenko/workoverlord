package application

import (
	"context"
	"sort"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// TrashAttachment is a soft-deleted attachment plus owner context for the
// Trash view. The embedded attachment keeps the wire shape flat.
type TrashAttachment struct {
	*domain.Attachment
	OwnerTitle   string `json:"owner_title,omitempty"`
	OwnerDeleted bool   `json:"owner_deleted"`
}

// TrashView is the read-only projection of soft-deleted rows. Restoring uses
// the existing note/attachment restore endpoints; nothing here mutates state.
type TrashView struct {
	Notes       []*domain.Note    `json:"notes"`
	Attachments []TrashAttachment `json:"attachments"`
}

// Trash lists every soft-deleted note and attachment, newest deletion first.
func (s *GraphService) Trash(ctx context.Context) (*TrashView, error) {
	allNotes, err := s.store.List(ctx, repository.NoteFilter{IncludeDeleted: true})
	if err != nil {
		return nil, err
	}
	notesByID := make(map[string]*domain.Note, len(allNotes))
	notes := make([]*domain.Note, 0)
	for _, n := range allNotes {
		notesByID[n.ID] = n
		if n.IsDeleted() {
			notes = append(notes, n)
		}
	}
	sort.Slice(notes, func(i, j int) bool {
		di, dj := notes[i].DeletedAt, notes[j].DeletedAt
		if di != nil && dj != nil && !di.Equal(*dj) {
			return di.After(*dj)
		}
		return notes[i].ID < notes[j].ID
	})

	allAtts, err := s.store.ListAllAttachments(ctx)
	if err != nil {
		return nil, err
	}
	atts := make([]TrashAttachment, 0)
	for _, a := range allAtts {
		if !a.IsDeleted() {
			continue
		}
		owner := notesByID[a.NoteID]
		entry := TrashAttachment{Attachment: a}
		if owner != nil {
			entry.OwnerTitle = owner.Title
			entry.OwnerDeleted = owner.IsDeleted()
		}
		atts = append(atts, entry)
	}
	sort.Slice(atts, func(i, j int) bool {
		di, dj := atts[i].DeletedAt, atts[j].DeletedAt
		if di != nil && dj != nil && !di.Equal(*dj) {
			return di.After(*dj)
		}
		return atts[i].ID < atts[j].ID
	})
	return &TrashView{Notes: notes, Attachments: atts}, nil
}

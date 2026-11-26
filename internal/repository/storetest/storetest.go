// Package storetest is the conformance suite every repository adapter must
// pass: the same behavioral contract, so SQLite and any future adapter
// (Postgres, file, graph store) behave identically behind the ports.
package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

func mkNote(id string, nt domain.NoteType, title string) *domain.Note {
	n, _ := domain.NewNote(id, nt, title)
	return n
}

// Check runs the full storage contract against s.
func Check(t *testing.T, s repository.Store) {
	ctx := context.Background()
	t.Helper()

	t.Run("EmptyListsAreNonNull", func(t *testing.T) {
		// The store is fresh at this point (first subtest), so any list must
		// be a non-nil empty slice: `null` breaks JSON clients that expect
		// arrays. Apply a zero-match filter too, since adapters may take
		// different code paths on a genuinely empty table.
		notes, err := s.List(ctx, repository.NoteFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if notes == nil {
			t.Fatalf("List on an empty store must return a non-nil []")
		}
		if len(notes) != 0 {
			t.Fatalf("expected 0 notes, got %d", len(notes))
		}
		rels, err := s.ListAll(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if rels == nil {
			t.Fatalf("ListAll on an empty store must return a non-nil []")
		}
		if len(rels) != 0 {
			t.Fatalf("expected 0 relations, got %d", len(rels))
		}
	})

	t.Run("CreateAndGet", func(t *testing.T) {
		n := mkNote("note-1", domain.NoteTypeInfo, "First note")
		n.SetTags([]string{"go", "learning"})
		if err := s.Create(ctx, n); err != nil {
			t.Fatalf("create: %v", err)
		}
		got, err := s.Get(ctx, "note-1")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.Title != "First note" || got.Type != domain.NoteTypeInfo {
			t.Fatalf("roundtrip mismatch: %+v", got)
		}
		if len(got.Tags) != 2 || got.Tags[0] != "go" {
			t.Fatalf("tags not persisted: %v", got.Tags)
		}
	})

	t.Run("GetMissing", func(t *testing.T) {
		if _, err := s.Get(ctx, "does-not-exist"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("CreateDuplicateReturnsErrDuplicateNote", func(t *testing.T) {
		n := mkNote("note-dup", domain.NoteTypeInfo, "Original")
		if err := s.Create(ctx, n); err != nil {
			t.Fatal(err)
		}
		// Same id, different content: the storage guard must be keyed on id.
		other := mkNote("note-dup", domain.NoteTypeTask, "Collision")
		if err := s.Create(ctx, other); !errors.Is(err, domain.ErrDuplicateNote) {
			t.Fatalf("expected ErrDuplicateNote, got %v", err)
		}
	})

	t.Run("UpdatePersists", func(t *testing.T) {
		n := mkNote("note-2", domain.NoteTypeInfo, "Before")
		if err := s.Create(ctx, n); err != nil {
			t.Fatal(err)
		}
		n.SetBody("updated body")
		n.SetPrivacy(domain.PrivacyLocalAI)
		if err := s.Update(ctx, n); err != nil {
			t.Fatalf("update: %v", err)
		}
		got, _ := s.Get(ctx, "note-2")
		if got.Body != "updated body" || got.Privacy != domain.PrivacyLocalAI {
			t.Fatalf("update not persisted: %+v", got)
		}
	})

	t.Run("UpdateMissing", func(t *testing.T) {
		if err := s.Update(ctx, mkNote("nope", domain.NoteTypeInfo, "x")); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("TaskAttributesRoundtrip", func(t *testing.T) {
		n := mkNote("note-task", domain.NoteTypeTask, "Ship it")
		due := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
		if err := n.UpdateTask(domain.TaskAttributes{
			Status: domain.TaskStatusInProgress, Importance: 5, EffortMin: 45, DueAt: &due,
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.Create(ctx, n); err != nil {
			t.Fatal(err)
		}
		got, _ := s.Get(ctx, "note-task")
		if got.Task == nil || got.Task.Status != domain.TaskStatusInProgress ||
			got.Task.Importance != 5 || got.Task.EffortMin != 45 ||
			got.Task.DueAt == nil || !got.Task.DueAt.Equal(due) {
			t.Fatalf("task attributes not roundtripped: %+v", got.Task)
		}
	})

	t.Run("SoftDeleteKeepsNoteRetrievable", func(t *testing.T) {
		n := mkNote("note-del", domain.NoteTypeInfo, "Doomed")
		_ = s.Create(ctx, n)
		at := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)
		if err := s.SoftDelete(ctx, "note-del", at); err != nil {
			t.Fatalf("soft delete: %v", err)
		}
		got, err := s.Get(ctx, "note-del")
		if err != nil || !got.IsDeleted() {
			t.Fatalf("soft-deleted note must stay retrievable: %v", err)
		}
		if !got.DeletedAt.Equal(at) {
			t.Fatalf("DeletedAt not persisted")
		}
		if err := s.SoftDelete(ctx, "missing", at); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("RestoreBringsNoteBack", func(t *testing.T) {
		n := mkNote("note-restore", domain.NoteTypeInfo, "Restorable")
		if err := s.Create(ctx, n); err != nil {
			t.Fatal(err)
		}
		deletedAt := time.Date(2026, 9, 24, 10, 0, 0, 0, time.UTC)
		if err := s.SoftDelete(ctx, "note-restore", deletedAt); err != nil {
			t.Fatalf("soft delete: %v", err)
		}
		restoredAt := deletedAt.Add(time.Hour)
		if err := s.Restore(ctx, "note-restore", restoredAt); err != nil {
			t.Fatalf("restore: %v", err)
		}
		got, err := s.Get(ctx, "note-restore")
		if err != nil || got.IsDeleted() {
			t.Fatalf("restored note must be live: %v", err)
		}
		if !got.UpdatedAt.Equal(restoredAt) {
			t.Fatalf("restore must stamp updated_at: got %v want %v", got.UpdatedAt, restoredAt)
		}

		// Restoring a live note is a no-op.
		if err := s.Restore(ctx, "note-restore", restoredAt.Add(time.Hour)); err != nil {
			t.Fatalf("restore of a live note must be idempotent: %v", err)
		}
		if got, err := s.Get(ctx, "note-restore"); err != nil || got.IsDeleted() {
			t.Fatalf("idempotent restore damaged the note: %v", err)
		}

		if err := s.Restore(ctx, "note-missing-restore", restoredAt); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("missing restore: expected ErrNotFound, got %v", err)
		}
	})

	t.Run("ListFilters", func(t *testing.T) {
		// Fresh store per adapter test invocation is not guaranteed; use a
		// dedicated namespace of ids so ordering assertions stay stable.
		info := mkNote("f-info", domain.NoteTypeInfo, "Info")
		info.SetTags([]string{"uniquetag"})
		info.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		task := mkNote("f-task", domain.NoteTypeTask, "Task")
		task.CreatedAt = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		gone := mkNote("f-gone", domain.NoteTypeInfo, "Gone")
		gone.CreatedAt = time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
		for _, n := range []*domain.Note{info, task, gone} {
			if err := s.Create(ctx, n); err != nil {
				t.Fatal(err)
			}
		}
		_ = s.SoftDelete(ctx, "f-gone", time.Now())

		byType, err := s.List(ctx, repository.NoteFilter{Types: []domain.NoteType{domain.NoteTypeTask}})
		if err != nil {
			t.Fatal(err)
		}
		if !containsNoteID(byType, "f-task") || containsNoteID(byType, "f-info") || containsNoteID(byType, "f-gone") {
			t.Fatalf("type filter wrong: %v", byType)
		}

		byTag, _ := s.List(ctx, repository.NoteFilter{Tag: "uniquetag"})
		if len(byTag) != 1 || byTag[0].ID != "f-info" {
			t.Fatalf("tag filter wrong: %+v", byTag)
		}

		all, _ := s.List(ctx, repository.NoteFilter{})
		for _, n := range all {
			if n.ID == "f-gone" {
				t.Fatalf("soft-deleted note must be excluded by default")
			}
		}

		withDeleted, _ := s.List(ctx, repository.NoteFilter{IncludeDeleted: true})
		found := false
		for _, n := range withDeleted {
			if n.ID == "f-gone" {
				found = true
			}
		}
		if !found {
			t.Fatalf("IncludeDeleted must return soft-deleted notes")
		}

		// Deterministic order: created_at ascending.
		if len(all) < 2 {
			t.Fatalf("expected at least 2 notes, got %d", len(all))
		}
		for i := 1; i < len(all); i++ {
			if all[i].CreatedAt.Before(all[i-1].CreatedAt) {
				t.Fatalf("list not ordered by created_at: %s before %s", all[i].ID, all[i-1].ID)
			}
		}

		// A zero-match filter on a populated store must also be a non-nil [].
		zeroMatch, _ := s.List(ctx, repository.NoteFilter{Tag: "no-such-tag-zzz"})
		if zeroMatch == nil || len(zeroMatch) != 0 {
			t.Fatalf("zero-match filter must return a non-nil empty slice")
		}
	})

	t.Run("Limit", func(t *testing.T) {
		// Dedicated namespace with distinct, earliest CreatedAt values so the
		// top-N (created_at asc) is deterministic even in a shared store.
		for i, id := range []string{"lim-1", "lim-2", "lim-3"} {
			n := mkNote(id, domain.NoteTypeInfo, "Limited "+id)
			n.CreatedAt = time.Date(2025, 1, 1+i, 0, 0, 0, 0, time.UTC)
			if err := s.Create(ctx, n); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.List(ctx, repository.NoteFilter{Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].ID != "lim-1" || got[1].ID != "lim-2" {
			t.Fatalf("Limit must cap at the 2 earliest notes, got %v", got)
		}
		// Limit 0 means no limit.
		all, err := s.List(ctx, repository.NoteFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if len(all) < 3 {
			t.Fatalf("Limit 0 must not cap results, got %d", len(all))
		}
	})

	t.Run("MultiStatus", func(t *testing.T) {
		mk := func(id string, st domain.TaskStatus) *domain.Note {
			n := mkNote(id, domain.NoteTypeTask, "Status "+id)
			if err := n.UpdateTask(domain.TaskAttributes{Status: st, Importance: 3}); err != nil {
				t.Fatal(err)
			}
			n.CreatedAt = time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
			return n
		}
		for _, n := range []*domain.Note{
			mk("ms-pending", domain.TaskStatusPending),
			mk("ms-done", domain.TaskStatusDone),
			mk("ms-cancel", domain.TaskStatusCancelled),
		} {
			if err := s.Create(ctx, n); err != nil {
				t.Fatal(err)
			}
		}
		info := mkNote("ms-info", domain.NoteTypeInfo, "Info")
		info.CreatedAt = time.Date(2025, 2, 2, 0, 0, 0, 0, time.UTC)
		if err := s.Create(ctx, info); err != nil {
			t.Fatal(err)
		}

		got, err := s.List(ctx, repository.NoteFilter{
			Statuses: []domain.TaskStatus{domain.TaskStatusPending, domain.TaskStatusDone},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !containsNoteID(got, "ms-pending") || !containsNoteID(got, "ms-done") {
			t.Fatalf("multi-status must act as OR and include both: %v", got)
		}
		if containsNoteID(got, "ms-cancel") || containsNoteID(got, "ms-info") {
			t.Fatalf("multi-status must exclude other statuses and non-task notes: %v", got)
		}

		single, err := s.List(ctx, repository.NoteFilter{
			Statuses: []domain.TaskStatus{domain.TaskStatusDone},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(single) != 1 || single[0].ID != "ms-done" {
			t.Fatalf("single-status filter: %v", single)
		}
	})

	t.Run("CombinedFilters", func(t *testing.T) {
		mk := func(id string, isTask bool, tag string, st domain.TaskStatus) *domain.Note {
			nt := domain.NoteTypeInfo
			if isTask {
				nt = domain.NoteTypeTask
			}
			n := mkNote(id, nt, "Combo "+id)
			if isTask {
				if err := n.UpdateTask(domain.TaskAttributes{Status: st, Importance: 3}); err != nil {
					t.Fatal(err)
				}
			}
			n.SetTags([]string{tag})
			return n
		}
		for _, n := range []*domain.Note{
			mk("c-pt", true, "combo", domain.TaskStatusPending),
			mk("c-dt", true, "combo", domain.TaskStatusDone),
			mk("c-px", true, "other-tag", domain.TaskStatusPending),
		} {
			n.CreatedAt = time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
			if err := s.Create(ctx, n); err != nil {
				t.Fatal(err)
			}
		}
		info := mk("c-it", false, "combo", domain.TaskStatusPending)
		info.CreatedAt = time.Date(2025, 3, 2, 0, 0, 0, 0, time.UTC)
		if err := s.Create(ctx, info); err != nil {
			t.Fatal(err)
		}

		got, err := s.List(ctx, repository.NoteFilter{
			Types:    []domain.NoteType{domain.NoteTypeTask},
			Tag:      "combo",
			Statuses: []domain.TaskStatus{domain.TaskStatusPending},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].ID != "c-pt" {
			t.Fatalf("combined filter must narrow to the single match, got %v", got)
		}
	})

	t.Run("Relations", func(t *testing.T) {
		r1, _ := domain.NewRelation("a", "b", domain.RelationDependsOn)
		r2, _ := domain.NewRelation("b", "c", domain.RelationPartOf)

		if err := s.Add(ctx, r1); err != nil {
			t.Fatalf("add relation: %v", err)
		}
		if err := s.Add(ctx, r2); err != nil {
			t.Fatalf("add relation: %v", err)
		}
		// Duplicate storage-level guard (defense in depth; app validates first).
		if err := s.Add(ctx, r1); !errors.Is(err, domain.ErrDuplicateRelation) {
			t.Fatalf("expected ErrDuplicateRelation, got %v", err)
		}

		all, err := s.ListAll(ctx)
		if err != nil {
			t.Fatal(err)
		}
		contains := func(rs []domain.Relation, want domain.Relation) bool {
			for _, r := range rs {
				if r == want {
					return true
				}
			}
			return false
		}
		if !contains(all, r1) || !contains(all, r2) {
			t.Fatalf("relations not persisted: %+v", all)
		}

		if err := s.Remove(ctx, "a", "b", domain.RelationDependsOn); err != nil {
			t.Fatalf("remove: %v", err)
		}
		all, _ = s.ListAll(ctx)
		if contains(all, r1) {
			t.Fatalf("relation not removed")
		}
		// Removing a missing relation is idempotent (safe HTTP DELETE).
		if err := s.Remove(ctx, "a", "b", domain.RelationDependsOn); err != nil {
			t.Fatalf("remove must be idempotent, got %v", err)
		}
	})
}

func containsNoteID(ns []*domain.Note, id string) bool {
	for _, n := range ns {
		if n.ID == id {
			return true
		}
	}
	return false
}

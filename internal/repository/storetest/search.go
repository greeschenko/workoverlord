package storetest

import (
	"context"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// CheckSearch is the full-text recall contract every adapter must honor.
// It runs after the other suites, so the store may already hold notes: every
// assertion is relative to the dedicated "srch-" namespace and never assumes
// an empty store.
func CheckSearch(t *testing.T, s repository.Store) {
	ctx := context.Background()

	mk := func(id string, nt domain.NoteType, title, body string, tags []string) *domain.Note {
		n := mkNote(id, nt, title)
		n.Body = body
		n.Tags = tags
		return n
	}
	// Namespace with distinct CreatedAt so relative ordering is exact.
	setup := []*domain.Note{
		mk("srch-a", domain.NoteTypeInfo, "Shipping docs for the API", "about parcels", []string{"go"}),
		mk("srch-b", domain.NoteTypeTask, "Notes", "how to ship a crate smoothly", []string{"delivery"}),
		mk("srch-c", domain.NoteTypeInfo, "Taxes", "nothing matches here", []string{"go", "finance"}),
		mk("srch-d", domain.NoteTypeInfo, "Shipping deleted note", "still searchable text", nil),
		mk("srch-e", domain.NoteTypeTask, "Shipping in task form", "irrelevant", []string{"ops"}),
	}
	for i, n := range setup {
		n.CreatedAt = time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC)
		if err := s.Create(ctx, n); err != nil {
			t.Fatalf("create %s: %v", n.ID, err)
		}
	}
	// Soft-deleted through the store so the adapter's delete path runs too.
	if err := s.SoftDelete(ctx, "srch-d", time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("soft delete srch-d: %v", err)
	}

	search := func(terms []string, types []domain.NoteType, tag string) []*domain.Note {
		t.Helper()
		got, err := s.Search(ctx, domain.SearchQuery{Raw: "test", Terms: terms, Types: types, Tag: tag})
		if err != nil {
			t.Fatalf("search %v: %v", terms, err)
		}
		return got
	}
	contains := func(ns []*domain.Note, id string) bool {
		for _, n := range ns {
			if n.ID == id {
				return true
			}
		}
		return false
	}

	t.Run("ZeroMatchReturnsNonNullEmpty", func(t *testing.T) {
		got := search([]string{"zzznope7x"}, nil, "")
		if got == nil {
			t.Fatalf("zero-match recall must be a non-nil []")
		}
		if len(got) != 0 {
			t.Fatalf("expected no matches, got %+v", got)
		}
	})

	t.Run("RecallPrefixAndCaseInsensitiveExcludesDeleted", func(t *testing.T) {
		// "ship" prefix-matches "Shipping", and the query is case-blind.
		got := search([]string{"ship"}, nil, "")
		for _, id := range []string{"srch-a", "srch-b", "srch-e"} {
			if !contains(got, id) {
				t.Fatalf("term ship must recall %s (title/body/tag prefix match)", id)
			}
		}
		for _, id := range []string{"srch-c", "srch-d"} {
			if contains(got, id) {
				t.Fatalf("term ship must not recall %s (no match / deleted)", id)
			}
		}
	})

	t.Run("TagTermRecallsTagMatches", func(t *testing.T) {
		got := search([]string{"delivery"}, nil, "")
		if !contains(got, "srch-b") {
			t.Fatalf("tag term must recall the note tagged delivery, got %+v", got)
		}
	})

	t.Run("AllTermsMustMatch", func(t *testing.T) {
		got := search([]string{"ship", "crate"}, nil, "")
		for _, id := range []string{"srch-a", "srch-e"} {
			if contains(got, id) {
				t.Fatalf("note %s lacks term crate and must be excluded", id)
			}
		}
		if !contains(got, "srch-b") {
			t.Fatalf("only srch-b matches both terms, got %+v", got)
		}
	})

	t.Run("TypeFilter", func(t *testing.T) {
		got := search([]string{"ship"}, []domain.NoteType{domain.NoteTypeTask}, "")
		for _, id := range []string{"srch-b", "srch-e"} {
			if !contains(got, id) {
				t.Fatalf("task filter must recall %s", id)
			}
		}
		if contains(got, "srch-a") {
			t.Fatalf("info note must be excluded by the task filter")
		}
	})

	t.Run("ExactTagFilter", func(t *testing.T) {
		got := search([]string{"ship"}, nil, "delivery")
		if !contains(got, "srch-b") {
			t.Fatalf("exact tag filter must keep srch-b, got %+v", got)
		}
		if contains(got, "srch-a") || contains(got, "srch-e") {
			t.Fatalf("notes without the exact tag must be excluded, got %+v", got)
		}
	})

	t.Run("StatusPrivacyMultiTagAndFilterOnly", func(t *testing.T) {
		private := mk("srch-p", domain.NoteTypeInfo, "Shipping private note", "", []string{"go", "finance"})
		private.Privacy = domain.PrivacyLocalAI
		private.CreatedAt = time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC)
		if err := s.Create(ctx, private); err != nil {
			t.Fatalf("create srch-p: %v", err)
		}
		// Status filter narrows to task notes with the requested status.
		got, err := s.Search(ctx, domain.SearchQuery{Terms: []string{"ship"}, Statuses: []domain.TaskStatus{domain.TaskStatusPending}})
		if err != nil {
			t.Fatal(err)
		}
		if !contains(got, "srch-b") || !contains(got, "srch-e") || contains(got, "srch-a") || contains(got, "srch-p") {
			t.Fatalf("status filter: %+v", got)
		}
		// Privacy filter.
		got, err = s.Search(ctx, domain.SearchQuery{Privacies: []domain.PrivacyScope{domain.PrivacyLocalAI}})
		if err != nil {
			t.Fatal(err)
		}
		if !contains(got, "srch-p") || contains(got, "srch-a") || contains(got, "srch-b") {
			t.Fatalf("privacy filter: %+v", got)
		}
		// Multiple tag filters are AND-ed; filter-only queries work.
		got, err = s.Search(ctx, domain.SearchQuery{Tags: []string{"go", "finance"}})
		if err != nil {
			t.Fatal(err)
		}
		if !contains(got, "srch-p") || !contains(got, "srch-c") || contains(got, "srch-a") {
			t.Fatalf("multi-tag filter: %+v", got)
		}
	})

	t.Run("DeterministicOrdering", func(t *testing.T) {
		got := search([]string{"ship"}, nil, "")
		idx := map[string]int{}
		for i, n := range got {
			idx[n.ID] = i
		}
		// CreatedAt is a < b < e within the namespace.
		if !(idx["srch-a"] < idx["srch-b"] && idx["srch-b"] < idx["srch-e"]) {
			t.Fatalf("recall must be ordered by created_at asc: %+v", got)
		}
	})

	t.Run("IndexStaysInSyncOnUpdate", func(t *testing.T) {
		u := mk("srch-u", domain.NoteTypeInfo, "zkplead alpha", "", nil)
		u.CreatedAt = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
		if err := s.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
		if !contains(search([]string{"zkplead"}, nil, ""), "srch-u") {
			t.Fatalf("newly created note must be searchable")
		}
		u.Title = "zkptail beta"
		if err := s.Update(ctx, u); err != nil {
			t.Fatal(err)
		}
		if contains(search([]string{"zkplead"}, nil, ""), "srch-u") {
			t.Fatalf("stale index entry survived a title update")
		}
		if !contains(search([]string{"zkptail"}, nil, ""), "srch-u") {
			t.Fatalf("updated title must be searchable")
		}
	})

	// Runs last: it brings srch-d back, changing later recall sets.
	t.Run("RestoreReindexesNote", func(t *testing.T) {
		if contains(search([]string{"still"}, nil, ""), "srch-d") {
			t.Fatalf("soft-deleted note must not be searchable")
		}
		if err := s.Restore(ctx, "srch-d", time.Date(2026, 9, 26, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatalf("restore: %v", err)
		}
		if !contains(search([]string{"still"}, nil, ""), "srch-d") {
			t.Fatalf("restored note must be searchable again")
		}
	})
}

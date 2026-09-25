package application

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

func seedSearchNote(store repository.Store, id, title, body string, tags []string) *domain.Note {
	n := seedNote(store, id, domain.NoteTypeInfo, title)
	n.Body = body
	n.Tags = tags
	if err := store.Update(context.Background(), n); err != nil {
		panic(err)
	}
	return n
}

func hitIDs(hits []domain.SearchHit) []string {
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.Note.ID)
	}
	return out
}

func TestSearchServiceRejectsEmptyQuery(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	for _, q := range []string{"", "   ", "\t\n"} {
		if _, err := svc.Search.Search(ctx, SearchInput{Query: q}); !errors.Is(err, domain.ErrInvalidSearchQuery) {
			t.Fatalf("query %q: expected ErrInvalidSearchQuery, got %v", q, err)
		}
	}
}

func TestSearchServiceRejectsUnknownType(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	_, err := svc.Search.Search(ctx, SearchInput{Query: "ship", Types: []domain.NoteType{"bogus"}})
	if !errors.Is(err, domain.ErrInvalidNoteType) {
		t.Fatalf("expected ErrInvalidNoteType, got %v", err)
	}
}

func TestSearchServiceRanksResults(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	_ = seedSearchNote(store, "t", "Shipping the parcel", "", nil)
	_ = seedSearchNote(store, "b", "Notes", "how to ship a crate", nil)
	_ = seedSearchNote(store, "g", "Stuff", "", []string{"ship"})

	res, err := svc.Search.Search(ctx, SearchInput{Query: "ship"})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if res.Query != "ship" {
		t.Fatalf("result must echo the normalized query, got %q", res.Query)
	}
	if !reflect.DeepEqual(hitIDs(res.Hits), []string{"t", "b", "g"}) {
		t.Fatalf("ranking must be title > body > tag, got %v", hitIDs(res.Hits))
	}
	for _, h := range res.Hits {
		if len(h.Fields) == 0 {
			t.Fatalf("every hit must carry matched fields: %+v", h)
		}
		if h.Score < 0 || h.Score > 1 {
			t.Fatalf("score must be normalized into [0,1], got %v", h.Score)
		}
	}
}

func TestSearchServiceTypeAndTagFilters(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	_ = seedNote(store, "task-1", domain.NoteTypeTask, "Shipping task")
	_ = seedSearchNote(store, "info-1", "Shipping info", "", nil)
	_ = seedSearchNote(store, "tag-1", "Shipping stuff", "", []string{"delivery"})

	taskRes, err := svc.Search.Search(ctx, SearchInput{Query: "ship", Types: []domain.NoteType{domain.NoteTypeTask}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(hitIDs(taskRes.Hits), []string{"task-1"}) {
		t.Fatalf("type filter must narrow to the task, got %v", hitIDs(taskRes.Hits))
	}

	tagRes, err := svc.Search.Search(ctx, SearchInput{Query: "ship", Tag: "delivery"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(hitIDs(tagRes.Hits), []string{"tag-1"}) {
		t.Fatalf("tag filter must narrow to the tagged note, got %v", hitIDs(tagRes.Hits))
	}
}

func TestSearchServiceExcludesDeleted(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	alive := seedSearchNote(store, "alive", "Shipping stays", "", nil)
	_ = seedSearchNote(store, "gone", "Shipping doomed", "", nil)
	if err := svc.Notes.SoftDeleteNote(ctx, "gone"); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Search.Search(ctx, SearchInput{Query: "ship"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(hitIDs(res.Hits), []string{alive.ID}) {
		t.Fatalf("soft-deleted notes must never be searched, got %v", hitIDs(res.Hits))
	}
}

func TestSearchServiceEmptyHitsAreNonNull(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	res, err := svc.Search.Search(ctx, SearchInput{Query: "nothingmatches"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Hits == nil || len(res.Hits) != 0 {
		t.Fatalf("empty hits must be a non-nil slice, got %#v", res.Hits)
	}
}

func TestSearchServiceLimit(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	for _, id := range []string{"l1", "l2", "l3"} {
		_ = seedSearchNote(store, id, "Shipping limit", "", nil)
	}
	res, err := svc.Search.Search(ctx, SearchInput{Query: "ship", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) != 2 {
		t.Fatalf("limit must cap the ranked hits, got %d", len(res.Hits))
	}
}

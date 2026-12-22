package domain

import (
	"errors"
	"reflect"
	"testing"
)

func mkSearchNote(id string, title, body string, tags []string) *Note {
	n, _ := NewNote(id, NoteTypeInfo, title)
	n.Body = body
	n.Tags = tags
	return n
}

func searchIDs(hits []SearchHit) []string {
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.Note.ID)
	}
	return out
}

func TestParseSearchQuery(t *testing.T) {
	// Empty and whitespace-only queries are rejected with the sentinel.
	for _, raw := range []string{"", "   ", "\t\n  "} {
		if _, err := ParseSearchQuery(raw, nil, "", 0); !errors.Is(err, ErrInvalidSearchQuery) {
			t.Fatalf("raw %q: expected ErrInvalidSearchQuery, got %v", raw, err)
		}
	}
	// An unknown note type is rejected exactly like note creation does.
	if _, err := ParseSearchQuery("ship", []NoteType{"bogus"}, "", 0); !errors.Is(err, ErrInvalidNoteType) {
		t.Fatalf("invalid type: expected ErrInvalidNoteType, got %v", err)
	}

	q, err := ParseSearchQuery("  Ship Now! NOW  ", []NoteType{NoteTypeTask, NoteTypeInfo}, "go", 5)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if q.Raw != "Ship Now! NOW" {
		t.Fatalf("raw must keep the trimmed original, got %q", q.Raw)
	}
	if !reflect.DeepEqual(q.Terms, []string{"ship", "now"}) {
		t.Fatalf("terms must be lowercase, unique and punctuation-free, got %v", q.Terms)
	}
	if !reflect.DeepEqual(q.Types, []NoteType{NoteTypeTask, NoteTypeInfo}) {
		t.Fatalf("types must round-trip, got %v", q.Types)
	}
	if q.Tag != "go" || q.Limit != 5 {
		t.Fatalf("tag/limit round-trip: %q %d", q.Tag, q.Limit)
	}
}

func TestRankSearchResultsOrdersTitleOverBodyOverTag(t *testing.T) {
	title := mkSearchNote("t", "Shipping the parcel", "nothing", nil)
	body := mkSearchNote("b", "Notes", "how to ship a crate", nil)
	tag := mkSearchNote("g", "Stuff", "nothing", []string{"ship"})

	hits := RankSearchResults([]*Note{tag, body, title}, mustQuery(t, "ship"))
	got := searchIDs(hits)
	if !reflect.DeepEqual(got, []string{"t", "b", "g"}) {
		t.Fatalf("order must be title > body > tag, got %v", got)
	}
	if len(hits[0].Fields) == 0 {
		t.Fatalf("a hit must carry the matched fields: %+v", hits[0])
	}
}

func TestRankSearchResultsPrefixAndCaseInsensitive(t *testing.T) {
	long := mkSearchNote("l", "Shipping manifests", "", nil)
	// "ship" must prefix-match "Shipping", and the query is case-blind.
	hits := RankSearchResults([]*Note{long}, mustQuery(t, "SHIP"))
	if len(hits) != 1 || hits[0].Note.ID != "l" {
		t.Fatalf("prefix/case match failed: %+v", hits)
	}
	if !reflect.DeepEqual(hits[0].Fields, []SearchMatchField{MatchFieldTitle}) {
		t.Fatalf("expected title field, got %v", hits[0].Fields)
	}
}

func TestRankSearchResultsMultiTermScoring(t *testing.T) {
	// Both terms in the title beats one term played twice in body/tag.
	both := mkSearchNote("both", "Ship crates everywhere", "", nil)
	one := mkSearchNote("one", "Shipping the crate is done", "", nil)
	two := mkSearchNote("two", "Notes", "ship ship", []string{"crate"})

	hits := RankSearchResults([]*Note{two, one, both}, mustQuery(t, "ship crate"))
	got := searchIDs(hits)
	if !reflect.DeepEqual(got, []string{"both", "one", "two"}) {
		t.Fatalf("more matched terms must rank higher, got %v", got)
	}
}

func TestRankSearchResultsDeterministicTieBreak(t *testing.T) {
	z := mkSearchNote("zzz-b", "Shipping", "", nil)
	a := mkSearchNote("aaa-a", "Shipping", "", nil)
	hits := RankSearchResults([]*Note{z, a}, mustQuery(t, "ship"))
	got := searchIDs(hits)
	if !reflect.DeepEqual(got, []string{"aaa-a", "zzz-b"}) {
		t.Fatalf("equal scores must tie-break by id ascending, got %v", got)
	}
}

func TestRankSearchResultsCap(t *testing.T) {
	notes := make([]*Note, 0, 5)
	for _, id := range []string{"c1", "c2", "c3", "c4", "c5"} {
		notes = append(notes, mkSearchNote(id, "Shipping", "", nil))
	}
	hits := RankSearchResults(notes, mustQuery(t, "ship"))
	if len(hits) != 5 {
		t.Fatalf("limit 0 must default to the full default cap, got %d", len(hits))
	}
	hits = RankSearchResults(notes, mustQueryLimit(t, "ship", 2))
	if len(hits) != 2 {
		t.Fatalf("explicit limit must cap results, got %d", len(hits))
	}
}

func TestRankSearchResultsEmptyIsNonNullSlice(t *testing.T) {
	q := mustQuery(t, "ship")
	hits := RankSearchResults(nil, q)
	if hits == nil || len(hits) != 0 {
		t.Fatalf("empty ranking must be a non-nil empty slice, got %#v", hits)
	}
}

func TestRankSearchResultsDropsCandidatesWithNoMatch(t *testing.T) {
	// A candidate the recall layer (adapter) returned by accident but that
	// the ranking rule cannot score must never surface as a result.
	noMatch := mkSearchNote("x", "Taxes", "nothing here", nil)
	hits := RankSearchResults([]*Note{noMatch}, mustQuery(t, "ship"))
	if len(hits) != 0 {
		t.Fatalf("zero-score candidates must be dropped, got %+v", hits)
	}
}

func mustQuery(t *testing.T, raw string) SearchQuery {
	t.Helper()
	q, err := ParseSearchQuery(raw, nil, "", 0)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return q
}

func mustQueryLimit(t *testing.T, raw string, limit int) SearchQuery {
	t.Helper()
	q, err := ParseSearchQuery(raw, nil, "", limit)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return q
}

func TestParseSearchQueryOperators(t *testing.T) {
	q, err := ParseSearchQueryWithFilters(
		"ship type:task,goal tag:delivery tag:#urgent status:in_progress privacy:local-ai",
		SearchFilter{},
	)
	if err != nil {
		t.Fatalf("parse operators: %v", err)
	}
	if !reflect.DeepEqual(q.Terms, []string{"ship"}) {
		t.Fatalf("terms: %v", q.Terms)
	}
	if !reflect.DeepEqual(q.Types, []NoteType{NoteTypeTask, NoteTypeGoal}) {
		t.Fatalf("types: %v", q.Types)
	}
	if !reflect.DeepEqual(q.RequiredTags(), []string{"delivery", "urgent"}) {
		t.Fatalf("tags: %v", q.RequiredTags())
	}
	if !reflect.DeepEqual(q.Statuses, []TaskStatus{TaskStatusInProgress}) {
		t.Fatalf("statuses: %v", q.Statuses)
	}
	if !reflect.DeepEqual(q.Privacies, []PrivacyScope{PrivacyLocalAI}) {
		t.Fatalf("privacies: %v", q.Privacies)
	}

	// Explicit API filters merge with inline operators.
	merged, err := ParseSearchQueryWithFilters("ship type:info tag:api", SearchFilter{
		Types:    []NoteType{NoteTypeTask},
		Tags:     []string{"delivery"},
		Statuses: []TaskStatus{TaskStatusPending},
	})
	if err != nil {
		t.Fatalf("merge filters: %v", err)
	}
	if !reflect.DeepEqual(merged.Types, []NoteType{NoteTypeTask, NoteTypeInfo}) ||
		!reflect.DeepEqual(merged.RequiredTags(), []string{"delivery", "api"}) ||
		!reflect.DeepEqual(merged.Statuses, []TaskStatus{TaskStatusPending}) {
		t.Fatalf("merged query: %+v", merged)
	}

	// A filters-only query is valid; completely empty is not.
	filterOnly, err := ParseSearchQueryWithFilters("type:task tag:ops", SearchFilter{})
	if err != nil || len(filterOnly.Terms) != 0 || len(filterOnly.Types) != 1 {
		t.Fatalf("filter-only query: %+v err=%v", filterOnly, err)
	}
	if _, err := ParseSearchQueryWithFilters("   ", SearchFilter{}); !errors.Is(err, ErrInvalidSearchQuery) {
		t.Fatalf("empty: %v", err)
	}
}

func TestParseSearchQueryRejectsBadOperators(t *testing.T) {
	cases := []struct {
		raw string
		err error
	}{
		{"ship type:bogus", ErrInvalidNoteType},
		{"ship status:bogus", ErrInvalidTaskStatus},
		{"ship privacy:secret", ErrInvalidPrivacy},
		{"ship unknown:value", ErrInvalidSearchQuery},
		{"ship tag:", ErrInvalidSearchQuery},
	}
	for _, tc := range cases {
		if _, err := ParseSearchQueryWithFilters(tc.raw, SearchFilter{}); !errors.Is(err, tc.err) {
			t.Fatalf("%q: got %v want %v", tc.raw, err, tc.err)
		}
	}
}

func TestRankSearchResultsFilterOnlyReturnsCandidates(t *testing.T) {
	q, err := ParseSearchQueryWithFilters("status:pending", SearchFilter{})
	if err != nil {
		t.Fatal(err)
	}
	notes := []*Note{mkSearchNote("b", "B", "", nil), mkSearchNote("a", "A", "", nil)}
	hits := RankSearchResults(notes, q)
	if !reflect.DeepEqual(searchIDs(hits), []string{"a", "b"}) {
		t.Fatalf("filter-only ranking order: %v", searchIDs(hits))
	}
}

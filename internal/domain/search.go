package domain

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Full-text search is split like the scheduler: the store owns recall (which
// notes match the terms), this file owns the ranking rule. Ranking is a pure
// function over a read-only candidate set — it never reads or writes storage,
// and its output is a derived projection.

// Search weights decide why a match ranks where it does: a term in the title
// matters more than in the body, a body term more than a tag. They sum with
// the per-term weights so a note matching every term in every field scores 1.
const (
	weightSearchTitle = 1.0
	weightSearchBody  = 0.6
	weightSearchTag   = 0.4
	// defaultSearchLimit caps results when the caller does not ask for more.
	defaultSearchLimit = 20
)

// SearchQuery is the parsed, validated form of a search request. Raw is kept
// for display; Terms drive both recall (store) and ranking (domain). Filters
// narrow the recall set before ranking; Tag is the legacy single-tag field.
type SearchQuery struct {
	Raw       string
	Terms     []string
	Types     []NoteType     // non-empty: only these note types may be returned
	Tag       string         // legacy exact tag filter (kept for callers/tests)
	Tags      []string       // every tag here must be present
	Statuses  []TaskStatus   // non-empty: task notes with one of these statuses
	Privacies []PrivacyScope // non-empty: one of these privacy scopes
	Limit     int            // 0 or negative = default cap
}

// RequiredTags returns the deduplicated union of Tags and the legacy Tag.
func (q SearchQuery) RequiredTags() []string {
	out := make([]string, 0, len(q.Tags)+1)
	seen := map[string]bool{}
	for _, t := range q.Tags {
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if q.Tag != "" && !seen[q.Tag] {
		out = append(out, q.Tag)
	}
	return out
}

// SearchFilter carries explicit (API-level) filters that merge with inline
// query operators such as type:task, tag:release, status:pending and
// privacy:local-ai.
type SearchFilter struct {
	Types     []NoteType
	Tags      []string
	Statuses  []TaskStatus
	Privacies []PrivacyScope
	Limit     int
}

// ParseSearchQuery validates a human search request and normalizes it: an
// empty/whitespace-only query (or one with no usable tokens) is rejected with
// ErrInvalidSearchQuery; terms are lowercased, punctuation-free, unique
// tokens. Unknown note types are rejected exactly like note creation does.
// This legacy signature keeps the single explicit tag parameter.
func ParseSearchQuery(raw string, types []NoteType, tag string, limit int) (SearchQuery, error) {
	var tags []string
	if tag != "" {
		tags = []string{tag}
	}
	q, err := ParseSearchQueryWithFilters(raw, SearchFilter{
		Types: types,
		Tags:  tags,
		Limit: limit,
	})
	if err != nil {
		return SearchQuery{}, err
	}
	q.Tag = tag
	return q, nil
}

// ParseSearchQueryWithFilters parses inline operators (type:, tag:, status:,
// privacy:) out of the raw query and merges them with explicit filters.
// Multiple values may be comma-separated; repeated filters union for
// type/status/privacy and AND for tags. Filters-only queries are valid.
func ParseSearchQueryWithFilters(raw string, filter SearchFilter) (SearchQuery, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return SearchQuery{}, ErrInvalidSearchQuery
	}
	types := append([]NoteType{}, filter.Types...)
	tags := append([]string{}, filter.Tags...)
	statuses := append([]TaskStatus{}, filter.Statuses...)
	privacies := append([]PrivacyScope{}, filter.Privacies...)
	var termParts []string

	for _, token := range strings.Fields(trimmed) {
		if idx := strings.Index(token, ":"); idx > 0 && isOperatorPrefix(token[:idx]) {
			op := strings.ToLower(token[:idx])
			switch op {
			case "type", "tag", "status", "privacy":
			default:
				return SearchQuery{}, fmt.Errorf("%w: unknown operator %q", ErrInvalidSearchQuery, op)
			}
			valRaw := token[idx+1:]
			if strings.TrimSpace(valRaw) == "" {
				return SearchQuery{}, fmt.Errorf("%w: operator %s needs a value", ErrInvalidSearchQuery, op)
			}
			values := strings.Split(valRaw, ",")
			for _, value := range values {
				value = strings.TrimSpace(value)
				if value == "" {
					return SearchQuery{}, fmt.Errorf("%w: operator %s needs a value", ErrInvalidSearchQuery, op)
				}
				switch op {
				case "type":
					nt := NoteType(strings.ToLower(value))
					if !nt.Valid() {
						return SearchQuery{}, fmt.Errorf("%w: %q", ErrInvalidNoteType, nt)
					}
					types = append(types, nt)
				case "tag":
					tag := strings.TrimPrefix(value, "#")
					if tag == "" {
						return SearchQuery{}, fmt.Errorf("%w: operator tag needs a value", ErrInvalidSearchQuery)
					}
					tags = append(tags, tag)
				case "status":
					st := TaskStatus(strings.ToLower(value))
					if !st.Valid() {
						return SearchQuery{}, fmt.Errorf("%w: %q", ErrInvalidTaskStatus, st)
					}
					statuses = append(statuses, st)
				case "privacy":
					p := PrivacyScope(strings.ToLower(value))
					if !p.Valid() {
						return SearchQuery{}, fmt.Errorf("%w: %q", ErrInvalidPrivacy, p)
					}
					privacies = append(privacies, p)
				}
			}
			continue
		}
		if idx := strings.Index(token, ":"); idx > 0 {
			// Unknown colon operator: reject clearly instead of silently
			// treating type:task-like syntax as a literal term.
			op := token[:idx]
			if isOperatorPrefix(op) {
				return SearchQuery{}, fmt.Errorf("%w: unknown operator %q", ErrInvalidSearchQuery, op)
			}
		}
		termParts = append(termParts, token)
	}

	types = uniqueTypes(types)
	tags = uniqueStrings(tags)
	statuses = uniqueStatuses(statuses)
	privacies = uniquePrivacies(privacies)
	// Validate explicit filters too (inline values were checked above).
	for _, t := range types {
		if !t.Valid() {
			return SearchQuery{}, fmt.Errorf("%w: %q", ErrInvalidNoteType, t)
		}
	}
	for _, st := range statuses {
		if !st.Valid() {
			return SearchQuery{}, fmt.Errorf("%w: %q", ErrInvalidTaskStatus, st)
		}
	}
	for _, p := range privacies {
		if !p.Valid() {
			return SearchQuery{}, fmt.Errorf("%w: %q", ErrInvalidPrivacy, p)
		}
	}
	terms := uniqueStrings(Tokenize(strings.Join(termParts, " ")))
	if len(terms) == 0 && len(types) == 0 && len(tags) == 0 && len(statuses) == 0 && len(privacies) == 0 {
		return SearchQuery{}, ErrInvalidSearchQuery
	}
	limit := filter.Limit
	if limit < 0 {
		limit = 0
	}
	return SearchQuery{
		Raw:       trimmed,
		Terms:     terms,
		Types:     types,
		Tags:      tags,
		Statuses:  statuses,
		Privacies: privacies,
		Limit:     limit,
	}, nil
}

func isOperatorPrefix(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

func uniqueTypes(in []NoteType) []NoteType {
	seen := map[NoteType]bool{}
	out := make([]NoteType, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func uniqueStatuses(in []TaskStatus) []TaskStatus {
	seen := map[TaskStatus]bool{}
	out := make([]TaskStatus, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func uniquePrivacies(in []PrivacyScope) []PrivacyScope {
	seen := map[PrivacyScope]bool{}
	out := make([]PrivacyScope, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// Tokenize splits s into lowercase word tokens on any run of non-letter/digit
// characters. It is the single definition of "word" for search: adapters use
// it to build their recall indexes and the ranker uses it for scoring, so
// every layer agrees on word boundaries.
func Tokenize(s string) []string {
	var out []string
	var cur strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// SearchMatchField names which note field carried a term match. Clients use
// it to explain why a result ranked where it did.
type SearchMatchField string

const (
	MatchFieldTitle SearchMatchField = "title"
	MatchFieldBody  SearchMatchField = "body"
	MatchFieldTag   SearchMatchField = "tag"
)

// SearchHit is one ranked result: the note plus its normalized score in
// [0,1] and the fields that matched.
type SearchHit struct {
	Note   *Note              `json:"note"`
	Score  float64            `json:"score"`
	Fields []SearchMatchField `json:"fields"`
}

// RankSearchResults scores, orders and caps the candidate set the store's
// recall returned. Ordering is deterministic: higher score first, ties broken
// by note id ascending. A candidate whose fields carry no term match is
// dropped — the recall-agreement guard keeps accidental adapter matches from
// surfacing as results. The candidate slice itself is never modified.
func RankSearchResults(notes []*Note, q SearchQuery) []SearchHit {
	limit := q.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	hits := make([]SearchHit, 0, len(notes))
	if len(q.Terms) == 0 {
		// Filters-only search: recall already applied the filters; return
		// every candidate with a neutral score, deterministically by id.
		for _, n := range notes {
			hits = append(hits, SearchHit{Note: n, Score: 0, Fields: []SearchMatchField{}})
		}
		sort.Slice(hits, func(i, j int) bool {
			return hits[i].Note.ID < hits[j].Note.ID
		})
		if len(hits) > limit {
			hits = hits[:limit]
		}
		return hits
	}
	for _, n := range notes {
		score, fields := rankNote(n, q.Terms)
		if score <= 0 {
			continue
		}
		hits = append(hits, SearchHit{Note: n, Score: score, Fields: fields})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Note.ID < hits[j].Note.ID
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// rankNote scores one note for every term: each field a term hits adds that
// field's weight, fields are collected once, and the total is normalized by
// the best possible score (every term × every field).
func rankNote(n *Note, terms []string) (float64, []SearchMatchField) {
	titleWords := Tokenize(n.Title)
	bodyWords := Tokenize(n.Body)
	tagWords := Tokenize(strings.Join(n.Tags, " "))
	var score float64
	var fields []SearchMatchField
	for _, term := range terms {
		if hasPrefixWord(titleWords, term) {
			score += weightSearchTitle
			fields = appendUniqueField(fields, MatchFieldTitle)
		}
		if hasPrefixWord(bodyWords, term) {
			score += weightSearchBody
			fields = appendUniqueField(fields, MatchFieldBody)
		}
		if hasPrefixWord(tagWords, term) {
			score += weightSearchTag
			fields = appendUniqueField(fields, MatchFieldTag)
		}
	}
	if len(fields) == 0 {
		return 0, nil
	}
	max := float64(len(terms)) * (weightSearchTitle + weightSearchBody + weightSearchTag)
	return score / max, fields
}

// hasPrefixWord reports whether any word starts with term (prefix matching:
// "ship" finds "Shipping", case already normalized by Tokenize).
func hasPrefixWord(words []string, term string) bool {
	for _, w := range words {
		if strings.HasPrefix(w, term) {
			return true
		}
	}
	return false
}

func appendUniqueField(fields []SearchMatchField, f SearchMatchField) []SearchMatchField {
	for _, x := range fields {
		if x == f {
			return fields
		}
	}
	return append(fields, f)
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

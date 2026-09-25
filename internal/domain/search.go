package domain

import (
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
// for display; Terms drive both recall (store) and ranking (domain).
type SearchQuery struct {
	Raw   string
	Terms []string
	Types []NoteType // non-empty: only these note types may be returned
	Tag   string     // non-empty: exact tag filter
	Limit int        // 0 or negative = default cap
}

// ParseSearchQuery validates a human search request and normalizes it: an
// empty/whitespace-only query (or one with no usable tokens) is rejected with
// ErrInvalidSearchQuery; terms are lowercased, punctuation-free, unique
// tokens. Unknown note types are rejected exactly like note creation does.
func ParseSearchQuery(raw string, types []NoteType, tag string, limit int) (SearchQuery, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return SearchQuery{}, ErrInvalidSearchQuery
	}
	for _, t := range types {
		if !t.Valid() {
			return SearchQuery{}, ErrInvalidNoteType
		}
	}
	terms := uniqueStrings(Tokenize(trimmed))
	if len(terms) == 0 {
		return SearchQuery{}, ErrInvalidSearchQuery
	}
	if limit < 0 {
		limit = 0
	}
	return SearchQuery{Raw: trimmed, Terms: terms, Types: types, Tag: tag, Limit: limit}, nil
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

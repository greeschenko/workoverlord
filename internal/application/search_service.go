package application

import (
	"context"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// SearchService is the full-text search use case. It validates and normalizes
// the human query, asks the store for candidate notes (recall), and lets the
// pure domain ranker order and cap them. Entirely read-only: searching never
// writes state.
type SearchService struct {
	store repository.Store
}

// SearchInput is a search request before validation.
type SearchInput struct {
	Query     string
	Types     []domain.NoteType
	Tag       string
	Tags      []string
	Statuses  []domain.TaskStatus
	Privacies []domain.PrivacyScope
	Limit     int
}

// SearchResult is the derived projection returned to callers.
type SearchResult struct {
	Query string             `json:"query"`
	Hits  []domain.SearchHit `json:"hits"`
}

// Search runs the full pipeline: parse/validate → store recall → domain
// ranking. An empty or whitespace-only query fails with the
// ErrInvalidSearchQuery sentinel; unknown note types fail like note creation.
func (s *SearchService) Search(ctx context.Context, in SearchInput) (*SearchResult, error) {
	tags := append([]string{}, in.Tags...)
	if in.Tag != "" {
		tags = append(tags, in.Tag)
	}
	q, err := domain.ParseSearchQueryWithFilters(in.Query, domain.SearchFilter{
		Types:     in.Types,
		Tags:      tags,
		Statuses:  in.Statuses,
		Privacies: in.Privacies,
		Limit:     in.Limit,
	})
	if err != nil {
		return nil, err
	}
	cands, err := s.store.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	return &SearchResult{Query: q.Raw, Hits: domain.RankSearchResults(cands, q)}, nil
}

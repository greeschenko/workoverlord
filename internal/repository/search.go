package repository

import (
	"context"

	"workoverlord/internal/domain"
)

// SearchRepository is the recall engine behind full-text search. Which notes
// match the query terms is a storage concern (SQLite FTS5 vs an in-process
// scan); how results are ordered and capped is a domain rule
// (domain.RankSearchResults) applied by the application layer.
//
// Contract: only live (non-soft-deleted) notes are returned, the type and
// exact-tag filters from the query narrow the set before matching, all query
// terms must match as word prefixes in title/body/tags, and results are
// ordered deterministically (created_at asc, id asc) so ranking stays stable.
// The query's Limit is NOT applied here — capping happens in Ranking, because
// capping recall before ranking would cut the top-N short.
type SearchRepository interface {
	Search(ctx context.Context, q domain.SearchQuery) ([]*domain.Note, error)
}

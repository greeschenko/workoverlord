package repository

import (
	"context"

	"workoverlord/internal/domain"
)

// CanvasNodeRepository persists manual mind-map positions. Positions are
// user-owned state (unlike the scheduler's derived projections): a node can
// be dragged anywhere, and the free-form canvas stores exactly that. Nodes
// without a stored position get a deterministic client-side fallback; the
// read path never writes.
//
// Nodes are addressed by (kind, id) — a note and an attachment may share an
// id space. Upserts are idempotent and bulk (a drag of a selection is one
// write).
type CanvasNodeRepository interface {
	// UpsertCanvasNodes inserts or overwrites positions in one operation.
	// Each node must pass domain validation; invalid nodes fail the whole
	// batch with domain.ErrInvalidCanvasNode. Ordering is irrelevant.
	UpsertCanvasNodes(ctx context.Context, nodes []domain.CanvasNode) error
	// ListCanvasNodes returns every stored position, ordered by (kind, id)
	// for deterministic results. An empty store yields an empty, non-nil
	// slice.
	ListCanvasNodes(ctx context.Context) ([]domain.CanvasNode, error)
}

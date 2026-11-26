package application

import (
	"context"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// CanvasService owns manual mind-map positions. Positions are user state:
// the client may compute a deterministic fallback for nodes without one, but
// only an explicit drag or arrange command writes here — the read path never
// mutates.
type CanvasService struct {
	store repository.Store
	now   func() time.Time
}

// Upsert stores (or overwrites) positions in one write. The application
// stamps UpdatedAt; callers send coordinates only. Any invalid node rejects
// the whole batch before storage is touched.
func (s *CanvasService) Upsert(ctx context.Context, nodes []domain.CanvasNode) error {
	if len(nodes) == 0 {
		return nil
	}
	now := s.now()
	stamped := make([]domain.CanvasNode, len(nodes))
	copy(stamped, nodes)
	for i := range stamped {
		if err := stamped[i].Validate(); err != nil {
			return err
		}
		stamped[i].UpdatedAt = now
	}
	return s.store.UpsertCanvasNodes(ctx, stamped)
}

// List returns every stored position, ordered by (kind, id).
func (s *CanvasService) List(ctx context.Context) ([]domain.CanvasNode, error) {
	return s.store.ListCanvasNodes(ctx)
}

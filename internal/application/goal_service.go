package application

import (
	"context"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// GoalService answers "what should I do next for this goal?". It reuses the
// scheduler's immutable snapshot and lets the pure domain projection rank the
// goal's actionable descendants with the exact /now rule. A pure read:
// reading next actions never writes task state.
type GoalService struct {
	store repository.Store
	now   func() time.Time
}

// NextActionResult is the derived projection for one goal: the goal itself,
// its ranked actionable descendants (best next action first), and the
// excluded lineage tasks with their reasons.
type NextActionResult struct {
	Goal        *domain.Note   `json:"goal"`
	GeneratedAt time.Time      `json:"generated_at"`
	Candidates  []NowCandidate `json:"candidates"`
	Excluded    []NowExcluded  `json:"excluded"`
}

// Next computes the next-action projection for a goal. Guards: a missing goal
// → ErrNotFound, a soft-deleted goal → ErrNoteDeleted, a note that is not a
// goal → ErrNotGoal. The projection itself is derived (domain.RankNextActions)
// over the same snapshot the /now set ranks.
func (s *GoalService) Next(ctx context.Context, goalID string, limit int) (*NextActionResult, error) {
	goal, err := s.store.Get(ctx, goalID)
	if err != nil {
		return nil, err
	}
	snap, byID, rels, err := loadSchedulerSnapshot(ctx, s.store)
	if err != nil {
		return nil, err
	}
	outcome, err := domain.RankNextActions(domain.GoalSnapshot{
		Goal:  goal,
		Tasks: snap.Tasks,
		Rels:  rels,
	}, domain.RankOptions{Now: s.now(), Limit: limit})
	if err != nil {
		return nil, err
	}

	res := &NextActionResult{
		Goal:        goal,
		GeneratedAt: s.now(),
		Candidates:  make([]NowCandidate, 0, len(outcome.Candidates)),
		Excluded:    make([]NowExcluded, 0, len(outcome.Excluded)),
	}
	for _, c := range outcome.Candidates {
		res.Candidates = append(res.Candidates, NowCandidate{Note: byID[c.Task.ID], Score: c.Score, Reasons: c.Reasons})
	}
	for _, e := range outcome.Excluded {
		res.Excluded = append(res.Excluded, NowExcluded{Note: byID[e.Task.ID], Reason: e.Reason})
	}
	return res, nil
}

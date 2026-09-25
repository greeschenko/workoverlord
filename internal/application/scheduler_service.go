package application

import (
	"context"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// SchedulerService answers "what should I do now?". It builds a read-only
// snapshot from the store (notes + relations) and hands it to the pure domain
// scheduler, whose output is a derived projection: nothing here ever writes
// task state back to the store.
type SchedulerService struct {
	store repository.Store
	now   func() time.Time
}

// NowInput narrows the generated now set.
type NowInput struct {
	Limit            int
	ContextTags      []string
	AvailableMinutes int
}

// NowCandidate pairs a note with its ranking and reasons.
type NowCandidate struct {
	Note    *domain.Note    `json:"note"`
	Score   domain.Score    `json:"score"`
	Reasons []domain.Reason `json:"reasons"`
}

// NowExcluded explains why a task was filtered out.
type NowExcluded struct {
	Note   *domain.Note  `json:"note"`
	Reason domain.Reason `json:"reason"`
}

// NowResult is the capped, ranked, room for explanation projection.
type NowResult struct {
	Candidates  []NowCandidate `json:"candidates"`
	Excluded    []NowExcluded  `json:"excluded"`
	GeneratedAt time.Time      `json:"generated_at"`
}

// Now computes the now set. It is a pure read: the store is only queried, and
// the snapshot passed to the domain scheduler is immutable.
func (s *SchedulerService) Now(ctx context.Context, in NowInput) (*NowResult, error) {
	snap, byID, _, err := loadSchedulerSnapshot(ctx, s.store)
	if err != nil {
		return nil, err
	}
	cands, excluded := domain.RankTasks(snap, domain.RankOptions{
		Now:              s.now(),
		Limit:            in.Limit,
		ContextTags:      in.ContextTags,
		AvailableMinutes: in.AvailableMinutes,
	})

	res := &NowResult{
		Candidates:  make([]NowCandidate, 0, len(cands)),
		Excluded:    make([]NowExcluded, 0, len(excluded)),
		GeneratedAt: s.now(),
	}
	for _, c := range cands {
		res.Candidates = append(res.Candidates, NowCandidate{Note: byID[c.Task.ID], Score: c.Score, Reasons: c.Reasons})
	}
	for _, e := range excluded {
		res.Excluded = append(res.Excluded, NowExcluded{Note: byID[e.Task.ID], Reason: e.Reason})
	}
	return res, nil
}

const maxAncestorDepth = 6

// loadSchedulerSnapshot loads everything the scheduler projections read into
// one immutable snapshot: notes, relations, active instances and execution
// statistics. Both /now and the goal next-action projection (Stage 7) rank
// this exact data, so their answers are consistent. It is a pure read — the
// snapshot is thrown away and never written back.
func loadSchedulerSnapshot(ctx context.Context, store repository.Store) (domain.Snapshot, map[string]*domain.Note, []domain.Relation, error) {
	notes, err := store.List(ctx, repository.NoteFilter{})
	if err != nil {
		return domain.Snapshot{}, nil, nil, err
	}
	rels, err := store.ListAll(ctx)
	if err != nil {
		return domain.Snapshot{}, nil, nil, err
	}

	byID := make(map[string]*domain.Note, len(notes))
	tasks := make([]*domain.Note, 0, len(notes))
	for _, n := range notes {
		if n.IsDeleted() {
			continue
		}
		byID[n.ID] = n
		if n.Type == domain.NoteTypeTask && n.Task != nil {
			tasks = append(tasks, n)
		}
	}

	// open reports whether a note is an actionable, non-deleted task.
	open := func(id string) bool {
		n, ok := byID[id]
		if !ok || n.Task == nil {
			return false
		}
		return n.Task.Status == domain.TaskStatusPending || n.Task.Status == domain.TaskStatusInProgress
	}

	blockedBy := make(map[string][]string)
	unblocks := make(map[string]int)
	var derivesFrom, partOf []domain.Relation
	for _, r := range rels {
		switch r.Kind {
		case domain.RelationDependsOn:
			// FromID depends on ToID: ToID blocks FromID while open.
			if open(r.ToID) {
				blockedBy[r.FromID] = append(blockedBy[r.FromID], r.ToID)
			}
			// An open dependent is unblocked when ToID is done.
			if open(r.FromID) {
				unblocks[r.ToID]++
			}
		case domain.RelationDerivedFrom:
			derivesFrom = append(derivesFrom, r)
		case domain.RelationPartOf:
			partOf = append(partOf, r)
		}
	}

	goalRelevant := ancestorReachesGoal(tasks, derivesFrom, partOf, byID)

	// Recurring templates rank on their current occurrence: the earliest
	// non-terminal instance. Loading it here keeps the scheduler a pure read,
	// and the domain hard-filters templates whose occurrence is not actionable.
	activeInsts, err := store.ListActiveInstances(ctx)
	if err != nil {
		return domain.Snapshot{}, nil, nil, err
	}
	instsByNote := make(map[string][]*domain.TaskInstance)
	for _, inst := range activeInsts {
		instsByNote[inst.NoteID] = append(instsByNote[inst.NoteID], inst)
	}

	// Execution history feeds two scheduler inputs: observed effort (replaces
	// the template estimate for effort fit once real sessions exist) and the
	// deferral count (repeated deferral adds urgency). Pure read; this never
	// touches task state.
	stats, err := observedStats(ctx, store)
	if err != nil {
		return domain.Snapshot{}, nil, nil, err
	}

	snap := domain.Snapshot{Tasks: make([]domain.SchedulableTask, 0, len(tasks))}
	for _, n := range tasks {
		es := stats[n.ID]
		st := domain.SchedulableTask{
			ID:                    n.ID,
			Title:                 n.Title,
			Status:                n.Task.Status,
			Importance:            n.Task.Importance,
			EffortMin:             n.Task.EffortMin,
			DueAt:                 n.Task.DueAt,
			Tags:                  n.Tags,
			BlockedBy:             blockedBy[n.ID],
			Unblocks:              unblocks[n.ID],
			GoalRelevant:          goalRelevant[n.ID],
			Recurring:             n.Task.Recurrence != nil,
			HasActionableInstance: true, // one-off tasks always rank
			ObservedEffortMin:     es.ObservedEffortMin,
			DeferralCount:         es.DeferralCount,
		}
		if n.Task.Recurrence != nil {
			// The live instance carries the actionable occurrence, but the
			// template's OWN status gates the series: a closed template (done /
			// cancelled) is not_actionable regardless of open instances.
			if n.Task.Status == domain.TaskStatusPending || n.Task.Status == domain.TaskStatusInProgress {
				var current *domain.TaskInstance
				for _, inst := range instsByNote[n.ID] {
					if inst.Status == domain.TaskStatusPending || inst.Status == domain.TaskStatusInProgress {
						current = inst
						break
					}
				}
				if current == nil {
					st.HasActionableInstance = false
				} else {
					st.Status = current.Status
					st.DueAt = &current.DueAt
				}
			}
		}
		snap.Tasks = append(snap.Tasks, st)
	}
	return snap, byID, rels, nil
}

// ancestorReachesGoal marks a task goal-relevant when walking its
// derived_from / part_of lineage (depth-capped, cycle-safe via a visited
// set) reaches a note of type goal.
func ancestorReachesGoal(tasks []*domain.Note, derivesFrom, partOf []domain.Relation, byID map[string]*domain.Note) map[string]bool {
	parents := make(map[string][]string)
	add := func(rs []domain.Relation) {
		for _, r := range rs {
			parents[r.FromID] = append(parents[r.FromID], r.ToID)
		}
	}
	add(derivesFrom)
	add(partOf)

	out := make(map[string]bool)
	for _, t := range tasks {
		if reachesGoal(t.ID, parents, byID, make(map[string]bool), 0) {
			out[t.ID] = true
		}
	}
	return out
}

func reachesGoal(id string, parents map[string][]string, byID map[string]*domain.Note, seen map[string]bool, depth int) bool {
	if depth >= maxAncestorDepth || seen[id] {
		return false
	}
	seen[id] = true
	for _, p := range parents[id] {
		if n, ok := byID[p]; ok && n.Type == domain.NoteTypeGoal {
			return true
		}
		if reachesGoal(p, parents, byID, seen, depth+1) {
			return true
		}
	}
	return false
}

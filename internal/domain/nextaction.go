package domain

import "fmt"

// The next-action projection answers "now" one level up: given a goal, what
// is the next concrete action? Like the scheduler it is a pure function over
// a read-only snapshot — derived, never persisted, and it never writes task
// state on the read path.

// maxLineageDepth bounds the descendant walk. A lineage deeper than this is
// not a "next action" candidate; the scheduler's own goal-relevance walk uses
// the same bound so both projections agree on reachability.
const maxLineageDepth = 6

// GoalSnapshot is the read-only state the projection reads: the goal note
// itself, the scheduler's task projection (built by the application from the
// store exactly like /now builds it, so both projections rank identical
// data), and the full relation set for the lineage walk.
type GoalSnapshot struct {
	Goal  *Note
	Tasks []SchedulableTask
	Rels  []Relation
}

// NextActionOutcome is the derived projection: the goal's ranked actionable
// descendants (best next action first), the excluded lineage tasks with their
// reasons, and the goal id the projection was computed for.
type NextActionOutcome struct {
	GoalID     string
	Candidates []Candidate
	Excluded   []ExcludedNote
}

// GoalDescendants returns the set of note ids reachable from a goal going
// down its part_of / derived_from edges (children and everything below). The
// walk is depth-capped (lineage deeper than the scheduler's ancestor bound is
// not a "next action" candidate) and cycle-safe — the DAG invariant plus a
// visited set, so a crafted cycle can never hang it. It is purely structural:
// callers intersect the result with their task set.
func GoalDescendants(goalID string, rels []Relation) map[string]bool {
	children := make(map[string][]string)
	for _, r := range rels {
		if r.Kind == RelationPartOf || r.Kind == RelationDerivedFrom {
			children[r.ToID] = append(children[r.ToID], r.FromID)
		}
	}
	out := make(map[string]bool)
	seen := make(map[string]bool)
	stack := make([]struct {
		id    string
		depth int
	}, 0, len(children[goalID]))
	for _, c := range children[goalID] {
		stack = append(stack, struct {
			id    string
			depth int
		}{id: c, depth: 1})
	}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if cur.depth > maxLineageDepth || seen[cur.id] {
			continue
		}
		seen[cur.id] = true
		out[cur.id] = true
		for _, c := range children[cur.id] {
			stack = append(stack, struct {
				id    string
				depth int
			}{id: c, depth: cur.depth + 1})
		}
	}
	return out
}

// RankNextActions validates the goal and computes its next-action projection:
// the goal's descendants (via GoalDescendants) that are actionable tasks rank
// with the exact /now rule — RankTasks' hard filters run first (not
// actionable, blocked, no current instance), then its weighted scoring,
// capped by RankOptions.Limit. The projection is derived; the snapshot is
// never modified. Validation: a nil goal → ErrNotFound, a deleted goal →
// ErrNoteDeleted, a note that is not a goal → ErrNotGoal.
func RankNextActions(snap GoalSnapshot, opts RankOptions) (NextActionOutcome, error) {
	if snap.Goal == nil {
		return NextActionOutcome{}, fmt.Errorf("%w: goal", ErrNotFound)
	}
	if snap.Goal.IsDeleted() {
		return NextActionOutcome{}, fmt.Errorf("%w: %s", ErrNoteDeleted, snap.Goal.ID)
	}
	if snap.Goal.Type != NoteTypeGoal {
		return NextActionOutcome{}, fmt.Errorf("%w: %s has type %s", ErrNotGoal, snap.Goal.ID, snap.Goal.Type)
	}
	descendants := GoalDescendants(snap.Goal.ID, snap.Rels)
	members := make([]SchedulableTask, 0, len(snap.Tasks))
	for _, t := range snap.Tasks {
		if descendants[t.ID] {
			members = append(members, t)
		}
	}
	cands, excluded := RankTasks(Snapshot{Tasks: members}, opts)
	return NextActionOutcome{GoalID: snap.Goal.ID, Candidates: cands, Excluded: excluded}, nil
}

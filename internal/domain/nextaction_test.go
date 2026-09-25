package domain

import (
	"errors"
	"testing"
	"time"
)

func mkSched(id string, status TaskStatus, importance int) SchedulableTask {
	return SchedulableTask{
		ID:                    id,
		Title:                 "Task " + id,
		Status:                status,
		Importance:            importance,
		HasActionableInstance: true,
	}
}

func candIDs(out NextActionOutcome) []string {
	ids := make([]string, 0, len(out.Candidates))
	for _, c := range out.Candidates {
		ids = append(ids, c.Task.ID)
	}
	return ids
}

func excludeReasons(out NextActionOutcome) map[string]Reason {
	m := make(map[string]Reason)
	for _, e := range out.Excluded {
		m[e.Task.ID] = e.Reason
	}
	return m
}

func fixedClock() time.Time { return time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC) }

func TestGoalDescendants(t *testing.T) {
	rels := []Relation{
		{FromID: "plan", ToID: "goal", Kind: RelationDerivedFrom},
		{FromID: "t1", ToID: "plan", Kind: RelationDerivedFrom},
		{FromID: "t2", ToID: "goal", Kind: RelationPartOf},
		{FromID: "out", ToID: "other", Kind: RelationPartOf},
	}
	got := GoalDescendants("goal", rels)
	for _, id := range []string{"plan", "t1", "t2"} {
		if !got[id] {
			t.Fatalf("goal lineage must reach %s, got %v", id, got)
		}
	}
	for _, id := range []string{"goal", "out"} {
		if got[id] {
			t.Fatalf("%s must not be a descendant of the goal, got %v", id, got)
		}
	}
}

func TestGoalDescendantsCycleSafe(t *testing.T) {
	// part_of is a DAG by invariant, but a crafted cycle must never hang the
	// walk: the visited set terminates it.
	rels := []Relation{
		{FromID: "g2", ToID: "goal", Kind: RelationPartOf},
		{FromID: "a", ToID: "g2", Kind: RelationPartOf},
		{FromID: "b", ToID: "a", Kind: RelationPartOf},
		{FromID: "g2", ToID: "b", Kind: RelationPartOf}, // cycle g2 -> a -> b -> g2
	}
	got := GoalDescendants("goal", rels)
	for _, id := range []string{"g2", "a", "b"} {
		if !got[id] {
			t.Fatalf("cycle member %s must still be reached, got %v", id, got)
		}
	}
}

func TestGoalDescendantsDepthCapped(t *testing.T) {
	// Chain goal <- d1 <- d2 <- ... : cap excludes the hop beyond the bound.
	var rels []Relation
	prev := "goal"
	for i := 1; i <= 8; i++ {
		id := mkID(i)
		rels = append(rels, Relation{FromID: id, ToID: prev, Kind: RelationPartOf})
		prev = id
	}
	got := GoalDescendants("goal", rels)
	for i := 1; i <= 6; i++ {
		if !got[mkID(i)] {
			t.Fatalf("depth %d must be within the cap, got %v", i, got)
		}
	}
	if got[mkID(7)] {
		t.Fatalf("depth %d must be beyond the cap, got %v", 7, got)
	}
}

func mkID(i int) string {
	return "d" + string(rune('0'+i))
}

func TestRankNextActionsGoalValidation(t *testing.T) {
	now := fixedClock()
	if _, err := RankNextActions(GoalSnapshot{}, RankOptions{Now: now}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nil goal: expected ErrNotFound, got %v", err)
	}

	del, _ := NewNote("g", NoteTypeGoal, "Goal")
	del.SoftDelete(now)
	if _, err := RankNextActions(GoalSnapshot{Goal: del}, RankOptions{Now: now}); !errors.Is(err, ErrNoteDeleted) {
		t.Fatalf("deleted goal: expected ErrNoteDeleted, got %v", err)
	}

	task, _ := NewNote("t", NoteTypeTask, "Task")
	if _, err := RankNextActions(GoalSnapshot{Goal: task}, RankOptions{Now: now}); !errors.Is(err, ErrNotGoal) {
		t.Fatalf("task goal: expected ErrNotGoal, got %v", err)
	}
}

func TestRankNextActionsRanksGoalDescendants(t *testing.T) {
	goal, _ := NewNote("goal", NoteTypeGoal, "Learn Go")
	snap := GoalSnapshot{
		Goal: goal,
		Tasks: []SchedulableTask{
			mkSched("t2", TaskStatusPending, 3),
			mkSched("unrelated", TaskStatusPending, 5),
			mkSched("t1", TaskStatusPending, 5),
		},
		Rels: []Relation{
			{FromID: "plan", ToID: "goal", Kind: RelationDerivedFrom},
			{FromID: "t1", ToID: "plan", Kind: RelationDerivedFrom},
			{FromID: "t2", ToID: "goal", Kind: RelationPartOf},
			{FromID: "unrelated", ToID: "other", Kind: RelationDerivedFrom},
		},
	}
	out, err := RankNextActions(snap, RankOptions{Now: fixedClock()})
	if err != nil {
		t.Fatalf("rank: %v", err)
	}
	if out.GoalID != "goal" {
		t.Fatalf("outcome must echo the goal id, got %q", out.GoalID)
	}
	if got := candIDs(out); !sliceEqual(got, []string{"t1", "t2"}) {
		t.Fatalf("only goal descendants may rank, sorted by the now rule: got %v", got)
	}
	for _, c := range out.Candidates {
		if len(c.Reasons) == 0 {
			t.Fatalf("every candidate must carry a reason: %+v", c)
		}
	}
}

func TestRankNextActionsExcludesNonActionableDescendants(t *testing.T) {
	goal, _ := NewNote("goal", NoteTypeGoal, "Ship")
	blocked := mkSched("blocked", TaskStatusPending, 5)
	blocked.BlockedBy = []string{"dep"}
	done := mkSched("done", TaskStatusDone, 5)
	rec := mkSched("rec", TaskStatusPending, 5)
	rec.Recurring = true
	rec.HasActionableInstance = false
	snap := GoalSnapshot{
		Goal:  goal,
		Tasks: []SchedulableTask{blocked, done, rec, mkSched("active", TaskStatusPending, 1)},
		Rels: []Relation{
			{FromID: "blocked", ToID: "goal", Kind: RelationPartOf},
			{FromID: "done", ToID: "goal", Kind: RelationPartOf},
			{FromID: "rec", ToID: "goal", Kind: RelationPartOf},
			{FromID: "active", ToID: "goal", Kind: RelationPartOf},
		},
	}
	out, err := RankNextActions(snap, RankOptions{Now: fixedClock()})
	if err != nil {
		t.Fatalf("rank: %v", err)
	}
	if got := candIDs(out); !sliceEqual(got, []string{"active"}) {
		t.Fatalf("only the actionable descendant may rank, got %v", got)
	}
	reasons := excludeReasons(out)
	if reasons["done"] != ReasonNotActionable {
		t.Fatalf("done must be excluded as not_actionable, got %v", reasons)
	}
	if reasons["blocked"] != ReasonBlocked {
		t.Fatalf("blocked must be excluded as blocked, got %v", reasons)
	}
	if reasons["rec"] != ReasonNoCurrentInstance {
		t.Fatalf("recurring template without an instance must be excluded, got %v", reasons)
	}
}

func TestRankNextActionsNoActionableDescendant(t *testing.T) {
	// Goal with only non-actionable descendants: empty projection, no error.
	goal, _ := NewNote("goal", NoteTypeGoal, "Done road")
	out, err := RankNextActions(GoalSnapshot{
		Goal:  goal,
		Tasks: []SchedulableTask{mkSched("done", TaskStatusDone, 5)},
		Rels:  []Relation{{FromID: "done", ToID: "goal", Kind: RelationPartOf}},
	}, RankOptions{Now: fixedClock()})
	if err != nil {
		t.Fatalf("rank: %v", err)
	}
	if out.Candidates == nil || len(out.Candidates) != 0 {
		t.Fatalf("no actionable descendant must be a non-nil empty projection, got %#v", out.Candidates)
	}

	// Goal with no descendants at all.
	orphan, _ := NewNote("orphan", NoteTypeGoal, "Empty")
	out, err = RankNextActions(GoalSnapshot{Goal: orphan}, RankOptions{Now: fixedClock()})
	if err != nil {
		t.Fatalf("rank: %v", err)
	}
	if len(out.Candidates) != 0 || len(out.Excluded) != 0 {
		t.Fatalf("orphan goal must project nothing, got %v/%v", out.Candidates, out.Excluded)
	}
}

func TestRankNextActionsCap(t *testing.T) {
	goal, _ := NewNote("goal", NoteTypeGoal, "Many")
	var tasks []SchedulableTask
	var rels []Relation
	for _, id := range []string{"c1", "c2", "c3", "c4", "c5"} {
		tasks = append(tasks, mkSched(id, TaskStatusPending, 5))
		rels = append(rels, Relation{FromID: id, ToID: "goal", Kind: RelationPartOf})
	}
	snap := GoalSnapshot{Goal: goal, Tasks: tasks, Rels: rels}

	out, err := RankNextActions(snap, RankOptions{Now: fixedClock(), Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Candidates) != 2 {
		t.Fatalf("limit 2 must cap the projection, got %d", len(out.Candidates))
	}
	out, err = RankNextActions(snap, RankOptions{Now: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Candidates) != 5 {
		t.Fatalf("limit 0 must default to the full default cap, got %d", len(out.Candidates))
	}
}

func sliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

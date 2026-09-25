package domain

import (
	"reflect"
	"testing"
	"time"
)

func taskView(id string, importance int) SchedulableTask {
	return SchedulableTask{ID: id, Status: TaskStatusPending, Importance: importance}
}

func due(hoursFromNow time.Duration) *time.Time {
	t := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC).Add(hoursFromNow)
	return &t
}

func alwaysNow() time.Time { return time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC) }

func approx(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 1e-9
}

func hasReason(c Candidate, r Reason) bool {
	for _, have := range c.Reasons {
		if have == r {
			return true
		}
	}
	return false
}

func TestRankTasksRecurringWithoutOpenInstanceExcluded(t *testing.T) {
	rec := taskView("rec", 5)
	rec.Recurring = true
	rec.HasActionableInstance = false
	oneoff := taskView("one", 1)
	snap := Snapshot{Tasks: []SchedulableTask{rec, oneoff}}

	cands, excluded := RankTasks(snap, RankOptions{Now: alwaysNow()})
	if len(cands) != 1 || cands[0].Task.ID != "one" {
		t.Fatalf("only the one-off task may rank, got %v", ids(cands))
	}
	ex := excluded[0]
	if ex.Task.ID != "rec" || ex.Reason != ReasonNoCurrentInstance {
		t.Fatalf("recurring template without an open occurrence must be excluded with no_current_instance, got %+v", ex)
	}
}

func TestRankTasksRecurringWithInstanceRanksOnItsOccurrence(t *testing.T) {
	rec := taskView("rec", 3)
	rec.Recurring = true
	rec.HasActionableInstance = true
	rec.Status = TaskStatusInProgress // the current instance's state
	due := time.Date(2026, 9, 26, 9, 0, 0, 0, time.UTC)
	rec.DueAt = &due
	snap := Snapshot{Tasks: []SchedulableTask{rec}}

	cands, excluded := RankTasks(snap, RankOptions{Now: alwaysNow(), AvailableMinutes: 60})
	if len(excluded) != 0 {
		t.Fatalf("no exclusions expected: %v", excluded)
	}
	if len(cands) != 1 || cands[0].Task.ID != "rec" {
		t.Fatalf("recurring task with an open occurrence must rank: %v", ids(cands))
	}
	if !cands[0].Task.DueAt.Equal(due) || cands[0].Task.Status != TaskStatusInProgress {
		t.Fatalf("candidate must carry the instance's due/status: %+v", cands[0].Task)
	}
}

func TestRankTasksByImportance(t *testing.T) {
	snap := Snapshot{
		Tasks: []SchedulableTask{
			taskView("low", 1),
			taskView("high", 5),
		},
	}
	cands, excluded := RankTasks(snap, RankOptions{Now: alwaysNow()})
	if len(excluded) != 0 {
		t.Fatalf("no exclusions expected, got %v", excluded)
	}
	if len(cands) != 2 || cands[0].Task.ID != "high" {
		t.Fatalf("high-importance task must rank first: %v", ids(cands))
	}
	if !hasReason(cands[0], ReasonHighImportance) {
		t.Fatalf("expected high_importance reason, got %v", cands[0].Reasons)
	}
	if !approx(cands[0].Score.Total, 0.3) {
		t.Fatalf("expected total 0.3 (importance 1.0 * 0.3), got %f", cands[0].Score.Total)
	}
}

func TestRankTasksOverdueFirst(t *testing.T) {
	now := alwaysNow()
	overdue := taskView("overdue", 3)
	overdue.DueAt = due(-2 * time.Hour)
	nodue := taskView("nodue", 3)
	snap := Snapshot{Tasks: []SchedulableTask{nodue, overdue}}

	cands, _ := RankTasks(snap, RankOptions{Now: now})
	if cands[0].Task.ID != "overdue" {
		t.Fatalf("overdue task must rank first: %v", ids(cands))
	}
	if !hasReason(cands[0], ReasonOverdue) {
		t.Fatalf("expected overdue reason, got %v", cands[0].Reasons)
	}
	if !approx(cands[0].Score.Urgency, 1.0) {
		t.Fatalf("overdue urgency must be 1.0, got %f", cands[0].Score.Urgency)
	}
	if !approx(cands[1].Score.Urgency, 0.0) {
		t.Fatalf("task without a deadline must have 0 urgency, got %f", cands[1].Score.Urgency)
	}
}

func TestRankTasksNearDeadline(t *testing.T) {
	soon := taskView("soon", 3)
	soon.DueAt = due(24 * time.Hour) // 1 day away, inside the 7-day horizon
	later := taskView("later", 3)
	later.DueAt = due(10 * 24 * time.Hour) // beyond the horizon: no urgency signal

	cands, _ := RankTasks(Snapshot{Tasks: []SchedulableTask{later, soon}}, RankOptions{Now: alwaysNow()})
	if cands[0].Task.ID != "soon" {
		t.Fatalf("near-deadline task must rank first: %v", ids(cands))
	}
	if !hasReason(cands[0], ReasonNearDeadline) {
		t.Fatalf("expected near_deadline reason, got %v", cands[0].Reasons)
	}
	if !approx(cands[0].Score.Urgency, 1-24.0/168.0) {
		t.Fatalf("urgency must be linear inside the horizon, got %f", cands[0].Score.Urgency)
	}
	if !approx(cands[1].Score.Urgency, 0.0) {
		t.Fatalf("task beyond the horizon must have 0 urgency, got %f", cands[1].Score.Urgency)
	}
}

func TestRankTasksBlockedFiltered(t *testing.T) {
	blocked := taskView("blocked", 5)
	blocked.BlockedBy = []string{"dep"}
	open := taskView("open", 1)

	cands, excluded := RankTasks(Snapshot{Tasks: []SchedulableTask{blocked, open}}, RankOptions{Now: alwaysNow()})
	if len(cands) != 1 || cands[0].Task.ID != "open" {
		t.Fatalf("blocked task must be excluded: %v", ids(cands))
	}
	if len(excluded) != 1 || excluded[0].Task.ID != "blocked" || excluded[0].Reason != ReasonBlocked {
		t.Fatalf("expected blocked exclusion, got %v", excluded)
	}

	// A completed dependency is no longer a blocker.
	blocked.BlockedBy = nil
	cands, _ = RankTasks(Snapshot{Tasks: []SchedulableTask{blocked, open}}, RankOptions{Now: alwaysNow()})
	if len(cands) != 2 {
		t.Fatalf("task with no open blockers must be a candidate: %v", ids(cands))
	}
}

func TestRankTasksContextFilter(t *testing.T) {
	work := taskView("work", 3)
	work.Tags = []string{"work", "backend"}
	personal := taskView("personal", 5)
	personal.Tags = []string{"personal"}
	untagged := taskView("untagged", 5)

	cands, excluded := RankTasks(Snapshot{Tasks: []SchedulableTask{work, personal, untagged}},
		RankOptions{Now: alwaysNow(), ContextTags: []string{"work"}})
	if len(cands) != 1 || cands[0].Task.ID != "work" {
		t.Fatalf("only the context-matching task may be a candidate: %v", ids(cands))
	}
	if len(excluded) != 2 {
		t.Fatalf("two tasks must be excluded, got %v", excluded)
	}
	for _, e := range excluded {
		if e.Reason != ReasonWrongContext {
			t.Fatalf("expected wrong_context exclusion, got %v", e)
		}
	}
}

func TestRankTasksExcludesDoneAndCancelled(t *testing.T) {
	done := taskView("done", 5)
	done.Status = TaskStatusDone
	cancelled := taskView("cancelled", 5)
	cancelled.Status = TaskStatusCancelled
	active := taskView("active", 1)
	inprog := taskView("inprog", 1)
	inprog.Status = TaskStatusInProgress

	cands, excluded := RankTasks(Snapshot{Tasks: []SchedulableTask{done, cancelled, active, inprog}},
		RankOptions{Now: alwaysNow()})
	if len(cands) != 2 {
		t.Fatalf("active and in-progress tasks must be candidates: %v", ids(cands))
	}
	if len(excluded) != 2 {
		t.Fatalf("done and cancelled must be excluded: %v", excluded)
	}
	for _, e := range excluded {
		if e.Reason != ReasonNotActionable {
			t.Fatalf("expected not_actionable exclusion, got %v", e)
		}
	}
}

func TestRankTasksUnblocksScoring(t *testing.T) {
	a := taskView("a", 3)
	a.Unblocks = 2
	b := taskView("b", 3)

	cands, _ := RankTasks(Snapshot{Tasks: []SchedulableTask{b, a}}, RankOptions{Now: alwaysNow()})
	if cands[0].Task.ID != "a" {
		t.Fatalf("task that unblocks others must rank higher: %v", ids(cands))
	}
	if !hasReason(cands[0], ReasonUnblocks) {
		t.Fatalf("expected unblocks reason, got %v", cands[0].Reasons)
	}
	if !approx(cands[0].Score.Unblocks, 2.0/3.0) {
		t.Fatalf("unblocks score must normalize by a cap of 3, got %f", cands[0].Score.Unblocks)
	}
}

func TestRankTasksGoalRelevance(t *testing.T) {
	goal := taskView("goal", 3)
	goal.GoalRelevant = true
	other := taskView("other", 3)

	cands, _ := RankTasks(Snapshot{Tasks: []SchedulableTask{other, goal}}, RankOptions{Now: alwaysNow()})
	if cands[0].Task.ID != "goal" {
		t.Fatalf("goal-relevant task must rank first: %v", ids(cands))
	}
	if !hasReason(cands[0], ReasonGoalRelevance) {
		t.Fatalf("expected goal_relevance reason, got %v", cands[0].Reasons)
	}
}

func TestRankTasksEffortFit(t *testing.T) {
	fits := taskView("fits", 3)
	fits.EffortMin = 30
	overruns := taskView("overruns", 3)
	overruns.EffortMin = 240

	cands, _ := RankTasks(Snapshot{Tasks: []SchedulableTask{overruns, fits}},
		RankOptions{Now: alwaysNow(), AvailableMinutes: 60})
	if cands[0].Task.ID != "fits" {
		t.Fatalf("task fitting the window must rank higher: %v", ids(cands))
	}
	if !hasReason(cands[0], ReasonEffortFit) {
		t.Fatalf("expected effort_fit reason, got %v", cands[0].Reasons)
	}
	if !approx(cands[0].Score.EffortFit, 1.0) {
		t.Fatalf("fits score must be 1.0, got %f", cands[0].Score.EffortFit)
	}
	if !approx(cands[1].Score.EffortFit, 60.0/240.0) {
		t.Fatalf("overrun task must score by window/effort ratio, got %f", cands[1].Score.EffortFit)
	}
}

func TestRankTasksEffortUnknown(t *testing.T) {
	unknown := taskView("unknown", 3) // EffortMin 0 = unknown
	cands, _ := RankTasks(Snapshot{Tasks: []SchedulableTask{unknown}},
		RankOptions{Now: alwaysNow(), AvailableMinutes: 60})
	if !approx(cands[0].Score.EffortFit, 0.0) {
		t.Fatalf("unknown effort must score 0, got %f", cands[0].Score.EffortFit)
	}
}

func TestRankTasksLimitCapsNowSet(t *testing.T) {
	snap := Snapshot{Tasks: []SchedulableTask{
		taskView("a", 5), taskView("b", 4), taskView("c", 3), taskView("d", 2),
	}}
	cands, _ := RankTasks(snap, RankOptions{Now: alwaysNow(), Limit: 2})
	if len(cands) != 2 || cands[0].Task.ID != "a" || cands[1].Task.ID != "b" {
		t.Fatalf("limit must return the top-2: %v", ids(cands))
	}
}

func TestRankTasksDeterministicTieBreak(t *testing.T) {
	snap := Snapshot{Tasks: []SchedulableTask{taskView("b", 3), taskView("a", 3)}}
	opts := RankOptions{Now: alwaysNow()}
	first, _ := RankTasks(snap, opts)
	second, _ := RankTasks(snap, opts)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("ranking must be deterministic: %v vs %v", ids(first), ids(second))
	}
	if first[0].Task.ID != "a" || first[1].Task.ID != "b" {
		t.Fatalf("ties must break by id ascending: %v", ids(first))
	}
}

func TestRankTasksEveryCandidateCarriesAReason(t *testing.T) {
	cands, _ := RankTasks(Snapshot{Tasks: []SchedulableTask{
		taskView("silent", 3), // no deadline, no tags, no signals
	}}, RankOptions{Now: alwaysNow(), AvailableMinutes: 0})
	if len(cands) != 1 {
		t.Fatalf("a signal-free task must still be a candidate, got %d", len(cands))
	}
	if len(cands[0].Reasons) == 0 {
		t.Fatalf("every candidate must carry at least one reason")
	}
	if !hasReason(cands[0], ReasonFallback) {
		t.Fatalf("expected fallback reason, got %v", cands[0].Reasons)
	}
}

func TestRankTasksCustomWeights(t *testing.T) {
	goal := taskView("goal", 1)
	goal.GoalRelevant = true
	urgent := taskView("urgent", 5)
	urgent.DueAt = due(-time.Hour)

	opts := RankOptions{Now: alwaysNow(), Weights: &Weights{GoalRelevance: 1}}
	cands, _ := RankTasks(Snapshot{Tasks: []SchedulableTask{urgent, goal}}, opts)
	if cands[0].Task.ID != "goal" {
		t.Fatalf("custom weights must override defaults: %v", ids(cands))
	}
	if !approx(cands[0].Score.Total, 1.0) {
		t.Fatalf("goal-only weighting must yield total 1.0, got %f", cands[0].Score.Total)
	}
}

func TestDefaultWeightsSumToOne(t *testing.T) {
	w := DefaultWeights()
	if total := w.Importance + w.Urgency + w.Unblocks + w.GoalRelevance + w.EffortFit; !approx(total, 1.0) {
		t.Fatalf("default weights must sum to 1.0, got %f", total)
	}
}

func TestRankTasksEmptySnapshot(t *testing.T) {
	cands, excluded := RankTasks(Snapshot{}, RankOptions{Now: alwaysNow()})
	if cands == nil || len(cands) != 0 {
		t.Fatalf("empty snapshot must yield a non-nil empty candidate list")
	}
	if excluded == nil || len(excluded) != 0 {
		t.Fatalf("empty snapshot must yield a non-nil empty exclusion list")
	}
}

func ids(cs []Candidate) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Task.ID)
	}
	return out
}

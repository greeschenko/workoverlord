package application

import (
	"context"
	"reflect"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

func seedTask(store repository.Store, id string, importance int, status domain.TaskStatus, effort int, tags []string, due *time.Time) *domain.Note {
	n, _ := domain.NewNote(id, domain.NoteTypeTask, "Task "+id)
	n.Task = &domain.TaskAttributes{Status: status, Importance: importance, EffortMin: effort, DueAt: due}
	n.SetTags(tags)
	if err := store.Create(context.Background(), n); err != nil {
		panic(err)
	}
	return n
}

func TestNowRanksByImportance(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "low", 1, domain.TaskStatusPending, 0, nil, nil)
	seedTask(store, "high", 5, domain.TaskStatusPending, 0, nil, nil)

	res, err := svc.Scheduler.Now(ctx, NowInput{})
	if err != nil {
		t.Fatalf("now: %v", err)
	}
	if len(res.Candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(res.Candidates))
	}
	if res.Candidates[0].Note.ID != "high" {
		t.Fatalf("high-importance task must rank first: %v", res.Candidates[0].Note.ID)
	}
	if !reflect.DeepEqual(res.Candidates[0].Reasons, []domain.Reason{domain.ReasonHighImportance}) {
		t.Fatalf("expected high_importance reason, got %v", res.Candidates[0].Reasons)
	}
}

func TestNowExcludesDoneAndCancelled(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "done", 5, domain.TaskStatusDone, 0, nil, nil)
	seedTask(store, "cancel", 5, domain.TaskStatusCancelled, 0, nil, nil)
	seedTask(store, "active", 1, domain.TaskStatusPending, 0, nil, nil)

	res, _ := svc.Scheduler.Now(ctx, NowInput{})
	if len(res.Candidates) != 1 || res.Candidates[0].Note.ID != "active" {
		t.Fatalf("only the pending task may be a candidate, got %d", len(res.Candidates))
	}
	if len(res.Excluded) != 2 {
		t.Fatalf("done+cancelled must be excluded, got %d", len(res.Excluded))
	}
	for _, e := range res.Excluded {
		if e.Reason != domain.ReasonNotActionable {
			t.Fatalf("expected not_actionable, got %v", e.Reason)
		}
	}
}

func TestNowBlockedByOpenDependency(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	dep := seedTask(store, "dep", 3, domain.TaskStatusPending, 0, nil, nil)
	blocked := seedTask(store, "blocked", 5, domain.TaskStatusPending, 0, nil, nil)
	if err := svc.Graph.AddRelation(ctx, blocked.ID, dep.ID, domain.RelationDependsOn); err != nil {
		t.Fatal(err)
	}

	res, _ := svc.Scheduler.Now(ctx, NowInput{})
	if len(res.Candidates) != 1 || res.Candidates[0].Note.ID != "dep" {
		t.Fatalf("blocked task must be excluded: %v", res.Candidates)
	}
	if len(res.Excluded) != 1 || res.Excluded[0].Note.ID != "blocked" || res.Excluded[0].Reason != domain.ReasonBlocked {
		t.Fatalf("expected blocked exclusion, got %v", res.Excluded)
	}

	// Completing the dependency unblocks the task.
	dep.Task.Status = domain.TaskStatusDone
	if err := store.Update(ctx, dep); err != nil {
		t.Fatal(err)
	}
	res2, _ := svc.Scheduler.Now(ctx, NowInput{})
	for _, c := range res2.Candidates {
		if c.Note.ID == "blocked" {
			return
		}
	}
	t.Fatalf("completed dependency must unblock the task: %v", res2.Candidates)
}

func TestNowUnblocksScoring(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	a := seedTask(store, "a", 3, domain.TaskStatusPending, 0, nil, nil)
	_ = seedTask(store, "b", 3, domain.TaskStatusPending, 0, nil, nil)
	c := seedTask(store, "c", 3, domain.TaskStatusPending, 0, nil, nil)
	d := seedTask(store, "d", 3, domain.TaskStatusPending, 0, nil, nil)
	if err := svc.Graph.AddRelation(ctx, c.ID, a.ID, domain.RelationDependsOn); err != nil {
		t.Fatal(err)
	}
	if err := svc.Graph.AddRelation(ctx, d.ID, a.ID, domain.RelationDependsOn); err != nil {
		t.Fatal(err)
	}

	res, _ := svc.Scheduler.Now(ctx, NowInput{})
	if len(res.Candidates) < 2 || res.Candidates[0].Note.ID != "a" {
		t.Fatalf("task unblocking others must rank first: %v", idsOfNowC(res.Candidates))
	}
	if !hasNowReason(res.Candidates[0], domain.ReasonUnblocks) {
		t.Fatalf("expected unblocks reason, got %v", res.Candidates[0].Reasons)
	}
}

func TestNowGoalRelevanceViaDerivedFrom(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	goal := seedNote(store, "goal", domain.NoteTypeGoal, "Goal")
	plan := seedNote(store, "plan", domain.NoteTypePlan, "Plan")
	seedTask(store, "task", 3, domain.TaskStatusPending, 0, nil, nil)
	seedTask(store, "other", 3, domain.TaskStatusPending, 0, nil, nil)
	if err := svc.Graph.AddRelation(ctx, plan.ID, goal.ID, domain.RelationDerivedFrom); err != nil {
		t.Fatal(err)
	}
	if err := svc.Graph.AddRelation(ctx, "task", plan.ID, domain.RelationDerivedFrom); err != nil {
		t.Fatal(err)
	}

	res, _ := svc.Scheduler.Now(ctx, NowInput{})
	if res.Candidates[0].Note.ID != "task" {
		t.Fatalf("goal-derived task must rank first: %v", idsOfNowC(res.Candidates))
	}
	if !hasNowReason(res.Candidates[0], domain.ReasonGoalRelevance) {
		t.Fatalf("expected goal_relevance reason, got %v", res.Candidates[0].Reasons)
	}
}

func TestNowGoalRelevanceViaPartOf(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	goal := seedNote(store, "goal", domain.NoteTypeGoal, "Goal")
	seedTask(store, "kid", 3, domain.TaskStatusPending, 0, nil, nil)
	seedTask(store, "other", 3, domain.TaskStatusPending, 0, nil, nil)
	if err := svc.Graph.AddRelation(ctx, "kid", goal.ID, domain.RelationPartOf); err != nil {
		t.Fatal(err)
	}

	res, _ := svc.Scheduler.Now(ctx, NowInput{})
	if res.Candidates[0].Note.ID != "kid" {
		t.Fatalf("task under a goal must rank first: %v", idsOfNowC(res.Candidates))
	}
	if !hasNowReason(res.Candidates[0], domain.ReasonGoalRelevance) {
		t.Fatalf("expected goal_relevance reason, got %v", res.Candidates[0].Reasons)
	}
}

func TestNowRespectsLimit(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	for i, imp := range []int{5, 4, 3, 2, 1} {
		seedTask(store, string(rune('a'+i)), imp, domain.TaskStatusPending, 0, nil, nil)
	}
	res, _ := svc.Scheduler.Now(ctx, NowInput{Limit: 2})
	if len(res.Candidates) != 2 {
		t.Fatalf("limit must cap the now set, got %d", len(res.Candidates))
	}
}

func TestNowContextTags(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "work", 5, domain.TaskStatusPending, 0, []string{"work", "backend"}, nil)
	seedTask(store, "personal", 5, domain.TaskStatusPending, 0, []string{"personal"}, nil)

	res, _ := svc.Scheduler.Now(ctx, NowInput{ContextTags: []string{"work"}})
	if len(res.Candidates) != 1 || res.Candidates[0].Note.ID != "work" {
		t.Fatalf("context filter must leave only the matching task: %v", idsOfNowC(res.Candidates))
	}
	if len(res.Excluded) != 1 || res.Excluded[0].Reason != domain.ReasonWrongContext {
		t.Fatalf("expected wrong_context exclusion, got %v", res.Excluded)
	}
}

func TestNowEffortFit(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "fits", 3, domain.TaskStatusPending, 30, nil, nil)
	seedTask(store, "big", 3, domain.TaskStatusPending, 240, nil, nil)

	res, _ := svc.Scheduler.Now(ctx, NowInput{AvailableMinutes: 60})
	if res.Candidates[0].Note.ID != "fits" {
		t.Fatalf("task fitting the window must rank first: %v", idsOfNowC(res.Candidates))
	}
	if !hasNowReason(res.Candidates[0], domain.ReasonEffortFit) {
		t.Fatalf("expected effort_fit reason, got %v", res.Candidates[0].Reasons)
	}
}

func TestNowEmpty(t *testing.T) {
	svc, _ := newApp(t)
	res, err := svc.Scheduler.Now(context.Background(), NowInput{})
	if err != nil {
		t.Fatalf("now: %v", err)
	}
	if res.Candidates == nil || len(res.Candidates) != 0 {
		t.Fatalf("empty store must yield a non-nil empty candidate list")
	}
	if res.Excluded == nil || len(res.Excluded) != 0 {
		t.Fatalf("empty store must yield a non-nil empty exclusion list")
	}
	if res.GeneratedAt.IsZero() {
		t.Fatalf("generated_at must be set")
	}
}

func TestNowIgnoresDeletedTask(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	del := seedTask(store, "del", 5, domain.TaskStatusPending, 0, nil, nil)
	seedTask(store, "active", 1, domain.TaskStatusPending, 0, nil, nil)
	if err := store.SoftDelete(ctx, del.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	res, _ := svc.Scheduler.Now(ctx, NowInput{})
	if len(res.Candidates) != 1 || res.Candidates[0].Note.ID != "active" {
		t.Fatalf("deleted task must not be a candidate: %v", idsOfNowC(res.Candidates))
	}
}

func TestNowNeverPersists(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "a", 5, domain.TaskStatusPending, 0, nil, nil)
	beforeNotes, _ := store.List(ctx, repository.NoteFilter{})
	beforeRels, _ := store.ListAll(ctx)

	if _, err := svc.Scheduler.Now(ctx, NowInput{}); err != nil {
		t.Fatal(err)
	}
	afterNotes, _ := store.List(ctx, repository.NoteFilter{})
	afterRels, _ := store.ListAll(ctx)

	if !reflect.DeepEqual(beforeNotes, afterNotes) {
		t.Fatalf("scheduler must not mutate notes (derived projection)")
	}
	if !reflect.DeepEqual(beforeRels, afterRels) {
		t.Fatalf("scheduler must not mutate relations (derived projection)")
	}
}

func hasNowReason(c NowCandidate, r domain.Reason) bool {
	for _, have := range c.Reasons {
		if have == r {
			return true
		}
	}
	return false
}

func idsOfNowC(cs []NowCandidate) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Note.ID)
	}
	return out
}

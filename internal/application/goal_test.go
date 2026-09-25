package application

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

func seedGoal(store repository.Store, id string) *domain.Note {
	return seedNote(store, id, domain.NoteTypeGoal, "Goal "+id)
}

func TestGoalNextRejectsMissingGoal(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	if _, err := svc.Goals.Next(ctx, "missing", 0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestGoalNextRejectsDeletedGoal(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	g := seedGoal(store, "goal")
	if err := svc.Notes.SoftDeleteNote(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Goals.Next(ctx, g.ID, 0); !errors.Is(err, domain.ErrNoteDeleted) {
		t.Fatalf("expected ErrNoteDeleted, got %v", err)
	}
}

func TestGoalNextRejectsNonGoal(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	task := seedTask(store, "t", 3, domain.TaskStatusPending, 0, nil, nil)
	if _, err := svc.Goals.Next(ctx, task.ID, 0); !errors.Is(err, domain.ErrNotGoal) {
		t.Fatalf("expected ErrNotGoal, got %v", err)
	}
}

func TestGoalNextRanksActionableDescendants(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	goal := seedGoal(store, "goal")
	plan := seedNote(store, "plan", domain.NoteTypePlan, "Plan")
	t1 := seedTask(store, "t1", 5, domain.TaskStatusPending, 0, nil, nil)
	t2 := seedTask(store, "t2", 3, domain.TaskStatusPending, 0, nil, nil)
	_ = seedTask(store, "un", 5, domain.TaskStatusPending, 0, nil, nil)
	for _, r := range []struct {
		from, to string
		kind     domain.RelationKind
	}{
		{plan.ID, goal.ID, domain.RelationDerivedFrom},
		{t1.ID, plan.ID, domain.RelationDerivedFrom},
		{t2.ID, goal.ID, domain.RelationPartOf},
	} {
		if err := svc.Graph.AddRelation(ctx, r.from, r.to, r.kind); err != nil {
			t.Fatalf("rel %s %s %s: %v", r.from, r.kind, r.to, err)
		}
	}

	res, err := svc.Goals.Next(ctx, goal.ID, 0)
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	if res.Goal.ID != goal.ID {
		t.Fatalf("result must carry the goal, got %+v", res.Goal)
	}
	if !reflect.DeepEqual(idsOfNowC(res.Candidates), []string{"t1", "t2"}) {
		t.Fatalf("only the goal's descendants may rank (highest first), got %v", idsOfNowC(res.Candidates))
	}
	for _, c := range res.Candidates {
		if len(c.Reasons) == 0 {
			t.Fatalf("every candidate must carry a reason: %+v", c)
		}
	}
}

func TestGoalNextExposesExclusionsAndSkipsDeleted(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	goal := seedGoal(store, "goal")
	dep := seedTask(store, "dep", 5, domain.TaskStatusPending, 0, nil, nil)
	active := seedTask(store, "active", 1, domain.TaskStatusPending, 0, nil, nil)
	done := seedTask(store, "done", 5, domain.TaskStatusDone, 0, nil, nil)
	blocked := seedTask(store, "blocked", 5, domain.TaskStatusPending, 0, nil, nil)
	deleted := seedTask(store, "deleted", 5, domain.TaskStatusPending, 0, nil, nil)
	for _, r := range []struct {
		from, to string
		kind     domain.RelationKind
	}{
		{active.ID, goal.ID, domain.RelationPartOf},
		{done.ID, goal.ID, domain.RelationPartOf},
		{blocked.ID, goal.ID, domain.RelationPartOf},
		{deleted.ID, goal.ID, domain.RelationPartOf},
		{blocked.ID, dep.ID, domain.RelationDependsOn},
	} {
		if err := svc.Graph.AddRelation(ctx, r.from, r.to, r.kind); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.Notes.SoftDeleteNote(ctx, deleted.ID); err != nil {
		t.Fatal(err)
	}

	res, err := svc.Goals.Next(ctx, goal.ID, 0)
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	if !reflect.DeepEqual(idsOfNowC(res.Candidates), []string{"active"}) {
		t.Fatalf("only the actionable, live descendant may rank, got %v", idsOfNowC(res.Candidates))
	}
	reasons := make(map[string]domain.Reason)
	for _, e := range res.Excluded {
		reasons[e.Note.ID] = e.Reason
	}
	if reasons["done"] != domain.ReasonNotActionable {
		t.Fatalf("done must be excluded as not_actionable, got %v", reasons)
	}
	if reasons["blocked"] != domain.ReasonBlocked {
		t.Fatalf("blocked must be excluded as blocked, got %v", reasons)
	}
	for _, e := range res.Excluded {
		if e.Note.ID == "deleted" {
			t.Fatalf("soft-deleted descendants must never appear, got %v", res.Excluded)
		}
	}
}

func TestGoalNextNeverWrites(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	goal := seedGoal(store, "goal")
	seedTask(store, "t", 5, domain.TaskStatusPending, 0, nil, nil)
	if err := svc.Graph.AddRelation(ctx, "t", goal.ID, domain.RelationPartOf); err != nil {
		t.Fatal(err)
	}

	before, err := store.List(ctx, repository.NoteFilter{})
	if err != nil {
		t.Fatal(err)
	}
	relsBefore, err := store.ListAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Goals.Next(ctx, goal.ID, 0); err != nil {
		t.Fatal(err)
	}
	after, err := store.List(ctx, repository.NoteFilter{})
	if err != nil {
		t.Fatal(err)
	}
	relsAfter, err := store.ListAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("reading next actions wrote notes: before %+v after %+v", before, after)
	}
	if !reflect.DeepEqual(relsBefore, relsAfter) {
		t.Fatalf("reading next actions wrote relations: %v", relsAfter)
	}
}

func TestGoalNextRespectsLimit(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	goal := seedGoal(store, "goal")
	for i, imp := range []int{5, 4, 3} {
		id := string(rune('a' + i))
		task := seedTask(store, id, imp, domain.TaskStatusPending, 0, nil, nil)
		if err := svc.Graph.AddRelation(ctx, task.ID, goal.ID, domain.RelationPartOf); err != nil {
			t.Fatal(err)
		}
	}
	res, err := svc.Goals.Next(ctx, goal.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 2 || res.Candidates[0].Note.ID != "a" {
		t.Fatalf("limit must cap to the best next actions, got %v", idsOfNowC(res.Candidates))
	}
}

package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/storage/memory"
)

// fixedNow freezes the materialization window and instance timestamps for
// deterministic assertions.
var fixedNow = time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)

func newAppFrozen(t *testing.T) *Services {
	t.Helper()
	svc := New(memory.New(), memory.NewBlobStore(), WithClock(func() time.Time { return fixedNow }))
	return svc
}

func recTask(t *testing.T, svc *Services, due time.Time, r *domain.Recurrence) *domain.Note {
	t.Helper()
	n, err := svc.Notes.CreateNote(context.Background(), CreateNoteInput{
		Type:  domain.NoteTypeTask,
		Title: "Recurring",
		Task: &domain.TaskAttributes{
			Status:     domain.TaskStatusPending,
			Importance: 3,
			DueAt:      &due,
			Recurrence: r,
		},
	})
	if err != nil {
		t.Fatalf("create recurring task: %v", err)
	}
	return n
}

// With the frozen clock (Sep 25) and a 14-day horizon, a weekly series
// anchored Sep 21 (Mon) materializes Sep 21, Sep 28 and Oct 5.
func TestCreateRecurringTaskMaterializesInstances(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n := recTask(t, svc, due, &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1})

	insts, err := svc.Instances.List(context.Background(), n.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(insts) != 3 {
		t.Fatalf("expected 3 occurrences in the horizon, got %d", len(insts))
	}
	for _, in := range insts {
		if in.NoteID != n.ID || in.Status != domain.TaskStatusPending {
			t.Fatalf("bad instance: %+v", in)
		}
	}
	if !insts[0].DueAt.Equal(due) {
		t.Fatalf("first instance must be the anchor, got %v", insts[0].DueAt)
	}
}

func TestRecurringTaskWithoutDueRejected(t *testing.T) {
	svc := newAppFrozen(t)
	_, err := svc.Notes.CreateNote(context.Background(), CreateNoteInput{
		Type:  domain.NoteTypeTask,
		Title: "No anchor",
		Task: &domain.TaskAttributes{
			Status:     domain.TaskStatusPending,
			Importance: 3,
			Recurrence: &domain.Recurrence{Frequency: domain.FrequencyDaily, Interval: 1},
		},
	})
	if !errors.Is(err, domain.ErrInvalidTask) {
		t.Fatalf("a recurring task needs a due anchor, got %v", err)
	}
}

func TestCompleteCurrentInstanceMaterializesNext(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n := recTask(t, svc, due, &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1})

	insts, _ := svc.Instances.List(context.Background(), n.ID)
	current := insts[0] // Sep 21
	done, err := svc.Instances.Complete(context.Background(), current.ID)
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if done.Status != domain.TaskStatusDone {
		t.Fatalf("instance must be done after complete, got %+v", done)
	}

	after, _ := svc.Instances.List(context.Background(), n.ID)
	open := 0
	for _, in := range after {
		if !in.IsTerminal() {
			open++
		}
	}
	// Sep 28 and Oct 5 remain: the series always has an actionable next step.
	if open != 2 {
		t.Fatalf("completing an occurrence must keep the series alive, got %+v", after)
	}
}

func TestCompleteOneOffLastInstance(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n, err := svc.Notes.CreateNote(context.Background(), CreateNoteInput{
		Type: domain.NoteTypeTask, Title: "One-off",
		Task: &domain.TaskAttributes{Status: domain.TaskStatusPending, Importance: 3, DueAt: &due},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// One-off = exactly one copy.
	created, err := svc.Instances.Materialize(context.Background(), n.ID, 0)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(created) != 1 {
		t.Fatalf("one-off must yield a single copy, got %d", len(created))
	}
	if _, err := svc.Instances.Complete(context.Background(), created[0].ID); err != nil {
		t.Fatalf("complete: %v", err)
	}
	// Materializing again after completion yields nothing (the copy exists
	// and no recurrence keeps the series alive).
	again, err := svc.Instances.Materialize(context.Background(), n.ID, 0)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("re-materializing a completed one-off must be a no-op, got %v", again)
	}
}

func TestMaterializeIsIdempotent(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n := recTask(t, svc, due, &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1})

	first, _ := svc.Instances.Materialize(context.Background(), n.ID, 0)
	if len(first) != 0 {
		t.Fatalf("instances were already created on create; rematerializing must yield nothing, got %v", first)
	}
}

func TestUpdateRecurrenceResyncsInstances(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n := recTask(t, svc, due, &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1})

	// Change the rule: weekly -> daily. Old live occurrences are cancelled and
	// the new schedule is materialized (Jan 1 anchor of the daily series is
	// outside any window, but the rule swap itself is what we assert).
	newDue := time.Date(2026, 9, 24, 9, 0, 0, 0, time.UTC)
	_, err := svc.Notes.UpdateNote(context.Background(), n.ID, UpdateNoteInput{
		Task: &domain.TaskAttributes{
			DueAt:      &newDue,
			Recurrence: &domain.Recurrence{Frequency: domain.FrequencyDaily, Interval: 1},
		},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	insts, _ := svc.Instances.List(context.Background(), n.ID)
	cancelledOld := 0
	openNew := 0
	for _, in := range insts {
		if in.Status == domain.TaskStatusCancelled {
			cancelledOld++
		}
		if !in.IsTerminal() {
			openNew++
		}
	}
	if cancelledOld != 0 {
		t.Fatalf("stale live instances must be dropped, not cancelled (terminal history stays), got %+v", insts)
	}
	// Daily from Sep 24 within [Sep 25-1d, Sep 25+14d] = [Sep 24, Oct 9]. The
	// anchor occurrence (Sep 24 09:00) sits before the back-window start
	// (Sep 24 12:00) and is skipped, so Sep 25..Oct 9 materializes: 15 open.
	if openNew != 15 {
		t.Fatalf("the new daily series must be materialized, got %d open (%+v)", openNew, insts)
	}
}

func TestInstanceUpdateStatusAndOverride(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n := recTask(t, svc, due, &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1})
	insts, _ := svc.Instances.List(context.Background(), n.ID)
	id := insts[0].ID

	st := domain.TaskStatusInProgress
	override := true
	got, err := svc.Instances.Update(context.Background(), id, &st, &override)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if got.Status != domain.TaskStatusInProgress || !got.Override {
		t.Fatalf("update not applied: %+v", got)
	}

	// Terminal immutability via the service: complete, then try to reopen.
	if _, err := svc.Instances.Complete(context.Background(), id); err != nil {
		t.Fatalf("complete: %v", err)
	}
	pending := domain.TaskStatusPending
	if _, err := svc.Instances.Update(context.Background(), id, &pending, nil); !errors.Is(err, domain.ErrInstanceTerminal) {
		t.Fatalf("terminal instance must reject an open status, got %v", err)
	}
}

func TestInstanceOpsOnNonTaskNoteRejected(t *testing.T) {
	svc := newAppFrozen(t)
	n, err := svc.Notes.CreateNote(context.Background(), CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Info"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Instances.Materialize(context.Background(), n.ID, 0); !errors.Is(err, domain.ErrInvalidInstance) {
		t.Fatalf("materializing a non-task note must be rejected, got %v", err)
	}
	if _, err := svc.Instances.List(context.Background(), n.ID); err != nil {
		t.Fatalf("listing instances of an info note should be fine (empty), got %v", err)
	}
}

func TestInstanceOpsOnDeletedNoteRejected(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n := recTask(t, svc, due, &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1})
	_ = svc.Notes.SoftDeleteNote(context.Background(), n.ID)

	if _, err := svc.Instances.List(context.Background(), n.ID); !errors.Is(err, domain.ErrNoteDeleted) {
		t.Fatalf("listing instances of a deleted note must fail, got %v", err)
	}
}

func TestNowExcludesClosedRecurringTemplate(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n := recTask(t, svc, due, &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1})

	// Closing the series (template done) applies to the template's own state:
	// the open instances no longer rank, even though they exist.
	st := domain.TaskStatusDone
	if _, err := svc.Notes.UpdateNote(context.Background(), n.ID, UpdateNoteInput{Task: &domain.TaskAttributes{Status: st}}); err != nil {
		t.Fatalf("close series: %v", err)
	}

	res, err := svc.Scheduler.Now(context.Background(), NowInput{})
	if err != nil {
		t.Fatalf("now: %v", err)
	}
	if len(res.Candidates) != 0 || len(res.Excluded) != 1 {
		t.Fatalf("expected only an excluded closed template, got %d candidates (%v)", len(res.Candidates), res.Candidates)
	}
	if res.Excluded[0].Note.ID != n.ID || res.Excluded[0].Reason != domain.ReasonNotActionable {
		t.Fatalf("closed template must be not_actionable, got %+v", res.Excluded[0])
	}
}

func TestNowRanksRecurringOnCurrentInstance(t *testing.T) {
	svc := newAppFrozen(t)
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	n := recTask(t, svc, due, &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1})
	// One-off task that must rank below the recurring one (same importance,
	// but the recurring candidate is overdue: its anchor is before now).
	_, _ = svc.Notes.CreateNote(context.Background(), CreateNoteInput{
		Type: domain.NoteTypeTask, Title: "One-off",
		Task: &domain.TaskAttributes{Status: domain.TaskStatusPending, Importance: 3},
	})

	res, err := svc.Scheduler.Now(context.Background(), NowInput{})
	if err != nil {
		t.Fatalf("now: %v", err)
	}
	if len(res.Candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d (%v)", len(res.Candidates), res.Candidates)
	}
	// The recurring task must candidate on its earliest pending occurrence.
	first := res.Candidates[0]
	if first.Note.ID != n.ID {
		t.Fatalf("overdue recurring occurrence must rank first, got %s", first.Note.ID)
	}
	for _, e := range res.Excluded {
		t.Fatalf("no exclusions expected, got %v", e)
	}
}

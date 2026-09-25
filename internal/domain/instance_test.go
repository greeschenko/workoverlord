package domain

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func mustInstance(t *testing.T, id, noteID string, due time.Time) *TaskInstance {
	t.Helper()
	in, err := NewTaskInstance(id, noteID, due)
	if err != nil {
		t.Fatalf("new task instance: %v", err)
	}
	return in
}

func TestNewTaskInstanceDefaultsPending(t *testing.T) {
	due := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	in, err := NewTaskInstance("i1", "n1", due)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if in.ID != "i1" || in.NoteID != "n1" {
		t.Fatalf("ids not applied: %+v", in)
	}
	if !in.DueAt.Equal(due) {
		t.Fatalf("due applied: got %v want %v", in.DueAt, due)
	}
	if in.Status != TaskStatusPending || in.Override {
		t.Fatalf("new instances must be pending and non-overridden: %+v", in)
	}
}

func TestNewTaskInstanceRequiresFields(t *testing.T) {
	due := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		id     string
		noteID string
		due    time.Time
	}{
		{"empty id", "", "n1", due},
		{"empty note id", "i1", "", due},
		{"zero due", "i1", "n1", time.Time{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := NewTaskInstance(c.id, c.noteID, c.due); !errors.Is(err, ErrInvalidInstance) {
				t.Fatalf("expected ErrInvalidInstance, got %v", err)
			}
		})
	}
}

func TestInstanceValidate(t *testing.T) {
	in := mustInstance(t, "i1", "n1", time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC))
	if err := in.Validate(); err != nil {
		t.Fatalf("valid instance must validate, got %v", err)
	}
	bad := *in
	bad.Status = TaskStatus("halfway")
	if err := bad.Validate(); !errors.Is(err, ErrInvalidTaskStatus) {
		t.Fatalf("bogus status must be rejected, got %v", err)
	}
}

func TestInstanceSetStatusTransitions(t *testing.T) {
	in := mustInstance(t, "i1", "n1", time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC))
	now := time.Now().UTC()

	if err := in.SetStatus(TaskStatusInProgress, now); err != nil {
		t.Fatalf("pending -> in_progress: %v", err)
	}
	if err := in.SetStatus(TaskStatusDone, now); err != nil {
		t.Fatalf("in_progress -> done: %v", err)
	}
	if !in.IsTerminal() {
		t.Fatalf("done must be terminal: %+v", in)
	}
	if err := in.SetStatus(TaskStatus("halfway"), now); !errors.Is(err, ErrInvalidTaskStatus) {
		t.Fatalf("bogus status must fail, got %v", err)
	}
}

func TestInstanceTerminalImmutability(t *testing.T) {
	in := mustInstance(t, "i1", "n1", time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC))
	now := time.Now().UTC()

	if err := in.Complete(now); err != nil {
		t.Fatalf("complete: %v", err)
	}
	// Same-status no-op stays allowed.
	if err := in.Complete(now); err != nil {
		t.Fatalf("re-complete same status must be a no-op, got %v", err)
	}
	if err := in.Cancel(now); !errors.Is(err, ErrInstanceTerminal) {
		t.Fatalf("terminal instance must reject cancel, got %v", err)
	}
}

func TestInstanceOverride(t *testing.T) {
	in := mustInstance(t, "i1", "n1", time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC))
	now := time.Now().UTC()
	in.SetOverride(true, now)
	if !in.Override {
		t.Fatalf("override flag must be persisted: %+v", in)
	}
}

// --- Materialization: the recurrence/occurrence schedule rule ---

func TestMaterializeOneOff(t *testing.T) {
	due := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	tpl := InstanceTemplate{NoteID: "n1", DueAt: &due}
	opts := MaterializeOptions{Now: time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC), Horizon: 7 * 24 * time.Hour}

	got, err := Materialize(tpl, opts)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(got) != 1 || !got[0].Equal(due) {
		t.Fatalf("one-off = one copy at the due anchor, got %v", got)
	}
}

func TestMaterializeOneOffExistingCopy(t *testing.T) {
	due := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	tpl := InstanceTemplate{NoteID: "n1", DueAt: &due}
	opts := MaterializeOptions{
		Now:      time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC),
		Horizon:  7 * 24 * time.Hour,
		Existing: []TaskInstance{{NoteID: "n1", DueAt: due, Status: TaskStatusPending}},
	}
	got, err := Materialize(tpl, opts)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("a one-off task has exactly one copy; got %v", got)
	}
}

func TestMaterializeOneOffWithoutAnchor(t *testing.T) {
	tpl := InstanceTemplate{NoteID: "n1"} // no due, no recurrence
	got, err := Materialize(tpl, MaterializeOptions{Now: time.Now().UTC()})
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("no anchor -> no instances, got %v", got)
	}
}

func TestMaterializeRecurringWithinHorizon(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	anchor := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC) // a Monday
	tpl := InstanceTemplate{
		NoteID:     "n1",
		DueAt:      &anchor,
		Recurrence: &Recurrence{Frequency: FrequencyWeekly, Interval: 1},
	}
	opts := MaterializeOptions{Now: now, Horizon: 7 * 24 * time.Hour}

	got, err := Materialize(tpl, opts)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	// Window [now-7d, now+7d] = [Sep 17, Oct 1]. Occurrences: Sep 21 (k=0),
	// Sep 28 (k=1); Oct 5 is beyond the horizon.
	want := []time.Time{
		time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 28, 9, 0, 0, 0, time.UTC),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestMaterializeRecurringCatchesMissedOccurrence(t *testing.T) {
	// Anchored 10 days ago: the immediate previous occurrence (7 days ago) is
	// still actionable (overdue) and must be materialized.
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	anchor := now.Add(-10 * 24 * time.Hour)
	tpl := InstanceTemplate{
		NoteID:     "n1",
		DueAt:      &anchor,
		Recurrence: &Recurrence{Frequency: FrequencyWeekly, Interval: 1},
	}
	got, err := Materialize(tpl, MaterializeOptions{Now: now, Horizon: 7 * 24 * time.Hour})
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	want := []time.Time{
		now.Add(-3 * 24 * time.Hour), // the missed occurrence (anchor + 7d)
		now.Add(4 * 24 * time.Hour),  // the next one
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestMaterializeIdempotent(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	anchor := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	tpl := InstanceTemplate{
		NoteID:     "n1",
		DueAt:      &anchor,
		Recurrence: &Recurrence{Frequency: FrequencyWeekly, Interval: 1},
	}
	opts := MaterializeOptions{Now: now, Horizon: 7 * 24 * time.Hour}

	first, err := Materialize(tpl, opts)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("expected 2 occurrences, got %v", first)
	}
	existing := make([]TaskInstance, 0, len(first))
	for _, due := range first {
		existing = append(existing, TaskInstance{NoteID: "n1", DueAt: due, Status: TaskStatusPending})
	}
	second, err := Materialize(tpl, MaterializeOptions{Now: now, Horizon: 7 * 24 * time.Hour, Existing: existing})
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("materialization must be idempotent, got %v", second)
	}
}

func TestMaterializeRespectsOverride(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	anchor := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	tpl := InstanceTemplate{
		NoteID:     "n1",
		DueAt:      &anchor,
		Recurrence: &Recurrence{Frequency: FrequencyWeekly, Interval: 1},
	}
	sep28 := time.Date(2026, 9, 28, 9, 0, 0, 0, time.UTC)
	opts := MaterializeOptions{
		Now:      now,
		Horizon:  7 * 24 * time.Hour,
		Existing: []TaskInstance{{NoteID: "n1", DueAt: sep28, Status: TaskStatusPending, Override: true}},
	}
	got, err := Materialize(tpl, opts)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	// The Sep 28 slot is occupied by the overridden instance: only Sep 21.
	want := []time.Time{time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestMaterializeInterval(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	anchor := time.Date(2026, 9, 7, 9, 0, 0, 0, time.UTC)
	tpl := InstanceTemplate{
		NoteID:     "n1",
		DueAt:      &anchor,
		Recurrence: &Recurrence{Frequency: FrequencyWeekly, Interval: 2},
	}
	got, err := Materialize(tpl, MaterializeOptions{Now: now, Horizon: 21 * 24 * time.Hour})
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	// Every 14 days: Sep 7 (in window? window start = now-14d = Sep 10 -> skipped),
	// Sep 21 (k=1), Oct 5 (k=2; within now+21d = Oct 15).
	want := []time.Time{
		time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestMaterializeMonthly(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	anchor := time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC)
	tpl := InstanceTemplate{
		NoteID:     "n1",
		DueAt:      &anchor,
		Recurrence: &Recurrence{Frequency: FrequencyMonthly, Interval: 1},
	}
	got, err := Materialize(tpl, MaterializeOptions{Now: now, Horizon: 92 * 24 * time.Hour})
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	// Window [Jun 2, Sep 1]. Month-end clamping: May 31, Jun 30, Jul 31,
	// Aug 31; Sep 30 is beyond the horizon.
	want := []time.Time{
		time.Date(2026, 5, 31, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 30, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 7, 31, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestMaterializeRejectsInvalidRecurrence(t *testing.T) {
	tpl := InstanceTemplate{
		NoteID:     "n1",
		Recurrence: &Recurrence{Frequency: Frequency("fortnightly"), Interval: 1},
	}
	if _, err := Materialize(tpl, MaterializeOptions{Now: time.Now().UTC()}); !errors.Is(err, ErrInvalidRecurrence) {
		t.Fatalf("expected ErrInvalidRecurrence, got %v", err)
	}
}

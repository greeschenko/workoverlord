package domain

import (
	"testing"
	"time"
)

func reminderDue(base time.Time, d time.Duration) *time.Time {
	t := base.Add(d)
	return &t
}

func TestDueRemindersFiltersAndOrders(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	base := now
	snap := Snapshot{Tasks: []SchedulableTask{
		{ID: "done", Title: "Done", Status: TaskStatusDone, DueAt: reminderDue(base, -time.Hour), Importance: 5},
		{ID: "cancel", Title: "Cancelled", Status: TaskStatusCancelled, DueAt: reminderDue(base, -time.Hour), Importance: 5},
		{ID: "nodue", Title: "No due", Status: TaskStatusPending, Importance: 3},
		{ID: "beyond", Title: "Beyond", Status: TaskStatusPending, DueAt: reminderDue(base, 25*time.Hour), Importance: 3},
		{ID: "recurring-none", Title: "Recurring idle", Status: TaskStatusPending, DueAt: reminderDue(base, 10*time.Minute), Recurring: true, HasActionableInstance: false, Importance: 3},
		{ID: "edge", Title: "Edge", Status: TaskStatusPending, DueAt: reminderDue(base, 24*time.Hour), Importance: 2},
		{ID: "soon", Title: "Soon", Status: TaskStatusInProgress, DueAt: reminderDue(base, 30*time.Minute), Tags: []string{"work"}, Importance: 4},
		{ID: "blocked", Title: "Blocked", Status: TaskStatusPending, DueAt: reminderDue(base, 10*time.Minute), BlockedBy: []string{"x"}, Importance: 3},
		{ID: "recurring-live", Title: "Recurring live", Status: TaskStatusPending, DueAt: reminderDue(base, -10*time.Minute), Recurring: true, HasActionableInstance: true, Importance: 3},
		{ID: "overdue", Title: "Overdue", Status: TaskStatusPending, DueAt: reminderDue(base, -2*time.Hour), Importance: 5},
		{ID: "overdue-b", Title: "Overdue B", Status: TaskStatusPending, DueAt: reminderDue(base, -2*time.Hour), Importance: 1},
	}}

	got := DueReminders(snap, ReminderOptions{Now: now, Within: 24 * time.Hour})
	wantIDs := []string{"overdue", "overdue-b", "recurring-live", "blocked", "soon", "edge"}
	if len(got) != len(wantIDs) {
		t.Fatalf("reminders: %+v", got)
	}
	for i, id := range wantIDs {
		if got[i].NoteID != id {
			t.Fatalf("order[%d]: got %s want %s (%+v)", i, got[i].NoteID, id, got)
		}
		if got[i].Key == "" {
			t.Fatalf("reminder missing key: %+v", got[i])
		}
	}
	if !got[0].Overdue || got[0].MinutesUntilDue != -120 {
		t.Fatalf("overdue reminder: %+v", got[0])
	}
	if got[1].Key == got[0].Key {
		t.Fatalf("distinct reminders need distinct keys: %+v", got)
	}
	if !got[2].Overdue || got[2].MinutesUntilDue != -10 {
		t.Fatalf("recurring occurrence reminder: %+v", got[2])
	}
	if !got[3].Blocked || got[3].MinutesUntilDue != 10 {
		t.Fatalf("blocked reminder: %+v", got[3])
	}
	if got[4].Overdue || got[4].MinutesUntilDue != 30 || got[4].Status != TaskStatusInProgress || len(got[4].Tags) != 1 {
		t.Fatalf("upcoming reminder: %+v", got[4])
	}
	if got[5].Overdue || got[5].MinutesUntilDue != 1440 {
		t.Fatalf("edge reminder: %+v", got[5])
	}
	// Tags are copied, not aliased to the snapshot.
	got[4].Tags[0] = "mutated"
	if snap.Tasks[6].Tags[0] != "work" {
		t.Fatalf("snapshot mutated through reminder tags")
	}
}

func TestDueRemindersDefaultsAndEmpty(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	empty := DueReminders(Snapshot{}, ReminderOptions{Now: now})
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty reminders must be a non-nil empty slice: %#v", empty)
	}
	snap := Snapshot{Tasks: []SchedulableTask{
		{ID: "in", Title: "In", Status: TaskStatusPending, DueAt: reminderDue(now, 23*time.Hour), Importance: 3},
		{ID: "out", Title: "Out", Status: TaskStatusPending, DueAt: reminderDue(now, 25*time.Hour), Importance: 3},
	}}
	got := DueReminders(snap, ReminderOptions{Now: now, Within: 0})
	if len(got) != 1 || got[0].NoteID != "in" {
		t.Fatalf("default horizon must be 24h: %+v", got)
	}
}

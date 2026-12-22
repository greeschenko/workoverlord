package application

import (
	"context"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/storage/memory"
)

func TestRemindersProjection(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	store := memory.New()
	svc := New(store, memory.NewBlobStore(), WithClock(func() time.Time { return now }))
	ctx := context.Background()
	due := func(d time.Duration) *time.Time {
		t := now.Add(d)
		return &t
	}
	seedTask(store, "late", 4, domain.TaskStatusPending, 10, []string{"ops"}, due(-30*time.Minute))
	seedTask(store, "soon", 3, domain.TaskStatusInProgress, 10, nil, due(20*time.Minute))
	seedTask(store, "hour2", 2, domain.TaskStatusPending, 10, nil, due(2*time.Hour))
	seedTask(store, "tomorrow", 2, domain.TaskStatusPending, 10, nil, due(30*time.Hour))
	seedTask(store, "done", 5, domain.TaskStatusDone, 10, nil, due(-time.Hour))

	res, err := svc.Scheduler.Reminders(ctx, ReminderInput{})
	if err != nil {
		t.Fatalf("reminders: %v", err)
	}
	if res.WithinMinutes != 1440 || !res.GeneratedAt.Equal(now) {
		t.Fatalf("metadata: %+v", res)
	}
	if len(res.Reminders) != 3 {
		t.Fatalf("default 24h reminders: %+v", res.Reminders)
	}
	if res.Reminders[0].NoteID != "late" || !res.Reminders[0].Overdue || res.Reminders[0].MinutesUntilDue != -30 {
		t.Fatalf("late reminder: %+v", res.Reminders[0])
	}
	if res.Reminders[1].NoteID != "soon" || res.Reminders[2].NoteID != "hour2" {
		t.Fatalf("order: %+v", res.Reminders)
	}

	narrow, err := svc.Scheduler.Reminders(ctx, ReminderInput{WithinMinutes: 60})
	if err != nil {
		t.Fatal(err)
	}
	if narrow.WithinMinutes != 60 || len(narrow.Reminders) != 2 {
		t.Fatalf("60m window: %+v", narrow)
	}
	if narrow.Reminders[1].NoteID != "soon" {
		t.Fatalf("60m window order: %+v", narrow.Reminders)
	}

	// No due tasks must return a non-nil empty slice (JSON [] not null).
	emptyStore := memory.New()
	emptySvc := New(emptyStore, memory.NewBlobStore(), WithClock(func() time.Time { return now }))
	empty, err := emptySvc.Scheduler.Reminders(ctx, ReminderInput{})
	if err != nil || empty.Reminders == nil || len(empty.Reminders) != 0 {
		t.Fatalf("empty reminders: %+v err=%v", empty, err)
	}
}

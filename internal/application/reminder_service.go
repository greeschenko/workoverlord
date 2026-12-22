package application

import (
	"context"
	"time"

	"workoverlord/internal/domain"
)

const defaultReminderWithinMinutes = 24 * 60

// ReminderInput narrows the derived reminder projection. Zero means the
// default 24-hour horizon.
type ReminderInput struct {
	WithinMinutes int
}

// ReminderResult is the derived reminder projection plus its deterministic
// metadata. Nothing here is persisted.
type ReminderResult struct {
	GeneratedAt   time.Time         `json:"generated_at"`
	WithinMinutes int               `json:"within_minutes"`
	Reminders     []domain.Reminder `json:"reminders"`
}

// Reminders computes due and upcoming task reminders from the same read-only
// scheduler snapshot used by /now, so recurring templates resolve to their
// active occurrence and blocked/done/cancelled states are consistent. It is a
// pure projection: the store is only read.
func (s *SchedulerService) Reminders(ctx context.Context, in ReminderInput) (*ReminderResult, error) {
	snap, _, _, err := loadSchedulerSnapshot(ctx, s.store)
	if err != nil {
		return nil, err
	}
	withinMinutes := in.WithinMinutes
	if withinMinutes <= 0 {
		withinMinutes = defaultReminderWithinMinutes
	}
	now := s.now()
	reminders := domain.DueReminders(snap, domain.ReminderOptions{
		Now:    now,
		Within: time.Duration(withinMinutes) * time.Minute,
	})
	return &ReminderResult{
		GeneratedAt:   now,
		WithinMinutes: withinMinutes,
		Reminders:     reminders,
	}, nil
}

package domain

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Reminders are a derived projection of task due dates, never persisted
// state. The scheduler snapshot already resolves recurring templates to
// their live occurrence, so one pure function covers both one-off and
// recurring tasks.

const defaultReminderWithin = 24 * time.Hour

// ReminderOptions control a reminder projection. Zero values mean "defaults".
type ReminderOptions struct {
	Now    time.Time
	Within time.Duration // horizon for upcoming reminders; <=0 = 24h
}

// Reminder is one currently due or upcoming task occurrence.
type Reminder struct {
	Key             string     `json:"key"`
	NoteID          string     `json:"note_id"`
	Title           string     `json:"title"`
	Status          TaskStatus `json:"status"`
	DueAt           time.Time  `json:"due_at"`
	Overdue         bool       `json:"overdue"`
	MinutesUntilDue int        `json:"minutes_until_due"`
	Importance      int        `json:"importance"`
	Tags            []string   `json:"tags,omitempty"`
	Blocked         bool       `json:"blocked,omitempty"`
}

// DueReminders returns every open task occurrence whose deadline is overdue
// or falls within opts.Within, ordered by due time then note id. The key is
// stable for a note + due instant so clients can dedupe/snooze notifications;
// changing the deadline produces a new key.
func DueReminders(snap Snapshot, opts ReminderOptions) []Reminder {
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	within := opts.Within
	if within <= 0 {
		within = defaultReminderWithin
	}
	cutoff := now.Add(within)
	out := make([]Reminder, 0)
	for _, task := range snap.Tasks {
		if task.Recurring && !task.HasActionableInstance {
			continue
		}
		if task.Status != TaskStatusPending && task.Status != TaskStatusInProgress {
			continue
		}
		if task.DueAt == nil {
			continue
		}
		due := task.DueAt.In(now.Location())
		if due.After(cutoff) {
			continue
		}
		minutes := int(math.Floor(due.Sub(now).Minutes()))
		var tags []string
		if len(task.Tags) > 0 {
			tags = append([]string(nil), task.Tags...)
		}
		out = append(out, Reminder{
			Key:             fmt.Sprintf("%s|%s", task.ID, due.UTC().Format(time.RFC3339Nano)),
			NoteID:          task.ID,
			Title:           task.Title,
			Status:          task.Status,
			DueAt:           due.UTC(),
			Overdue:         !due.After(now),
			MinutesUntilDue: minutes,
			Importance:      task.Importance,
			Tags:            tags,
			Blocked:         len(task.BlockedBy) > 0,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].DueAt.Equal(out[j].DueAt) {
			return out[i].DueAt.Before(out[j].DueAt)
		}
		return out[i].NoteID < out[j].NoteID
	})
	return out
}

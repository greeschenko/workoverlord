package domain

import (
	"fmt"
	"time"
)

// Frequency is the unit of a recurrence step for recurring task templates.
type Frequency string

const (
	FrequencyDaily   Frequency = "daily"
	FrequencyWeekly  Frequency = "weekly"
	FrequencyMonthly Frequency = "monthly"
)

// Valid reports whether f is a known recurrence frequency.
func (f Frequency) Valid() bool {
	switch f {
	case FrequencyDaily, FrequencyWeekly, FrequencyMonthly:
		return true
	}
	return false
}

// Recurrence is the repeat rule of a task template. It is a value object: it
// has no identity and is stored inline with the task's TaskAttributes. The
// series is anchored at the task's due date and repeats every Interval units
// of Frequency (monthly steps use calendar arithmetic, so Jan 31 + 1 month
// normalizes like Go's time.AddDate).
type Recurrence struct {
	Frequency Frequency `json:"frequency"`
	Interval  int       `json:"interval"` // every N units; must be >= 1
}

// Validate enforces the recurrence invariants. A nil rule is valid (no
// recurrence).
func (r *Recurrence) Validate() error {
	if r == nil {
		return nil
	}
	if !r.Frequency.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidRecurrence, r.Frequency)
	}
	if r.Interval < 1 {
		return fmt.Errorf("%w: interval must be >= 1, got %d", ErrInvalidRecurrence, r.Interval)
	}
	return nil
}

// addFrequency steps t forward by n units of f, always computed from the
// original anchor (occ(k) = anchor + k*interval units). Monthly steps clamp
// the day to the target month's last day — a series anchored on the 31st runs
// on month-ends (Jan 31 -> Feb 28 -> Mar 31), which is what calendar apps
// mean by "every month".
func addFrequency(t time.Time, f Frequency, n int) time.Time {
	switch f {
	case FrequencyDaily:
		return t.AddDate(0, 0, n)
	case FrequencyWeekly:
		return t.AddDate(0, 0, 7*n)
	case FrequencyMonthly:
		first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
		lastDay := first.AddDate(0, 1, -1).Day()
		day := t.Day()
		if day > lastDay {
			day = lastDay
		}
		return time.Date(first.Year(), first.Month(), day,
			t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	}
	return t
}

// periodOf is the approximate wall-clock length of one recurrence step. It is
// used only to size the "missed occurrence" back-window, so an approximation
// (30 days for a month) is fine.
func periodOf(r *Recurrence) time.Duration {
	switch r.Frequency {
	case FrequencyDaily:
		return 24 * time.Hour * time.Duration(r.Interval)
	case FrequencyWeekly:
		return 7 * 24 * time.Hour * time.Duration(r.Interval)
	case FrequencyMonthly:
		return 30 * 24 * time.Hour * time.Duration(r.Interval)
	}
	return 0
}

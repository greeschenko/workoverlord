package domain

import (
	"errors"
	"testing"
)

func TestRecurrenceValidate(t *testing.T) {
	valid := []*Recurrence{
		{Frequency: FrequencyDaily, Interval: 1},
		{Frequency: FrequencyWeekly, Interval: 2},
		{Frequency: FrequencyMonthly, Interval: 3},
	}
	for _, r := range valid {
		if err := r.Validate(); err != nil {
			t.Fatalf("%+v must validate, got %v", r, err)
		}
	}

	invalid := []*Recurrence{
		{Frequency: Frequency("fortnightly"), Interval: 1},
		{Frequency: FrequencyDaily, Interval: 0},
		{Frequency: FrequencyDaily, Interval: -2},
	}
	for _, r := range invalid {
		if err := r.Validate(); !errors.Is(err, ErrInvalidRecurrence) {
			t.Fatalf("%+v must fail with ErrInvalidRecurrence, got %v", r, err)
		}
	}
}

func TestRecurrenceNilPasses(t *testing.T) {
	if err := (*Recurrence)(nil).Validate(); err != nil {
		t.Fatalf("nil recurrence must validate (absent rule), got %v", err)
	}
}

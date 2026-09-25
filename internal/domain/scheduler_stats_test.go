package domain

import (
	"testing"
	"time"
)

// Stage 2.5b: execution history feeds the scheduler — observed effort replaces
// the template estimate for effort fit, and repeated deferral adds urgency.

func TestRankTasksUsesObservedEffort(t *testing.T) {
	task := taskView("t", 3)
	task.EffortMin = 30         // stale template estimate
	task.ObservedEffortMin = 60 // actual sessions say 60
	snap := Snapshot{Tasks: []SchedulableTask{task}}

	cands, excluded := RankTasks(snap, RankOptions{Now: alwaysNow(), AvailableMinutes: 45})
	if len(excluded) != 0 {
		t.Fatalf("no exclusions expected: %v", excluded)
	}
	// Effort fit uses observed (60): 45/60 = 0.75. The template estimate (30)
	// would have scored clamp01(45/30) = 1.
	if !approx(cands[0].Score.EffortFit, 0.75) {
		t.Fatalf("effort fit must use observed effort, got %v", cands[0].Score)
	}
	if !hasReason(cands[0], ReasonObservedEffort) {
		t.Fatalf("candidate must carry reason_observed_effort, got %v", cands[0].Reasons)
	}
	if !hasReason(cands[0], ReasonEffortFit) {
		t.Fatalf("candidate must still be explainable as an effort fit, got %v", cands[0].Reasons)
	}
}

func TestRankTasksFallsBackToEstimateWithoutObserved(t *testing.T) {
	task := taskView("t", 3)
	task.EffortMin = 30
	task.ObservedEffortMin = 0 // no history
	snap := Snapshot{Tasks: []SchedulableTask{task}}

	cands, _ := RankTasks(snap, RankOptions{Now: alwaysNow(), AvailableMinutes: 45})
	if !approx(cands[0].Score.EffortFit, 1) {
		t.Fatalf("without history, effort fit must use the estimate, got %v", cands[0].Score)
	}
	if hasReason(cands[0], ReasonObservedEffort) {
		t.Fatalf("no observed effort means no such reason: %v", cands[0].Reasons)
	}
}

func TestRankTasksDeferralRaisesUrgency(t *testing.T) {
	// No deadline at all: base urgency is 0. Two defers add 0.1 each.
	task := taskView("t", 1)
	task.DeferralCount = 2
	snap := Snapshot{Tasks: []SchedulableTask{task}}

	cands, _ := RankTasks(snap, RankOptions{Now: alwaysNow()})
	if !approx(cands[0].Score.Urgency, 0.2) {
		t.Fatalf("2 defers must boost urgency to 0.2, got %v", cands[0].Score)
	}
	if !hasReason(cands[0], ReasonDeferredPattern) {
		t.Fatalf("candidate must carry reason_deferred_pattern, got %v", cands[0].Reasons)
	}
}

func TestRankTasksDeferralBoostCapsAtTwo(t *testing.T) {
	task := taskView("t", 1)
	task.DeferralCount = 7 // clamp to 2 -> boost 0.2
	snap := Snapshot{Tasks: []SchedulableTask{task}}

	cands, _ := RankTasks(snap, RankOptions{Now: alwaysNow()})
	if !approx(cands[0].Score.Urgency, 0.2) {
		t.Fatalf("deferral boost must cap at 0.2, got %v", cands[0].Score)
	}
}

func TestRankTasksDeferralBoostClampedByOverdue(t *testing.T) {
	task := taskView("t", 1)
	task.DueAt = due(-time.Hour) // overdue -> urgency already 1
	task.DeferralCount = 5
	snap := Snapshot{Tasks: []SchedulableTask{task}}

	cands, _ := RankTasks(snap, RankOptions{Now: alwaysNow()})
	if !approx(cands[0].Score.Urgency, 1) {
		t.Fatalf("urgency must stay clamped to 1, got %v", cands[0].Score)
	}
	// The boost was clamped away; no deferred_pattern reason for an already
	// overdue task.
	if hasReason(cands[0], ReasonDeferredPattern) {
		t.Fatalf("overdue already explains urgency: %v", cands[0].Reasons)
	}
}

func TestRankTasksNoDeferralsNoBoost(t *testing.T) {
	task := taskView("t", 1)
	task.DeferralCount = 0
	snap := Snapshot{Tasks: []SchedulableTask{task}}

	cands, _ := RankTasks(snap, RankOptions{Now: alwaysNow()})
	if !approx(cands[0].Score.Urgency, 0) {
		t.Fatalf("no defers -> urgency 0, got %v", cands[0].Score)
	}
	if hasReason(cands[0], ReasonDeferredPattern) {
		t.Fatalf("no defers means no such reason: %v", cands[0].Reasons)
	}
}

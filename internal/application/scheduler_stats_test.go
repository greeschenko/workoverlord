package application

import (
	"context"
	"reflect"
	"testing"
	"time"

	"workoverlord/internal/domain"
)

// Stage 2.5b: execution history feeds the scheduler snapshot through the
// read-only stats port. Nothing on the /now path writes task state.

func TestNowUsesObservedEffortAndDeferrals(t *testing.T) {
	clock := &mutableClock{t: fixedNow}
	svc := newAppWithClock(t, clock.now)
	ctx := context.Background()
	n := execTask(t, svc, "Measured") // template estimate left at 0

	// Three sessions on the note: two deferred, one done at 60 minutes.
	session := func(outcome domain.ExecutionStatus, effort int) {
		t.Helper()
		if _, err := svc.Executions.Start(ctx, n.ID); err != nil {
			t.Fatalf("start: %v", err)
		}
		if _, err := svc.Executions.End(ctx, n.ID, outcome, effort); err != nil {
			t.Fatalf("end: %v", err)
		}
		clock.advance(2 * time.Hour)
	}
	session(domain.ExecutionStatusDeferred, 30)
	session(domain.ExecutionStatusDeferred, 45)
	session(domain.ExecutionStatusDone, 60)

	res, err := svc.Scheduler.Now(ctx, NowInput{AvailableMinutes: 45})
	if err != nil {
		t.Fatalf("now: %v", err)
	}
	if len(res.Candidates) != 1 {
		t.Fatalf("expected exactly the one candidate, got %d", len(res.Candidates))
	}
	c := res.Candidates[0]
	if c.Note.ID != n.ID {
		t.Fatalf("unexpected candidate: %v", c.Note.ID)
	}
	// Observed effort (60) replaces the template estimate: fit = 45/60.
	if c.Score.EffortFit != 0.75 {
		t.Fatalf("effort fit must use observed effort, got %v", c.Score)
	}
	// Two defers, no deadline: urgency 0 + 0.2 boost.
	if c.Score.Urgency != 0.2 {
		t.Fatalf("urgency must carry the deferral boost, got %v", c.Score)
	}
	want := []domain.Reason{domain.ReasonEffortFit, domain.ReasonObservedEffort, domain.ReasonDeferredPattern}
	if !reflect.DeepEqual(c.Reasons, want) {
		t.Fatalf("reasons: got %v want %v", c.Reasons, want)
	}
}

func TestNowWithoutExecutionHistoryMapsToZero(t *testing.T) {
	// Regression guard: tasks without sessions keep the stats-neutral path so
	// pre-2.5b rankings and reasons are unchanged.
	svc, store := newApp(t)
	ctx := context.Background()
	seedTask(store, "clean", 3, domain.TaskStatusPending, 0, nil, nil)

	res, err := svc.Scheduler.Now(ctx, NowInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 1 {
		t.Fatalf("expected one candidate, got %d", len(res.Candidates))
	}
	c := res.Candidates[0]
	if c.Score.EffortFit != 0 || c.Score.Urgency != 0 {
		t.Fatalf("no history must not change scores: %+v", c.Score)
	}
	if hasAppReason(c.Reasons, domain.ReasonObservedEffort) || hasAppReason(c.Reasons, domain.ReasonDeferredPattern) {
		t.Fatalf("no history must not add stats reasons: %v", c.Reasons)
	}
}

func hasAppReason(reasons []domain.Reason, want domain.Reason) bool {
	for _, r := range reasons {
		if r == want {
			return true
		}
	}
	return false
}

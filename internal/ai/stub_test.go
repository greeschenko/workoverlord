package ai

import (
	"context"
	"testing"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// The stub is the deterministic reference provider: whatever pruned context it
// receives becomes a fixed, small set of proposals. These tests lock its
// behavior so application/delivery tests can build on it.

func TestStubTierAndName(t *testing.T) {
	if NewStub(domain.AITierCloud).Tier() != domain.AITierCloud {
		t.Fatal("cloud tier not preserved")
	}
	if NewStub(domain.AITier("bogus")).Tier() != domain.AITierLocal {
		t.Fatal("invalid tier must fall back to local")
	}
	if NewStub(domain.AITierLocal).Name() != StubName {
		t.Fatal("name mismatch")
	}
}

func TestStubProposeEmptyContext(t *testing.T) {
	res, err := NewStub(domain.AITierLocal).Propose(context.Background(),
		repository.AIRequest{Tier: domain.AITierLocal})
	if err != nil {
		t.Fatalf("empty context: %v", err)
	}
	if len(res.Tasks) != 0 || len(res.Plans) != 0 {
		t.Fatalf("expected no proposals, got tasks=%d plans=%d", len(res.Tasks), len(res.Plans))
	}
}

// TestStubProposeDerivesFromContext locks the derivation rules: a plan item
// under the first visible note, and a task nudge on the first pending task.
func TestStubProposeDerivesFromContext(t *testing.T) {
	ctx := []domain.AIContextNote{
		{ID: "n-plan", Type: domain.NoteTypeGoal, Title: "Quarter", Privacy: domain.PrivacyPublic},
		{ID: "n-task", Type: domain.NoteTypeTask, Title: "Shippable", Status: domain.TaskStatusPending, EffortMin: 30, Privacy: domain.PrivacyPublic},
	}
	res, err := NewStub(domain.AITierLocal).Propose(context.Background(), repository.AIRequest{
		Tier:    domain.AITierLocal,
		Context: ctx,
	})
	if err != nil {
		t.Fatalf("propose: %v", err)
	}

	if len(res.Plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(res.Plans))
	}
	plan := res.Plans[0]
	if plan.ID != StubName+"-plan-1" || plan.ParentID != "n-plan" || plan.Type != domain.NoteTypeTask {
		t.Fatalf("plan: %+v", plan)
	}
	if plan.Title != "Follow-up: Quarter" {
		t.Fatalf("plan title = %q, want %q", plan.Title, "Follow-up: Quarter")
	}

	if len(res.Tasks) != 1 {
		t.Fatalf("tasks = %d, want 1", len(res.Tasks))
	}
	task := res.Tasks[0]
	if task.ID != StubName+"-task-1" || task.NoteID != "n-task" {
		t.Fatalf("task: %+v", task)
	}
	if task.Importance == nil || *task.Importance != 5 {
		t.Fatalf("task importance = %v, want 5", task.Importance)
	}
}

// TestStubProposeSkipsFinishedTasks: done/cancelled tasks never receive a
// nudge, but the plan still derives from the first visible note.
func TestStubProposeSkipsFinishedTasks(t *testing.T) {
	ctx := []domain.AIContextNote{
		{ID: "n-done", Type: domain.NoteTypeTask, Title: "Finished", Status: domain.TaskStatusDone, Privacy: domain.PrivacyPublic},
		{ID: "n-next", Type: domain.NoteTypeTask, Title: "Next", Status: domain.TaskStatusInProgress, Privacy: domain.PrivacyPublic},
	}
	res, err := NewStub(domain.AITierLocal).Propose(context.Background(), repository.AIRequest{
		Tier:    domain.AITierLocal,
		Context: ctx,
	})
	if err != nil {
		t.Fatalf("propose: %v", err)
	}
	if res.Plans[0].ParentID != "n-done" {
		t.Fatalf("plan parent = %q, want first context note", res.Plans[0].ParentID)
	}
	if len(res.Tasks) != 1 || res.Tasks[0].NoteID != "n-next" {
		t.Fatalf("task nudge must target the pending/in-progress note, got %+v", res.Tasks)
	}
}

// TestStubRefusesForeignTier: a provider refuses to serve a request whose tier
// does not match its own — the physical travel boundary cannot be widened.
func TestStubRefusesForeignTier(t *testing.T) {
	_, err := NewStub(domain.AITierLocal).Propose(context.Background(),
		repository.AIRequest{Tier: domain.AITierCloud})
	if err == nil {
		t.Fatal("local stub must refuse a cloud-tier request")
	}
}

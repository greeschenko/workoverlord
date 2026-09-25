// Package ai holds the AI provider adapters. The built-in Stub is
// deterministic: it derives proposals from the privacy-pruned context it is
// handed, so tests can assert exactly what a provider sees — and therefore
// that the pruning rules held. Real providers (Ollama/llama.cpp locally,
// vendor clouds) implement the same repository.AIClient port.
package ai

import (
	"context"
	"fmt"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// StubName is the stable identifier of the built-in stub provider.
const StubName = "stub"

// Stub is a deterministic reference provider. It never calls out and never
// mutates anything: whatever pruned context it receives becomes a fixed, small
// set of proposals. Local and cloud variants differ only in which notes they
// may be handed (set at construction), demonstrating the port is
// transport-agnostic.
type Stub struct {
	tier domain.AITier
}

// NewStub builds a deterministic provider for the given tier. An invalid tier
// falls back to local.
func NewStub(tier domain.AITier) *Stub {
	if !tier.Valid() {
		tier = domain.AITierLocal
	}
	return &Stub{tier: tier}
}

// Name returns the stable provider identifier.
func (s *Stub) Name() string { return StubName }

// Tier reports where this provider runs.
func (s *Stub) Tier() domain.AITier { return s.tier }

// Propose turns the pruned context into two canned suggestions:
//
//   - a plan item ("Follow-up: <title>") attached under the first visible note
//     — breakdown style — and
//   - an importance nudge to 5 on the first pending/in-progress task.
//
// Deterministic ids keep tests exact. The tier guard keeps a provider from
// ever serving a request whose travel boundary is wider than its own.
func (s *Stub) Propose(_ context.Context, req repository.AIRequest) (*repository.AIProposeResult, error) {
	if req.Tier != s.tier {
		return nil, fmt.Errorf("stub tier %s cannot serve a %s request", s.tier, req.Tier)
	}
	res := &repository.AIProposeResult{}
	if len(req.Context) == 0 {
		return res, nil
	}
	first := req.Context[0]
	res.Plans = append(res.Plans, domain.PlanProposal{
		ID:       StubName + "-plan-1",
		Title:    "Follow-up: " + first.Title,
		Type:     domain.NoteTypeTask,
		ParentID: first.ID,
		Reason:   "stub: break down the first context item",
	})
	for _, cn := range req.Context {
		if cn.Type != domain.NoteTypeTask {
			continue
		}
		if cn.Status != domain.TaskStatusPending && cn.Status != domain.TaskStatusInProgress {
			continue
		}
		imp := 5
		res.Tasks = append(res.Tasks, domain.TaskProposal{
			ID:         StubName + "-task-1",
			NoteID:     cn.ID,
			Importance: &imp,
			Reason:     "stub: high-priority nudge",
		})
		break
	}
	return res, nil
}

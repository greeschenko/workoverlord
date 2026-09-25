// Package repository defines the storage ports and the provider ports the
// application depends on. The domain never touches them; services depend on
// these interfaces, and adapters implement them — which is what keeps storage
// and AI providers swappable.
package repository

import (
	"context"

	"workoverlord/internal/domain"
)

// AIRequest is the privacy-pruned context and instruction handed to an AI
// provider. Context has already been cut to what the provider's tier may see —
// the provider never needs to re-check scopes.
type AIRequest struct {
	Tier    domain.AITier
	Context []domain.AIContextNote
	Goal    string
}

// AIProposeResult is the set of structured proposals a provider returns.
// Proposals are suggestions only: the application validates each one before
// anything touches state.
type AIProposeResult struct {
	Tasks []domain.TaskProposal `json:"tasks"`
	Plans []domain.PlanProposal `json:"plans"`
}

// AIClient is implemented by AI providers (local or cloud). The port is
// deliberately provider-agnostic so "local AI" (e.g. Ollama/llama.cpp) and
// "cloud AI" (vendor-hosted) are interchangeable behind the same interface.
type AIClient interface {
	// Name is a stable provider identifier (e.g. "ollama", "openai").
	Name() string
	// Tier reports where the provider runs. Context assembly prunes notes
	// that must not travel to this tier — the provider's own tier is the
	// boundary of what it is allowed to see.
	Tier() domain.AITier
	// Propose returns structured proposals derived from the pruned context.
	// It must be read-only: returning proposals never mutates the store.
	Propose(ctx context.Context, req AIRequest) (*AIProposeResult, error)
}

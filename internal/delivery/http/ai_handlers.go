package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"workoverlord/internal/domain"
)

// aiStatus exposes whether a provider is configured and its privacy tier.
func (s *Server) aiStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Proposals.Status())
}

// aiContext exposes the privacy-pruned prompt snapshot for a tier: exactly the
// notes a given AI may see, and nothing else. It exists so clients (and
// audits) can preview the pruning before anything reaches a provider.
func (s *Server) aiContext(w http.ResponseWriter, r *http.Request) {
	tier := domain.AITier(r.URL.Query().Get("tier"))
	if tier == "" {
		writeError(w, fmt.Errorf("%w: tier query is required", domain.ErrInvalidAITier))
		return
	}
	ctx, err := s.svc.Proposals.Context(r.Context(), tier)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ctx)
}

type generateProposalsRequest struct {
	Goal string `json:"goal"`
}

// generateProposals runs the provider over the pruned context and returns its
// proposals. Read-only: nothing is written; each proposal must pass an apply
// call before it touches state.
func (s *Server) generateProposals(w http.ResponseWriter, r *http.Request) {
	var in generateProposalsRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	res, err := s.svc.Proposals.Generate(r.Context(), in.Goal)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposals": res})
}

// applyProposalRequest carries either proposal shape; Kind selects which one.
type applyProposalRequest struct {
	Kind domain.ProposalKind `json:"kind"`
	// task proposal deltas (kind == "task")
	NoteID     string             `json:"note_id"`
	Status     *domain.TaskStatus `json:"status"`
	Importance *int               `json:"importance"`
	EffortMin  *int               `json:"effort_min"`
	DueAt      *time.Time         `json:"due_at"`
	Recurrence *domain.Recurrence `json:"recurrence"`
	// plan proposal fields (kind == "plan")
	Title    string                 `json:"title"`
	Type     domain.NoteType        `json:"type"`
	Task     *domain.TaskAttributes `json:"task"`
	ParentID string                 `json:"parent_id"`
	Reason   string                 `json:"reason"`
}

// applyProposal validates and applies a single proposal. Task proposals are a
// human-PATCH-equivalent merge on an existing task note (200); plan proposals
// create a new note, optionally under an existing parent (201). Rejected
// proposals map to the shared error contract and leave state untouched.
func (s *Server) applyProposal(w http.ResponseWriter, r *http.Request) {
	var in applyProposalRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	switch in.Kind {
	case domain.ProposalKindTask:
		n, err := s.svc.Proposals.ApplyTask(r.Context(), domain.TaskProposal{
			NoteID:     in.NoteID,
			Reason:     in.Reason,
			Status:     in.Status,
			Importance: in.Importance,
			EffortMin:  in.EffortMin,
			DueAt:      in.DueAt,
			Recurrence: in.Recurrence,
		})
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"note": n})
	case domain.ProposalKindPlan:
		n, err := s.svc.Proposals.ApplyPlan(r.Context(), domain.PlanProposal{
			Title:    in.Title,
			Type:     in.Type,
			Task:     in.Task,
			ParentID: in.ParentID,
			Reason:   in.Reason,
		})
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"note": n})
	default:
		writeError(w, fmt.Errorf("%w: unknown proposal kind %q", domain.ErrInvalidProposal, in.Kind))
	}
}

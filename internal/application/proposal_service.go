package application

import (
	"context"
	"fmt"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// ProposalService is the application flow for AI proposals. AI never writes
// state: it produces proposals (Generate), and the human/AI-assistant applies
// them (ApplyTask / ApplyPlan) through the same domain-validated paths as
// human input. A rejected proposal leaves state untouched.
type ProposalService struct {
	store     repository.Store
	now       func() time.Time
	ai        repository.AIClient // nil = no provider configured
	instances *InstanceService    // wired by New(); nil keeps unit tests pure
}

// Context assembles the privacy-pruned prompt snapshot for an AI tier: only
// notes whose PrivacyScope explicitly allows the tier are included, and
// soft-deleted notes never are. It is a derived projection — reading it writes
// nothing.
func (s *ProposalService) Context(ctx context.Context, tier domain.AITier) (domain.AIContext, error) {
	notes, err := s.store.List(ctx, repository.NoteFilter{})
	if err != nil {
		return domain.AIContext{}, err
	}
	vals := make([]domain.Note, 0, len(notes))
	for _, n := range notes {
		vals = append(vals, *n)
	}
	return domain.BuildAIContext(vals, tier)
}

// AIStatus describes the configured proposal provider without exposing any
// credentials. It lets clients show whether AI is available and which privacy
// tier its context is pruned for.
type AIStatus struct {
	Configured bool   `json:"configured"`
	Provider   string `json:"provider,omitempty"`
	Tier       string `json:"tier,omitempty"`
}

func (s *ProposalService) Status() AIStatus {
	if s.ai == nil {
		return AIStatus{}
	}
	return AIStatus{Configured: true, Provider: s.ai.Name(), Tier: string(s.ai.Tier())}
}

// Generate asks the configured provider for proposals. The context is pruned
// to the provider's own tier — where the data physically travels is the
// boundary, so nothing can leak across it. Read-only: returning proposals
// never writes state; each one must pass validation before Apply.
func (s *ProposalService) Generate(ctx context.Context, goal string) (*repository.AIProposeResult, error) {
	if s.ai == nil {
		return nil, fmt.Errorf("%w: no AI provider configured", domain.ErrAIUnavailable)
	}
	actx, err := s.Context(ctx, s.ai.Tier())
	if err != nil {
		return nil, err
	}
	res, err := s.ai.Propose(ctx, repository.AIRequest{Tier: s.ai.Tier(), Context: actx.Notes, Goal: goal})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrAIUnavailable, err)
	}
	return res, nil
}

// ApplyTask validates an AI task proposal against live state, then applies its
// deltas with the human PATCH merge. A rejected proposal leaves the note
// untouched. Recurrence/rule changes resync materialized instances exactly as
// a human PATCH would.
func (s *ProposalService) ApplyTask(ctx context.Context, p domain.TaskProposal) (*domain.Note, error) {
	if p.ID == "" {
		p.ID = NewID()
	}
	n, err := s.store.Get(ctx, p.NoteID)
	if err != nil {
		return nil, err
	}
	if err := domain.ValidateTaskProposal(n, p); err != nil {
		return nil, err
	}
	oldRec, oldDue := n.Task.Recurrence, n.Task.DueAt
	merged, err := domain.MergeTaskProposal(*n.Task, p)
	if err != nil {
		return nil, err
	}
	n.Task = &merged
	n.Touch(s.now())
	if err := n.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, n); err != nil {
		return nil, err
	}
	// The recurrence series is anchored on the due time: a rule or anchor
	// change invalidates the materialized schedule and must resync it.
	if (oldRec != nil || merged.Recurrence != nil) &&
		(!recurrencesEqual(oldRec, merged.Recurrence) || !dueTimesEqual(oldDue, merged.DueAt)) {
		if err := s.applyResync(ctx, n.ID); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// ApplyPlan validates an AI plan proposal and creates the note — plus the
// optional part_of link to an existing parent. Validation runs over the
// snapshot before any write, so a rejected proposal leaves state untouched.
func (s *ProposalService) ApplyPlan(ctx context.Context, p domain.PlanProposal) (*domain.Note, error) {
	if p.ID == "" {
		p.ID = NewID()
	}
	// Snapshot for validation: all notes (incl. deleted, so a deleted parent
	// is rejected) plus the relation set for the graph guard.
	notes, err := s.store.List(ctx, repository.NoteFilter{IncludeDeleted: true})
	if err != nil {
		return nil, err
	}
	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	vals := make([]domain.Note, 0, len(notes))
	for _, n := range notes {
		vals = append(vals, *n)
	}
	if err := domain.ValidatePlanProposal(vals, p); err != nil {
		return nil, err
	}

	nt := p.Type
	if nt == "" {
		nt = domain.NoteTypeInfo
	}
	n, err := domain.NewNote(NewID(), nt, p.Title)
	if err != nil {
		return nil, err
	}
	if p.Task != nil {
		if err := n.UpdateTask(*p.Task); err != nil {
			return nil, err
		}
	}
	if err := n.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.Create(ctx, n); err != nil {
		return nil, err
	}
	if p.ParentID != "" {
		r, err := domain.NewRelation(n.ID, p.ParentID, domain.RelationPartOf)
		if err != nil {
			return nil, err
		}
		// Defense in depth: a freshly generated id has no graph presence, so
		// the edge cannot create a cycle — but the pure graph check still runs
		// before the edge is persisted.
		if err := domain.ValidateNewRelation(rels, r); err != nil {
			return nil, err
		}
		if err := s.store.Add(ctx, r); err != nil {
			return nil, err
		}
	}
	if s.instances != nil && n.Task != nil && n.Task.Recurrence != nil {
		if _, err := s.instances.Materialize(ctx, n.ID, 0); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// applyResync delegates schedule resync to the instance service; nil keeps the
// unit-test service pure.
func (s *ProposalService) applyResync(ctx context.Context, id string) error {
	if s.instances == nil {
		return nil
	}
	return s.instances.Resync(ctx, id)
}

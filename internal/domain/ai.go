package domain

import (
	"fmt"
	"sort"
	"time"
)

// AITier identifies where an AI model runs. Privacy-scoped context assembly
// prunes notes by how much the user trusts each tier with their content: a
// cloud tier travels to a vendor, a local tier never leaves the machine.
type AITier string

const (
	// AITierLocal is an on-device model (e.g. llama.cpp / Ollama).
	AITierLocal AITier = "local"
	// AITierCloud is a vendor-hosted model.
	AITierCloud AITier = "cloud"
)

// Valid reports whether t is a known AI tier.
func (t AITier) Valid() bool { return t == AITierLocal || t == AITierCloud }

// AllowsAI reports whether a note carrying this scope may be included in a
// prompt sent to the given AI tier. The rule is fail-closed: only scopes that
// explicitly permit a tier pass, and any unknown scope is treated as "no AI at
// all".
//
//	public          → any tier (local and cloud)
//	local-ai        → local only
//	cloud-forbidden → no AI tier
func (p PrivacyScope) AllowsAI(tier AITier) bool {
	switch p {
	case PrivacyPublic:
		return true
	case PrivacyLocalAI:
		return tier == AITierLocal
	default:
		return false
	}
}

// AIContextNote is the prompt-safe projection of a note: everything the model
// may need, nothing it is not allowed to have. Privacy is carried along so
// providers and audits can confirm the pruning rule that let the note in.
type AIContextNote struct {
	ID        string       `json:"id"`
	Type      NoteType     `json:"type"`
	Title     string       `json:"title"`
	Body      string       `json:"body,omitempty"`
	Tags      []string     `json:"tags,omitempty"`
	Privacy   PrivacyScope `json:"privacy"`
	Status    TaskStatus   `json:"status,omitempty"` // "" for non-task notes
	DueAt     *time.Time   `json:"due_at,omitempty"`
	EffortMin int          `json:"effort_min,omitempty"`
}

// AIContext is the privacy-pruned snapshot handed to an AI provider. It is a
// derived projection — reading it never writes anything.
type AIContext struct {
	Tier  AITier          `json:"tier"`
	Notes []AIContextNote `json:"notes"`
}

// BuildAIContext prunes a note snapshot to what the target AI tier may see:
// soft-deleted notes never enter any prompt, and notes whose PrivacyScope does
// not explicitly allow the tier are dropped (fail-closed). The result is
// deterministic — notes are ordered by id, independent of caller order.
func BuildAIContext(notes []Note, tier AITier) (AIContext, error) {
	if !tier.Valid() {
		return AIContext{}, fmt.Errorf("%w: %q", ErrInvalidAITier, tier)
	}
	ctx := AIContext{Tier: tier, Notes: make([]AIContextNote, 0, len(notes))}
	for i := range notes {
		n := &notes[i]
		if n.IsDeleted() || !n.Privacy.AllowsAI(tier) {
			continue
		}
		cn := AIContextNote{
			ID:      n.ID,
			Type:    n.Type,
			Title:   n.Title,
			Body:    n.Body,
			Tags:    append([]string(nil), n.Tags...), // copy, never alias the caller's slice
			Privacy: n.Privacy,
		}
		if n.Task != nil {
			cn.Status = n.Task.Status
			cn.DueAt = n.Task.DueAt
			cn.EffortMin = n.Task.EffortMin
		}
		ctx.Notes = append(ctx.Notes, cn)
	}
	sort.Slice(ctx.Notes, func(i, j int) bool { return ctx.Notes[i].ID < ctx.Notes[j].ID })
	return ctx, nil
}

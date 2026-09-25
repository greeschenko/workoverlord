package domain

import (
	"sort"
	"time"
)

// The scheduler is a pure function over a read-only snapshot: it never reads
// storage and never mutates task state. Its output is a derived projection —
// ranked "what should I do now" candidates — that the application layer maps
// back to notes and serves. Every candidate carries at least one reason so the
// ranking is explainable.

// SchedulableTask is the read model the scheduler ranks. The application layer
// builds it from stored notes and relations (blockers, unblocks and goal
// relevance are derived from the graph before ranking).
type SchedulableTask struct {
	ID           string
	Title        string
	Status       TaskStatus
	Importance   int // 1..5
	EffortMin    int // estimated minutes; 0 = unknown
	DueAt        *time.Time
	Tags         []string
	BlockedBy    []string // open tasks this task depends on (still blocking)
	Unblocks     int      // open tasks that depend on this one
	GoalRelevant bool     // derived_from / part_of lineage reaches a goal note
	// Recurring marks a task template whose actionable state lives in
	// TaskInstances (the scheduler ranks the current occurrence, carried in
	// Status/DueAt). One-off tasks leave it false and rank from raw notes.
	Recurring bool
	// HasActionableInstance is meaningful only when Recurring: false means
	// the template currently has no pending/in_progress occurrence, so it is
	// hard-filtered with ReasonNoCurrentInstance. One-off tasks always rank.
	HasActionableInstance bool
	// ObservedEffortMin is the actual effort recorded in the execution
	// history; when > 0 it replaces the template estimate for effort fit.
	ObservedEffortMin int
	// DeferralCount is how many times the task has been deferred; repeated
	// deferral raises urgency (harder to ignore each time).
	DeferralCount int
}

// Snapshot is the immutable state the scheduler reads.
type Snapshot struct {
	Tasks []SchedulableTask
}

// Weights of the deterministic scoring function. Defaults (sum to 1):
// importance .3, urgency .3, unblocks .2, goal relevance .1, effort fit .1.
type Weights struct {
	Importance    float64
	Urgency       float64
	Unblocks      float64
	GoalRelevance float64
	EffortFit     float64
}

const (
	defaultWeightImportance    = 0.3
	defaultWeightUrgency       = 0.3
	defaultWeightUnblocks      = 0.2
	defaultWeightGoalRelevance = 0.1
	defaultWeightEffortFit     = 0.1
	defaultNowLimit            = 10
	// urgencyHorizon is how far ahead a deadline exerts urgency: a task due
	// in a week has urgency 0; one due now is 1; inside, urgency is linear.
	urgencyHorizon = 7 * 24 * time.Hour
)

// DefaultWeights returns the standard scoring weights (sum 1.0).
func DefaultWeights() Weights {
	return Weights{
		Importance:    defaultWeightImportance,
		Urgency:       defaultWeightUrgency,
		Unblocks:      defaultWeightUnblocks,
		GoalRelevance: defaultWeightGoalRelevance,
		EffortFit:     defaultWeightEffortFit,
	}
}

// RankOptions control a ranking run. Zero values mean "defaults". Options are
// deterministic: Now is an explicit clock input so tests can freeze time.
type RankOptions struct {
	Now              time.Time
	Limit            int      // cap on the "now set"; <=0 = default 10
	ContextTags      []string // non-empty: hard filter, only tasks sharing a tag
	AvailableMinutes int      // 0 = window unknown (effort fit scores 0)
	Weights          *Weights // nil = defaults
}

// Score is the computed contribution of each dimension in [0,1] plus the
// weighted Total.
type Score struct {
	Importance    float64 `json:"importance"`
	Urgency       float64 `json:"urgency"`
	Unblocks      float64 `json:"unblocks"`
	GoalRelevance float64 `json:"goal_relevance"`
	EffortFit     float64 `json:"effort_fit"`
	Total         float64 `json:"total"`
}

// Reason is a stable, client-facing explanation tag.
type Reason string

const (
	ReasonHighImportance Reason = "high_importance"
	ReasonOverdue        Reason = "overdue"
	ReasonNearDeadline   Reason = "near_deadline"
	ReasonUnblocks       Reason = "unblocks"
	ReasonGoalRelevance  Reason = "goal_relevance"
	ReasonEffortFit      Reason = "effort_fit"
	ReasonFallback       Reason = "no_priority_signals"

	// ReasonObservedEffort marks a candidate whose effort fit came from the
	// execution history instead of the template estimate.
	ReasonObservedEffort Reason = "observed_effort"
	// ReasonDeferredPattern marks a candidate whose urgency was raised by a
	// history of deferrals (the task has been put off before).
	ReasonDeferredPattern Reason = "deferred_pattern"

	ReasonBlocked       Reason = "blocked"
	ReasonWrongContext  Reason = "wrong_context"
	ReasonNotActionable Reason = "not_actionable"
	// ReasonNoCurrentInstance marks a recurring template that has no open
	// occurrence right now (all instances terminal, or none materialized yet).
	ReasonNoCurrentInstance Reason = "no_current_instance"
)

// Candidate is one ranked task: the projection of a task plus its score and
// the reasons behind it.
type Candidate struct {
	Task    SchedulableTask
	Score   Score
	Reasons []Reason
}

// ExcludedNote explains why a task was hard-filtered out of the now set.
type ExcludedNote struct {
	Task   SchedulableTask
	Reason Reason
}

// RankTasks applies the hard filters (no actionable instance, blocked, wrong
// context, not actionable), scores the rest, and returns the capped,
// deterministically ordered "now set" plus the excluded tasks with their
// reasons. Output is a derived projection — the snapshot is never modified.
func RankTasks(snap Snapshot, opts RankOptions) ([]Candidate, []ExcludedNote) {
	w := DefaultWeights()
	if opts.Weights != nil {
		w = *opts.Weights
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultNowLimit
	}

	cands := make([]Candidate, 0, len(snap.Tasks))
	excluded := make([]ExcludedNote, 0)
	for _, t := range snap.Tasks {
		if t.Recurring && !t.HasActionableInstance {
			excluded = append(excluded, ExcludedNote{Task: t, Reason: ReasonNoCurrentInstance})
			continue
		}
		if t.Status != TaskStatusPending && t.Status != TaskStatusInProgress {
			excluded = append(excluded, ExcludedNote{Task: t, Reason: ReasonNotActionable})
			continue
		}
		if len(t.BlockedBy) > 0 {
			excluded = append(excluded, ExcludedNote{Task: t, Reason: ReasonBlocked})
			continue
		}
		if len(opts.ContextTags) > 0 && !sharesTag(t.Tags, opts.ContextTags) {
			excluded = append(excluded, ExcludedNote{Task: t, Reason: ReasonWrongContext})
			continue
		}
		cands = append(cands, Candidate{Task: t, Score: scoreTask(t, opts.Now, opts.AvailableMinutes, w)})
	}

	// Reasons must explain the candidate; a signal-free task keeps a fallback
	// so "candidate without explanation" never happens.
	for i := range cands {
		cands[i].Reasons = reasonsFor(&cands[i], opts.Now)
	}

	sort.Slice(cands, func(i, j int) bool {
		if d := cands[i].Score.Total - cands[j].Score.Total; d != 0 {
			return d > 0
		}
		return cands[i].Task.ID < cands[j].Task.ID
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}
	sort.Slice(excluded, func(i, j int) bool { return excluded[i].Task.ID < excluded[j].Task.ID })

	return cands, excluded
}

func scoreTask(t SchedulableTask, now time.Time, availableMin int, w Weights) Score {
	// The execution history overrides the template estimate: reality beats
	// estimation whenever we have real sessions on record.
	effort := t.ObservedEffortMin
	if effort <= 0 {
		effort = t.EffortMin
	}
	s := Score{
		Importance:    clamp01(float64(t.Importance-1) / 4),
		Urgency:       urgencyWithDeferrals(t.DueAt, now, t.DeferralCount),
		Unblocks:      clamp01(float64(t.Unblocks) / 3),
		GoalRelevance: bool01(t.GoalRelevant),
		EffortFit:     effortFit(effort, availableMin),
	}
	s.Total = w.Importance*s.Importance + w.Urgency*s.Urgency +
		w.Unblocks*s.Unblocks + w.GoalRelevance*s.GoalRelevance +
		w.EffortFit*s.EffortFit
	return s
}

// urgency is 1 for overdue, 0 beyond the horizon, linear inside it.
func urgency(due *time.Time, now time.Time) float64 {
	if due == nil {
		return 0
	}
	remaining := due.Sub(now)
	if remaining <= 0 {
		return 1
	}
	if remaining >= urgencyHorizon {
		return 0
	}
	return 1 - float64(remaining)/float64(urgencyHorizon)
}

// urgencyWithDeferrals adds deferral pressure on top of the raw deadline
// urgency: each deferral contributes 0.1, capped at two (max boost 0.2), then
// the sum is clamped to [0,1]. A task that keeps being put off gets harder to
// ignore — but an overdue task is already maxed out.
func urgencyWithDeferrals(due *time.Time, now time.Time, deferrals int) float64 {
	base := urgency(due, now)
	if deferrals <= 0 {
		return base
	}
	boost := 0.1 * float64(min(deferrals, 2))
	return clamp01(base + boost)
}

// effortFit scores how well a task's estimate fits the available window:
// 1 when it fits inside, window/effort when it overruns, 0 when either side
// is unknown (effort 0 or no window).
func effortFit(effortMin, availableMin int) float64 {
	if effortMin <= 0 || availableMin <= 0 {
		return 0
	}
	return clamp01(float64(availableMin) / float64(effortMin))
}

func reasonsFor(c *Candidate, now time.Time) []Reason {
	s := c.Score
	var out []Reason
	if s.Importance >= 0.75 {
		out = append(out, ReasonHighImportance)
	}
	// Deadline labels come from the raw deadline proximity (base urgency), so
	// a deferral-boosted score never mislabels a not-yet-due task overdue.
	baseUrgency := urgency(c.Task.DueAt, now)
	switch {
	case c.Task.DueAt != nil && baseUrgency >= 1:
		out = append(out, ReasonOverdue)
	case c.Task.DueAt != nil && baseUrgency > 0:
		out = append(out, ReasonNearDeadline)
	}
	if s.Unblocks > 0 {
		out = append(out, ReasonUnblocks)
	}
	if s.GoalRelevance > 0 {
		out = append(out, ReasonGoalRelevance)
	}
	if s.EffortFit >= 0.5 {
		out = append(out, ReasonEffortFit)
	}
	if c.Task.ObservedEffortMin > 0 && s.EffortFit > 0 {
		out = append(out, ReasonObservedEffort)
	}
	if c.Task.DeferralCount > 0 && s.Urgency > baseUrgency {
		out = append(out, ReasonDeferredPattern)
	}
	if len(out) == 0 {
		out = append(out, ReasonFallback)
	}
	return out
}

func sharesTag(have, want []string) bool {
	for _, h := range have {
		for _, w := range want {
			if h == w {
				return true
			}
		}
	}
	return false
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func bool01(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

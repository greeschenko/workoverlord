package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"workoverlord/internal/ai"
	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/memory"
)

// newAppWithAIClient wires the shared memory store (so tests can inspect it
// directly) plus an AI provider, with a frozen clock for determinism. nil
// client = no provider configured.
func newAppWithAIClient(t *testing.T, client repository.AIClient) (*Services, repository.Store) {
	t.Helper()
	st := memory.New()
	svc := New(st, memory.NewBlobStore(),
		WithClock(func() time.Time { return fixedNow }),
		WithAIClient(client))
	return svc, st
}

func newAppNoAI(t *testing.T) (*Services, repository.Store) {
	t.Helper()
	return newAppWithAIClient(t, nil)
}

// mkNote creates a note through the app and sets its privacy scope.
func mkNote(t *testing.T, svc *Services, nt domain.NoteType, title string, scope domain.PrivacyScope) *domain.Note {
	t.Helper()
	n, err := svc.Notes.CreateNote(context.Background(), CreateNoteInput{Type: nt, Title: title})
	if err != nil {
		t.Fatalf("create %q: %v", title, err)
	}
	if _, err := svc.Notes.UpdateNote(context.Background(), n.ID, UpdateNoteInput{Privacy: &scope}); err != nil {
		t.Fatalf("set privacy on %q: %v", title, err)
	}
	return n
}

// TestProposalContextPrunesByTier: the /ai/context projection prunes exactly
// what the tier may see.
func TestProposalContextPrunesByTier(t *testing.T) {
	svc, _ := newAppNoAI(t)
	mkNote(t, svc, domain.NoteTypeTask, "Public task", domain.PrivacyPublic)
	mkNote(t, svc, domain.NoteTypeTask, "Local task", domain.PrivacyLocalAI)
	mkNote(t, svc, domain.NoteTypeTask, "Forbidden task", domain.PrivacyCloudForbidden)

	ctx, err := svc.Proposals.Context(context.Background(), domain.AITierLocal)
	if err != nil {
		t.Fatalf("context(local): %v", err)
	}
	if len(ctx.Notes) != 2 {
		t.Fatalf("local tier context = %d notes, want 2", len(ctx.Notes))
	}
	for _, cn := range ctx.Notes {
		if cn.Privacy == domain.PrivacyCloudForbidden {
			t.Fatalf("cloud-forbidden note leaked to local context: %+v", cn)
		}
	}

	ctx, err = svc.Proposals.Context(context.Background(), domain.AITierCloud)
	if err != nil {
		t.Fatalf("context(cloud): %v", err)
	}
	if len(ctx.Notes) != 1 {
		t.Fatalf("cloud tier context = %d notes, want 1", len(ctx.Notes))
	}
	if ctx.Notes[0].Privacy != domain.PrivacyPublic {
		t.Fatalf("cloud context must only hold public notes: %+v", ctx.Notes[0])
	}

	if _, err := svc.Proposals.Context(context.Background(), domain.AITier("edge")); !errors.Is(err, domain.ErrInvalidAITier) {
		t.Fatalf("invalid tier: want ErrInvalidAITier, got %v", err)
	}
}

// TestProposalContextExcludesDeleted: a soft-deleted note is invisible to AI
// whatever its scope.
func TestProposalContextExcludesDeleted(t *testing.T) {
	svc, _ := newAppNoAI(t)
	n := mkNote(t, svc, domain.NoteTypeInfo, "Gone", domain.PrivacyPublic)
	if err := svc.Notes.SoftDeleteNote(context.Background(), n.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	ctx, err := svc.Proposals.Context(context.Background(), domain.AITierLocal)
	if err != nil {
		t.Fatalf("context: %v", err)
	}
	if len(ctx.Notes) != 0 {
		t.Fatalf("deleted note leaked into context: %+v", ctx.Notes)
	}
}

// TestProposalGenerateRequiresProvider: without a provider, generation fails
// closed with ErrAIUnavailable — no empty-handed "success".
func TestProposalGenerateRequiresProvider(t *testing.T) {
	svc, _ := newAppNoAI(t)
	if _, err := svc.Proposals.Generate(context.Background(), ""); !errors.Is(err, domain.ErrAIUnavailable) {
		t.Fatalf("want ErrAIUnavailable, got %v", err)
	}
}

// TestProposalGenerateThroughStub: generation is read-only and derives
// proposals from the pruned context only — nothing gets written, and no
// proposal references a note the tier may not see.
func TestProposalGenerateThroughStub(t *testing.T) {
	svc, st := newAppWithAIClient(t, ai.NewStub(domain.AITierLocal))
	goal := mkNote(t, svc, domain.NoteTypeGoal, "Quarter", domain.PrivacyPublic)
	task := mkNote(t, svc, domain.NoteTypeTask, "Ship feature", domain.PrivacyPublic)
	forbid := mkNote(t, svc, domain.NoteTypeTask, "Secret", domain.PrivacyCloudForbidden)

	res, err := svc.Proposals.Generate(context.Background(), "plan the quarter")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(res.Plans) != 1 || len(res.Tasks) != 1 {
		t.Fatalf("proposals = tasks:%d plans:%d, want 1+1", len(res.Tasks), len(res.Plans))
	}
	for _, p := range res.Plans {
		if p.ParentID == forbid.ID {
			t.Fatalf("plan references a forbidden note: %+v", p)
		}
	}
	for _, p := range res.Tasks {
		if p.NoteID == forbid.ID {
			t.Fatalf("task proposal references a forbidden note: %+v", p)
		}
	}
	// The stub's plan necessarily references a real note the tier could see.
	if res.Plans[0].ParentID != goal.ID && res.Plans[0].ParentID != task.ID {
		t.Fatalf("plan parent %q is not a visible note", res.Plans[0].ParentID)
	}
	// Generation is read-only: nothing was persisted.
	notes, err := st.List(context.Background(), repository.NoteFilter{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(notes) != 3 {
		t.Fatalf("generate wrote state: %d notes, want 3", len(notes))
	}
}

// TestProposalGeneratePrunesForCloud: a cloud-tier provider never sees
// local-ai notes, so its proposals can only reference public ones.
func TestProposalGeneratePrunesForCloud(t *testing.T) {
	svc, _ := newAppWithAIClient(t, ai.NewStub(domain.AITierCloud))
	mkNote(t, svc, domain.NoteTypeGoal, "Quarter", domain.PrivacyPublic)
	local := mkNote(t, svc, domain.NoteTypeTask, "Local only", domain.PrivacyLocalAI)

	res, err := svc.Proposals.Generate(context.Background(), "")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, p := range res.Plans {
		if p.ParentID == local.ID {
			t.Fatalf("cloud proposal leaked a local-ai note: %+v", p)
		}
	}
	for _, p := range res.Tasks {
		if p.NoteID == local.ID {
			t.Fatalf("cloud proposal leaked a local-ai note: %+v", p)
		}
	}
}

// TestApplyTaskAppliesDelta: a valid proposal is persisted exactly like a
// human PATCH would have applied it.
func TestApplyTaskAppliesDelta(t *testing.T) {
	svc, _ := newAppNoAI(t)
	n := mkNote(t, svc, domain.NoteTypeTask, "Refactor", domain.PrivacyPublic)
	imp := 5
	eff := 40
	status := domain.TaskStatusInProgress
	due := time.Date(2026, 10, 2, 17, 0, 0, 0, time.UTC)

	got, err := svc.Proposals.ApplyTask(context.Background(), domain.TaskProposal{
		ID:         "p1",
		NoteID:     n.ID,
		Status:     &status,
		Importance: &imp,
		EffortMin:  &eff,
		DueAt:      &due,
	})
	if err != nil {
		t.Fatalf("apply task: %v", err)
	}
	if got.Task.Status != status || got.Task.Importance != imp || got.Task.EffortMin != eff {
		t.Fatalf("proposal not applied: %+v", got.Task)
	}
	if got.Task.DueAt == nil || !got.Task.DueAt.Equal(due) {
		t.Fatalf("due not applied: %+v", got.Task.DueAt)
	}

	// Persisted: a fresh read sees the proposal's state.
	read, err := svc.Proposals.Context(context.Background(), domain.AITierLocal)
	if err != nil {
		t.Fatalf("context: %v", err)
	}
	if len(read.Notes) != 1 || read.Notes[0].Status != status {
		t.Fatalf("proposal state not persisted: %+v", read.Notes)
	}
}

// TestApplyTaskRejectedLeavesStateUntouched: an invalid proposal must not
// write anything — the note stays exactly as it was.
func TestApplyTaskRejectedLeavesStateUntouched(t *testing.T) {
	svc, _ := newAppNoAI(t)
	n := mkNote(t, svc, domain.NoteTypeTask, "Refactor", domain.PrivacyPublic)
	before := *n.Task

	bad := domain.TaskStatus("paused")
	if _, err := svc.Proposals.ApplyTask(context.Background(), domain.TaskProposal{
		ID: "p1", NoteID: n.ID, Status: &bad,
	}); !errors.Is(err, domain.ErrInvalidTaskStatus) {
		t.Fatalf("invalid status: want ErrInvalidTaskStatus, got %v", err)
	}

	read, err := svc.Notes.GetNote(context.Background(), n.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if read.Task.Status != before.Status || read.Task.Importance != before.Importance {
		t.Fatalf("rejected proposal changed state: before=%+v after=%+v", before, read.Task)
	}
}

// TestApplyTaskGuardrails: missing/deleted/non-task notes are rejected with
// the human-equivalent sentinels.
func TestApplyTaskGuardrails(t *testing.T) {
	svc, _ := newAppNoAI(t)
	info := mkNote(t, svc, domain.NoteTypeInfo, "Notes", domain.PrivacyPublic)
	task := mkNote(t, svc, domain.NoteTypeTask, "Do it", domain.PrivacyPublic)
	if err := svc.Notes.SoftDeleteNote(context.Background(), task.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if _, err := svc.Proposals.ApplyTask(context.Background(), domain.TaskProposal{ID: "p1", NoteID: "missing"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing: want ErrNotFound, got %v", err)
	}
	if _, err := svc.Proposals.ApplyTask(context.Background(), domain.TaskProposal{ID: "p1", NoteID: info.ID}); !errors.Is(err, domain.ErrInvalidTask) {
		t.Fatalf("info note: want ErrInvalidTask, got %v", err)
	}
	if _, err := svc.Proposals.ApplyTask(context.Background(), domain.TaskProposal{ID: "p1", NoteID: task.ID}); !errors.Is(err, domain.ErrNoteDeleted) {
		t.Fatalf("deleted: want ErrNoteDeleted, got %v", err)
	}
}

// TestApplyTaskRecurrenceResyncsInstances: adding a recurrence through a
// proposal behaves exactly like a human PATCH — instances materialize; an
// anchor/rule change hard-replaces the live schedule (terminal history kept).
func TestApplyTaskRecurrenceResyncsInstances(t *testing.T) {
	svc, st := newAppNoAI(t)
	task := mkNote(t, svc, domain.NoteTypeTask, "Standup prep", domain.PrivacyPublic)

	// 1. Proposal adds a weekly recurrence anchored on a due date → instances
	// materialize (weekly from Sep 21 within the 14-day horizon from the
	// frozen clock Sep 25: Sep 21/28/Oct 5).
	due := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	weekly := &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 1}
	if _, err := svc.Proposals.ApplyTask(context.Background(), domain.TaskProposal{
		ID: "p1", NoteID: task.ID, DueAt: &due, Recurrence: weekly,
	}); err != nil {
		t.Fatalf("apply recurrence: %v", err)
	}
	first, err := st.ListInstances(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("list instances: %v", err)
	}
	if len(first) != 3 {
		t.Fatalf("expected 3 instances after recurrence proposal, got %d", len(first))
	}
	for _, in := range first {
		if in.IsTerminal() {
			t.Fatalf("fresh schedule must not be terminal: %+v", in)
		}
	}

	// 2. Proposal changes the interval → the schedule hard-replaces: the
	// Sep 28 occurrence (which the interval-2 series skips) must be gone and
	// the new series must hold Sep 21 + Oct 5.
	biweekly := &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 2}
	if _, err := svc.Proposals.ApplyTask(context.Background(), domain.TaskProposal{
		ID: "p2", NoteID: task.ID, Recurrence: biweekly,
	}); err != nil {
		t.Fatalf("apply interval change: %v", err)
	}
	second, err := st.ListInstances(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("list instances: %v", err)
	}
	if len(second) != 2 {
		t.Fatalf("expected 2 instances after interval change, got %d", len(second))
	}
	skipped := time.Date(2026, 9, 28, 9, 0, 0, 0, time.UTC)
	kept := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	hasSkipped, hasKept := false, false
	for _, in := range second {
		if in.DueAt.Equal(skipped) {
			hasSkipped = true
		}
		if in.DueAt.Equal(kept) {
			hasKept = true
		}
	}
	if hasSkipped {
		t.Fatal("stale Sep 28 instance survived the resync")
	}
	if !hasKept {
		t.Fatal("resync did not materialize the new series' Oct 5 occurrence")
	}
}

// TestApplyPlanCreatesNote: applying a plan proposal creates a persisted note
// with the same invariants as a human create.
func TestApplyPlanCreatesNote(t *testing.T) {
	svc, st := newAppNoAI(t)
	n, err := svc.Proposals.ApplyPlan(context.Background(), domain.PlanProposal{
		ID:    "p1",
		Title: "Quarter objectives",
		Type:  domain.NoteTypeGoal,
	})
	if err != nil {
		t.Fatalf("apply plan: %v", err)
	}
	if n.Type != domain.NoteTypeGoal || n.Title != "Quarter objectives" {
		t.Fatalf("created note: %+v", n)
	}
	notes, _ := st.List(context.Background(), repository.NoteFilter{})
	if len(notes) != 1 {
		t.Fatalf("expected 1 note, got %d", len(notes))
	}
}

// TestApplyPlanCreatesUnderParent: a plan item attaches to an existing parent
// via the part_of DAG edge.
func TestApplyPlanCreatesUnderParent(t *testing.T) {
	svc, st := newAppNoAI(t)
	parent := mkNote(t, svc, domain.NoteTypeGoal, "Quarter", domain.PrivacyPublic)
	n, err := svc.Proposals.ApplyPlan(context.Background(), domain.PlanProposal{
		ID:       "p1",
		Title:    "Break it down",
		Type:     domain.NoteTypeTask,
		ParentID: parent.ID,
	})
	if err != nil {
		t.Fatalf("apply plan: %v", err)
	}
	rels, err := st.ListAll(context.Background())
	if err != nil {
		t.Fatalf("list relations: %v", err)
	}
	found := false
	for _, r := range rels {
		if r.Kind == domain.RelationPartOf && r.FromID == n.ID && r.ToID == parent.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("part_of relation missing: %+v", rels)
	}
}

// TestApplyPlanRejectedLeavesStateUntouched: validation happens before any
// write, so a rejected plan creates nothing.
func TestApplyPlanRejectedLeavesStateUntouched(t *testing.T) {
	svc, st := newAppNoAI(t)
	deleted := mkNote(t, svc, domain.NoteTypeInfo, "gone", domain.PrivacyPublic)
	if err := svc.Notes.SoftDeleteNote(context.Background(), deleted.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}

	cases := []struct {
		name string
		p    domain.PlanProposal
		want error
	}{
		{"empty title", domain.PlanProposal{ID: "p1", Title: "  "}, domain.ErrEmptyTitle},
		{"missing parent", domain.PlanProposal{ID: "p1", Title: "x", ParentID: "nope"}, domain.ErrNotFound},
		{"deleted parent", domain.PlanProposal{ID: "p1", Title: "x", ParentID: deleted.ID}, domain.ErrNoteDeleted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Proposals.ApplyPlan(context.Background(), tc.p); !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
			notes, _ := st.List(context.Background(), repository.NoteFilter{})
			if len(notes) != 0 {
				t.Fatalf("rejected plan wrote state: %d notes, want 0", len(notes))
			}
		})
	}
}

// TestApplyPlanRecurringTaskMaterializes: a planned task with a recurring
// schedule materializes its instances, exactly like a human create.
func TestApplyPlanRecurringTaskMaterializes(t *testing.T) {
	svc, st := newAppNoAI(t)
	due := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	n, err := svc.Proposals.ApplyPlan(context.Background(), domain.PlanProposal{
		ID:    "p1",
		Title: "Daily sync",
		Type:  domain.NoteTypeTask,
		Task: &domain.TaskAttributes{
			Status:     domain.TaskStatusPending,
			Importance: 3,
			DueAt:      &due,
			Recurrence: &domain.Recurrence{Frequency: domain.FrequencyDaily, Interval: 1},
		},
	})
	if err != nil {
		t.Fatalf("apply recurring plan: %v", err)
	}
	insts, err := st.ListInstances(context.Background(), n.ID)
	if err != nil {
		t.Fatalf("list instances: %v", err)
	}
	if len(insts) == 0 {
		t.Fatal("recurring plan task has no instances")
	}
}

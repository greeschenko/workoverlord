package domain

import (
	"errors"
	"testing"
	"time"
)

// TestPrivacyScopeAllowsAI locks the privacy × tier matrix. The rule is
// fail-closed: only scopes that explicitly permit a tier pass, and any
// unknown scope is treated as "no AI at all".
func TestPrivacyScopeAllowsAI(t *testing.T) {
	cases := []struct {
		name  string
		scope PrivacyScope
		tier  AITier
		allow bool
	}{
		{"public sees local", PrivacyPublic, AITierLocal, true},
		{"public sees cloud", PrivacyPublic, AITierCloud, true},
		{"local-ai sees local", PrivacyLocalAI, AITierLocal, true},
		{"local-ai is cloud-forbidden", PrivacyLocalAI, AITierCloud, false},
		{"cloud-forbidden sees local", PrivacyCloudForbidden, AITierLocal, false},
		{"cloud-forbidden sees cloud", PrivacyCloudForbidden, AITierCloud, false},
		{"unknown scope fails closed", PrivacyScope("bogus"), AITierLocal, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.AllowsAI(tc.tier); got != tc.allow {
				t.Fatalf("AllowsAI(%s) = %v, want %v", tc.tier, got, tc.allow)
			}
		})
	}
}

// mkTestNote builds a stored-style note without touching time-based validity
// (CreateAt/UpdatedAt are not validated).
func mkTestNote(id string, nt NoteType, title string, scope PrivacyScope) *Note {
	n, err := NewNote(id, nt, title)
	if err != nil {
		panic(err)
	}
	n.Privacy = scope
	return n
}

// TestBuildAIContextPrunesByTier verifies the whole pruning rule end to end:
// local sees public + local-ai, cloud sees only public, cloud-forbidden is
// invisible to both. Ordering is deterministic by id regardless of input order.
func TestBuildAIContextPrunesByTier(t *testing.T) {
	notes := []Note{
		*mkTestNote("n-local", NoteTypeTask, "local only", PrivacyLocalAI),
		*mkTestNote("n-public", NoteTypeTask, "anyone", PrivacyPublic),
		*mkTestNote("n-forbid", NoteTypeTask, "never", PrivacyCloudForbidden),
	}

	ctx, err := BuildAIContext(notes, AITierLocal)
	if err != nil {
		t.Fatalf("BuildAIContext(local): %v", err)
	}
	wantLocal := []string{"n-local", "n-public"}
	if got := contextIds(ctx); !equalStrings(got, wantLocal) {
		t.Fatalf("local tier sees %v, want %v", got, wantLocal)
	}

	ctx, err = BuildAIContext(notes, AITierCloud)
	if err != nil {
		t.Fatalf("BuildAIContext(cloud): %v", err)
	}
	wantCloud := []string{"n-public"}
	if got := contextIds(ctx); !equalStrings(got, wantCloud) {
		t.Fatalf("cloud tier sees %v, want %v", got, wantCloud)
	}
}

// TestBuildAIContextInvalidTier rejects tiers outside the known set.
func TestBuildAIContextInvalidTier(t *testing.T) {
	if _, err := BuildAIContext(nil, AITier("edge")); !errors.Is(err, ErrInvalidAITier) {
		t.Fatalf("expected ErrInvalidAITier, got %v", err)
	}
}

// TestBuildAIContextProjection locks which task fields enter a prompt and
// confirms non-task notes carry none of them.
func TestBuildAIContextProjection(t *testing.T) {
	due := time.Date(2026, 9, 30, 9, 0, 0, 0, time.UTC)
	task := mkTestNote("n-task", NoteTypeTask, "Wrap up", PrivacyPublic)
	task.Body = "details"
	task.Tags = []string{"go", "x"}
	task.Task = &TaskAttributes{Status: TaskStatusInProgress, Importance: 4, EffortMin: 25, DueAt: &due}

	info := mkTestNote("n-info", NoteTypeInfo, "Reference", PrivacyPublic)
	info.Body = "reading"

	ctx, err := BuildAIContext([]Note{*info, *task}, AITierLocal)
	if err != nil {
		t.Fatalf("BuildAIContext: %v", err)
	}
	if len(ctx.Notes) != 2 {
		t.Fatalf("len = %d, want 2", len(ctx.Notes))
	}
	byID := map[string]AIContextNote{}
	for _, cn := range ctx.Notes {
		byID[cn.ID] = cn
	}

	tc := byID["n-task"]
	if tc.Title != "Wrap up" || tc.Body != "details" || tc.Privacy != PrivacyPublic {
		t.Fatalf("task projection: %+v", tc)
	}
	if tc.Type != NoteTypeTask || tc.Status != TaskStatusInProgress || tc.EffortMin != 25 {
		t.Fatalf("task projection fields: %+v", tc)
	}
	if tc.DueAt == nil || !tc.DueAt.Equal(due) {
		t.Fatalf("due projection: %+v", tc.DueAt)
	}
	if len(tc.Tags) != 2 || tc.Tags[0] != "go" {
		t.Fatalf("tags projection: %v", tc.Tags)
	}

	ic := byID["n-info"]
	if ic.Type != NoteTypeInfo || ic.Status != "" || ic.EffortMin != 0 || ic.DueAt != nil {
		t.Fatalf("info note must carry no task fields: %+v", ic)
	}
}

// TestBuildAIContextDropsDeleted keeps deleted notes out of prompts entirely:
// a deleted note's content belongs to nobody, whatever its scope.
func TestBuildAIContextDropsDeleted(t *testing.T) {
	n := mkTestNote("n-del", NoteTypeTask, "gone", PrivacyPublic)
	n.DeletedAt = &time.Time{}

	ctx, err := BuildAIContext([]Note{*n}, AITierLocal)
	if err != nil {
		t.Fatalf("BuildAIContext: %v", err)
	}
	if len(ctx.Notes) != 0 {
		t.Fatalf("deleted note leaked into context: %+v", ctx.Notes)
	}
}

// TestBuildAIContextDeterministic locks the id-ordered output regardless of
// the caller's slice order, so provider prompts are stable.
func TestBuildAIContextDeterministic(t *testing.T) {
	a := mkTestNote("a", NoteTypeInfo, "A", PrivacyPublic)
	b := mkTestNote("b", NoteTypeInfo, "B", PrivacyPublic)
	c := mkTestNote("c", NoteTypeInfo, "C", PrivacyPublic)

	ctx, err := BuildAIContext([]Note{*c, *a, *b}, AITierLocal)
	if err != nil {
		t.Fatalf("BuildAIContext: %v", err)
	}
	if got := contextIds(ctx); !equalStrings(got, []string{"a", "b", "c"}) {
		t.Fatalf("context order = %v, want [a b c]", got)
	}
}

func contextIds(ctx AIContext) []string {
	ids := make([]string, 0, len(ctx.Notes))
	for _, n := range ctx.Notes {
		ids = append(ids, n.ID)
	}
	return ids
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

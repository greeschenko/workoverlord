package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/storage/memory"
)

func newAgentServices(t *testing.T, opts ...Option) (*Services, context.Context) {
	t.Helper()
	store := memory.New()
	svc := New(store, memory.NewBlobStore(), opts...)
	ctx := context.Background()
	return svc, ctx
}

func seedAgentNote(t *testing.T, svc *Services, ctx context.Context, id, title string, privacy domain.PrivacyScope) *domain.Note {
	t.Helper()
	n, err := domain.NewNote(id, domain.NoteTypeInfo, title)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.SetPrivacy(privacy); err != nil {
		t.Fatal(err)
	}
	n.SetBody("body of " + title)
	n.SetTags([]string{"agent"})
	if err := svc.Notes.store.Create(ctx, n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAgentReadsOnlyVisibleTier(t *testing.T) {
	svc, ctx := newAgentServices(t) // default tier cloud = public only
	seedAgentNote(t, svc, ctx, "pub", "Public", domain.PrivacyPublic)
	seedAgentNote(t, svc, ctx, "local", "Local", domain.PrivacyLocalAI)
	seedAgentNote(t, svc, ctx, "secret", "Secret", domain.PrivacyCloudForbidden)
	gone := seedAgentNote(t, svc, ctx, "gone", "Gone", domain.PrivacyPublic)
	if err := svc.Notes.store.SoftDelete(ctx, gone.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	notes, err := svc.Agent.ListNotes(ctx, AgentListInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].ID != "pub" {
		t.Fatalf("cloud tier must see only public notes: %+v", notes)
	}
	if _, err := svc.Agent.GetNote(ctx, "local"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("hidden note must look not-found: %v", err)
	}
	if _, err := svc.Agent.GetNote(ctx, "gone"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted note must look not-found: %v", err)
	}

	localSvc := New(memory.New(), memory.NewBlobStore(), WithAgentTier(domain.AITierLocal))
	seedAgentNote(t, localSvc, ctx, "local", "Local", domain.PrivacyLocalAI)
	seeded, err := localSvc.Agent.GetNote(ctx, "local")
	if err != nil || seeded.Note.Title != "Local" {
		t.Fatalf("local tier should see local-ai: %+v err=%v", seeded, err)
	}
	localSvc.Agent.writeEnabled = true
	if err := localSvc.Notes.store.Create(ctx, mustNote(t, "secret", "Secret", domain.PrivacyCloudForbidden)); err != nil {
		t.Fatal(err)
	}
	if _, err := localSvc.Agent.GetNote(ctx, "secret"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cloud-forbidden must never be visible: %v", err)
	}
}

func mustNote(t *testing.T, id, title string, privacy domain.PrivacyScope) *domain.Note {
	t.Helper()
	n, err := domain.NewNote(id, domain.NoteTypeInfo, title)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.SetPrivacy(privacy); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAgentWritesAndWorkspaceOperations(t *testing.T) {
	svc, ctx := newAgentServices(t)
	// Parent must be visible; create defaults privacy to public.
	parent := seedAgentNote(t, svc, ctx, "parent", "Parent", domain.PrivacyPublic)
	created, err := svc.Agent.CreateNote(ctx, AgentCreateInput{
		Type: domain.NoteTypeInfo, Title: "Child", Body: "hello", Tags: []string{"x"},
		ParentIDs: []string{parent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Note.Privacy != domain.PrivacyPublic || created.Note.Title != "Child" ||
		len(created.Relations) != 1 || created.Relations[0].Kind != domain.RelationPartOf {
		t.Fatalf("created note: %+v", created)
	}
	id := created.Note.ID

	// Update + append.
	title := "Renamed"
	if _, err := svc.Agent.UpdateNote(ctx, id, AgentUpdateInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Agent.AppendBody(ctx, id, " more"); err != nil {
		t.Fatal(err)
	}
	detail, _ := svc.Agent.GetNote(ctx, id)
	if detail.Note.Title != "Renamed" || detail.Note.Body != "hello more" {
		t.Fatalf("update/append failed: %+v", detail.Note)
	}

	// Task conversion + replace task.
	if _, err := svc.Agent.ConvertType(ctx, id, domain.NoteTypeTask); err != nil {
		t.Fatal(err)
	}
	due := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	if _, err := svc.Agent.ReplaceTask(ctx, id, domain.TaskAttributes{
		Status: domain.TaskStatusPending, Importance: 5, EffortMin: 30, DueAt: &due,
	}); err != nil {
		t.Fatal(err)
	}
	detail, _ = svc.Agent.GetNote(ctx, id)
	if detail.Note.Task == nil || detail.Note.Task.Importance != 5 || detail.Note.Task.Status != domain.TaskStatusPending {
		t.Fatalf("task not replaced: %+v", detail.Note.Task)
	}

	// Positions.
	pos, err := svc.Agent.SetPositions(ctx, []AgentPositionInput{{Kind: "note", NodeID: id, X: 10, Y: 20}})
	if err != nil || len(pos) != 1 || pos[0].X != 10 || pos[0].Y != 20 {
		t.Fatalf("positions: %+v err=%v", pos, err)
	}
	stored, _ := svc.Agent.ListPositions(ctx)
	if len(stored) != 1 {
		t.Fatalf("list positions: %+v", stored)
	}

	// Execution lifecycle.
	ex, err := svc.Agent.StartExecution(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	ended, err := svc.Agent.EndExecution(ctx, id, domain.ExecutionStatusDone, 15)
	if err != nil || ended.Status != domain.ExecutionStatusDone || ended.ID != ex.ID {
		t.Fatalf("execution: %+v err=%v", ended, err)
	}

	// Link attachment, delete and restore.
	att, err := svc.Agent.AddLink(ctx, id, "https://example.com/page", "Example")
	if err != nil {
		t.Fatal(err)
	}
	if att.Kind != domain.AttachmentKindLink {
		t.Fatalf("link kind: %+v", att)
	}
	if err := svc.Agent.DeleteAttachment(ctx, att.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Agent.ListAttachments(ctx, id); err != nil {
		t.Fatal(err)
	}
	restored, err := svc.Agent.RestoreAttachment(ctx, att.ID)
	if err != nil || restored.IsDeleted() {
		t.Fatalf("restore attachment: %+v err=%v", restored, err)
	}

	// Delete/restore note.
	if err := svc.Agent.DeleteNote(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Agent.GetNote(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted note visible: %v", err)
	}
	if _, err := svc.Agent.RestoreNote(ctx, id); err != nil {
		t.Fatalf("restore note: %v", err)
	}
}

func TestAgentMoveNoteRejectsCyclesAndDisabledWrites(t *testing.T) {
	svc, ctx := newAgentServices(t)
	a := seedAgentNote(t, svc, ctx, "a", "A", domain.PrivacyPublic)
	b := seedAgentNote(t, svc, ctx, "b", "B", domain.PrivacyPublic)
	if err := svc.Graph.AddRelation(ctx, b.ID, a.ID, domain.RelationPartOf); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Agent.MoveNote(ctx, a.ID, []string{b.ID}); !errors.Is(err, domain.ErrCycle) {
		t.Fatalf("move cycle: %v", err)
	}
	if _, err := svc.Agent.MoveNote(ctx, b.ID, nil); err != nil {
		t.Fatalf("detach to root: %v", err)
	}

	readOnly := New(memory.New(), memory.NewBlobStore(), WithAgentWrite(false))
	seedAgentNote(t, readOnly, ctx, "ro", "RO", domain.PrivacyPublic)
	if _, err := readOnly.Agent.CreateNote(ctx, AgentCreateInput{Title: "Nope"}); !errors.Is(err, ErrAgentWriteDisabled) {
		t.Fatalf("read-only write: %v", err)
	}
}

func TestAgentHiddenNotesNeverLeakInRelationsOrAttachments(t *testing.T) {
	svc, ctx := newAgentServices(t)
	pub := seedAgentNote(t, svc, ctx, "pub", "Public", domain.PrivacyPublic)
	secret := seedAgentNote(t, svc, ctx, "secret", "Secret", domain.PrivacyLocalAI)
	if err := svc.Graph.AddRelation(ctx, pub.ID, secret.ID, domain.RelationRelatedTo); err != nil {
		t.Fatal(err)
	}
	secretAtt := mustUploadSecret(t, svc, ctx, secret.ID)
	if err := svc.Attachments.store.LinkAttachment(ctx, domain.AttachmentLink{AttachmentID: secretAtt.ID, NoteID: pub.ID}); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.Agent.GetNote(ctx, pub.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Relations) != 0 {
		t.Fatalf("hidden relation leaked: %+v", detail.Relations)
	}
	if len(detail.Attachments) != 0 {
		t.Fatalf("hidden attachment leaked: %+v", detail.Attachments)
	}
	_ = secretAtt
}

func mustUploadSecret(t *testing.T, svc *Services, ctx context.Context, noteID string) *domain.Attachment {
	t.Helper()
	a, err := domain.NewAttachment("secret-att", noteID, "secret.txt", "text/plain", 2,
		strings.Repeat("a", 64), strings.Repeat("a", 64), domain.PrivacyLocalAI)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Notes.store.CreateAttachment(ctx, a); err != nil {
		t.Fatal(err)
	}
	return a
}

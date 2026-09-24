package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/memory"
)

func newApp(t *testing.T) (*Services, repository.Store) {
	t.Helper()
	store := memory.New()
	return New(store, memory.NewBlobStore()), store
}

func seedNote(store repository.Store, id string, nt domain.NoteType, title string) *domain.Note {
	n, _ := domain.NewNote(id, nt, title)
	if err := store.Create(context.Background(), n); err != nil {
		panic(err)
	}
	return n
}

func TestCreateNote(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()

	n, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "   Hello  "})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if n.ID == "" {
		t.Fatalf("id must be generated")
	}
	if n.Title != "Hello" {
		t.Fatalf("title must be trimmed, got %q", n.Title)
	}
	if n.Privacy != domain.PrivacyPublic {
		t.Fatalf("default privacy must be public")
	}

	got, _ := store.Get(ctx, n.ID)
	if got.Title != "Hello" {
		t.Fatalf("not persisted: %+v", got)
	}
}

func TestCreateNoteValidation(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()

	if _, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteType("bogus"), Title: "x"}); err == nil {
		t.Fatalf("invalid type must be rejected")
	}
	if _, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "  "}); err == nil {
		t.Fatalf("empty title must be rejected")
	}
	// Task attributes on a non-task note must be rejected.
	if _, err := svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type: domain.NoteTypeInfo, Title: "x", Task: &domain.TaskAttributes{Importance: 2},
	}); err == nil {
		t.Fatalf("task attributes on info note must be rejected")
	}
}

func TestCreateTaskNoteWithCustomAttributes(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	due := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

	n, err := svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type: domain.NoteTypeTask, Title: "Ship",
		Task: &domain.TaskAttributes{Status: domain.TaskStatusPending, Importance: 5, EffortMin: 120, DueAt: &due},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if n.Task == nil || n.Task.Importance != 5 || n.Task.EffortMin != 120 || n.Task.DueAt == nil {
		t.Fatalf("custom task attributes not applied: %+v", n.Task)
	}
}

func TestGetNotFound(t *testing.T) {
	svc, _ := newApp(t)
	if _, err := svc.Notes.GetNote(context.Background(), "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPromoteNote(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	n, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Idea"})

	got, err := svc.Notes.PromoteNote(ctx, n.ID, domain.TaskAttributes{Importance: 4})
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if got.Type != domain.NoteTypeTask || got.Task.Importance != 4 {
		t.Fatalf("promote failed: %+v", got.Task)
	}
	if _, err := svc.Notes.PromoteNote(ctx, n.ID, domain.TaskAttributes{}); !errors.Is(err, domain.ErrAlreadyActionable) {
		t.Fatalf("second promote must fail with ErrAlreadyActionable, got %v", err)
	}
}

func TestPromoteDeletedNoteFails(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	n, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "x"})
	_ = svc.Notes.SoftDeleteNote(ctx, n.ID)
	if _, err := svc.Notes.PromoteNote(ctx, n.ID, domain.TaskAttributes{}); !errors.Is(err, domain.ErrNoteDeleted) {
		t.Fatalf("expected ErrNoteDeleted, got %v", err)
	}
}

func TestDemoteBlockedByChildren(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	parent, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeTask, Title: "Parent task"})
	child := seedNote(store, "child-1", domain.NoteTypeInfo, "Child")
	if err := svc.Graph.AddRelation(ctx, child.ID, parent.ID, domain.RelationPartOf); err != nil {
		t.Fatalf("add relation: %v", err)
	}
	if _, err := svc.Notes.DemoteNote(ctx, parent.ID); !errors.Is(err, domain.ErrDemoteBlocked) {
		t.Fatalf("demote with children must be blocked, got %v", err)
	}
}

func TestDemoteBlockedByDependents(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	auth, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeTask, Title: "Auth"})
	billing, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeTask, Title: "Billing"})
	if err := svc.Graph.AddRelation(ctx, billing.ID, auth.ID, domain.RelationDependsOn); err != nil {
		t.Fatalf("add relation: %v", err)
	}
	if _, err := svc.Notes.DemoteNote(ctx, auth.ID); !errors.Is(err, domain.ErrDemoteBlocked) {
		t.Fatalf("demote with dependents must be blocked, got %v", err)
	}
}

func TestDemoteSucceedsWithoutRelations(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	n, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeTask, Title: "Task"})
	got, err := svc.Notes.DemoteNote(ctx, n.ID)
	if err != nil {
		t.Fatalf("demote: %v", err)
	}
	if got.Type != domain.NoteTypeInfo || got.Task != nil {
		t.Fatalf("demote failed: %+v", got)
	}
}

func TestUpdateNote(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	n, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Before"})

	title := "After"
	tags := []string{"a", "b"}
	got, err := svc.Notes.UpdateNote(ctx, n.ID, UpdateNoteInput{Title: &title, Tags: &tags})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if got.Title != "After" || len(got.Tags) != 2 {
		t.Fatalf("update failed: %+v", got)
	}
	if _, err := svc.Notes.UpdateNote(ctx, "nope", UpdateNoteInput{Title: &title}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestSoftDeleteNote(t *testing.T) {
	svc, _ := newApp(t)
	ctx := context.Background()
	n, _ := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "x"})
	if err := svc.Notes.SoftDeleteNote(ctx, n.ID); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	got, _ := svc.Notes.GetNote(ctx, n.ID)
	if !got.IsDeleted() {
		t.Fatalf("note must be deleted")
	}
	if err := svc.Notes.SoftDeleteNote(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestAddRelationValidatesEndpoints(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	a := seedNote(store, "a", domain.NoteTypeTask, "A")
	gone := seedNote(store, "gone", domain.NoteTypeInfo, "Gone")
	_ = store.SoftDelete(ctx, "gone", time.Now())

	if err := svc.Graph.AddRelation(ctx, a.ID, "missing", domain.RelationDependsOn); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing endpoint must be rejected, got %v", err)
	}
	if err := svc.Graph.AddRelation(ctx, a.ID, gone.ID, domain.RelationDependsOn); !errors.Is(err, domain.ErrNoteDeleted) {
		t.Fatalf("deleted endpoint must be rejected, got %v", err)
	}
}

func TestAddRelationInvocations(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	a := seedNote(store, "a", domain.NoteTypeTask, "A")
	b := seedNote(store, "b", domain.NoteTypeTask, "B")
	c := seedNote(store, "c", domain.NoteTypeTask, "C")

	// Self relation.
	if err := svc.Graph.AddRelation(ctx, a.ID, a.ID, domain.RelationDependsOn); !errors.Is(err, domain.ErrSelfRelation) {
		t.Fatalf("self relation must be rejected, got %v", err)
	}
	// Dependencies a->b, b->c, then c->a must form a cycle.
	if err := svc.Graph.AddRelation(ctx, a.ID, b.ID, domain.RelationDependsOn); err != nil {
		t.Fatal(err)
	}
	if err := svc.Graph.AddRelation(ctx, b.ID, c.ID, domain.RelationDependsOn); err != nil {
		t.Fatal(err)
	}
	if err := svc.Graph.AddRelation(ctx, c.ID, a.ID, domain.RelationDependsOn); !errors.Is(err, domain.ErrCycle) {
		t.Fatalf("cycle must be rejected, got %v", err)
	}
	// Duplicate.
	if err := svc.Graph.AddRelation(ctx, a.ID, b.ID, domain.RelationDependsOn); !errors.Is(err, domain.ErrDuplicateRelation) {
		t.Fatalf("duplicate must be rejected, got %v", err)
	}
	// Related_to canonicalization.
	if err := svc.Graph.AddRelation(ctx, b.ID, a.ID, domain.RelationRelatedTo); err != nil {
		t.Fatal(err)
	}
	rels, _ := store.ListAll(ctx)
	var related *domain.Relation
	for i := range rels {
		if rels[i].Kind == domain.RelationRelatedTo {
			related = &rels[i]
		}
	}
	if related == nil || related.FromID != a.ID || related.ToID != b.ID {
		t.Fatalf("related_to must be canonicalized a->b, got %+v", related)
	}
	// Remove idempotent.
	if err := svc.Graph.RemoveRelation(ctx, a.ID, b.ID, domain.RelationDependsOn); err != nil {
		t.Fatal(err)
	}
	if err := svc.Graph.RemoveRelation(ctx, a.ID, b.ID, domain.RelationDependsOn); err != nil {
		t.Fatalf("remove must be idempotent: %v", err)
	}
}

func TestGraphTraversal(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	// root -> [l1, l2] ; l1 -> l1kid
	root := seedNote(store, "root", domain.NoteTypePlan, "Root")
	_ = seedNote(store, "l1", domain.NoteTypeTask, "Leaf 1")
	_ = seedNote(store, "l2", domain.NoteTypeTask, "Leaf 2")
	_ = seedNote(store, "l1kid", domain.NoteTypeTask, "Kid")
	for _, r := range []struct {
		f, t string
		k    domain.RelationKind
	}{
		{"l1", "root", domain.RelationPartOf},
		{"l2", "root", domain.RelationPartOf},
		{"l1kid", "l1", domain.RelationPartOf},
	} {
		if err := svc.Graph.AddRelation(ctx, r.f, r.t, r.k); err != nil {
			t.Fatal(err)
		}
	}

	g1, err := svc.Graph.Graph(ctx, root.ID, GraphOptions{Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(g1.Nodes) != 3 {
		t.Fatalf("depth 1 must see root + 2 children, got %d", len(g1.Nodes))
	}
	for _, id := range []string{"root", "l1", "l2"} {
		if _, ok := g1.Nodes[id]; !ok {
			t.Fatalf("missing node %s", id)
		}
	}
	if _, ok := g1.Nodes["l1kid"]; ok {
		t.Fatalf("depth 1 must not reach grandchild")
	}

	g2, _ := svc.Graph.Graph(ctx, root.ID, GraphOptions{Depth: 2})
	if _, ok := g2.Nodes["l1kid"]; !ok {
		t.Fatalf("depth 2 must reach grandchild")
	}
}

func TestGraphKindFilterAndDerivedBlocks(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	a := seedNote(store, "a", domain.NoteTypeTask, "A")
	b := seedNote(store, "b", domain.NoteTypeTask, "B")
	_ = svc.Graph.AddRelation(ctx, a.ID, b.ID, domain.RelationDependsOn)

	countKinds := func(g *Graph) (depends, blocks bool) {
		for _, e := range g.Edges {
			switch e.Kind {
			case domain.RelationDependsOn:
				depends = true
			case domain.RelationBlockedBy:
				blocks = true
			}
		}
		return
	}

	// Exact filter: asks for depends_on, gets depends_on only.
	g, err := svc.Graph.Graph(ctx, a.ID, GraphOptions{Depth: 1, Kinds: []domain.RelationKind{domain.RelationDependsOn}})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(g.Nodes))
	}
	if d, b := countKinds(g); !d || b {
		t.Fatalf("depends_on filter must return only depends_on edges: %+v", g.Edges)
	}

	// Exact filter: asks for derived blocks, gets blocks only.
	g2, _ := svc.Graph.Graph(ctx, a.ID, GraphOptions{Depth: 1, Kinds: []domain.RelationKind{domain.RelationBlockedBy}})
	if d, b := countKinds(g2); d || !b {
		t.Fatalf("blocks filter must return only derived blocks: %+v", g2.Edges)
	}

	// No filter: stored edge AND its derived inverse.
	g3, _ := svc.Graph.Graph(ctx, a.ID, GraphOptions{Depth: 1})
	if d, b := countKinds(g3); !d || !b {
		t.Fatalf("no filter must include stored depends_on and derived blocks: %+v", g3.Edges)
	}

	// Kind filter unrelated to the edge removes it entirely.
	g4, _ := svc.Graph.Graph(ctx, a.ID, GraphOptions{Depth: 1, Kinds: []domain.RelationKind{domain.RelationPartOf}})
	if len(g4.Edges) != 0 {
		t.Fatalf("part_of filter must exclude depends_on edges: %+v", g4.Edges)
	}
	if len(g4.Nodes) != 1 {
		t.Fatalf("kind filter should still return the root node")
	}
}

func TestGraphMissingRoot(t *testing.T) {
	svc, _ := newApp(t)
	if _, err := svc.Graph.Graph(context.Background(), "nope", GraphOptions{Depth: 1}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestRootsChildrenParentsBacklinks(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	root := seedNote(store, "root", domain.NoteTypePlan, "Root")
	child1 := seedNote(store, "c1", domain.NoteTypeTask, "Child 1")
	child2 := seedNote(store, "c2", domain.NoteTypeTask, "Child 2")
	back := seedNote(store, "back", domain.NoteTypeInfo, "Backlink source")
	_ = svc.Graph.AddRelation(ctx, child1.ID, root.ID, domain.RelationPartOf)
	_ = svc.Graph.AddRelation(ctx, child2.ID, root.ID, domain.RelationPartOf)
	_ = svc.Graph.AddRelation(ctx, back.ID, child1.ID, domain.RelationRelatedTo)

	roots, err := svc.Graph.Roots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Both `root` and `back` have no part_of parent, so both are roots.
	if len(roots) != 2 {
		t.Fatalf("expected 2 roots (root, back), got %d: %+v", len(roots), roots)
	}
	rootFound := false
	for _, r := range roots {
		if r.ID == "root" {
			rootFound = true
		}
	}
	if !rootFound {
		t.Fatalf("root must be among roots: %+v", roots)
	}

	kids, _ := svc.Graph.Children(ctx, root.ID)
	if len(kids) != 2 {
		t.Fatalf("expected 2 children, got %d", len(kids))
	}
	parents, _ := svc.Graph.Parents(ctx, child1.ID)
	if len(parents) != 1 || parents[0].ID != "root" {
		t.Fatalf("expected parent root, got %+v", parents)
	}

	bkl, err := svc.Graph.Backlinks(ctx, child1.ID)
	if err != nil {
		t.Fatal(err)
	}
	// child1's part_of edge points at root (outgoing); only the related_to
	// note points back at child1.
	if len(bkl) != 1 || bkl[0].Note.ID != "back" {
		t.Fatalf("expected single related_to backlink (back), got %+v", bkl)
	}

	rootLinks, err := svc.Graph.Backlinks(ctx, root.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Both children point at root via part_of.
	if len(rootLinks) != 2 {
		t.Fatalf("expected 2 backlinks on root, got %d: %+v", len(rootLinks), rootLinks)
	}
	foundC1, foundC2 := false, false
	for _, bl := range rootLinks {
		switch bl.Note.ID {
		case "c1":
			foundC1 = true
		case "c2":
			foundC2 = true
		}
	}
	if !foundC1 || !foundC2 {
		t.Fatalf("expected backlinks c1 and c2 on root, got %+v", rootLinks)
	}
}

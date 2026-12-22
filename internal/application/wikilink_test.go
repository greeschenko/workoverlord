package application

import (
	"context"
	"strings"
	"testing"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

func liveNotesByTitle(t *testing.T, store repository.Store) map[string][]*domain.Note {
	t.Helper()
	notes, err := store.List(context.Background(), repository.NoteFilter{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]*domain.Note{}
	for _, n := range notes {
		out[n.Title] = append(out[n.Title], n)
	}
	return out
}

func TestCreateAndUpdateBodyAutoCreatesMissingWikiTargets(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	source, err := svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type:    domain.NoteTypeInfo,
		Title:   "Source",
		Body:    "See [[New Note]] and [[New Note|alias]], self [[Source]], and `[[Code]]`.",
		Privacy: domain.PrivacyLocalAI,
	})
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	byTitle := liveNotesByTitle(t, store)
	if len(byTitle["Source"]) != 1 || len(byTitle["New Note"]) != 1 || len(byTitle["Code"]) != 0 {
		t.Fatalf("auto-created notes: %+v", byTitle)
	}
	created := byTitle["New Note"][0]
	if created.ID == source.ID || created.Type != domain.NoteTypeInfo || created.Privacy != domain.PrivacyLocalAI {
		t.Fatalf("created target must be info and inherit privacy: %+v", created)
	}
	if created.Body != "" {
		t.Fatalf("created target body must be empty: %q", created.Body)
	}

	// Saving a body with a new link creates only that missing target; removing
	// a link never deletes the note it referenced.
	body := "Now [[Second Note]] and [[New Note]]."
	if _, err := svc.Notes.UpdateNote(ctx, source.ID, UpdateNoteInput{Body: &body}); err != nil {
		t.Fatalf("update body: %v", err)
	}
	byTitle = liveNotesByTitle(t, store)
	if len(byTitle["Second Note"]) != 1 || len(byTitle["New Note"]) != 1 {
		t.Fatalf("updated auto-created notes: %+v", byTitle)
	}
	body = "Removed both links."
	if _, err := svc.Notes.UpdateNote(ctx, source.ID, UpdateNoteInput{Body: &body}); err != nil {
		t.Fatalf("remove links: %v", err)
	}
	byTitle = liveNotesByTitle(t, store)
	if len(byTitle["Second Note"]) != 1 || len(byTitle["New Note"]) != 1 {
		t.Fatalf("removing links must not delete notes: %+v", byTitle)
	}
}

func TestWikiTargetsSkipAmbiguousAndCreateAfterSoftDelete(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	if _, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Dup"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Dup"}); err != nil {
		t.Fatal(err)
	}
	gone, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Gone"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Notes.SoftDeleteNote(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	source, err := svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type:  domain.NoteTypeInfo,
		Title: "Source",
		Body:  "[[Dup]] and [[Gone]]",
	})
	if err != nil {
		t.Fatal(err)
	}
	byTitle := liveNotesByTitle(t, store)
	if len(byTitle["Dup"]) != 2 {
		t.Fatalf("ambiguous title must not auto-create: %+v", byTitle)
	}
	if len(byTitle["Gone"]) != 1 || byTitle["Gone"][0].ID == gone.ID {
		t.Fatalf("trashed target is missing and gets a fresh note: %+v", byTitle["Gone"])
	}

	snap, err := svc.Graph.Snapshot(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.WikiLinks) < 2 {
		t.Fatalf("snapshot wiki_link entries missing: %+v", snap.WikiLinks)
	}
	statuses := map[string]domain.WikiLinkStatus{}
	for _, l := range snap.WikiLinks {
		if l.FromID == source.ID {
			statuses[l.Target] = l.Status
		}
	}
	if statuses["Dup"] != domain.WikiLinkAmbiguous || statuses["Gone"] != domain.WikiLinkResolved {
		t.Fatalf("snapshot statuses: %+v", statuses)
	}
}

func TestRenameRewritesWikiLinksToRenamedNote(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	target, err := svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type:  domain.NoteTypeInfo,
		Title: "Old Target",
		Body:  "Self reference [[Old Target]].",
	})
	if err != nil {
		t.Fatal(err)
	}
	source, err := svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type:  domain.NoteTypeInfo,
		Title: "Source",
		Body:  "[[Old Target]] and [[Old Target|Alias]] and `[[Old Target]]`.",
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type:  domain.NoteTypeInfo,
		Title: "Other",
		Body:  "Mentions [[old target]] only.",
	})
	if err != nil {
		t.Fatal(err)
	}
	newTitle := "New Target"
	renamed, err := svc.Notes.UpdateNote(ctx, target.ID, UpdateNoteInput{Title: &newTitle})
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if renamed.Title != newTitle {
		t.Fatalf("renamed title: %q", renamed.Title)
	}
	loaded, err := store.Get(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Body != "[[New Target]] and [[New Target|Alias]] and `[[Old Target]]`." {
		t.Fatalf("source body after rename: %q", loaded.Body)
	}
	self, err := store.Get(ctx, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if self.Body != "Self reference [[New Target]]." {
		t.Fatalf("self body after rename: %q", self.Body)
	}
	otherLoaded, err := store.Get(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if otherLoaded.Body != "Mentions [[New Target]] only." {
		t.Fatalf("case-insensitive link rewrite: %q", otherLoaded.Body)
	}
	// No stray old-target notes were created during the rename.
	if strings.Contains(loaded.Body, "[[Old Target]]`") == false {
		t.Fatalf("code span must remain untouched: %q", loaded.Body)
	}
}

func TestRenameWithDuplicateTitlesOnlyRewritesResolvedLinks(t *testing.T) {
	svc, store := newApp(t)
	ctx := context.Background()
	first, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "Foo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Notes.CreateNote(ctx, CreateNoteInput{Type: domain.NoteTypeInfo, Title: "foo"}); err != nil {
		t.Fatal(err)
	}
	source, err := svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type:  domain.NoteTypeInfo,
		Title: "Source",
		Body:  "exact [[Foo]] other [[foo]] ambiguous [[FOO]]",
	})
	if err != nil {
		t.Fatal(err)
	}
	newTitle := "Bar"
	if _, err := svc.Notes.UpdateNote(ctx, first.ID, UpdateNoteInput{Title: &newTitle}); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Get(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := "exact [[Bar]] other [[foo]] ambiguous [[FOO]]"
	if loaded.Body != want {
		t.Fatalf("duplicate rename body:\n got %q\nwant %q", loaded.Body, want)
	}
}

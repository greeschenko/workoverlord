package application

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/memory"
)

type exportFixture struct {
	ctx     context.Context
	svc     *Services
	store   repository.Store
	due     time.Time
	created time.Time
	note    *domain.Note
	goal    *domain.Note
	gone    *domain.Note
	file    *domain.Attachment
}

func seedExportFixture(t *testing.T) *exportFixture {
	t.Helper()
	svc, store := newApp(t)
	ctx := context.Background()
	created := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	due := time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)

	n, err := domain.NewNote("exp-task", domain.NoteTypeTask, "Write report")
	if err != nil {
		t.Fatal(err)
	}
	n.CreatedAt = created
	n.UpdatedAt = created
	n.SetBody("# Report\n\nShip the portable export.")
	n.SetTags([]string{"work", "urgent"})
	if err := n.SetPrivacy(domain.PrivacyLocalAI); err != nil {
		t.Fatal(err)
	}
	if err := n.UpdateTask(domain.TaskAttributes{
		Status:     domain.TaskStatusPending,
		Importance: 4,
		EffortMin:  45,
		DueAt:      &due,
		Recurrence: &domain.Recurrence{Frequency: domain.FrequencyWeekly, Interval: 2},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(ctx, n); err != nil {
		t.Fatal(err)
	}

	goal, err := domain.NewNote("exp-goal", domain.NoteTypeGoal, "Ship v1")
	if err != nil {
		t.Fatal(err)
	}
	goal.CreatedAt = created.Add(time.Minute)
	goal.UpdatedAt = goal.CreatedAt
	goal.SetBody("Goal body")
	if err := store.Create(ctx, goal); err != nil {
		t.Fatal(err)
	}

	if err := store.Add(ctx, domain.Relation{
		FromID: n.ID, ToID: goal.ID, Kind: domain.RelationPartOf,
	}); err != nil {
		t.Fatal(err)
	}

	gone, err := domain.NewNote("exp-gone", domain.NoteTypeInfo, "Deleted note")
	if err != nil {
		t.Fatal(err)
	}
	gone.CreatedAt = created
	gone.UpdatedAt = created
	gone.SoftDelete(created.Add(time.Hour))
	if err := store.Create(ctx, gone); err != nil {
		t.Fatal(err)
	}

	if err := store.UpsertCanvasNodes(ctx, []domain.CanvasNode{
		{Kind: domain.CanvasNodeNote, NodeID: n.ID, X: 120, Y: -40, Pinned: true, UpdatedAt: created},
		{Kind: domain.CanvasNodeNote, NodeID: goal.ID, X: -300, Y: 80, UpdatedAt: created},
	}); err != nil {
		t.Fatal(err)
	}

	file, err := svc.Attachments.Upload(ctx, UploadInput{
		NoteID:   n.ID,
		Filename: "spec.txt",
		MIME:     "text/plain",
		Content:  strings.NewReader("attachment payload"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Attachments.Link(ctx, file.ID, goal.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertCanvasNodes(ctx, []domain.CanvasNode{
		{Kind: domain.CanvasNodeAttachment, NodeID: file.ID, X: 40, Y: 40, UpdatedAt: created},
	}); err != nil {
		t.Fatal(err)
	}

	return &exportFixture{ctx: ctx, svc: svc, store: store, due: due, created: created, note: n, goal: goal, gone: gone, file: file}
}

func exportJSON(t *testing.T, svc *Services, ctx context.Context) ([]byte, ExportBundle) {
	t.Helper()
	var buf bytes.Buffer
	if err := svc.Export.WriteJSON(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	var bundle ExportBundle
	if err := json.Unmarshal(buf.Bytes(), &bundle); err != nil {
		t.Fatalf("decode export: %v\n%s", err, buf.String())
	}
	return buf.Bytes(), bundle
}

func exportMarkdown(t *testing.T, svc *Services, ctx context.Context) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := svc.Export.WriteMarkdown(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExportJSONContainsGraphButNoBlobs(t *testing.T) {
	f := seedExportFixture(t)
	raw, bundle := exportJSON(t, f.svc, f.ctx)

	if bundle.Format != ExportFormat || bundle.Version != ExportVersion {
		t.Fatalf("unexpected header: %s v%d", bundle.Format, bundle.Version)
	}
	if bundle.BlobsIncluded {
		t.Fatal("JSON export must advertise that blob bytes are not included")
	}
	if len(bundle.Notes) != 3 {
		t.Fatalf("want 3 notes incl. deleted, got %d", len(bundle.Notes))
	}
	var task *domain.Note
	for _, n := range bundle.Notes {
		if n.ID == f.note.ID {
			task = n
		}
	}
	if task == nil || task.Body == "" || task.Task == nil || task.Task.Importance != 4 {
		t.Fatalf("task not exported faithfully: %+v", task)
	}
	if len(bundle.Relations) != 1 || bundle.Relations[0].Kind != domain.RelationPartOf {
		t.Fatalf("relations missing: %+v", bundle.Relations)
	}
	if len(bundle.Attachments) != 1 || bundle.Attachments[0].Filename != "spec.txt" {
		t.Fatalf("attachments missing: %+v", bundle.Attachments)
	}
	if len(bundle.AttachmentLinks) != 1 {
		t.Fatalf("attachment links missing: %+v", bundle.AttachmentLinks)
	}
	if len(bundle.CanvasNodes) != 3 {
		t.Fatalf("canvas nodes missing: %+v", bundle.CanvasNodes)
	}
	if bytes.Contains(raw, []byte("attachment payload")) {
		t.Fatal("JSON export embedded a blob; it must stay metadata-only")
	}
}

func TestImportJSONRestoresGraphAndRequiresExistingBlobs(t *testing.T) {
	source := seedExportFixture(t)
	raw, _ := exportJSON(t, source.svc, source.ctx)

	targetSvc, targetStore := newApp(t)
	result, err := targetSvc.Export.Import(context.Background(), raw, ImportMerge)
	if err != nil {
		t.Fatal(err)
	}

	if result.NotesCreated != 3 || result.RelationsAdded != 1 || result.CanvasUpdated != 2 || result.CanvasSkipped != 1 {
		t.Fatalf("unexpected import result: %+v", result)
	}
	if result.AttachmentsSkipped != 1 || result.AttachmentsCreated != 0 {
		t.Fatalf("JSON import must skip attachments without bytes: %+v", result)
	}
	note, err := targetStore.Get(context.Background(), source.note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if note.Title != "Write report" || note.Body != source.note.Body || note.Task == nil || note.Task.EffortMin != 45 {
		t.Fatalf("note not restored: %+v", note)
	}
	if note.Privacy != domain.PrivacyLocalAI || len(note.Tags) != 2 {
		t.Fatalf("privacy/tags not restored: %+v", note)
	}
	gone, err := targetStore.Get(context.Background(), source.gone.ID)
	if err != nil || !gone.IsDeleted() {
		t.Fatalf("soft delete not restored: %+v, %v", gone, err)
	}
	rels, _ := targetStore.ListAll(context.Background())
	if len(rels) != 1 {
		t.Fatalf("relation not restored: %+v", rels)
	}
	positions, _ := targetStore.ListCanvasNodes(context.Background())
	if len(positions) != 2 {
		t.Fatalf("positions not restored: %+v", positions)
	}
}

func TestMarkdownArchiveIsHumanReadableAndRoundtripsEverything(t *testing.T) {
	source := seedExportFixture(t)
	archive := exportMarkdown(t, source.svc, source.ctx)

	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("export is not a zip: %v", err)
	}
	names := map[string]*zip.File{}
	for _, file := range zr.File {
		names[file.Name] = file
	}
	if names["manifest.json"] == nil || names["README.txt"] == nil {
		t.Fatalf("archive is missing manifest/README: %v", names)
	}
	var noteFile *zip.File
	for name := range names {
		if strings.Contains(name, source.note.ID) {
			noteFile = names[name]
		}
	}
	if noteFile == nil {
		t.Fatal("archive has no notes/*.md entry")
	}
	rc, _ := noteFile.Open()
	body, _ := io.ReadAll(rc)
	rc.Close()
	if string(body) != source.note.Body {
		t.Fatalf("note body not preserved: %q", body)
	}
	if names["blobs/"+source.file.Checksum] == nil {
		t.Fatalf("attachment blob missing from archive: %v", names)
	}

	targetSvc, targetStore := newApp(t)
	result, err := targetSvc.Export.Import(context.Background(), archive, ImportMerge)
	if err != nil {
		t.Fatal(err)
	}
	if result.NotesCreated != 3 || result.AttachmentsCreated != 1 || result.BlobsWritten != 1 || result.LinksAdded != 1 {
		t.Fatalf("unexpected import result: %+v", result)
	}

	restored, err := targetStore.GetAttachment(context.Background(), source.file.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Checksum != source.file.Checksum || restored.Filename != "spec.txt" || restored.Privacy != domain.PrivacyLocalAI {
		t.Fatalf("attachment metadata not restored: %+v", restored)
	}
	_, rc2, err := targetSvc.Attachments.Content(context.Background(), restored.ID)
	if err != nil {
		t.Fatal(err)
	}
	bytesBack, _ := io.ReadAll(rc2)
	rc2.Close()
	if string(bytesBack) != "attachment payload" {
		t.Fatalf("blob not restored: %q", bytesBack)
	}
	links, _ := targetStore.ListAttachmentLinks(context.Background())
	if len(links) != 1 || links[0].NoteID != source.goal.ID {
		t.Fatalf("link not restored: %+v", links)
	}
}

func TestImportMergeIsIdempotentAndOverwriteUpdates(t *testing.T) {
	source := seedExportFixture(t)
	archive := exportMarkdown(t, source.svc, source.ctx)
	ctx := context.Background()

	targetSvc, targetStore := newApp(t)
	if _, err := targetSvc.Export.Import(ctx, archive, ImportMerge); err != nil {
		t.Fatal(err)
	}
	second, err := targetSvc.Export.Import(ctx, archive, ImportMerge)
	if err != nil {
		t.Fatal(err)
	}
	if second.NotesCreated != 0 || second.NotesSkipped != 3 || second.RelationsAdded != 0 {
		t.Fatalf("merge must skip existing IDs: %+v", second)
	}

	var manifest markdownManifest
	if err := json.Unmarshal(mustReadZipEntry(t, archive, "manifest.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	for _, n := range manifest.Notes {
		if n.ID == source.note.ID {
			n.Title = "Renamed report"
		}
	}
	bundle := manifest.ExportBundle
	bundle.Format = ExportFormat
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	overwritten, err := targetSvc.Export.Import(ctx, raw, ImportOverwrite)
	if err != nil {
		t.Fatal(err)
	}
	if overwritten.NotesUpdated != 3 {
		t.Fatalf("overwrite must update existing notes: %+v", overwritten)
	}
	restored, _ := targetStore.Get(ctx, source.note.ID)
	if restored.Title != "Renamed report" {
		t.Fatalf("overwrite did not apply: %+v", restored)
	}
}

func TestImportRejectsCyclesBeforeWritingAnything(t *testing.T) {
	ctx := context.Background()
	targetSvc, targetStore := newApp(t)
	existing, _ := domain.NewNote("exp-a", domain.NoteTypeInfo, "A")
	if err := targetStore.Create(ctx, existing); err != nil {
		t.Fatal(err)
	}
	other, _ := domain.NewNote("exp-b", domain.NoteTypeInfo, "B")
	if err := targetStore.Create(ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := targetStore.Add(ctx, domain.Relation{FromID: "exp-a", ToID: "exp-b", Kind: domain.RelationPartOf}); err != nil {
		t.Fatal(err)
	}

	bundle := ExportBundle{
		Format: ExportFormat, Version: ExportVersion, CreatedAt: time.Now().UTC(),
		Notes: []*domain.Note{
			{ID: "exp-c", Type: domain.NoteTypeInfo, Title: "C", Privacy: domain.PrivacyPublic},
		},
		Relations: []domain.Relation{
			{FromID: "exp-b", ToID: "exp-a", Kind: domain.RelationPartOf},
		},
	}
	raw, _ := json.Marshal(bundle)
	_, err := targetSvc.Export.Import(ctx, raw, ImportMerge)
	if !errors.Is(err, domain.ErrImportConflict) {
		t.Fatalf("want import conflict, got %v", err)
	}
	if _, err := targetStore.Get(ctx, "exp-c"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("failed import wrote notes: %v", err)
	}
}

func TestImportRejectsBadHeadersAndChecksums(t *testing.T) {
	targetSvc, _ := newApp(t)
	ctx := context.Background()

	_, err := targetSvc.Export.Import(ctx, []byte(`{"format":"nope","version":1}`), ImportMerge)
	if !errors.Is(err, domain.ErrInvalidImport) {
		t.Fatalf("want invalid import, got %v", err)
	}

	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	manifest := markdownManifest{
		ExportBundle: ExportBundle{
			Format: markdownFormat, Version: ExportVersion, CreatedAt: time.Now().UTC(),
			Notes: []*domain.Note{{
				ID: "bad", Type: domain.NoteTypeInfo, Title: "Bad", Privacy: domain.PrivacyPublic,
			}},
			Attachments: []*domain.Attachment{{
				ID: "att", NoteID: "bad", Filename: "bad.bin", MIME: "application/octet-stream",
				Size: 3, Checksum: strings.Repeat("0", 64), StorageKey: strings.Repeat("0", 64),
			}},
		},
		NoteFiles: map[string]string{"bad": "notes/bad.md"},
	}
	mb, _ := json.Marshal(manifest)
	writeZipEntry(t, zw, "manifest.json", mb)
	writeZipEntry(t, zw, "notes/bad.md", []byte("body"))
	writeZipEntry(t, zw, "blobs/"+strings.Repeat("0", 64), []byte("not the checksum"))
	zw.Close()

	_, err = targetSvc.Export.Import(ctx, archive.Bytes(), ImportMerge)
	if !errors.Is(err, domain.ErrInvalidImport) {
		t.Fatalf("want checksum rejection, got %v", err)
	}
}

func mustReadZipEntry(t *testing.T, archive []byte, name string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range zr.File {
		if file.Name == name {
			rc, _ := file.Open()
			defer rc.Close()
			data, _ := io.ReadAll(rc)
			return data
		}
	}
	t.Fatalf("zip entry %s not found", name)
	return nil
}

func writeZipEntry(t *testing.T, zw *zip.Writer, name string, data []byte) {
	t.Helper()
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
}

func TestMarkdownArchiveCarriesPreviewAndDrawingSource(t *testing.T) {
	store := memory.New()
	blobs := memory.NewBlobStore()
	svc := New(store, blobs)
	ctx := context.Background()
	note, _ := domain.NewNote("rich-note", domain.NoteTypeInfo, "Rich")
	if err := store.Create(ctx, note); err != nil {
		t.Fatal(err)
	}

	previewKey, _, err := blobs.Put(ctx, strings.NewReader("preview-image"))
	if err != nil {
		t.Fatal(err)
	}
	pngKey, size, err := blobs.Put(ctx, strings.NewReader("png-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	sourceKey, _, err := blobs.Put(ctx, strings.NewReader(`{"version":1}`))
	if err != nil {
		t.Fatal(err)
	}

	link, err := domain.NewLinkAttachment("rich-link", note.ID, domain.LinkProviderYouTube,
		"https://youtu.be/abc", "Video", "", "YouTube", domain.PrivacyPublic)
	if err != nil {
		t.Fatal(err)
	}
	link.PreviewKey = previewKey
	link.PreviewMIME = "image/png"
	if err := store.CreateAttachment(ctx, link); err != nil {
		t.Fatal(err)
	}
	drawing, err := domain.NewDrawingAttachment("rich-draw", note.ID, "drawing.png", size, pngKey, sourceKey, domain.PrivacyPublic)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateAttachment(ctx, drawing); err != nil {
		t.Fatal(err)
	}

	archive := exportMarkdown(t, svc, ctx)
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, key := range []string{previewKey, pngKey, sourceKey} {
		if !names["blobs/"+key] {
			t.Fatalf("missing blob %s in archive: %v", key, names)
		}
	}

	targetStore := memory.New()
	target := New(targetStore, memory.NewBlobStore())
	if _, err := target.Export.Import(ctx, archive, ImportMerge); err != nil {
		t.Fatal(err)
	}
	gotLink, err := targetStore.GetAttachment(ctx, "rich-link")
	if err != nil || gotLink.PreviewKey != previewKey || gotLink.Provider != domain.LinkProviderYouTube {
		t.Fatalf("link not restored: %+v err=%v", gotLink, err)
	}
	gotDraw, err := targetStore.GetAttachment(ctx, "rich-draw")
	if err != nil || gotDraw.SourceKey != sourceKey || gotDraw.StorageKey != pngKey {
		t.Fatalf("drawing not restored: %+v err=%v", gotDraw, err)
	}
	_, rc, err := target.Attachments.Source(ctx, "rich-draw")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(rc)
	rc.Close()
	if string(data) != `{"version":1}` {
		t.Fatalf("drawing source bytes: %q", data)
	}
}

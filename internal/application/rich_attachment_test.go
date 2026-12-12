package application

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/memory"
)

type fakePreviewer struct {
	preview *repository.LinkPreview
	err     error
	calls   int
	lastURL string
}

func (f *fakePreviewer) Preview(_ context.Context, rawURL string) (*repository.LinkPreview, error) {
	f.calls++
	f.lastURL = rawURL
	if f.err != nil {
		return nil, f.err
	}
	return f.preview, nil
}

func newRichApp(t *testing.T, preview repository.LinkPreviewer) (*Services, repository.Store, *fakePreviewer) {
	t.Helper()
	store := memory.New()
	svc := New(store, memory.NewBlobStore(), WithLinkPreviewer(preview))
	fp, _ := preview.(*fakePreviewer)
	return svc, store, fp
}

func mkRichNote(t *testing.T, store repository.Store, id string, privacy domain.PrivacyScope) *domain.Note {
	t.Helper()
	n, err := domain.NewNote(id, domain.NoteTypeInfo, "Note "+id)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.SetPrivacy(privacy); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateLinkStoresPreviewAndMetadata(t *testing.T) {
	fp := &fakePreviewer{preview: &repository.LinkPreview{
		Provider: domain.LinkProviderYouTube, URL: "https://youtu.be/abc",
		Title: "A video", Description: "desc", SiteName: "YouTube",
		Image: []byte("preview-bytes"), ImageMIME: "image/png",
	}}
	svc, store, _ := newRichApp(t, fp)
	mkRichNote(t, store, "n-link", domain.PrivacyLocalAI)

	a, err := svc.Attachments.CreateLink(context.Background(), LinkInput{NoteID: "n-link", URL: "https://youtu.be/abc"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Kind != domain.AttachmentKindLink || a.Provider != domain.LinkProviderYouTube ||
		a.Title != "A video" || a.Privacy != domain.PrivacyLocalAI {
		t.Fatalf("link fields: %+v", a)
	}
	if a.PreviewKey == "" || a.PreviewMIME != "image/png" {
		t.Fatalf("preview metadata: %+v", a)
	}
	meta, rc, err := svc.Attachments.Preview(context.Background(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if meta.PreviewKey != a.PreviewKey || string(data) != "preview-bytes" {
		t.Fatalf("preview bytes: %q meta=%+v", data, meta)
	}
	if _, _, err := svc.Attachments.Content(context.Background(), a.ID); !errors.Is(err, domain.ErrInvalidAttachment) {
		t.Fatalf("link content must be rejected, got %v", err)
	}
}

func TestCreateLinkSkipsPreviewForCloudForbidden(t *testing.T) {
	fp := &fakePreviewer{preview: &repository.LinkPreview{Title: "should not be used"}}
	svc, store, _ := newRichApp(t, fp)
	mkRichNote(t, store, "n-secret", domain.PrivacyCloudForbidden)

	a, err := svc.Attachments.CreateLink(context.Background(), LinkInput{NoteID: "n-secret", URL: "https://example.com/secret"})
	if err != nil {
		t.Fatal(err)
	}
	if fp.calls != 0 {
		t.Fatalf("cloud-forbidden notes must not trigger a fetch, calls=%d", fp.calls)
	}
	if a.Provider != domain.LinkProviderGeneric || a.Title == "" {
		t.Fatalf("fallback metadata: %+v", a)
	}
}

func TestCreateLinkSurvivesPreviewFailure(t *testing.T) {
	fp := &fakePreviewer{err: errors.New("offline")}
	svc, store, _ := newRichApp(t, fp)
	mkRichNote(t, store, "n-offline", domain.PrivacyPublic)

	a, err := svc.Attachments.CreateLink(context.Background(), LinkInput{NoteID: "n-offline", URL: "https://example.com/page", Title: "Manual"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Title != "Manual" || a.Kind != domain.AttachmentKindLink || a.PreviewKey != "" {
		t.Fatalf("fallback link: %+v", a)
	}
}

func TestRefreshLinkUpdatesPreview(t *testing.T) {
	fp := &fakePreviewer{preview: &repository.LinkPreview{
		Provider: domain.LinkProviderGeneric, URL: "https://example.com/a",
		Title: "First", SiteName: "Example",
	}}
	svc, store, _ := newRichApp(t, fp)
	mkRichNote(t, store, "n-refresh", domain.PrivacyPublic)
	a, err := svc.Attachments.CreateLink(context.Background(), LinkInput{NoteID: "n-refresh", URL: "https://example.com/a"})
	if err != nil {
		t.Fatal(err)
	}
	fp.preview = &repository.LinkPreview{
		Provider: domain.LinkProviderGeneric, URL: "https://example.com/a",
		Title: "Second", SiteName: "Example", Image: []byte("new"), ImageMIME: "image/jpeg",
	}
	got, err := svc.Attachments.RefreshLink(context.Background(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Second" || got.PreviewKey == "" || got.PreviewMIME != "image/jpeg" {
		t.Fatalf("refresh: %+v", got)
	}
}

func TestCreateAndUpdateDrawing(t *testing.T) {
	svc, store, _ := newRichApp(t, nil)
	mkRichNote(t, store, "n-draw", domain.PrivacyPublic)
	ctx := context.Background()

	pngOne := []byte("\x89PNG\r\n\x1a\n" + "one")
	pngTwo := []byte("\x89PNG\r\n\x1a\n" + "two")
	a, err := svc.Attachments.CreateDrawing(ctx, DrawingInput{
		NoteID: "n-draw", Filename: "drawing.png",
		Image: bytes.NewReader(pngOne), Source: strings.NewReader(`{"version":1}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Kind != domain.AttachmentKindDrawing || a.SourceKey == "" || a.SourceMIME != "application/json" {
		t.Fatalf("drawing: %+v", a)
	}
	_, rc, err := svc.Attachments.Content(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	png, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(png, pngOne) {
		t.Fatalf("png: %q", png)
	}
	src, rc2, err := svc.Attachments.Source(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	source, _ := io.ReadAll(rc2)
	rc2.Close()
	if src.SourceKey != a.SourceKey || string(source) != `{"version":1}` {
		t.Fatalf("source: %q", source)
	}

	updated, err := svc.Attachments.UpdateDrawing(ctx, a.ID, DrawingInput{
		Image: bytes.NewReader(pngTwo), Source: strings.NewReader(`{"version":1,"strokes":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.StorageKey == a.StorageKey || updated.SourceKey == a.SourceKey {
		t.Fatalf("edit must replace both content keys: %+v", updated)
	}
	if _, err := svc.Attachments.UpdateDrawing(ctx, "missing", DrawingInput{Image: bytes.NewReader([]byte("x"))}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
}

func TestDeleteAndRestoreAttachment(t *testing.T) {
	svc, store, _ := newRichApp(t, nil)
	mkRichNote(t, store, "n-restore", domain.PrivacyPublic)
	ctx := context.Background()
	a, err := svc.Attachments.CreateDrawing(ctx, DrawingInput{
		NoteID: "n-restore", Filename: "drawing.png",
		Image: bytes.NewReader([]byte("\x89PNG\r\n\x1a\nrestore")), Source: strings.NewReader(`{"version":1}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Attachments.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	gone, _ := store.GetAttachment(ctx, a.ID)
	if !gone.IsDeleted() {
		t.Fatal("delete must be soft")
	}
	if _, _, err := svc.Attachments.Content(ctx, a.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted content must 404: %v", err)
	}
	back, err := svc.Attachments.Restore(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if back.IsDeleted() {
		t.Fatal("restore must clear deleted_at")
	}
	if _, rc, err := svc.Attachments.Content(ctx, a.ID); err != nil {
		t.Fatalf("restored content: %v", err)
	} else {
		rc.Close()
	}
	if _, err := svc.Attachments.Restore(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("restore missing: %v", err)
	}
}

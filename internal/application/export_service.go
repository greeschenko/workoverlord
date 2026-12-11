package application

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

const (
	// ExportFormat/ExportVersion identify the portable JSON document.
	ExportFormat  = "workoverlord-export"
	ExportVersion = 1
	// markdownFormat identifies the human-readable zip archive.
	markdownFormat = "workoverlord-markdown-v1"

	defaultMaxImportBytes = 1 << 30 // 1 GiB
)

// ImportMode decides what happens when an imported id already exists.
type ImportMode string

const (
	// ImportMerge is the safe default: existing notes/canvas positions win and
	// only missing state is added.
	ImportMerge ImportMode = "merge"
	// ImportOverwrite replaces existing notes and canvas positions, while
	// attachment rows stay immutable (content-addressed bytes are shared).
	ImportOverwrite ImportMode = "overwrite"
)

// ExportBundle is the portable document. It contains the graph, bodies and
// all metadata, but no attachment bytes: JSON stays a text interchange format.
// The Markdown archive carries the same bundle plus one body file per note and
// the blobs referenced by attachments.
type ExportBundle struct {
	Format          string                  `json:"format"`
	Version         int                     `json:"version"`
	CreatedAt       time.Time               `json:"created_at"`
	BlobsIncluded   bool                    `json:"blobs_included"`
	Notes           []*domain.Note          `json:"notes"`
	Relations       []domain.Relation       `json:"relations"`
	Attachments     []*domain.Attachment    `json:"attachments"`
	AttachmentLinks []domain.AttachmentLink `json:"attachment_links"`
	CanvasNodes     []domain.CanvasNode     `json:"canvas_nodes"`
}

type markdownManifest struct {
	ExportBundle
	// NoteFiles maps note id -> zip entry holding the raw markdown body.
	NoteFiles map[string]string `json:"note_files"`
}

// ImportResult reports exactly what changed; it is also the conflict report.
type ImportResult struct {
	Mode               ImportMode `json:"mode"`
	NotesCreated       int        `json:"notes_created"`
	NotesUpdated       int        `json:"notes_updated"`
	NotesSkipped       int        `json:"notes_skipped"`
	RelationsAdded     int        `json:"relations_added"`
	RelationsSkipped   int        `json:"relations_skipped"`
	AttachmentsCreated int        `json:"attachments_created"`
	AttachmentsSkipped int        `json:"attachments_skipped"`
	BlobsWritten       int        `json:"blobs_written"`
	LinksAdded         int        `json:"links_added"`
	LinksSkipped       int        `json:"links_skipped"`
	CanvasUpdated      int        `json:"canvas_updated"`
	CanvasSkipped      int        `json:"canvas_skipped"`
}

type importPayload struct {
	bundle *ExportBundle
	// blobs is nil for JSON imports; zip entries are opened on demand so a
	// large media archive never has to fit in memory twice.
	blobs map[string]*zip.File
}

// ExportService writes and imports portable snapshots. Export is read-only.
// Import validates the whole bundle before the first write, then applies it in
// a deterministic order: blobs → notes → relations → attachments → links →
// canvas. Blobs are content-addressed, so a failed metadata write can only
// leave harmless orphans for garbage collection.
type ExportService struct {
	store          repository.Store
	blobs          repository.BlobStore
	now            func() time.Time
	maxImportBytes int64
}

func newExportService(store repository.Store, blobs repository.BlobStore) *ExportService {
	return &ExportService{
		store:          store,
		blobs:          blobs,
		now:            func() time.Time { return time.Now().UTC() },
		maxImportBytes: defaultMaxImportBytes,
	}
}

// WriteJSON streams the graph bundle as indented JSON. Attachment metadata is
// included, but bytes are not: importing this document requires the blobs to
// already exist in the target instance. Use the Markdown archive for a
// self-contained copy.
func (s *ExportService) WriteJSON(ctx context.Context, w io.Writer) error {
	bundle, err := s.buildBundle(ctx)
	if err != nil {
		return err
	}
	bundle.BlobsIncluded = false
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(bundle)
}

// WriteMarkdown streams a zip archive:
//
//	README.txt          format notes
//	manifest.json       full graph metadata + note id → body path
//	notes/*.md          raw markdown bodies (exact roundtrip)
//	blobs/<sha256>      every referenced attachment, content-addressed
func (s *ExportService) WriteMarkdown(ctx context.Context, w io.Writer) error {
	bundle, err := s.buildBundle(ctx)
	if err != nil {
		return err
	}

	manifest := markdownManifest{
		ExportBundle: *bundle,
		NoteFiles:    make(map[string]string, len(bundle.Notes)),
	}
	// Bodies live in individual files; copies keep both the store snapshot and
	// the bundle used for writing bodies untouched.
	manifest.Notes = make([]*domain.Note, len(bundle.Notes))
	for i, n := range bundle.Notes {
		cp := *n
		cp.Body = ""
		manifest.Notes[i] = &cp
		manifest.NoteFiles[n.ID] = noteFilePath(n)
	}
	manifest.Format = markdownFormat
	manifest.BlobsIncluded = true

	zw := zip.NewWriter(w)
	if err := writeZipString(zw, "README.txt", markdownReadme); err != nil {
		return err
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := writeZipBytes(zw, "manifest.json", manifestJSON); err != nil {
		return err
	}
	for _, n := range bundle.Notes {
		if err := writeZipBytes(zw, manifest.NoteFiles[n.ID], []byte(n.Body)); err != nil {
			return err
		}
	}

	written := map[string]bool{}
	for _, a := range bundle.Attachments {
		for _, key := range attachmentBlobKeys(a) {
			if written[key] {
				continue
			}
			rc, _, err := s.blobs.Open(ctx, key)
			if err != nil {
				return fmt.Errorf("export: open blob %s: %w", key, err)
			}
			entry, err := zw.CreateHeader(&zip.FileHeader{
				Name:   "blobs/" + key,
				Method: zip.Store, // media is already compressed
			})
			if err != nil {
				rc.Close()
				return err
			}
			if _, err := io.Copy(entry, rc); err != nil {
				rc.Close()
				return fmt.Errorf("export: copy blob %s: %w", key, err)
			}
			if err := rc.Close(); err != nil {
				return err
			}
			written[key] = true
		}
	}
	return zw.Close()
}

// Import auto-detects a Markdown zip or a JSON document.
func (s *ExportService) Import(ctx context.Context, data []byte, mode ImportMode) (*ImportResult, error) {
	if mode != ImportMerge && mode != ImportOverwrite {
		return nil, invalidImport("mode must be %q or %q", ImportMerge, ImportOverwrite)
	}
	if int64(len(data)) > s.maxImportBytes {
		return nil, invalidImport("archive is larger than %d bytes", s.maxImportBytes)
	}
	if len(data) >= 2 && data[0] == 'P' && data[1] == 'K' {
		payload, err := decodeMarkdownArchive(data)
		if err != nil {
			return nil, err
		}
		return s.apply(ctx, payload, mode)
	}

	var bundle ExportBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, invalidImport("not a zip archive or JSON export: %v", err)
	}
	return s.apply(ctx, &importPayload{bundle: &bundle}, mode)
}

func (s *ExportService) buildBundle(ctx context.Context) (*ExportBundle, error) {
	notes, err := s.store.List(ctx, repository.NoteFilter{IncludeDeleted: true})
	if err != nil {
		return nil, fmt.Errorf("export: list notes: %w", err)
	}
	relations, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("export: list relations: %w", err)
	}
	attachments, err := s.store.ListAllAttachments(ctx)
	if err != nil {
		return nil, fmt.Errorf("export: list attachments: %w", err)
	}
	links, err := s.store.ListAttachmentLinks(ctx)
	if err != nil {
		return nil, fmt.Errorf("export: list attachment links: %w", err)
	}
	canvas, err := s.store.ListCanvasNodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("export: list canvas nodes: %w", err)
	}
	return &ExportBundle{
		Format:          ExportFormat,
		Version:         ExportVersion,
		CreatedAt:       s.now().UTC(),
		BlobsIncluded:   false,
		Notes:           nonNilNotes(notes),
		Relations:       nonNilRelations(relations),
		Attachments:     nonNilAttachments(attachments),
		AttachmentLinks: nonNilLinks(links),
		CanvasNodes:     nonNilCanvas(canvas),
	}, nil
}

func (s *ExportService) apply(ctx context.Context, payload *importPayload, mode ImportMode) (*ImportResult, error) {
	b := payload.bundle
	if b == nil {
		return nil, invalidImport("missing bundle")
	}
	if b.Format != ExportFormat {
		return nil, invalidImport("unknown format %q", b.Format)
	}
	if b.Version != ExportVersion {
		return nil, invalidImport("unsupported version %d", b.Version)
	}

	result := &ImportResult{Mode: mode}
	noteIDs := make(map[string]bool, len(b.Notes))
	for _, n := range b.Notes {
		if n == nil || n.ID == "" {
			return nil, invalidImport("note id is required")
		}
		if noteIDs[n.ID] {
			return nil, invalidImport("duplicate note id %s", n.ID)
		}
		if err := n.Validate(); err != nil {
			return nil, invalidImport("note %s: %v", n.ID, err)
		}
		noteIDs[n.ID] = true
	}

	// Existing notes decide create/skip/update. Get returns tombstones too.
	existingNotes := make(map[string]*domain.Note, len(b.Notes))
	for _, n := range b.Notes {
		current, err := s.store.Get(ctx, n.ID)
		if err == nil {
			existingNotes[n.ID] = current
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}

	relationPlan, pendingRelations, err := s.planRelations(ctx, b.Relations, noteIDs, result)
	if err != nil {
		return nil, err
	}
	if err := s.checkDemotions(relationPlan, b.Notes, existingNotes, mode); err != nil {
		return nil, err
	}

	attachmentPlan, attachmentIDs, err := s.planAttachments(ctx, payload, b.Attachments, noteIDs, result)
	if err != nil {
		return nil, err
	}

	linkPlan, err := s.planLinks(ctx, b.AttachmentLinks, attachmentIDs, noteIDs, result)
	if err != nil {
		return nil, err
	}

	canvasPlan, err := s.planCanvas(ctx, b.CanvasNodes, noteIDs, attachmentIDs, mode, result)
	if err != nil {
		return nil, err
	}

	// Writes. Blobs first: content-addressed bytes are harmless orphans if a
	// later metadata write fails, and they never depend on note rows.
	if err := s.writeBlobs(ctx, payload, attachmentPlan, result); err != nil {
		return nil, err
	}

	for _, n := range b.Notes {
		if _, ok := existingNotes[n.ID]; ok {
			if mode == ImportOverwrite {
				if err := s.store.Update(ctx, n); err != nil {
					return nil, fmt.Errorf("import: update note %s: %w", n.ID, err)
				}
				result.NotesUpdated++
			} else {
				result.NotesSkipped++
			}
			continue
		}
		if err := s.store.Create(ctx, n); err != nil {
			return nil, fmt.Errorf("import: create note %s: %w", n.ID, err)
		}
		result.NotesCreated++
	}

	for _, r := range pendingRelations {
		if err := s.store.Add(ctx, r); err != nil {
			return nil, fmt.Errorf("import: add relation: %w", err)
		}
		result.RelationsAdded++
	}

	for _, a := range attachmentPlan {
		if err := s.store.CreateAttachment(ctx, a); err != nil {
			return nil, fmt.Errorf("import: create attachment %s: %w", a.ID, err)
		}
		result.AttachmentsCreated++
	}

	for _, l := range linkPlan {
		if err := s.store.LinkAttachment(ctx, l); err != nil {
			if errors.Is(err, domain.ErrNoteDeleted) || errors.Is(err, domain.ErrNotFound) {
				result.LinksSkipped++
				continue
			}
			return nil, fmt.Errorf("import: link attachment: %w", err)
		}
		result.LinksAdded++
	}

	if len(canvasPlan) > 0 {
		if err := s.store.UpsertCanvasNodes(ctx, canvasPlan); err != nil {
			return nil, fmt.Errorf("import: upsert canvas: %w", err)
		}
		result.CanvasUpdated += len(canvasPlan)
	}
	return result, nil
}

func (s *ExportService) planRelations(
	ctx context.Context,
	imported []domain.Relation,
	bundleNoteIDs map[string]bool,
	result *ImportResult,
) ([]domain.Relation, []domain.Relation, error) {
	current, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, nil, err
	}
	plan := append([]domain.Relation(nil), current...)
	seen := make(map[relationKey]bool, len(plan))
	for _, r := range plan {
		seen[relationKey{r.FromID, r.ToID, r.Kind}] = true
	}
	var pending []domain.Relation
	for _, raw := range imported {
		r, err := domain.NewRelation(raw.FromID, raw.ToID, raw.Kind)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %v", domain.ErrImportConflict, err)
		}
		if err := s.requireNote(ctx, r.FromID, bundleNoteIDs); err != nil {
			return nil, nil, err
		}
		if err := s.requireNote(ctx, r.ToID, bundleNoteIDs); err != nil {
			return nil, nil, err
		}
		key := relationKey{r.FromID, r.ToID, r.Kind}
		if seen[key] {
			result.RelationsSkipped++
			continue
		}
		if err := domain.ValidateNewRelation(plan, r); err != nil {
			return nil, nil, fmt.Errorf("%w: %v", domain.ErrImportConflict, err)
		}
		seen[key] = true
		plan = append(plan, r)
		pending = append(pending, r)
	}
	return plan, pending, nil
}

func (s *ExportService) requireNote(ctx context.Context, id string, bundleNoteIDs map[string]bool) error {
	if bundleNoteIDs[id] {
		return nil
	}
	if _, err := s.store.Get(ctx, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return invalidImport("relation endpoint %s is missing", id)
		}
		return err
	}
	return nil
}

func (s *ExportService) checkDemotions(
	relations []domain.Relation,
	notes []*domain.Note,
	existing map[string]*domain.Note,
	mode ImportMode,
) error {
	if mode != ImportOverwrite {
		return nil
	}
	for _, n := range notes {
		current, ok := existing[n.ID]
		if !ok || current.Type != domain.NoteTypeTask || n.Type == domain.NoteTypeTask {
			continue
		}
		if err := domain.CheckDemote(relations, n.ID); err != nil {
			return fmt.Errorf("%w: %v", domain.ErrImportConflict, err)
		}
	}
	return nil
}

func (s *ExportService) planAttachments(
	ctx context.Context,
	payload *importPayload,
	imported []*domain.Attachment,
	bundleNoteIDs map[string]bool,
	result *ImportResult,
) ([]*domain.Attachment, map[string]bool, error) {
	attachmentIDs := map[string]bool{}
	seen := map[string]bool{}
	var plan []*domain.Attachment
	for _, a := range imported {
		if a == nil || a.ID == "" {
			return nil, nil, invalidImport("attachment id is required")
		}
		if seen[a.ID] {
			return nil, nil, invalidImport("duplicate attachment id %s", a.ID)
		}
		seen[a.ID] = true
		if err := a.Validate(); err != nil {
			return nil, nil, invalidImport("attachment %s: %v", a.ID, err)
		}
		if !bundleNoteIDs[a.NoteID] {
			if _, err := s.store.Get(ctx, a.NoteID); err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return nil, nil, invalidImport("attachment %s references missing note %s", a.ID, a.NoteID)
				}
				return nil, nil, err
			}
		}
		if _, err := s.store.GetAttachment(ctx, a.ID); err == nil {
			attachmentIDs[a.ID] = true
			result.AttachmentsSkipped++
			continue
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, nil, err
		}

		keys := attachmentBlobKeys(a)
		if payload.blobs != nil {
			for _, key := range keys {
				if payload.blobs["blobs/"+key] == nil {
					return nil, nil, invalidImport("attachment %s is missing blob %s", a.ID, key)
				}
			}
			attachmentIDs[a.ID] = true
			plan = append(plan, a)
			continue
		}

		// JSON import: only restore metadata when every blob already exists.
		// Missing bytes would create rows whose content/preview endpoints 404.
		missing := false
		for _, key := range keys {
			if _, size, err := s.blobs.Open(ctx, key); err == nil {
				_ = size
			} else if errors.Is(err, domain.ErrNotFound) {
				missing = true
				break
			} else {
				return nil, nil, err
			}
		}
		if missing {
			result.AttachmentsSkipped++
			continue
		}
		attachmentIDs[a.ID] = true
		plan = append(plan, a)
	}
	return plan, attachmentIDs, nil
}

func (s *ExportService) planLinks(
	ctx context.Context,
	imported []domain.AttachmentLink,
	attachmentIDs, bundleNoteIDs map[string]bool,
	result *ImportResult,
) ([]domain.AttachmentLink, error) {
	current, err := s.store.ListAttachmentLinks(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[linkKey]bool, len(current))
	for _, l := range current {
		seen[linkKey{l.AttachmentID, l.NoteID}] = true
	}
	var plan []domain.AttachmentLink
	for _, l := range imported {
		if !attachmentIDs[l.AttachmentID] {
			result.LinksSkipped++
			continue
		}
		if !bundleNoteIDs[l.NoteID] {
			if _, err := s.store.Get(ctx, l.NoteID); err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					result.LinksSkipped++
					continue
				}
				return nil, err
			}
		}
		key := linkKey{l.AttachmentID, l.NoteID}
		if seen[key] {
			result.LinksSkipped++
			continue
		}
		seen[key] = true
		plan = append(plan, l)
	}
	return plan, nil
}

func (s *ExportService) planCanvas(
	ctx context.Context,
	imported []domain.CanvasNode,
	bundleNoteIDs, attachmentIDs map[string]bool,
	mode ImportMode,
	result *ImportResult,
) ([]domain.CanvasNode, error) {
	current, err := s.store.ListCanvasNodes(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[canvasKey]bool, len(current))
	for _, n := range current {
		seen[canvasKey{n.Kind, n.NodeID}] = true
	}
	var plan []domain.CanvasNode
	for _, n := range imported {
		if err := n.Validate(); err != nil {
			return nil, invalidImport("canvas node %s: %v", n.NodeID, err)
		}
		exists := false
		switch n.Kind {
		case domain.CanvasNodeNote:
			exists = bundleNoteIDs[n.NodeID]
			if !exists {
				if _, err := s.store.Get(ctx, n.NodeID); err == nil {
					exists = true
				} else if !errors.Is(err, domain.ErrNotFound) {
					return nil, err
				}
			}
		case domain.CanvasNodeAttachment:
			exists = attachmentIDs[n.NodeID]
		}
		if !exists {
			// JSON exports carry attachment metadata without bytes. When the
			// blob is absent the attachment row is skipped, so its position
			// must be skipped too instead of failing the whole import.
			if n.Kind == domain.CanvasNodeAttachment {
				result.CanvasSkipped++
				continue
			}
			return nil, invalidImport("canvas node references missing %s %s", n.Kind, n.NodeID)
		}
		key := canvasKey{n.Kind, n.NodeID}
		if seen[key] && mode == ImportMerge {
			result.CanvasSkipped++
			continue
		}
		seen[key] = true
		plan = append(plan, n)
	}
	return plan, nil
}

func (s *ExportService) writeBlobs(
	ctx context.Context,
	payload *importPayload,
	plan []*domain.Attachment,
	result *ImportResult,
) error {
	if len(plan) == 0 || payload.blobs == nil {
		return nil
	}
	for _, a := range plan {
		for _, want := range attachmentBlobKeys(a) {
			if _, size, err := s.blobs.Open(ctx, want); err == nil {
				_ = size
				continue
			} else if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			file := payload.blobs["blobs/"+want]
			if file == nil {
				return invalidImport("attachment %s is missing blob %s", a.ID, want)
			}
			rc, err := file.Open()
			if err != nil {
				return invalidImport("open blob %s: %v", want, err)
			}
			key, size, putErr := s.blobs.Put(ctx, rc)
			closeErr := rc.Close()
			if putErr != nil {
				return fmt.Errorf("import: store blob %s: %w", want, putErr)
			}
			if closeErr != nil {
				return closeErr
			}
			if key != want {
				return invalidImport("blob %s does not match its checksum", want)
			}
			if want == a.StorageKey && a.Size > 0 && size != a.Size {
				return invalidImport("blob %s does not match its size", want)
			}
			result.BlobsWritten++
		}
	}
	return nil
}

type relationKey struct {
	from, to string
	kind     domain.RelationKind
}

type canvasKey struct {
	kind domain.CanvasNodeKind
	id   string
}

type linkKey struct {
	attachmentID, noteID string
}

func decodeMarkdownArchive(data []byte) (*importPayload, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, invalidImport("invalid zip archive: %v", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}
	manifestFile := files["manifest.json"]
	if manifestFile == nil {
		return nil, invalidImport("archive has no manifest.json")
	}
	raw, err := readZipFile(manifestFile)
	if err != nil {
		return nil, invalidImport("read manifest: %v", err)
	}
	var manifest markdownManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, invalidImport("decode manifest: %v", err)
	}
	if manifest.Format != markdownFormat {
		return nil, invalidImport("unknown markdown format %q", manifest.Format)
	}
	bundle := manifest.ExportBundle
	bundle.Format = ExportFormat
	for _, n := range bundle.Notes {
		if n == nil {
			continue
		}
		path := manifest.NoteFiles[n.ID]
		if path == "" {
			return nil, invalidImport("note %s has no body file", n.ID)
		}
		body, err := readZipFile(files[path])
		if err != nil {
			return nil, invalidImport("read body for %s: %v", n.ID, err)
		}
		n.Body = string(body)
	}
	return &importPayload{bundle: &bundle, blobs: files}, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	if f == nil {
		return nil, fmt.Errorf("missing zip entry")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func writeZipString(zw *zip.Writer, name, content string) error {
	return writeZipBytes(zw, name, []byte(content))
}

func writeZipBytes(zw *zip.Writer, name string, content []byte) error {
	w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
	if err != nil {
		return err
	}
	_, err = w.Write(content)
	return err
}

func noteFilePath(n *domain.Note) string {
	return "notes/" + slug(n.Title) + "--" + safeSegment(n.ID) + ".md"
}

func slug(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 60 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "note"
	}
	return out
}

func safeSegment(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "note"
	}
	return b.String()
}

func attachmentBlobKeys(a *domain.Attachment) []string {
	if a == nil {
		return nil
	}
	keys := make([]string, 0, 3)
	for _, key := range []string{a.StorageKey, a.PreviewKey, a.SourceKey} {
		if key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

func invalidImport(format string, args ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrInvalidImport, fmt.Sprintf(format, args...))
}

func nonNilNotes(v []*domain.Note) []*domain.Note {
	if v == nil {
		return []*domain.Note{}
	}
	return v
}

func nonNilRelations(v []domain.Relation) []domain.Relation {
	if v == nil {
		return []domain.Relation{}
	}
	return v
}

func nonNilAttachments(v []*domain.Attachment) []*domain.Attachment {
	if v == nil {
		return []*domain.Attachment{}
	}
	return v
}

func nonNilLinks(v []domain.AttachmentLink) []domain.AttachmentLink {
	if v == nil {
		return []domain.AttachmentLink{}
	}
	return v
}

func nonNilCanvas(v []domain.CanvasNode) []domain.CanvasNode {
	if v == nil {
		return []domain.CanvasNode{}
	}
	return v
}

const markdownReadme = `WorkOverlord portable export
============================

manifest.json   machine-readable graph (notes, relations, attachments, canvas)
notes/*.md      one raw Markdown body per note
blobs/<sha256>  attachment bytes, content-addressed (SHA-256)
README.txt      this file

Import this .zip from WorkOverlord (toolbar -> Import) or:

  curl -X POST --data-binary @workoverlord-export.zip \
    "http://127.0.0.1:8080/api/v1/admin/import?mode=merge"

mode=merge (default) keeps existing ids and only adds what is missing.
mode=overwrite replaces existing notes and canvas positions.

Note bodies are byte-for-byte copies. Metadata is canonical in manifest.json;
editing a note file changes its body on import, while title/type/tags/task
attributes must be edited in manifest.json.
`

// Package application holds the use cases. These services orchestrate the
// domain and the storage ports: they load state, ask the domain to validate
// and mutate, and persist. They know nothing about HTTP or transport.
package application

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// Services bundles the application use cases.
type Services struct {
	Notes       *NoteService
	Graph       *GraphService
	Attachments *AttachmentService
	Canvas      *CanvasService
	Instances   *InstanceService
	Executions  *ExecutionService
	Scheduler   *SchedulerService
	Proposals   *ProposalService
	Search      *SearchService
	Goals       *GoalService
	Backup      *BackupService
	Export      *ExportService
	Agent       *AgentService
}

// Option customizes the Services bundle after construction.
type Option func(*Services)

// WithMaxUploadBytes overrides the per-upload size cap (default 512 MiB).
func WithMaxUploadBytes(n int64) Option {
	return func(s *Services) { s.Attachments.maxUploadBytes = n }
}

// WithAttachmentPurgeGrace overrides how long a soft-deleted attachment keeps
// its row and blob before garbage collection purges them (default 30 days).
// Zero means orphan-only mode: rows are never purged, only blobs that no row
// at all references are collected. Negative values clamp to zero.
func WithAttachmentPurgeGrace(d time.Duration) Option {
	return func(s *Services) {
		if d < 0 {
			d = 0
		}
		s.Attachments.purgeGrace = d
	}
}

// WithClock overrides the time source of every service. The scheduler and the
// instance materialization window both depend on "now"; freezing it makes
// tests deterministic. Production keeps time.Now via New().
func WithClock(now func() time.Time) Option {
	return func(s *Services) {
		s.Notes.now = now
		s.Attachments.now = now
		s.Canvas.now = now
		s.Instances.now = now
		s.Executions.now = now
		s.Scheduler.now = now
		s.Proposals.now = now
		s.Goals.now = now
		s.Backup.now = now
		s.Export.now = now
	}
}

// WithAgentTier sets the privacy tier used when the MCP/agent layer reads
// notes. Default is cloud (public-only, fail-closed); local also exposes
// local-ai notes.
func WithAgentTier(tier domain.AITier) Option {
	return func(s *Services) {
		if tier.Valid() {
			s.Agent.tier = tier
		}
	}
}

// WithAgentWrite enables or disables write tools in the MCP/agent layer.
// Writes are enabled by default.
func WithAgentWrite(enabled bool) Option {
	return func(s *Services) { s.Agent.writeEnabled = enabled }
}

// WithLinkPreviewer attaches the external link metadata fetcher. Nil leaves
// links metadata-only (URL + provider detection); preview failures never block
// creation.
func WithLinkPreviewer(previewer repository.LinkPreviewer) Option {
	return func(s *Services) { s.Attachments.previews = previewer }
}

// WithAIClient attaches an AI provider (local or cloud) to the proposal flow.
// A nil argument leaves no provider configured — Generate then fails closed
// with domain.ErrAIUnavailable; applying proposals still works, because Apply
// never depends on a provider.
func WithAIClient(ai repository.AIClient) Option {
	return func(s *Services) { s.Proposals.ai = ai }
}

// New wires the services onto a store (any repository.Store implementation)
// and a blob store (any repository.BlobStore implementation — typically a
// local directory; object storage later implements the same port). Blob
// bytes are deliberately not part of the note store: media lives its own
// life on disk/S3 while metadata lives with the aggregate.
func New(store repository.Store, blobs repository.BlobStore, opts ...Option) *Services {
	svc := &Services{
		Notes:       &NoteService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Graph:       &GraphService{store: store},
		Attachments: newAttachmentService(store, blobs, 0),
		Canvas:      &CanvasService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Instances:   &InstanceService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Executions:  &ExecutionService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Scheduler:   &SchedulerService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Proposals:   &ProposalService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Search:      &SearchService{store: store},
		Goals:       &GoalService{store: store, now: func() time.Time { return time.Now().UTC() }},
		Backup:      &BackupService{store: store, blobs: blobs, now: func() time.Time { return time.Now().UTC() }},
		Export:      newExportService(store, blobs),
	}
	svc.Agent = &AgentService{store: store, svc: svc, tier: domain.AITierCloud, writeEnabled: true}
	// NoteService auto-materializes instances when a task template carries a
	// recurrence (create/promote) and resyncs on template-anchor changes.
	svc.Notes.instances = svc.Instances
	// Provider is deliberately absent by default: nothing talks to an AI model
	// unless an adapter is configured via WithAIClient. Proposition apply is
	// provider-independent.
	svc.Proposals.instances = svc.Instances
	for _, o := range opts {
		o(svc)
	}
	return svc
}

// NewID returns a random 128-bit hex identifier (no external dependency).
func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("unable to read randomness: " + err.Error())
	}
	return hex.EncodeToString(b)
}

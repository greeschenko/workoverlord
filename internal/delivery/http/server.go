// Package httpapi exposes the application over HTTP/JSON for any client:
// desktop (Tauri), web, and mobile. Handlers are thin: they parse input, call
// application services, and map domain errors onto a stable error envelope.
// It is versioned under /api/v1 so future breaking changes can live at /api/v2.
package httpapi

import (
	"net/http"

	"workoverlord/internal/application"
	"workoverlord/internal/web"
)

// Server wires application services into HTTP routes.
type Server struct {
	svc    *application.Services
	events *application.ChangeHub
}

// HandlerOption customizes optional routes on the HTTP handler.
type HandlerOption func(*handlerConfig)

type handlerConfig struct {
	mcp    http.Handler
	events *application.ChangeHub
}

// WithMCP mounts an MCP endpoint at /mcp.
func WithMCP(handler http.Handler) HandlerOption {
	return func(c *handlerConfig) { c.mcp = handler }
}

// WithEventHub mounts the live-change SSE endpoint at GET /api/v1/events.
func WithEventHub(hub *application.ChangeHub) HandlerOption {
	return func(c *handlerConfig) { c.events = hub }
}

// NewHandler builds the full HTTP handler (routes + services).
func NewHandler(svc *application.Services, opts ...HandlerOption) http.Handler {
	cfg := &handlerConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	s := &Server{svc: svc, events: cfg.events}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.health)

	// Notes CRUD + transitions.
	mux.HandleFunc("POST /api/v1/notes", s.createNote)
	mux.HandleFunc("GET /api/v1/notes", s.listNotes)
	mux.HandleFunc("GET /api/v1/notes/roots", s.roots)
	mux.HandleFunc("GET /api/v1/notes/{id}", s.getNote)
	mux.HandleFunc("PATCH /api/v1/notes/{id}", s.updateNote)
	mux.HandleFunc("PUT /api/v1/notes/{id}/task", s.replaceTask)
	mux.HandleFunc("DELETE /api/v1/notes/{id}", s.deleteNote)
	mux.HandleFunc("POST /api/v1/notes/{id}/restore", s.restoreNote)
	mux.HandleFunc("PUT /api/v1/notes/{id}/type", s.convertNoteType)
	mux.HandleFunc("POST /api/v1/notes/{id}/promote", s.promoteNote)
	mux.HandleFunc("POST /api/v1/notes/{id}/demote", s.demoteNote)

	// Relations (edges).
	mux.HandleFunc("PUT /api/v1/relations", s.addRelation)
	mux.HandleFunc("DELETE /api/v1/relations", s.removeRelation)

	// Graph navigation + the whole-graph snapshot the mind-map client loads.
	mux.HandleFunc("GET /api/v1/graph", s.snapshot)
	mux.HandleFunc("GET /api/v1/trash", s.trash)
	mux.HandleFunc("GET /api/v1/events", s.eventsStream)
	mux.HandleFunc("GET /api/v1/notes/{id}/graph", s.graph)
	mux.HandleFunc("GET /api/v1/notes/{id}/children", s.children)
	mux.HandleFunc("GET /api/v1/notes/{id}/parents", s.parents)
	mux.HandleFunc("GET /api/v1/notes/{id}/backlinks", s.backlinks)

	// Attachments (media stored content-addressed in a BlobStore).
	mux.HandleFunc("POST /api/v1/notes/{id}/attachments", s.createAttachment)
	mux.HandleFunc("GET /api/v1/notes/{id}/attachments", s.listAttachments)
	mux.HandleFunc("GET /api/v1/attachments/{id}/content", s.getAttachmentContent)
	mux.HandleFunc("DELETE /api/v1/attachments/{id}", s.deleteAttachment)
	mux.HandleFunc("POST /api/v1/attachments/{id}/restore", s.restoreAttachment)
	mux.HandleFunc("POST /api/v1/attachments/{id}/links", s.linkAttachment)
	mux.HandleFunc("DELETE /api/v1/attachments/{id}/links/{noteID}", s.unlinkAttachment)
	// Rich attachments: external links with cached previews and drawings with
	// an editable stroke source.
	mux.HandleFunc("POST /api/v1/notes/{id}/links", s.createLink)
	mux.HandleFunc("POST /api/v1/attachments/{id}/refresh", s.refreshLink)
	mux.HandleFunc("GET /api/v1/attachments/{id}/preview", s.getLinkPreview)
	mux.HandleFunc("POST /api/v1/notes/{id}/drawings", s.createDrawing)
	mux.HandleFunc("PUT /api/v1/attachments/{id}/drawing", s.updateDrawing)
	mux.HandleFunc("GET /api/v1/attachments/{id}/source", s.getDrawingSource)
	// Manual mind-map positions (user state, not a derived projection).
	mux.HandleFunc("GET /api/v1/canvas/nodes", s.listCanvasNodes)
	mux.HandleFunc("PUT /api/v1/canvas/nodes", s.upsertCanvasNodes)
	// Maintenance: explicit blob GC (purge tombstones past grace, delete
	// unreferenced blobs). Manual trigger by design — no background ticker.
	mux.HandleFunc("POST /api/v1/admin/gc", s.adminGC)
	mux.HandleFunc("GET /api/v1/admin/backup", s.adminBackup)
	mux.HandleFunc("GET /api/v1/admin/backup/status", s.adminBackupStatus)
	mux.HandleFunc("GET /api/v1/admin/backups", s.adminBackupsList)
	mux.HandleFunc("POST /api/v1/admin/backups", s.adminBackupsCreate)
	mux.HandleFunc("GET /api/v1/admin/backups/{name}", s.adminBackupDownload)
	mux.HandleFunc("DELETE /api/v1/admin/backups/{name}", s.adminBackupDelete)
	mux.HandleFunc("POST /api/v1/admin/backups/{name}/verify", s.adminBackupVerify)
	// Portable export/import: human-readable Markdown archive or JSON.
	mux.HandleFunc("GET /api/v1/admin/export", s.adminExport)
	mux.HandleFunc("POST /api/v1/admin/import", s.adminImport)

	// Task instances (materialized occurrences of a task template).
	mux.HandleFunc("POST /api/v1/notes/{id}/instances/materialize", s.materializeInstances)
	mux.HandleFunc("GET /api/v1/notes/{id}/instances", s.listInstances)
	mux.HandleFunc("PATCH /api/v1/instances/{id}", s.updateInstance)
	mux.HandleFunc("POST /api/v1/instances/{id}/complete", s.completeInstance)
	mux.HandleFunc("POST /api/v1/instances/{id}/cancel", s.cancelInstance)

	// Executions (work-session history, note-level).
	mux.HandleFunc("POST /api/v1/notes/{id}/executions", s.startExecution)
	mux.HandleFunc("GET /api/v1/notes/{id}/executions", s.listExecutions)
	mux.HandleFunc("POST /api/v1/notes/{id}/executions/end", s.endExecution)
	mux.HandleFunc("POST /api/v1/executions/{id}/reopen", s.reopenExecution)

	// Scheduler: the derived "what should I do now" projection (read-only).
	mux.HandleFunc("GET /api/v1/now", s.now)
	mux.HandleFunc("GET /api/v1/reminders", s.reminders)

	// Goal depth: the derived next-action projection for one goal (read-only).
	mux.HandleFunc("GET /api/v1/goals/{id}/next", s.goalNext)

	// Full-text search: recall in the store, ranking a pure domain rule.
	mux.HandleFunc("GET /api/v1/search", s.search)

	// Embedded OpenCode chat (one session per dedicated workspace).
	mux.HandleFunc("GET /api/v1/chat/status", s.chatStatus)
	mux.HandleFunc("GET /api/v1/chat/bootstrap", s.chatBootstrap)
	mux.HandleFunc("GET /api/v1/chat/sessions", s.chatSessions)
	mux.HandleFunc("POST /api/v1/chat/sessions", s.chatNewSession)
	mux.HandleFunc("POST /api/v1/chat/sessions/{id}/select", s.chatSelectSession)
	mux.HandleFunc("POST /api/v1/chat/messages", s.chatMessages)
	mux.HandleFunc("POST /api/v1/chat/stop", s.chatStop)
	mux.HandleFunc("POST /api/v1/chat/model", s.chatModel)
	mux.HandleFunc("POST /api/v1/chat/permissions/{requestID}", s.chatPermission)

	if cfg.mcp != nil {
		mux.Handle("/mcp", cfg.mcp)
	}

	// The single-page client is embedded in the binary; API routes above win,
	// everything else falls back to the SPA shell.
	mux.Handle("/", web.Handler())

	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

package httpapi

import (
	"net/http"

	"workoverlord/internal/domain"
)

// canvasNodeRequest is one position in a bulk upsert. UpdatedAt is stamped by
// the application, never accepted from clients.
type canvasNodeRequest struct {
	Kind   domain.CanvasNodeKind `json:"kind"`
	ID     string                `json:"id"`
	X      float64               `json:"x"`
	Y      float64               `json:"y"`
	Pinned bool                  `json:"pinned"`
}

type canvasUpsertRequest struct {
	Nodes []canvasNodeRequest `json:"nodes"`
}

// listCanvasNodes returns every stored position: GET /api/v1/canvas/nodes.
// Clients compute a deterministic fallback for nodes without one.
func (s *Server) listCanvasNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.svc.Canvas.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": nodes})
}

// upsertCanvasNodes stores positions in one write (a drag of a selection is
// one request): PUT /api/v1/canvas/nodes.
func (s *Server) upsertCanvasNodes(w http.ResponseWriter, r *http.Request) {
	var in canvasUpsertRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	nodes := make([]domain.CanvasNode, 0, len(in.Nodes))
	for _, n := range in.Nodes {
		nodes = append(nodes, domain.CanvasNode{Kind: n.Kind, NodeID: n.ID, X: n.X, Y: n.Y, Pinned: n.Pinned})
	}
	if err := s.svc.Canvas.Upsert(r.Context(), nodes); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type attachmentLinkRequest struct {
	NoteID string `json:"note_id"`
}

// linkAttachment reuses a stored attachment on another note:
// POST /api/v1/attachments/{id}/links.
func (s *Server) linkAttachment(w http.ResponseWriter, r *http.Request) {
	var in attachmentLinkRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	if err := s.svc.Attachments.Link(r.Context(), r.PathValue("id"), in.NoteID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unlinkAttachment removes a reuse edge, idempotently:
// DELETE /api/v1/attachments/{id}/links/{noteID}.
func (s *Server) unlinkAttachment(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Attachments.Unlink(r.Context(), r.PathValue("id"), r.PathValue("noteID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

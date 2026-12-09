package domain

import (
	"fmt"
	"math"
	"time"
)

// CanvasNodeKind identifies what a canvas position points at. Positions are
// addressed by (kind, id), so a note and an attachment may share the same id
// without colliding. The set is closed: the canvas draws notes and file
// nodes, nothing else.
type CanvasNodeKind string

const (
	CanvasNodeNote       CanvasNodeKind = "note"
	CanvasNodeAttachment CanvasNodeKind = "attachment"
)

// Valid reports whether the kind is one the canvas understands.
func (k CanvasNodeKind) Valid() bool {
	switch k {
	case CanvasNodeNote, CanvasNodeAttachment:
		return true
	}
	return false
}

// CanvasNode is a manually owned position on the free-form mind map. Unlike
// the scheduler's derived projections, positions are real user state: moving
// a node is an edit, not a recomputation. The client may still compute a
// deterministic fallback for nodes without a stored position (reading never
// writes). UpdatedAt is stamped by the storage write path.
type CanvasNode struct {
	Kind   CanvasNodeKind `json:"kind"`
	NodeID string         `json:"id"`
	X      float64        `json:"x"`
	Y      float64        `json:"y"`
	// Pinned positions are user state too: arrange skips them so a deliberate
	// placement survives a whole-map or subtree relayout.
	Pinned    bool      `json:"pinned"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewCanvasNode builds and validates a position, stamping UpdatedAt.
func NewCanvasNode(kind CanvasNodeKind, nodeID string, x, y float64) (CanvasNode, error) {
	c := CanvasNode{Kind: kind, NodeID: nodeID, X: x, Y: y, UpdatedAt: time.Now().UTC()}
	if err := c.Validate(); err != nil {
		return CanvasNode{}, err
	}
	return c, nil
}

// Validate enforces the position invariants: a known kind, a non-empty id,
// and finite coordinates (NaN/Inf must never reach layout or rendering).
func (c CanvasNode) Validate() error {
	if !c.Kind.Valid() {
		return fmt.Errorf("%w: kind %q", ErrInvalidCanvasNode, c.Kind)
	}
	if c.NodeID == "" {
		return fmt.Errorf("%w: id is required", ErrInvalidCanvasNode)
	}
	if math.IsNaN(c.X) || math.IsInf(c.X, 0) || math.IsNaN(c.Y) || math.IsInf(c.Y, 0) {
		return fmt.Errorf("%w: coordinates must be finite, got (%v, %v)", ErrInvalidCanvasNode, c.X, c.Y)
	}
	return nil
}

// AttachmentLink is an explicit reuse edge: a stored attachment linked to a
// further note. The attachment's own NoteID is its origin (privacy is
// inherited there at upload time); links let one file node appear on several
// notes without duplicating rows or bytes. Links are many-to-many and
// idempotent; they are not graph relation kinds — attachments are not notes.
type AttachmentLink struct {
	AttachmentID string    `json:"attachment_id"`
	NoteID       string    `json:"note_id"`
	CreatedAt    time.Time `json:"created_at"`
}

// NewAttachmentLink builds and validates a link, stamping CreatedAt.
func NewAttachmentLink(attachmentID, noteID string) (AttachmentLink, error) {
	l := AttachmentLink{AttachmentID: attachmentID, NoteID: noteID, CreatedAt: time.Now().UTC()}
	if err := l.Validate(); err != nil {
		return AttachmentLink{}, err
	}
	return l, nil
}

// Validate enforces the link invariants: both endpoints are required.
func (l AttachmentLink) Validate() error {
	if l.AttachmentID == "" || l.NoteID == "" {
		return fmt.Errorf("%w: attachment_id and note_id are required", ErrInvalidAttachment)
	}
	return nil
}

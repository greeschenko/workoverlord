package domain

import (
	"errors"
	"math"
	"testing"
)

// TestCanvasNodeValid pins the free-canvas position value object: a node
// position is addressed by (kind, id) so a note and an attachment may share
// an id space without colliding.
func TestCanvasNodeValid(t *testing.T) {
	for _, kind := range []CanvasNodeKind{CanvasNodeNote, CanvasNodeAttachment} {
		c, err := NewCanvasNode(kind, "node-1", 12.5, -7.25)
		if err != nil {
			t.Fatalf("kind %q: unexpected error: %v", kind, err)
		}
		if c.Kind != kind || c.NodeID != "node-1" || c.X != 12.5 || c.Y != -7.25 {
			t.Fatalf("fields not set: %+v", c)
		}
		if c.UpdatedAt.IsZero() {
			t.Fatal("NewCanvasNode must stamp UpdatedAt")
		}
		if err := c.Validate(); err != nil {
			t.Fatalf("valid node rejected: %v", err)
		}
	}
	// The origin is a legitimate position.
	if _, err := NewCanvasNode(CanvasNodeNote, "root", 0, 0); err != nil {
		t.Fatalf("origin must be valid: %v", err)
	}
}

func TestCanvasNodeInvalid(t *testing.T) {
	cases := map[string]struct {
		kind CanvasNodeKind
		id   string
		x, y float64
	}{
		"empty id":       {CanvasNodeNote, "", 0, 0},
		"unknown kind":   {CanvasNodeKind("bogus"), "n1", 0, 0},
		"empty kind":     {"", "n1", 0, 0},
		"NaN x":          {CanvasNodeNote, "n1", math.NaN(), 0},
		"NaN y":          {CanvasNodeNote, "n1", 0, math.NaN()},
		"positive inf x": {CanvasNodeNote, "n1", math.Inf(1), 0},
		"negative inf y": {CanvasNodeNote, "n1", 0, math.Inf(-1)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := NewCanvasNode(c.kind, c.id, c.x, c.y); !errors.Is(err, ErrInvalidCanvasNode) {
				t.Fatalf("expected ErrInvalidCanvasNode, got %v", err)
			}
			n := CanvasNode{Kind: c.kind, NodeID: c.id, X: c.x, Y: c.y}
			if err := n.Validate(); !errors.Is(err, ErrInvalidCanvasNode) {
				t.Fatalf("Validate: expected ErrInvalidCanvasNode, got %v", err)
			}
		})
	}
}

// TestCanvasNodeKindsValid pins the closed kind set: canvas positions refer
// to notes and attachments, and nothing else.
func TestCanvasNodeKindsValid(t *testing.T) {
	if !CanvasNodeNote.Valid() || !CanvasNodeAttachment.Valid() {
		t.Fatal("note and attachment kinds must be valid")
	}
	if CanvasNodeKind("note ").Valid() || CanvasNodeKind("relation").Valid() || CanvasNodeKind("").Valid() {
		t.Fatal("unknown kinds must be invalid")
	}
}

// TestAttachmentLinkValid pins the explicit reuse edge: a stored attachment
// may be linked to further notes, and both endpoints are required.
func TestAttachmentLinkValid(t *testing.T) {
	l, err := NewAttachmentLink("att-1", "note-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if l.AttachmentID != "att-1" || l.NoteID != "note-1" || l.CreatedAt.IsZero() {
		t.Fatalf("fields not set: %+v", l)
	}
	if _, err := NewAttachmentLink("", "note-1"); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("empty attachment id: expected ErrInvalidAttachment, got %v", err)
	}
	if _, err := NewAttachmentLink("att-1", ""); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("empty note id: expected ErrInvalidAttachment, got %v", err)
	}
}

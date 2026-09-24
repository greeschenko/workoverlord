package domain

import "fmt"

// RelationKind identifies the relationship between two notes.
type RelationKind string

const (
	// RelationPartOf — FromID is part of ToID. Directed. A DAG: multiple
	// parents are allowed (Obsidian-way), cycles are not.
	RelationPartOf RelationKind = "part_of"
	// RelationDependsOn — FromID depends on ToID. Directed, acyclic.
	// Stored explicitly; its inverse "blocks" is derived, never stored.
	RelationDependsOn RelationKind = "depends_on"
	// RelationRelatedTo — undirected connective tissue between notes.
	RelationRelatedTo RelationKind = "related_to"
	// RelationDerivedFrom — FromID derives from ToID (lineage: task from
	// plan from goal from intent). Directed, acyclic.
	RelationDerivedFrom RelationKind = "derived_from"
	// RelationBlockedBy is the derived inverse of depends_on: ToID blocks
	// FromID. It is computed on read and must never be stored.
	RelationBlockedBy RelationKind = "blocks"
)

// Storable reports whether the kind may be persisted. Derived kinds (blocks)
// cannot be stored — they are computed from their inverse.
func (k RelationKind) Storable() bool {
	switch k {
	case RelationPartOf, RelationDependsOn, RelationRelatedTo, RelationDerivedFrom:
		return true
	}
	return false
}

// Valid reports whether k is a known relation kind.
func (k RelationKind) Valid() bool { return k.Storable() || k == RelationBlockedBy }

// IsDirected reports whether the kind has a meaningful direction.
func (k RelationKind) IsDirected() bool {
	switch k {
	case RelationPartOf, RelationDependsOn, RelationDerivedFrom, RelationBlockedBy:
		return true
	}
	return false
}

// Relation is a directed edge between two notes, plus its kind. For the
// undirected kind (related_to) the endpoints are canonicalized so that
// a->b and b->a denote the same edge.
type Relation struct {
	FromID string       `json:"from"`
	ToID   string       `json:"to"`
	Kind   RelationKind `json:"kind"`
}

// NewRelation builds and validates a relation, canonicalizing undirected
// kinds so no duplicate antiparallel edges can exist.
func NewRelation(from, to string, kind RelationKind) (Relation, error) {
	r := Relation{FromID: from, ToID: to, Kind: kind}
	if !kind.IsDirected() && from > to {
		r.FromID, r.ToID = to, from
	}
	if err := r.Validate(); err != nil {
		return Relation{}, err
	}
	return r, nil
}

// Validate enforces relation value invariants.
func (r Relation) Validate() error {
	if r.FromID == "" || r.ToID == "" {
		return fmt.Errorf("%w: ids must not be empty", ErrInvalidRelation)
	}
	if r.FromID == r.ToID {
		return fmt.Errorf("%w: %s", ErrSelfRelation, r.FromID)
	}
	if !r.Kind.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidRelation, r.Kind)
	}
	if !r.Kind.Storable() {
		return fmt.Errorf("%w: %q", ErrDerivedRelation, r.Kind)
	}
	return nil
}

// IsDirected reports whether this edge is directed.
func (r Relation) IsDirected() bool { return r.Kind.IsDirected() }

// Reversed returns the derived inverse edge when one exists in the model
// (depends_on <-> blocks). Other kinds have no named inverse.
func (r Relation) Reversed() (Relation, bool) {
	switch r.Kind {
	case RelationDependsOn:
		return Relation{FromID: r.ToID, ToID: r.FromID, Kind: RelationBlockedBy}, true
	case RelationBlockedBy:
		return Relation{FromID: r.ToID, ToID: r.FromID, Kind: RelationDependsOn}, true
	}
	return Relation{}, false
}

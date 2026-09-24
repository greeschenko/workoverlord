package domain

import "fmt"

// ValidateNewRelation validates a candidate edge against the existing
// relation set: value invariants, no duplicates, and acyclicity for directed
// kinds. It is a pure function over the relation snapshot, so it lives in the
// domain and is exercised directly by application services that hold the
// repository data.
func ValidateNewRelation(rels []Relation, r Relation) error {
	if err := r.Validate(); err != nil {
		return err
	}
	for _, ex := range rels {
		if ex.FromID == r.FromID && ex.ToID == r.ToID && ex.Kind == r.Kind {
			return fmt.Errorf("%w: %s %s %s", ErrDuplicateRelation, r.FromID, r.Kind, r.ToID)
		}
	}
	// Adding from->to only creates a cycle if `to` can already reach `from`.
	if r.Kind.IsDirected() && hasPath(rels, r.ToID, r.FromID) {
		return fmt.Errorf("%w: adding %s %s %s", ErrCycle, r.FromID, r.Kind, r.ToID)
	}
	return nil
}

// CheckDemote guards the demote transition against the graph: a note cannot
// lose its actionable nature while it is a parent (has children via part_of)
// or while other notes depend on it (depends_on points at it).
func CheckDemote(rels []Relation, noteID string) error {
	for _, r := range rels {
		if r.Kind == RelationPartOf && r.ToID == noteID {
			return fmt.Errorf("%w: note is a parent of %s", ErrDemoteBlocked, r.FromID)
		}
		if r.Kind == RelationDependsOn && r.ToID == noteID {
			return fmt.Errorf("%w: %s depends on it", ErrDemoteBlocked, r.FromID)
		}
	}
	return nil
}

// hasPath reports whether `from` can reach `to` following directed edges of
// the existing relation set.
func hasPath(rels []Relation, from, to string) bool {
	if from == to {
		return true
	}
	adj := make(map[string][]string)
	for _, r := range rels {
		if r.Kind.IsDirected() {
			adj[r.FromID] = append(adj[r.FromID], r.ToID)
		}
	}
	visited := make(map[string]bool)
	stack := append([]string(nil), adj[from]...)
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if cur == to {
			return true
		}
		if visited[cur] {
			continue
		}
		visited[cur] = true
		stack = append(stack, adj[cur]...)
	}
	return false
}

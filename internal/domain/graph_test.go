package domain

import (
	"errors"
	"testing"
)

func rels(rs ...Relation) []Relation { return rs }

func TestPartOfAllowsMultipleParents(t *testing.T) {
	// Obsidian-way: "Postgres" is part of both "Backend" and "Learning".
	r1, _ := NewRelation("postgres", "backend", RelationPartOf)
	r2, _ := NewRelation("postgres", "learning", RelationPartOf)
	if err := ValidateNewRelation(rels(r1), r2); err != nil {
		t.Fatalf("multiple parents must be allowed (DAG), got %v", err)
	}
}

func TestPartOfRejectsCycle(t *testing.T) {
	a, _ := NewRelation("a", "b", RelationPartOf) // a part of b
	b, _ := NewRelation("b", "c", RelationPartOf) // b part of c
	c, _ := NewRelation("c", "a", RelationPartOf) // c part of a -> cycle
	if err := ValidateNewRelation(rels(a, b), c); !errors.Is(err, ErrCycle) {
		t.Fatalf("cycle in part_of must be rejected with ErrCycle, got %v", err)
	}
}

func TestDependsOnRejectsCycle(t *testing.T) {
	x, _ := NewRelation("x", "y", RelationDependsOn) // x needs y
	y, _ := NewRelation("y", "z", RelationDependsOn) // y needs z
	z, _ := NewRelation("z", "x", RelationDependsOn) // z needs x -> cycle
	if err := ValidateNewRelation(rels(x, y), z); !errors.Is(err, ErrCycle) {
		t.Fatalf("cycle in depends_on must be rejected with ErrCycle, got %v", err)
	}
}

func TestDependsOnAllowsDiamond(t *testing.T) {
	// a needs b and c; d needs a and b — acyclic, must pass.
	b, _ := NewRelation("a", "b", RelationDependsOn)
	c, _ := NewRelation("a", "c", RelationDependsOn)
	d1, _ := NewRelation("d", "a", RelationDependsOn)
	if err := ValidateNewRelation(rels(b, c), d1); err != nil {
		t.Fatalf("diamond must be allowed, got %v", err)
	}
	d2, _ := NewRelation("d", "b", RelationDependsOn)
	if err := ValidateNewRelation(rels(b, c, d1), d2); err != nil {
		t.Fatalf("diamond must be allowed, got %v", err)
	}
}

func TestPartOfCycleWithIntermediate(t *testing.T) {
	// a part of b, b part of c, then adding c part of b must fail (cycle already implied).
	b, _ := NewRelation("a", "b", RelationPartOf)
	c, _ := NewRelation("b", "c", RelationPartOf)
	dup, _ := NewRelation("c", "b", RelationPartOf)
	if err := ValidateNewRelation(rels(b, c), dup); !errors.Is(err, ErrCycle) {
		t.Fatalf("duplicate-sibling cycle path must be rejected with ErrCycle, got %v", err)
	}
}

func TestDuplicateRelationRejected(t *testing.T) {
	r, _ := NewRelation("a", "b", RelationDependsOn)
	if err := ValidateNewRelation(rels(r), r); !errors.Is(err, ErrDuplicateRelation) {
		t.Fatalf("duplicate relation must be rejected with ErrDuplicateRelation, got %v", err)
	}
}

func TestDuplicateRelatedToCanonicalizedRejected(t *testing.T) {
	r, _ := NewRelation("a", "b", RelationRelatedTo)
	dup, _ := NewRelation("b", "a", RelationRelatedTo)
	if err := ValidateNewRelation(rels(r), dup); !errors.Is(err, ErrDuplicateRelation) {
		t.Fatalf("canonicalized duplicate related_to must be rejected with ErrDuplicateRelation, got %v", err)
	}
}

func TestDemoteBlockedWhenParentOfChildren(t *testing.T) {
	kid, _ := NewRelation("kid", "parent", RelationPartOf) // parent is a container
	if err := CheckDemote(rels(kid), "parent"); !errors.Is(err, ErrDemoteBlocked) {
		t.Fatalf("demote must be blocked with ErrDemoteBlocked while the note is a parent, got %v", err)
	}
}

func TestDemoteBlockedWhenDependentsRelyOnIt(t *testing.T) {
	dep, _ := NewRelation("billing", "auth", RelationDependsOn) // billing needs auth
	if err := CheckDemote(rels(dep), "auth"); !errors.Is(err, ErrDemoteBlocked) {
		t.Fatalf("demote must be blocked with ErrDemoteBlocked while others depend on the note, got %v", err)
	}
}

func TestDemoteAllowedWhenNoRelations(t *testing.T) {
	task, _ := NewRelation("t", "x", RelationDependsOn)
	if err := CheckDemote(rels(task), "note-with-no-relations"); err != nil {
		t.Fatalf("demote must be allowed for a note with no relations: %v", err)
	}
}

func TestValidateNewRelationRejectsInvalid(t *testing.T) {
	if err := ValidateNewRelation(nil, Relation{FromID: "a", ToID: "a", Kind: RelationRelatedTo}); !errors.Is(err, ErrSelfRelation) {
		t.Fatalf("self-relation must be rejected with ErrSelfRelation, got %v", err)
	}
}

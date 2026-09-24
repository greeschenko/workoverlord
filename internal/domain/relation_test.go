package domain

import "testing"

func TestRelationValidation(t *testing.T) {
	cases := []struct {
		name    string
		from    string
		to      string
		kind    RelationKind
		wantErr bool
	}{
		{"valid depends_on", "a", "b", RelationDependsOn, false},
		{"valid part_of", "a", "b", RelationPartOf, false},
		{"valid related_to", "a", "b", RelationRelatedTo, false},
		{"valid derived_from", "a", "b", RelationDerivedFrom, false},
		{"empty from", "", "b", RelationDependsOn, true},
		{"empty to", "a", "", RelationDependsOn, true},
		{"self relation", "a", "a", RelationDependsOn, true},
		{"bogus kind", "a", "b", RelationKind("archives_to"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewRelation(tc.from, tc.to, tc.kind)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.name, err)
			}
		})
	}
}

func TestRelatedToIsCanonicalized(t *testing.T) {
	// related_to is undirected: b->a must be stored as a->b.
	r, err := NewRelation("b", "a", RelationRelatedTo)
	if err != nil {
		t.Fatal(err)
	}
	if r.FromID != "a" || r.ToID != "b" {
		t.Fatalf("expected canonical a->b, got %s->%s", r.FromID, r.ToID)
	}
}

func TestRelatedToHasNoInverse(t *testing.T) {
	r, _ := NewRelation("a", "b", RelationRelatedTo)
	if _, ok := r.Reversed(); ok {
		t.Fatalf("related_to must not produce a named inverse")
	}
}

func TestBlocksIsDerivedInverseOfDependsOn(t *testing.T) {
	r, _ := NewRelation("a", "b", RelationDependsOn)
	rev, ok := r.Reversed()
	if !ok {
		t.Fatalf("depends_on must have an inverse")
	}
	if rev.Kind != RelationBlockedBy {
		t.Fatalf("expected derived kind blocks, got %s", rev.Kind)
	}
	if rev.FromID != "b" || rev.ToID != "a" {
		t.Fatalf("inverse must be b blocks a, got %s %s", rev.FromID, rev.ToID)
	}
}

func TestPartOfHasNoNamedInverse(t *testing.T) {
	r, _ := NewRelation("a", "b", RelationPartOf)
	if _, ok := r.Reversed(); ok {
		t.Fatalf("part_of must not produce a named inverse in stage 1")
	}
}

func TestIsDirected(t *testing.T) {
	if !(Relation{FromID: "a", ToID: "b", Kind: RelationPartOf}).IsDirected() {
		t.Fatalf("part_of must be directed")
	}
	if !(Relation{FromID: "a", ToID: "b", Kind: RelationDependsOn}).IsDirected() {
		t.Fatalf("depends_on must be directed")
	}
	if (Relation{FromID: "a", ToID: "b", Kind: RelationRelatedTo}).IsDirected() {
		t.Fatalf("related_to must be undirected")
	}
}

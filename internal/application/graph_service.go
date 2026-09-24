package application

import (
	"context"
	"fmt"
	"sort"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

const (
	maxGraphDepth = 4 // bound traversal so a neighborhood query stays cheap
	maxGraphNodes = 500
)

// GraphOptions control a neighborhood query.
type GraphOptions struct {
	Depth          int                   // 0/1 = direct neighbors
	Kinds          []domain.RelationKind // empty = all kinds (+ derived blocks)
	IncludeDeleted bool
}

// Graph is the result of a neighborhood query: the visited nodes and the
// edges whose endpoints were both visited. Edges are the raw stored kinds;
// depends_on edges additionally yield their derived blocks inverse.
type Graph struct {
	Nodes map[string]*domain.Note
	Edges []domain.Relation
}

// Backlink is a note that points at another note, with the pointing edge.
type Backlink struct {
	Relation domain.Relation
	Note     *domain.Note
}

// GraphService implements relation and graph-navigation use cases.
type GraphService struct {
	store repository.Store
}

// AddRelation validates and stores a directed edge.
func (s *GraphService) AddRelation(ctx context.Context, from, to string, kind domain.RelationKind) error {
	r, err := domain.NewRelation(from, to, kind)
	if err != nil {
		return err
	}
	for _, id := range []string{r.FromID, r.ToID} {
		n, err := s.store.Get(ctx, id)
		if err != nil {
			return fmt.Errorf("%w: endpoint note %s", err, id)
		}
		if n.IsDeleted() {
			return fmt.Errorf("%w: endpoint note %s", domain.ErrNoteDeleted, id)
		}
	}
	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return err
	}
	if err := domain.ValidateNewRelation(rels, r); err != nil {
		return err
	}
	return s.store.Add(ctx, r)
}

// RemoveRelation deletes an edge. Idempotent for repeated deletes.
func (s *GraphService) RemoveRelation(ctx context.Context, from, to string, kind domain.RelationKind) error {
	r, err := domain.NewRelation(from, to, kind)
	if err != nil {
		return err
	}
	return s.store.Remove(ctx, r.FromID, r.ToID, r.Kind)
}

// Graph runs a bounded breadth-first traversal around rootID, treating all
// edges as traversable (Obsidian-style navigation).
func (s *GraphService) Graph(ctx context.Context, rootID string, opts GraphOptions) (*Graph, error) {
	root, err := s.store.Get(ctx, rootID)
	if err != nil {
		return nil, err
	}
	if !opts.IncludeDeleted && root.IsDeleted() {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, rootID)
	}

	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.store.List(ctx, repository.NoteFilter{IncludeDeleted: true})
	if err != nil {
		return nil, err
	}
	noteByID := make(map[string]*domain.Note, len(all))
	for _, n := range all {
		noteByID[n.ID] = n
	}

	depth := opts.Depth
	if depth <= 0 {
		depth = 1
	}
	if depth > maxGraphDepth {
		depth = maxGraphDepth
	}

	wantAll := len(opts.Kinds) == 0
	wantKind := func(k domain.RelationKind) bool {
		if wantAll {
			return true
		}
		for _, x := range opts.Kinds {
			if x == k {
				return true
			}
		}
		return false
	}

	// Undirected adjacency: UI and users traverse both ways. When kinds are
	// filtered, only matching edges (or edges whose derived inverse matches)
	// are traversable, so the returned neighborhood reflects the filter.
	adj := make(map[string][]string)
	for _, r := range rels {
		matches := wantKind(r.Kind)
		if !matches {
			if rev, ok := r.Reversed(); ok {
				matches = wantKind(rev.Kind)
			}
		}
		if !matches {
			continue
		}
		adj[r.FromID] = append(adj[r.FromID], r.ToID)
		adj[r.ToID] = append(adj[r.ToID], r.FromID)
	}

	visited := map[string]bool{rootID: true}
	queue := []struct {
		id string
		d  int
	}{{rootID, 0}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.d >= depth {
			continue
		}
		for _, nb := range adj[cur.id] {
			if visited[nb] || len(visited) >= maxGraphNodes {
				continue
			}
			visited[nb] = true
			queue = append(queue, struct {
				id string
				d  int
			}{nb, cur.d + 1})
		}
	}

	nodes := make(map[string]*domain.Note)
	for id := range visited {
		n, ok := noteByID[id]
		if !ok || (!opts.IncludeDeleted && n.IsDeleted()) {
			continue
		}
		nodes[id] = n
	}

	// Report stored edges whose endpoints were visited, plus derived blocks.
	seen := make(map[string]bool)
	var edges []domain.Relation
	addEdge := func(r domain.Relation) {
		key := fmt.Sprintf("%s|%s|%s", r.FromID, r.Kind, r.ToID)
		if seen[key] {
			return
		}
		seen[key] = true
		edges = append(edges, r)
	}
	for _, r := range rels {
		if !visited[r.FromID] || !visited[r.ToID] {
			continue
		}
		if _, ok := nodes[r.FromID]; !ok {
			continue
		}
		if _, ok := nodes[r.ToID]; !ok {
			continue
		}
		if wantKind(r.Kind) {
			addEdge(r)
		}
		if rev, ok := r.Reversed(); ok && wantKind(rev.Kind) {
			addEdge(rev)
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].FromID != edges[j].FromID {
			return edges[i].FromID < edges[j].FromID
		}
		if edges[i].Kind != edges[j].Kind {
			return edges[i].Kind < edges[j].Kind
		}
		return edges[i].ToID < edges[j].ToID
	})

	return &Graph{Nodes: nodes, Edges: edges}, nil
}

// Roots returns notes that are not child nodes of any part_of edge: the
// natural starting points for a first graph render.
func (s *GraphService) Roots(ctx context.Context) ([]*domain.Note, error) {
	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	children := make(map[string]bool)
	for _, r := range rels {
		if r.Kind == domain.RelationPartOf {
			children[r.FromID] = true
		}
	}
	all, err := s.store.List(ctx, repository.NoteFilter{})
	if err != nil {
		return nil, err
	}
	var roots []*domain.Note
	for _, n := range all {
		if !children[n.ID] {
			roots = append(roots, n)
		}
	}
	return roots, nil
}

// Children returns the notes that are parts of id (part_of edges pointing at
// id), excluding soft-deleted notes.
func (s *GraphService) Children(ctx context.Context, id string) ([]*domain.Note, error) {
	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range rels {
		if r.Kind == domain.RelationPartOf && r.ToID == id {
			ids = append(ids, r.FromID)
		}
	}
	return s.fetchNotes(ctx, ids)
}

// Parents returns the notes that contain id (the To side of its part_of
// edges), excluding soft-deleted notes.
func (s *GraphService) Parents(ctx context.Context, id string) ([]*domain.Note, error) {
	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range rels {
		if r.Kind == domain.RelationPartOf && r.FromID == id {
			ids = append(ids, r.ToID)
		}
	}
	return s.fetchNotes(ctx, ids)
}

// Backlinks returns the notes pointing at id and the edges connecting them.
func (s *GraphService) Backlinks(ctx context.Context, id string) ([]Backlink, error) {
	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Backlink) // dedupe by source note id
	for _, r := range rels {
		var other string
		switch {
		case r.Kind == domain.RelationRelatedTo && r.FromID == id:
			other = r.ToID
		case r.Kind == domain.RelationRelatedTo && r.ToID == id:
			other = r.FromID
		case r.Kind.IsDirected() && r.ToID == id:
			other = r.FromID
		}
		if other == "" || other == id {
			continue
		}
		if _, ok := out[other]; ok {
			continue
		}
		n, err := s.store.Get(ctx, other)
		if err != nil || n.IsDeleted() {
			continue
		}
		out[other] = Backlink{Relation: r, Note: n}
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	result := make([]Backlink, 0, len(keys))
	for _, k := range keys {
		result = append(result, out[k])
	}
	return result, nil
}

// fetchNotes resolves ids to notes, dropping soft-deleted or missing ones,
// ordered deterministically by CreatedAt.
func (s *GraphService) fetchNotes(ctx context.Context, ids []string) ([]*domain.Note, error) {
	var out []*domain.Note
	for _, id := range ids {
		n, err := s.store.Get(ctx, id)
		if err != nil || n.IsDeleted() {
			continue
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

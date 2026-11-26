package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
)

type graphResponse struct {
	Nodes []*domain.Note    `json:"nodes"`
	Edges []domain.Relation `json:"edges"`
}

type backlinkResponse struct {
	Relation domain.Relation `json:"relation"`
	Note     *domain.Note    `json:"note"`
}

func (s *Server) graph(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := application.GraphOptions{IncludeDeleted: q.Get("include_deleted") == "true"}
	if v := q.Get("depth"); v != "" {
		d, err := strconv.Atoi(v)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("bad_request", "depth must be a number"))
			return
		}
		opts.Depth = d
	}
	if v := q.Get("kinds"); v != "" {
		for _, k := range strings.Split(v, ",") {
			if k = strings.TrimSpace(k); k != "" {
				opts.Kinds = append(opts.Kinds, domain.RelationKind(k))
			}
		}
	}
	g, err := s.svc.Graph.Graph(r.Context(), r.PathValue("id"), opts)
	if err != nil {
		writeError(w, err)
		return
	}
	nodes := make([]*domain.Note, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		nodes = append(nodes, n)
	}
	writeJSON(w, http.StatusOK, graphResponse{Nodes: nodes, Edges: g.Edges})
}

func nodeList(w http.ResponseWriter, notes []*domain.Note) {
	writeJSON(w, http.StatusOK, map[string]any{"nodes": notes})
}

// snapshot returns the whole graph in one read for the mind-map client:
// GET /api/v1/graph. Derived projection — reading never writes.
func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := s.svc.Graph.Snapshot(r.Context(), r.URL.Query().Get("include_deleted") == "true")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) roots(w http.ResponseWriter, r *http.Request) {
	roots, err := s.svc.Graph.Roots(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	nodeList(w, roots)
}

func (s *Server) children(w http.ResponseWriter, r *http.Request) {
	kids, err := s.svc.Graph.Children(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	nodeList(w, kids)
}

func (s *Server) parents(w http.ResponseWriter, r *http.Request) {
	parents, err := s.svc.Graph.Parents(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	nodeList(w, parents)
}

func (s *Server) backlinks(w http.ResponseWriter, r *http.Request) {
	bkl, err := s.svc.Graph.Backlinks(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]backlinkResponse, 0, len(bkl))
	for _, b := range bkl {
		out = append(out, backlinkResponse{Relation: b.Relation, Note: b.Note})
	}
	writeJSON(w, http.StatusOK, map[string]any{"backlinks": out})
}

type relationRequest struct {
	From string              `json:"from"`
	To   string              `json:"to"`
	Kind domain.RelationKind `json:"kind"`
}

func (s *Server) addRelation(w http.ResponseWriter, r *http.Request) {
	var in relationRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	if err := s.svc.Graph.AddRelation(r.Context(), in.From, in.To, in.Kind); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeRelation(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if err := s.svc.Graph.RemoveRelation(r.Context(), q.Get("from"), q.Get("to"), domain.RelationKind(q.Get("kind"))); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

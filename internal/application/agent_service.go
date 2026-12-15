package application

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// ErrAgentWriteDisabled is returned by AgentService write methods when the
// MCP/agent surface is configured read-only.
var ErrAgentWriteDisabled = errors.New("agent write access is disabled")

// AgentService is the application boundary for external agents (MCP). Every
// read is pruned to the configured AI privacy tier (public-only by default);
// writes go through the same domain invariants as the HTTP API.
type AgentService struct {
	store        repository.Store
	svc          *Services
	tier         domain.AITier
	writeEnabled bool
}

// AgentNoteSummary is the compact note shape used by search/list/now.
type AgentNoteSummary struct {
	ID        string              `json:"id"`
	Type      domain.NoteType     `json:"type"`
	Title     string              `json:"title"`
	Tags      []string            `json:"tags,omitempty"`
	Privacy   domain.PrivacyScope `json:"privacy"`
	Status    domain.TaskStatus   `json:"status,omitempty"`
	DueAt     *time.Time          `json:"due_at,omitempty"`
	EffortMin int                 `json:"effort_min,omitempty"`
	UpdatedAt time.Time           `json:"updated_at"`
}

type AgentSearchHit struct {
	Note   AgentNoteSummary          `json:"note"`
	Score  float64                   `json:"score"`
	Fields []domain.SearchMatchField `json:"fields,omitempty"`
}

type AgentSearchResult struct {
	Query string           `json:"query"`
	Hits  []AgentSearchHit `json:"hits"`
}

type AgentNowCandidate struct {
	Note    AgentNoteSummary `json:"note"`
	Score   domain.Score     `json:"score"`
	Reasons []domain.Reason  `json:"reasons"`
}

type AgentNowExcluded struct {
	Note   AgentNoteSummary `json:"note"`
	Reason domain.Reason    `json:"reason"`
}

type AgentNowResult struct {
	Candidates  []AgentNowCandidate `json:"candidates"`
	Excluded    []AgentNowExcluded  `json:"excluded"`
	GeneratedAt time.Time           `json:"generated_at"`
}

type AgentGoalNextResult struct {
	Goal        AgentNoteSummary    `json:"goal"`
	GeneratedAt time.Time           `json:"generated_at"`
	Candidates  []AgentNowCandidate `json:"candidates"`
	Excluded    []AgentNowExcluded  `json:"excluded"`
}

type AgentNoteDetail struct {
	Note        *domain.Note         `json:"note"`
	Relations   []domain.Relation    `json:"relations"`
	Attachments []*domain.Attachment `json:"attachments"`
}

type AgentListInput struct {
	Type   string
	Tag    string
	Status string
	Limit  int
}

type AgentCreateInput struct {
	Type            domain.NoteType
	Title           string
	Body            string
	Tags            []string
	Privacy         string
	Task            *domain.TaskAttributes
	ParentIDs       []string
	PreferredParent string
}

type AgentUpdateInput struct {
	Title           *string
	Body            *string
	Tags            *[]string
	Privacy         *string
	PreferredParent *string
	Task            *domain.TaskAttributes
}

type AgentPositionInput struct {
	Kind   string
	NodeID string
	X      float64
	Y      float64
	Pinned *bool
}

func (s *AgentService) visible(n *domain.Note) bool {
	return n != nil && !n.IsDeleted() && n.Privacy.AllowsAI(s.tier)
}

func (s *AgentService) requireWrite() error {
	if !s.writeEnabled {
		return ErrAgentWriteDisabled
	}
	return nil
}

func (s *AgentService) getVisibleNote(ctx context.Context, id string) (*domain.Note, error) {
	n, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !s.visible(n) {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNotFound, id)
	}
	return n, nil
}

func (s *AgentService) visibleAttachment(ctx context.Context, id string) (*domain.Attachment, error) {
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.IsDeleted() || !a.Privacy.AllowsAI(s.tier) {
		return nil, fmt.Errorf("%w: attachment %s", domain.ErrNotFound, id)
	}
	if _, err := s.getVisibleNote(ctx, a.NoteID); err != nil {
		return nil, fmt.Errorf("%w: attachment %s", domain.ErrNotFound, id)
	}
	return a, nil
}

func summarizeNote(n *domain.Note) AgentNoteSummary {
	out := AgentNoteSummary{
		ID: n.ID, Type: n.Type, Title: n.Title, Privacy: n.Privacy,
		Tags: append([]string(nil), n.Tags...), UpdatedAt: n.UpdatedAt,
	}
	if n.Task != nil {
		out.Status = n.Task.Status
		out.DueAt = n.Task.DueAt
		out.EffortMin = n.Task.EffortMin
	}
	return out
}

// Search runs full-text search and prunes hits to visible notes.
func (s *AgentService) Search(ctx context.Context, query, typeStr, tag string, limit int) (*AgentSearchResult, error) {
	var types []domain.NoteType
	if typeStr != "" {
		nt := domain.NoteType(typeStr)
		if !nt.Valid() {
			return nil, fmt.Errorf("%w: %q", domain.ErrInvalidNoteType, typeStr)
		}
		types = []domain.NoteType{nt}
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	res, err := s.svc.Search.Search(ctx, SearchInput{Query: query, Types: types, Tag: tag, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := &AgentSearchResult{Query: res.Query, Hits: make([]AgentSearchHit, 0, len(res.Hits))}
	for _, hit := range res.Hits {
		if hit.Note == nil || !s.visible(hit.Note) {
			continue
		}
		out.Hits = append(out.Hits, AgentSearchHit{
			Note: summarizeNote(hit.Note), Score: hit.Score, Fields: hit.Fields,
		})
	}
	return out, nil
}

// ListNotes lists notes with optional type/tag/status filters.
func (s *AgentService) ListNotes(ctx context.Context, in AgentListInput) ([]AgentNoteSummary, error) {
	filter := repository.NoteFilter{Tag: in.Tag}
	if in.Type != "" {
		nt := domain.NoteType(in.Type)
		if !nt.Valid() {
			return nil, fmt.Errorf("%w: %q", domain.ErrInvalidNoteType, in.Type)
		}
		filter.Types = []domain.NoteType{nt}
	}
	if in.Status != "" {
		st := domain.TaskStatus(in.Status)
		if !st.Valid() {
			return nil, fmt.Errorf("%w: %q", domain.ErrInvalidTaskStatus, in.Status)
		}
		filter.Statuses = []domain.TaskStatus{st}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	filter.Limit = limit
	notes, err := s.store.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := make([]AgentNoteSummary, 0, len(notes))
	for _, n := range notes {
		if s.visible(n) {
			out = append(out, summarizeNote(n))
		}
	}
	return out, nil
}

// GetNote returns a visible note with its visible relations and attachments.
func (s *AgentService) GetNote(ctx context.Context, id string) (*AgentNoteDetail, error) {
	n, err := s.getVisibleNote(ctx, id)
	if err != nil {
		return nil, err
	}
	rels, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	visible := map[string]bool{id: true}
	endpointVisible := func(endpointID string) bool {
		if ok, seen := visible[endpointID]; seen {
			return ok
		}
		other, err := s.store.Get(ctx, endpointID)
		ok := err == nil && s.visible(other)
		visible[endpointID] = ok
		return ok
	}
	relations := make([]domain.Relation, 0)
	for _, r := range rels {
		if r.FromID != id && r.ToID != id {
			continue
		}
		if endpointVisible(r.FromID) && endpointVisible(r.ToID) {
			relations = append(relations, r)
		}
	}
	atts, err := s.svc.Attachments.List(ctx, id)
	if err != nil {
		return nil, err
	}
	attachments := make([]*domain.Attachment, 0, len(atts))
	for _, a := range atts {
		if !a.IsDeleted() && a.Privacy.AllowsAI(s.tier) {
			attachments = append(attachments, a)
		}
	}
	return &AgentNoteDetail{Note: n, Relations: relations, Attachments: attachments}, nil
}

// Now returns the scheduler projection pruned to visible notes.
func (s *AgentService) Now(ctx context.Context, in NowInput) (*AgentNowResult, error) {
	res, err := s.svc.Scheduler.Now(ctx, in)
	if err != nil {
		return nil, err
	}
	out := &AgentNowResult{
		Candidates:  make([]AgentNowCandidate, 0, len(res.Candidates)),
		Excluded:    make([]AgentNowExcluded, 0, len(res.Excluded)),
		GeneratedAt: res.GeneratedAt,
	}
	for _, c := range res.Candidates {
		if s.visible(c.Note) {
			out.Candidates = append(out.Candidates, AgentNowCandidate{
				Note: summarizeNote(c.Note), Score: c.Score, Reasons: c.Reasons,
			})
		}
	}
	for _, e := range res.Excluded {
		if s.visible(e.Note) {
			out.Excluded = append(out.Excluded, AgentNowExcluded{
				Note: summarizeNote(e.Note), Reason: e.Reason,
			})
		}
	}
	return out, nil
}

// GoalNext returns the next-action projection for a visible goal.
func (s *AgentService) GoalNext(ctx context.Context, goalID string, limit int) (*AgentGoalNextResult, error) {
	goal, err := s.getVisibleNote(ctx, goalID)
	if err != nil {
		return nil, err
	}
	res, err := s.svc.Goals.Next(ctx, goalID, limit)
	if err != nil {
		return nil, err
	}
	out := &AgentGoalNextResult{
		Goal:        summarizeNote(goal),
		GeneratedAt: res.GeneratedAt,
		Candidates:  make([]AgentNowCandidate, 0, len(res.Candidates)),
		Excluded:    make([]AgentNowExcluded, 0, len(res.Excluded)),
	}
	for _, c := range res.Candidates {
		if s.visible(c.Note) {
			out.Candidates = append(out.Candidates, AgentNowCandidate{
				Note: summarizeNote(c.Note), Score: c.Score, Reasons: c.Reasons,
			})
		}
	}
	for _, e := range res.Excluded {
		if s.visible(e.Note) {
			out.Excluded = append(out.Excluded, AgentNowExcluded{
				Note: summarizeNote(e.Note), Reason: e.Reason,
			})
		}
	}
	return out, nil
}

// ListPositions returns stored positions for visible notes and attachments.
func (s *AgentService) ListPositions(ctx context.Context) ([]domain.CanvasNode, error) {
	nodes, err := s.svc.Canvas.List(ctx)
	if err != nil {
		return nil, err
	}
	noteCache := map[string]bool{}
	attSeen := map[string]bool{}
	out := make([]domain.CanvasNode, 0, len(nodes))
	for _, node := range nodes {
		switch node.Kind {
		case domain.CanvasNodeNote:
			ok, seen := noteCache[node.NodeID]
			if !seen {
				n, err := s.store.Get(ctx, node.NodeID)
				ok = err == nil && s.visible(n)
				noteCache[node.NodeID] = ok
			}
			if ok {
				out = append(out, node)
			}
		case domain.CanvasNodeAttachment:
			ok, seen := attSeen[node.NodeID]
			if !seen {
				_, err := s.visibleAttachment(ctx, node.NodeID)
				ok = err == nil
				attSeen[node.NodeID] = ok
			}
			if ok {
				out = append(out, node)
			}
		}
	}
	return out, nil
}

func (s *AgentService) ListExecutions(ctx context.Context, noteID string) ([]*domain.Execution, error) {
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return nil, err
	}
	return s.svc.Executions.List(ctx, noteID)
}

func (s *AgentService) ListInstances(ctx context.Context, noteID string) ([]*domain.TaskInstance, error) {
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return nil, err
	}
	return s.svc.Instances.List(ctx, noteID)
}

func (s *AgentService) ListAttachments(ctx context.Context, noteID string) ([]*domain.Attachment, error) {
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return nil, err
	}
	atts, err := s.svc.Attachments.List(ctx, noteID)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Attachment, 0, len(atts))
	for _, a := range atts {
		if !a.IsDeleted() && a.Privacy.AllowsAI(s.tier) {
			out = append(out, a)
		}
	}
	return out, nil
}

// CreateNote creates a note (default privacy public) and optional part_of
// parents. Parent endpoints must be visible.
func (s *AgentService) CreateNote(ctx context.Context, in AgentCreateInput) (*AgentNoteDetail, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	privacy := domain.PrivacyScope(in.Privacy)
	if privacy == "" {
		privacy = domain.PrivacyPublic
	}
	if !privacy.AllowsAI(s.tier) {
		return nil, fmt.Errorf("%w: privacy %q is not visible to this agent tier", domain.ErrInvalidPrivacy, privacy)
	}
	if in.Type != "" && !in.Type.Valid() {
		return nil, fmt.Errorf("%w: %q", domain.ErrInvalidNoteType, in.Type)
	}
	parents, err := s.uniqueVisibleParents(ctx, in.ParentIDs)
	if err != nil {
		return nil, err
	}
	task := in.Task
	if task != nil {
		cp := *task
		if cp.Status == "" {
			cp.Status = domain.TaskStatusPending
		}
		if cp.Importance == 0 {
			cp.Importance = 3
		}
		task = &cp
	}
	created, err := s.svc.Notes.CreateNote(ctx, CreateNoteInput{
		Type: in.Type, Title: in.Title, Body: in.Body, Tags: in.Tags,
		Privacy: privacy, Task: task, PreferredParent: in.PreferredParent,
	})
	if err != nil {
		return nil, err
	}
	for _, parentID := range parents {
		if err := s.svc.Graph.AddRelation(ctx, created.ID, parentID, domain.RelationPartOf); err != nil {
			_ = s.svc.Notes.SoftDeleteNote(ctx, created.ID)
			return nil, err
		}
	}
	return s.GetNote(ctx, created.ID)
}

func (s *AgentService) uniqueVisibleParents(ctx context.Context, ids []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if _, err := s.getVisibleNote(ctx, id); err != nil {
			return nil, fmt.Errorf("%w: parent note %s", domain.ErrNotFound, id)
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// UpdateNote applies a partial update to a visible note.
func (s *AgentService) UpdateNote(ctx context.Context, id string, in AgentUpdateInput) (*AgentNoteDetail, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, id); err != nil {
		return nil, err
	}
	update := UpdateNoteInput{
		Title: in.Title, Body: in.Body, Tags: in.Tags, Task: in.Task,
		PreferredParent: in.PreferredParent,
	}
	if in.Privacy != nil {
		p := domain.PrivacyScope(*in.Privacy)
		if !p.AllowsAI(s.tier) {
			return nil, fmt.Errorf("%w: privacy %q is not visible to this agent tier", domain.ErrInvalidPrivacy, p)
		}
		update.Privacy = &p
	}
	if _, err := s.svc.Notes.UpdateNote(ctx, id, update); err != nil {
		return nil, err
	}
	return s.GetNote(ctx, id)
}

func (s *AgentService) AppendBody(ctx context.Context, id, text string) (*AgentNoteDetail, error) {
	n, err := s.getVisibleNote(ctx, id)
	if err != nil {
		return nil, err
	}
	body := n.Body + text
	return s.UpdateNote(ctx, id, AgentUpdateInput{Body: &body})
}

func (s *AgentService) DeleteNote(ctx context.Context, id string) error {
	if err := s.requireWrite(); err != nil {
		return err
	}
	if _, err := s.getVisibleNote(ctx, id); err != nil {
		return err
	}
	return s.svc.Notes.SoftDeleteNote(ctx, id)
}

func (s *AgentService) RestoreNote(ctx context.Context, id string) (*AgentNoteDetail, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	n, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !n.Privacy.AllowsAI(s.tier) {
		return nil, fmt.Errorf("%w: note %s", domain.ErrNotFound, id)
	}
	if _, err := s.svc.Notes.RestoreNote(ctx, id); err != nil {
		return nil, err
	}
	return s.GetNote(ctx, id)
}

func (s *AgentService) ConvertType(ctx context.Context, id string, target domain.NoteType) (*AgentNoteDetail, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, id); err != nil {
		return nil, err
	}
	if _, err := s.svc.Notes.ConvertType(ctx, id, target); err != nil {
		return nil, err
	}
	return s.GetNote(ctx, id)
}

func (s *AgentService) PromoteNote(ctx context.Context, id string, task *domain.TaskAttributes) (*AgentNoteDetail, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, id); err != nil {
		return nil, err
	}
	ta := domain.TaskAttributes{Status: domain.TaskStatusPending, Importance: 3}
	if task != nil {
		ta = *task
	}
	if _, err := s.svc.Notes.PromoteNote(ctx, id, ta); err != nil {
		return nil, err
	}
	return s.GetNote(ctx, id)
}

func (s *AgentService) DemoteNote(ctx context.Context, id string) (*AgentNoteDetail, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, id); err != nil {
		return nil, err
	}
	if _, err := s.svc.Notes.DemoteNote(ctx, id); err != nil {
		return nil, err
	}
	return s.GetNote(ctx, id)
}

func (s *AgentService) ReplaceTask(ctx context.Context, id string, task domain.TaskAttributes) (*AgentNoteDetail, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, id); err != nil {
		return nil, err
	}
	if task.Status == "" {
		task.Status = domain.TaskStatusPending
	}
	if task.Importance == 0 {
		task.Importance = 3
	}
	if _, err := s.svc.Notes.ReplaceTask(ctx, id, task); err != nil {
		return nil, err
	}
	return s.GetNote(ctx, id)
}

func (s *AgentService) AddRelation(ctx context.Context, from, to string, kind domain.RelationKind) error {
	if err := s.requireWrite(); err != nil {
		return err
	}
	if _, err := s.getVisibleNote(ctx, from); err != nil {
		return err
	}
	if _, err := s.getVisibleNote(ctx, to); err != nil {
		return err
	}
	return s.svc.Graph.AddRelation(ctx, from, to, kind)
}

func (s *AgentService) RemoveRelation(ctx context.Context, from, to string, kind domain.RelationKind) error {
	if err := s.requireWrite(); err != nil {
		return err
	}
	if _, err := s.getVisibleNote(ctx, from); err != nil {
		return err
	}
	if _, err := s.getVisibleNote(ctx, to); err != nil {
		return err
	}
	return s.svc.Graph.RemoveRelation(ctx, from, to, kind)
}

// MoveNote replaces a note's part_of parents with parentIDs (empty = root).
func (s *AgentService) MoveNote(ctx context.Context, id string, parentIDs []string) (*AgentNoteDetail, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, id); err != nil {
		return nil, err
	}
	parents, err := s.uniqueVisibleParents(ctx, parentIDs)
	if err != nil {
		return nil, err
	}
	current, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	old := make([]string, 0)
	for _, r := range current {
		if r.Kind == domain.RelationPartOf && r.FromID == id {
			old = append(old, r.ToID)
		}
	}
	sort.Strings(old)
	// Validate the final graph before mutating: remove old part_of edges then
	// add the requested ones in deterministic order.
	plan := make([]domain.Relation, 0, len(current))
	for _, r := range current {
		if r.Kind == domain.RelationPartOf && r.FromID == id {
			continue
		}
		plan = append(plan, r)
	}
	toAdd := make([]string, 0, len(parents))
	for _, p := range parents {
		if p == id {
			return nil, fmt.Errorf("%w: note cannot be its own parent", domain.ErrInvalidRelation)
		}
		r := domain.Relation{FromID: id, ToID: p, Kind: domain.RelationPartOf}
		if err := domain.ValidateNewRelation(plan, r); err != nil {
			return nil, err
		}
		plan = append(plan, r)
		toAdd = append(toAdd, p)
	}
	removeSet := map[string]bool{}
	for _, p := range old {
		removeSet[p] = true
	}
	for _, p := range toAdd {
		delete(removeSet, p)
	}
	for _, p := range old {
		if removeSet[p] {
			if err := s.svc.Graph.RemoveRelation(ctx, id, p, domain.RelationPartOf); err != nil {
				return nil, err
			}
		}
	}
	have := map[string]bool{}
	for _, p := range old {
		have[p] = true
	}
	for _, p := range toAdd {
		if have[p] {
			continue
		}
		if err := s.svc.Graph.AddRelation(ctx, id, p, domain.RelationPartOf); err != nil {
			return nil, err
		}
	}
	return s.GetNote(ctx, id)
}

func (s *AgentService) SetPositions(ctx context.Context, inputs []AgentPositionInput) ([]domain.CanvasNode, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	existing, err := s.svc.Canvas.List(ctx)
	if err != nil {
		return nil, err
	}
	pinned := map[string]bool{}
	for _, n := range existing {
		pinned[string(n.Kind)+":"+n.NodeID] = n.Pinned
	}
	nodes := make([]domain.CanvasNode, 0, len(inputs))
	for _, in := range inputs {
		kind := domain.CanvasNodeKind(in.Kind)
		if !kind.Valid() {
			return nil, fmt.Errorf("%w: unknown node kind %q", domain.ErrInvalidCanvasNode, in.Kind)
		}
		switch kind {
		case domain.CanvasNodeNote:
			if _, err := s.getVisibleNote(ctx, in.NodeID); err != nil {
				return nil, err
			}
		case domain.CanvasNodeAttachment:
			if _, err := s.visibleAttachment(ctx, in.NodeID); err != nil {
				return nil, err
			}
		}
		pin := pinned[string(kind)+":"+in.NodeID]
		if in.Pinned != nil {
			pin = *in.Pinned
		}
		nodes = append(nodes, domain.CanvasNode{
			Kind: kind, NodeID: in.NodeID, X: in.X, Y: in.Y, Pinned: pin,
		})
	}
	if err := s.svc.Canvas.Upsert(ctx, nodes); err != nil {
		return nil, err
	}
	// Return the stored positions for these nodes.
	stored, err := s.svc.Canvas.List(ctx)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, n := range nodes {
		want[string(n.Kind)+":"+n.NodeID] = true
	}
	out := make([]domain.CanvasNode, 0, len(nodes))
	for _, n := range stored {
		if want[string(n.Kind)+":"+n.NodeID] {
			out = append(out, n)
		}
	}
	return out, nil
}

func (s *AgentService) StartExecution(ctx context.Context, noteID string) (*domain.Execution, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return nil, err
	}
	return s.svc.Executions.Start(ctx, noteID)
}

func (s *AgentService) EndExecution(ctx context.Context, noteID string, status domain.ExecutionStatus, effortMin int) (*domain.Execution, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return nil, err
	}
	return s.svc.Executions.End(ctx, noteID, status, effortMin)
}

func (s *AgentService) ReopenExecution(ctx context.Context, id string) (*domain.Execution, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	ex, err := s.store.GetExecution(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, ex.NoteID); err != nil {
		return nil, err
	}
	return s.svc.Executions.Reopen(ctx, id)
}

func (s *AgentService) MaterializeInstances(ctx context.Context, noteID string, horizonHours int) ([]*domain.TaskInstance, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return nil, err
	}
	horizon := time.Duration(horizonHours) * time.Hour
	return s.svc.Instances.Materialize(ctx, noteID, horizon)
}

func (s *AgentService) UpdateInstance(ctx context.Context, id string, status *domain.TaskStatus, override *bool) (*domain.TaskInstance, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	inst, err := s.store.GetInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, inst.NoteID); err != nil {
		return nil, err
	}
	return s.svc.Instances.Update(ctx, id, status, override)
}

func (s *AgentService) CompleteInstance(ctx context.Context, id string) (*domain.TaskInstance, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	inst, err := s.store.GetInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, inst.NoteID); err != nil {
		return nil, err
	}
	return s.svc.Instances.Complete(ctx, id)
}

func (s *AgentService) CancelInstance(ctx context.Context, id string) (*domain.TaskInstance, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	inst, err := s.store.GetInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, inst.NoteID); err != nil {
		return nil, err
	}
	return s.svc.Instances.Cancel(ctx, id)
}

func (s *AgentService) AddLink(ctx context.Context, noteID, url, title string) (*domain.Attachment, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return nil, err
	}
	return s.svc.Attachments.CreateLink(ctx, LinkInput{NoteID: noteID, URL: url, Title: title})
}

func (s *AgentService) RefreshLink(ctx context.Context, id string) (*domain.Attachment, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	if _, err := s.visibleAttachment(ctx, id); err != nil {
		return nil, err
	}
	return s.svc.Attachments.RefreshLink(ctx, id)
}

func (s *AgentService) LinkAttachment(ctx context.Context, attachmentID, noteID string) error {
	if err := s.requireWrite(); err != nil {
		return err
	}
	if _, err := s.visibleAttachment(ctx, attachmentID); err != nil {
		return err
	}
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return err
	}
	return s.svc.Attachments.Link(ctx, attachmentID, noteID)
}

func (s *AgentService) UnlinkAttachment(ctx context.Context, attachmentID, noteID string) error {
	if err := s.requireWrite(); err != nil {
		return err
	}
	if _, err := s.visibleAttachment(ctx, attachmentID); err != nil {
		return err
	}
	if _, err := s.getVisibleNote(ctx, noteID); err != nil {
		return err
	}
	return s.svc.Attachments.Unlink(ctx, attachmentID, noteID)
}

func (s *AgentService) DeleteAttachment(ctx context.Context, id string) error {
	if err := s.requireWrite(); err != nil {
		return err
	}
	if _, err := s.visibleAttachment(ctx, id); err != nil {
		return err
	}
	return s.svc.Attachments.Delete(ctx, id)
}

func (s *AgentService) RestoreAttachment(ctx context.Context, id string) (*domain.Attachment, error) {
	if err := s.requireWrite(); err != nil {
		return nil, err
	}
	a, err := s.store.GetAttachment(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.Privacy.AllowsAI(s.tier) {
		return nil, fmt.Errorf("%w: attachment %s", domain.ErrNotFound, id)
	}
	return s.svc.Attachments.Restore(ctx, id)
}

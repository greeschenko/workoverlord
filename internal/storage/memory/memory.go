// Package memory provides an in-memory Store implementation used by tests and
// as a reference for the storage contract.
package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// Store is a thread-safe, in-memory implementation of repository.Store.
type Store struct {
	mu          sync.RWMutex
	notes       map[string]*domain.Note
	rels        map[string]domain.Relation
	attachments map[string]*domain.Attachment
	canvasNodes map[canvasKey]domain.CanvasNode
	links       map[linkKey]domain.AttachmentLink
	instances   map[string]*domain.TaskInstance
	executions  map[string]*domain.Execution
}

// canvasKey addresses a position by (kind, id): a note and an attachment may
// share an id space.
type canvasKey struct {
	kind domain.CanvasNodeKind
	id   string
}

// linkKey addresses an explicit attachment→note reuse edge.
type linkKey struct {
	attachmentID string
	noteID       string
}

var _ repository.Store = (*Store)(nil)

// New creates an empty in-memory store.
func New() *Store {
	return &Store{
		notes:       make(map[string]*domain.Note),
		rels:        make(map[string]domain.Relation),
		attachments: make(map[string]*domain.Attachment),
		canvasNodes: make(map[canvasKey]domain.CanvasNode),
		links:       make(map[linkKey]domain.AttachmentLink),
		instances:   make(map[string]*domain.TaskInstance),
		executions:  make(map[string]*domain.Execution),
	}
}

func cloneNote(n *domain.Note) *domain.Note {
	c := *n
	if n.Tags != nil {
		c.Tags = append([]string(nil), n.Tags...)
	}
	if n.Task != nil {
		ta := *n.Task
		if n.Task.DueAt != nil {
			d := *n.Task.DueAt
			ta.DueAt = &d
		}
		if n.Task.Recurrence != nil {
			r := *n.Task.Recurrence
			ta.Recurrence = &r
		}
		c.Task = &ta
	}
	if n.DeletedAt != nil {
		d := *n.DeletedAt
		c.DeletedAt = &d
	}
	return &c
}

func (s *Store) Create(_ context.Context, n *domain.Note) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.notes[n.ID]; ok {
		return fmt.Errorf("%w: %s", domain.ErrDuplicateNote, n.ID)
	}
	s.notes[n.ID] = cloneNote(n)
	return nil
}

func (s *Store) Get(_ context.Context, id string) (*domain.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n, ok := s.notes[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return cloneNote(n), nil
}

func (s *Store) Update(_ context.Context, n *domain.Note) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.notes[n.ID]; !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, n.ID)
	}
	s.notes[n.ID] = cloneNote(n)
	return nil
}

func (s *Store) SoftDelete(_ context.Context, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.notes[id]
	if !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	n.SoftDelete(at)
	s.notes[id] = n
	return nil
}

// Restore clears a soft delete — the inverse of SoftDelete. Restoring a live
// note is a no-op; relations were never removed, so they become live again.
func (s *Store) Restore(_ context.Context, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.notes[id]
	if !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	if !n.IsDeleted() {
		return nil
	}
	n.Restore(at)
	s.notes[id] = n
	return nil
}

func (s *Store) List(_ context.Context, f repository.NoteFilter) ([]*domain.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*domain.Note, 0, len(s.notes))
	for _, n := range s.notes {
		if !f.IncludeDeleted && n.IsDeleted() {
			continue
		}
		if len(f.Types) > 0 && !containsType(f.Types, n.Type) {
			continue
		}
		if f.Tag != "" && !containsString(n.Tags, f.Tag) {
			continue
		}
		if len(f.Statuses) > 0 {
			if n.Task == nil || !containsStatus(f.Statuses, n.Task.Status) {
				continue
			}
		}
		out = append(out, cloneNote(n))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

// Search implements the full-text recall contract: live notes whose combined
// title/body/tags contain every query term as a word prefix (case-insensitive
// by domain.Tokenize), narrowed by the query's types and exact tag, ordered
// deterministically (created_at asc, id asc). Recall is intentionally not
// capped here — the domain ranker caps, so top-N ranking stays correct.
func (s *Store) Search(_ context.Context, q domain.SearchQuery) ([]*domain.Note, error) {
	reqTags := q.RequiredTags()
	if len(q.Terms) == 0 && len(q.Types) == 0 && len(reqTags) == 0 && len(q.Statuses) == 0 && len(q.Privacies) == 0 {
		return nil, fmt.Errorf("%w: empty query", domain.ErrInvalidSearchQuery)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*domain.Note, 0)
	for _, n := range s.notes {
		if n.IsDeleted() {
			continue
		}
		if len(q.Types) > 0 && !containsType(q.Types, n.Type) {
			continue
		}
		if !hasAllTags(n.Tags, reqTags) {
			continue
		}
		if len(q.Statuses) > 0 {
			if n.Task == nil || !containsTaskStatus(q.Statuses, n.Task.Status) {
				continue
			}
		}
		if len(q.Privacies) > 0 && !containsPrivacyScope(q.Privacies, n.Privacy) {
			continue
		}
		if len(q.Terms) > 0 {
			words := domain.Tokenize(n.Title + " " + n.Body + " " + strings.Join(n.Tags, " "))
			if !matchesAllPrefix(words, q.Terms) {
				continue
			}
		}
		out = append(out, cloneNote(n))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

// matchesAllPrefix reports whether every term prefixes at least one word.
func matchesAllPrefix(words, terms []string) bool {
	for _, term := range terms {
		found := false
		for _, w := range words {
			if strings.HasPrefix(w, term) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (s *Store) Add(_ context.Context, r domain.Relation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := relKey(r)
	if _, ok := s.rels[key]; ok {
		return fmt.Errorf("%w: %s %s %s", domain.ErrDuplicateRelation, r.FromID, r.Kind, r.ToID)
	}
	s.rels[key] = r
	return nil
}

func (s *Store) Remove(_ context.Context, from, to string, kind domain.RelationKind) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rels, fmt.Sprintf("%s|%s|%s", from, kind, to))
	return nil
}

func (s *Store) ListAll(_ context.Context) ([]domain.Relation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Relation, 0, len(s.rels))
	for _, r := range s.rels {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FromID != out[j].FromID {
			return out[i].FromID < out[j].FromID
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ToID < out[j].ToID
	})
	return out, nil
}

func (s *Store) Close() error { return nil }

func cloneAttachment(a *domain.Attachment) *domain.Attachment {
	c := *a
	if a.DeletedAt != nil {
		d := *a.DeletedAt
		c.DeletedAt = &d
	}
	if a.Geo != nil {
		g := *a.Geo
		c.Geo = &g
	}
	return &c
}

func (s *Store) CreateAttachment(_ context.Context, a *domain.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.attachments[a.ID]; ok {
		return fmt.Errorf("attachment %s already exists", a.ID)
	}
	s.attachments[a.ID] = cloneAttachment(a)
	return nil
}

func (s *Store) UpdateAttachment(_ context.Context, a *domain.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.attachments[a.ID]; !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, a.ID)
	}
	s.attachments[a.ID] = cloneAttachment(a)
	return nil
}

func (s *Store) GetAttachment(_ context.Context, id string) (*domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.attachments[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return cloneAttachment(a), nil
}

func (s *Store) ListAttachments(_ context.Context, noteID string, f repository.AttachmentFilter) ([]*domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// Owned rows plus explicitly linked ones (reuse). A note that both owns
	// and links the same attachment still sees it once — the attachment is
	// one row.
	linked := make(map[string]bool)
	for k := range s.links {
		if k.noteID == noteID {
			linked[k.attachmentID] = true
		}
	}
	out := make([]*domain.Attachment, 0)
	for _, a := range s.attachments {
		if a.NoteID != noteID && !linked[a.ID] {
			continue
		}
		if !f.IncludeDeleted && a.IsDeleted() {
			continue
		}
		out = append(out, cloneAttachment(a))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (s *Store) DeleteAttachment(_ context.Context, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.attachments[id]
	if !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	a.SoftDelete(at)
	s.attachments[id] = a
	return nil
}

// ListAllAttachments returns every row — live and tombstoned — ordered by id
// ascending. Garbage collection plans over this snapshot.
func (s *Store) ListAllAttachments(_ context.Context) ([]*domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*domain.Attachment, 0, len(s.attachments))
	for _, a := range s.attachments {
		out = append(out, cloneAttachment(a))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// PurgeAttachments hard-deletes rows by id. Unknown ids are skipped — the
// policy that decides which ids are purgeable lives in domain.GarbageCollect.
// A purged attachment's links disappear with it.
func (s *Store) PurgeAttachments(_ context.Context, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		delete(s.attachments, id)
		for k := range s.links {
			if k.attachmentID == id {
				delete(s.links, k)
			}
		}
	}
	return nil
}

// LinkAttachment records explicit reuse of a stored attachment by a note.
// Idempotent; the original link timestamp is kept on repeats.
func (s *Store) LinkAttachment(_ context.Context, l domain.AttachmentLink) error {
	if err := l.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.attachments[l.AttachmentID]
	if !ok || a.IsDeleted() {
		return fmt.Errorf("%w: attachment %s", domain.ErrNotFound, l.AttachmentID)
	}
	n, ok := s.notes[l.NoteID]
	if !ok {
		return fmt.Errorf("%w: note %s", domain.ErrNotFound, l.NoteID)
	}
	if n.IsDeleted() {
		return fmt.Errorf("%w: %s", domain.ErrNoteDeleted, l.NoteID)
	}
	if _, exists := s.links[linkKey{l.AttachmentID, l.NoteID}]; exists {
		return nil
	}
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now().UTC()
	}
	s.links[linkKey{l.AttachmentID, l.NoteID}] = l
	return nil
}

// UnlinkAttachment removes an explicit link. Idempotent.
func (s *Store) UnlinkAttachment(_ context.Context, attachmentID, noteID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.links, linkKey{attachmentID, noteID})
	return nil
}

// ListAttachmentLinks returns every explicit reuse edge, ordered by
// (attachment_id, note_id).
func (s *Store) ListAttachmentLinks(_ context.Context) ([]domain.AttachmentLink, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.AttachmentLink, 0, len(s.links))
	for _, l := range s.links {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AttachmentID != out[j].AttachmentID {
			return out[i].AttachmentID < out[j].AttachmentID
		}
		return out[i].NoteID < out[j].NoteID
	})
	return out, nil
}

// UpsertCanvasNodes inserts or overwrites manual mind-map positions. The
// whole batch is rejected if any node fails domain validation.
func (s *Store) UpsertCanvasNodes(_ context.Context, nodes []domain.CanvasNode) error {
	if len(nodes) == 0 {
		return nil
	}
	for _, n := range nodes {
		if err := n.Validate(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range nodes {
		s.canvasNodes[canvasKey{n.Kind, n.NodeID}] = n
	}
	return nil
}

// ListCanvasNodes returns every stored position, ordered by (kind, id).
func (s *Store) ListCanvasNodes(_ context.Context) ([]domain.CanvasNode, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.CanvasNode, 0, len(s.canvasNodes))
	for _, n := range s.canvasNodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].NodeID < out[j].NodeID
	})
	return out, nil
}

func relKey(r domain.Relation) string {
	if !r.Kind.IsDirected() && r.FromID > r.ToID {
		return fmt.Sprintf("%s|%s|%s", r.ToID, r.Kind, r.FromID)
	}
	return fmt.Sprintf("%s|%s|%s", r.FromID, r.Kind, r.ToID)
}

func cloneInstance(in *domain.TaskInstance) *domain.TaskInstance {
	c := *in
	return &c
}

func (s *Store) CreateInstance(_ context.Context, in *domain.TaskInstance) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.instances[in.ID]; ok {
		return fmt.Errorf("instance %s already exists", in.ID)
	}
	s.instances[in.ID] = cloneInstance(in)
	return nil
}

func (s *Store) GetInstance(_ context.Context, id string) (*domain.TaskInstance, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	in, ok := s.instances[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return cloneInstance(in), nil
}

func (s *Store) ListInstances(_ context.Context, noteID string) ([]*domain.TaskInstance, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return listInstances(s.instances, func(in *domain.TaskInstance) bool { return in.NoteID == noteID }), nil
}

func (s *Store) ListActiveInstances(_ context.Context) ([]*domain.TaskInstance, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return listInstances(s.instances, func(in *domain.TaskInstance) bool {
		return !in.IsTerminal()
	}), nil
}

func listInstances(all map[string]*domain.TaskInstance, keep func(*domain.TaskInstance) bool) []*domain.TaskInstance {
	out := make([]*domain.TaskInstance, 0)
	for _, in := range all {
		if keep(in) {
			out = append(out, cloneInstance(in))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DueAt.Equal(out[j].DueAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].DueAt.Before(out[j].DueAt)
	})
	return out
}

func (s *Store) UpdateInstance(_ context.Context, in *domain.TaskInstance) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.instances[in.ID]; !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, in.ID)
	}
	s.instances[in.ID] = cloneInstance(in)
	return nil
}

func (s *Store) DeleteInstance(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.instances[id]; !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	delete(s.instances, id)
	return nil
}

func cloneExecution(ex *domain.Execution) *domain.Execution {
	c := *ex
	if ex.EndedAt != nil {
		d := *ex.EndedAt
		c.EndedAt = &d
	}
	return &c
}

func (s *Store) CreateExecution(_ context.Context, ex *domain.Execution) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.executions[ex.ID]; ok {
		return fmt.Errorf("execution %s already exists", ex.ID)
	}
	s.executions[ex.ID] = cloneExecution(ex)
	return nil
}

func (s *Store) GetExecution(_ context.Context, id string) (*domain.Execution, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex, ok := s.executions[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrNotFound, id)
	}
	return cloneExecution(ex), nil
}

func (s *Store) ListExecutions(_ context.Context, noteID string) ([]*domain.Execution, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return listExecutions(s.executions, func(ex *domain.Execution) bool { return ex.NoteID == noteID }), nil
}

func (s *Store) ListAllExecutions(_ context.Context) ([]*domain.Execution, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return listExecutions(s.executions, func(ex *domain.Execution) bool { return true }), nil
}

func listExecutions(all map[string]*domain.Execution, keep func(*domain.Execution) bool) []*domain.Execution {
	out := make([]*domain.Execution, 0)
	for _, ex := range all {
		if keep(ex) {
			out = append(out, cloneExecution(ex))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].StartedAt.Before(out[j].StartedAt)
	})
	return out
}

func (s *Store) UpdateExecution(_ context.Context, ex *domain.Execution) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.executions[ex.ID]; !ok {
		return fmt.Errorf("%w: %s", domain.ErrNotFound, ex.ID)
	}
	s.executions[ex.ID] = cloneExecution(ex)
	return nil
}

func containsType(ts []domain.NoteType, t domain.NoteType) bool {
	for _, x := range ts {
		if x == t {
			return true
		}
	}
	return false
}

func containsString(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func containsStatus(ss []domain.TaskStatus, s domain.TaskStatus) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func hasAllTags(tags, required []string) bool {
	for _, want := range required {
		if !containsString(tags, want) {
			return false
		}
	}
	return true
}

func containsTaskStatus(statuses []domain.TaskStatus, status domain.TaskStatus) bool {
	for _, s := range statuses {
		if s == status {
			return true
		}
	}
	return false
}

func containsPrivacyScope(scopes []domain.PrivacyScope, scope domain.PrivacyScope) bool {
	for _, s := range scopes {
		if s == scope {
			return true
		}
	}
	return false
}

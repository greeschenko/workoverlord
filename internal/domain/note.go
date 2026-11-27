package domain

import (
	"fmt"
	"strings"
	"time"
)

// NoteType is the nature of a note. "task" is the only type that carries
// TaskAttributes — everything else is structural or informational.
type NoteType string

const (
	NoteTypeInfo   NoteType = "info"
	NoteTypeTask   NoteType = "task"
	NoteTypeGoal   NoteType = "goal"
	NoteTypePlan   NoteType = "plan"
	NoteTypeIntent NoteType = "intent"
)

// Valid reports whether t is a known note type.
func (t NoteType) Valid() bool {
	switch t {
	case NoteTypeInfo, NoteTypeTask, NoteTypeGoal, NoteTypePlan, NoteTypeIntent:
		return true
	}
	return false
}

// TaskStatus is the lifecycle of a task note's actionable state.
type TaskStatus string

const (
	TaskStatusPending    TaskStatus = "pending"
	TaskStatusInProgress TaskStatus = "in_progress"
	TaskStatusDone       TaskStatus = "done"
	TaskStatusCancelled  TaskStatus = "cancelled"
)

// Valid reports whether s is a known task status.
func (s TaskStatus) Valid() bool {
	switch s {
	case TaskStatusPending, TaskStatusInProgress, TaskStatusDone, TaskStatusCancelled:
		return true
	}
	return false
}

// PrivacyScope classifies how freely a note may travel. Later the AI
// context-assembly layer will only expose a note to a given AI tier when its
// scope allows it.
type PrivacyScope string

const (
	// PrivacyPublic notes may participate in any context, including cloud AI.
	PrivacyPublic PrivacyScope = "public"
	// PrivacyLocalAI notes may only be sent to locally running AI.
	PrivacyLocalAI PrivacyScope = "local-ai"
	// PrivacyCloudForbidden notes must never leave the machine.
	PrivacyCloudForbidden PrivacyScope = "cloud-forbidden"
)

// Valid reports whether p is a known privacy scope.
func (p PrivacyScope) Valid() bool {
	switch p {
	case PrivacyPublic, PrivacyLocalAI, PrivacyCloudForbidden:
		return true
	}
	return false
}

// TaskAttributes is a value object with the attributes a note gains once it
// is promoted to an actionable task.
type TaskAttributes struct {
	Status     TaskStatus `json:"status"`
	Importance int        `json:"importance"`       // 1..5
	EffortMin  int        `json:"effort_min"`       // estimated minutes
	DueAt      *time.Time `json:"due_at,omitempty"` // optional soft deadline
	// Recurrence, when set, turns the task note into a template whose
	// occurrences are materialized as TaskInstances. Recurs once per interval.
	Recurrence *Recurrence `json:"recurrence,omitempty"`
}

// Validate enforces the value-object invariants.
func (ta *TaskAttributes) Validate() error {
	if !ta.Status.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidTaskStatus, ta.Status)
	}
	if ta.Importance < 1 || ta.Importance > 5 {
		return fmt.Errorf("%w: importance must be within 1..5, got %d", ErrInvalidTask, ta.Importance)
	}
	if ta.EffortMin < 0 {
		return fmt.Errorf("%w: effort cannot be negative, got %d", ErrInvalidTask, ta.EffortMin)
	}
	if ta.Recurrence != nil {
		if err := ta.Recurrence.Validate(); err != nil {
			return err
		}
		if ta.DueAt == nil {
			return fmt.Errorf("%w: a recurring task needs a due anchor", ErrInvalidTask)
		}
	}
	return nil
}

// MergeTaskAttributes applies a partial patch over base task attributes: only
// fields explicitly set on the patch (non-empty status, non-zero importance /
// effort, non-nil due, non-nil recurrence) replace the base, and the merged
// result is validated. This is the merge semantics shared by promote and PATCH
// task updates. A valid zero field cannot be targeted by a patch (effort 0,
// clearing a deadline, clearing a recurrence); use UpdateTask for a wholesale
// replacement.
func MergeTaskAttributes(base TaskAttributes, patch TaskAttributes) (TaskAttributes, error) {
	if patch.Status != "" {
		base.Status = patch.Status
	}
	if patch.Importance != 0 {
		base.Importance = patch.Importance
	}
	if patch.EffortMin != 0 {
		base.EffortMin = patch.EffortMin
	}
	if patch.DueAt != nil {
		base.DueAt = patch.DueAt
	}
	if patch.Recurrence != nil {
		base.Recurrence = patch.Recurrence
	}
	if err := base.Validate(); err != nil {
		return TaskAttributes{}, err
	}
	return base, nil
}

// Note is the universal block of the system: knowledge, tasks, goals, plans
// and intents are all notes. A note is a task when it is of type "task" and
// carries TaskAttributes. This is enforced by Validate.
type Note struct {
	ID      string          `json:"id"`
	Type    NoteType        `json:"type"`
	Title   string          `json:"title"`
	Body    string          `json:"body,omitempty"`
	Tags    []string        `json:"tags,omitempty"`
	Task    *TaskAttributes `json:"task,omitempty"`
	Privacy PrivacyScope    `json:"privacy"`
	// PreferredParent optionally names the parent used for tree rendering
	// when a note has multiple part_of parents (Obsidian-style DAG).
	PreferredParent string     `json:"preferred_parent,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"` // soft delete; relations survive
}

// NewNote creates a note and validates it. A note of type "task" is
// automatically given default TaskAttributes so that "task" and "actionable"
// can never diverge.
func NewNote(id string, nt NoteType, title string) (*Note, error) {
	if id == "" {
		return nil, fmt.Errorf("note id is required")
	}
	if !nt.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidNoteType, nt)
	}
	if strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("%w", ErrEmptyTitle)
	}
	now := time.Now().UTC()
	n := &Note{
		ID:        id,
		Type:      nt,
		Title:     strings.TrimSpace(title),
		Privacy:   PrivacyPublic,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if nt == NoteTypeTask {
		n.Task = &TaskAttributes{Status: TaskStatusPending, Importance: 3}
	}
	if err := n.Validate(); err != nil {
		return nil, err
	}
	return n, nil
}

// Validate enforces the note's invariants:
//   - known type, non-empty title, known privacy scope
//   - taskness consistency: Type == task  <=>  Task != nil
//   - valid TaskAttributes when present
func (n *Note) Validate() error {
	if !n.Type.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidNoteType, n.Type)
	}
	if strings.TrimSpace(n.Title) == "" {
		return fmt.Errorf("%w", ErrEmptyTitle)
	}
	if !n.Privacy.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidPrivacy, n.Privacy)
	}
	if n.Type == NoteTypeTask && n.Task == nil {
		return fmt.Errorf("%w: task note without task attributes", ErrInvalidTask)
	}
	if n.Type != NoteTypeTask && n.Task != nil {
		return fmt.Errorf("%w: task attributes on %s note", ErrInvalidTask, n.Type)
	}
	if n.Task != nil {
		if err := n.Task.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// IsDeleted reports whether the note is soft-deleted.
func (n *Note) IsDeleted() bool { return n.DeletedAt != nil }

// Touch updates UpdatedAt. Called by every mutating operation.
func (n *Note) Touch(t time.Time) { n.UpdatedAt = t }

// SoftDelete marks the note deleted at t. Relations to it are kept (stable
// IDs) so graph clients do not break.
func (n *Note) SoftDelete(t time.Time) {
	n.DeletedAt = &t
	n.Touch(t)
}

// Restore clears the tombstone — the inverse of SoftDelete, used by undo.
// The stable id is untouched, so every relation that survived deletion becomes
// live again with it.
func (n *Note) Restore(t time.Time) {
	n.DeletedAt = nil
	n.Touch(t)
}

// Promote turns an info note into an actionable task note. Promoting sets the
// default TaskAttributes; customize afterwards with UpdateTask.
func (n *Note) Promote() error {
	if n.IsDeleted() {
		return fmt.Errorf("%w", ErrNoteDeleted)
	}
	if n.Task != nil {
		return fmt.Errorf("%w", ErrAlreadyActionable)
	}
	if n.Type != NoteTypeInfo {
		return fmt.Errorf("%w: note of type %s", ErrInvalidPromote, n.Type)
	}
	n.Type = NoteTypeTask
	n.Task = &TaskAttributes{Status: TaskStatusPending, Importance: 3}
	n.Touch(time.Now().UTC())
	return nil
}

// Demote reverts a task note to a pure info note. The graph-level guard
// (no children/dependents) lives in CheckDemote and is enforced by the
// application layer, which has access to the relation set.
func (n *Note) Demote() error {
	if n.IsDeleted() {
		return fmt.Errorf("%w", ErrNoteDeleted)
	}
	if n.Task == nil {
		return fmt.Errorf("%w", ErrNotActionable)
	}
	n.Task = nil
	n.Type = NoteTypeInfo
	n.Touch(time.Now().UTC())
	return nil
}

// ConvertType changes a note's type across the full closed set. A task target
// installs default task attributes when the note has none; leaving the task
// type drops them. Relation-based guards for task → non-task (children or
// dependents) live in the application via CheckDemote, like Demote.
func (n *Note) ConvertType(target NoteType) error {
	if n.IsDeleted() {
		return fmt.Errorf("%w", ErrNoteDeleted)
	}
	if !target.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidNoteType, target)
	}
	if target == n.Type {
		return nil
	}
	if target == NoteTypeTask {
		n.Type = NoteTypeTask
		if n.Task == nil {
			n.Task = &TaskAttributes{Status: TaskStatusPending, Importance: 3}
		}
		n.Touch(time.Now().UTC())
		return nil
	}
	n.Type = target
	n.Task = nil
	n.Touch(time.Now().UTC())
	return nil
}

// UpdateTask validates and applies new task attributes to an actionable note.
func (n *Note) UpdateTask(ta TaskAttributes) error {
	if n.IsDeleted() {
		return fmt.Errorf("%w", ErrNoteDeleted)
	}
	if n.Task == nil {
		return fmt.Errorf("%w", ErrNotActionable)
	}
	if err := ta.Validate(); err != nil {
		return err
	}
	n.Task = &ta
	n.Touch(time.Now().UTC())
	return nil
}

// SetPrivacy validates and applies a privacy scope.
func (n *Note) SetPrivacy(p PrivacyScope) error {
	if !p.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidPrivacy, p)
	}
	n.Privacy = p
	n.Touch(time.Now().UTC())
	return nil
}

// SetBody replaces the note body.
func (n *Note) SetBody(body string) { n.Body = body; n.Touch(time.Now().UTC()) }

// SetTags replaces the note tags.
func (n *Note) SetTags(tags []string) { n.Tags = tags; n.Touch(time.Now().UTC()) }

// SetPreferredParent names the parent used for tree rendering.
func (n *Note) SetPreferredParent(id string) {
	n.PreferredParent = id
	n.Touch(time.Now().UTC())
}

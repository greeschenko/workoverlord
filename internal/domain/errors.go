// Package domain holds the core model of the note system: universal notes,
// task promotion, and relations. It has no external dependencies and no
// storage concerns — every business rule lives here.
package domain

import "errors"

// Sentinel domain errors. The application and delivery layers map them to
// API codes via errors.Is.
var (
	ErrNotFound           = errors.New("not found")
	ErrDuplicateNote      = errors.New("note already exists")
	ErrEmptyTitle         = errors.New("title must not be empty")
	ErrInvalidNoteType    = errors.New("invalid note type")
	ErrInvalidTaskStatus  = errors.New("invalid task status")
	ErrInvalidPrivacy     = errors.New("invalid privacy scope")
	ErrInvalidTask        = errors.New("invalid task attributes")
	ErrNotActionable      = errors.New("note is not actionable")
	ErrAlreadyActionable  = errors.New("note is already actionable")
	ErrInvalidPromote     = errors.New("only info notes can be promoted to tasks")
	ErrNoteDeleted        = errors.New("note is deleted")
	ErrInvalidRelation    = errors.New("invalid relation")
	ErrSelfRelation       = errors.New("relation cannot reference itself")
	ErrDuplicateRelation  = errors.New("relation already exists")
	ErrDerivedRelation    = errors.New("derived relation kinds cannot be stored")
	ErrCycle              = errors.New("relation would create a cycle")
	ErrDemoteBlocked      = errors.New("note cannot be demoted while it has children or dependents")
	ErrInvalidAttachment  = errors.New("invalid attachment")
	ErrUnsafeFilename     = errors.New("filename is unsafe")
	ErrInvalidRecurrence  = errors.New("invalid recurrence rule")
	ErrInvalidInstance    = errors.New("invalid task instance")
	ErrInstanceTerminal   = errors.New("task instance is terminal")
	ErrInvalidExecution   = errors.New("invalid execution")
	ErrExecutionTerminal  = errors.New("execution is terminal")
	ErrExecutionOpen      = errors.New("note already has an open execution")
	ErrNoOpenExecution    = errors.New("note has no open execution")
	ErrInvalidProposal    = errors.New("invalid AI proposal")
	ErrInvalidAITier      = errors.New("invalid AI tier")
	ErrAIUnavailable      = errors.New("AI provider is not configured")
	ErrInvalidSearchQuery = errors.New("invalid search query")
	ErrNotGoal            = errors.New("note is not a goal")
	ErrInvalidCanvasNode  = errors.New("invalid canvas node")
	ErrInvalidImport      = errors.New("invalid import")
	ErrImportConflict     = errors.New("import conflict")
	ErrInvalidExport      = errors.New("invalid export format")
	ErrPreviewUnavailable = errors.New("link preview is unavailable")
)

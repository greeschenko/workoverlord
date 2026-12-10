package httpapi

import (
	"net/http"
	"time"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

type createNoteRequest struct {
	Type            domain.NoteType        `json:"type"`
	Title           string                 `json:"title"`
	Body            string                 `json:"body"`
	Tags            []string               `json:"tags"`
	Privacy         domain.PrivacyScope    `json:"privacy"`
	Task            *domain.TaskAttributes `json:"task"`
	PreferredParent string                 `json:"preferred_parent"`
}

func (s *Server) createNote(w http.ResponseWriter, r *http.Request) {
	var in createNoteRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	n, err := s.svc.Notes.CreateNote(r.Context(), application.CreateNoteInput{
		Type:            in.Type,
		Title:           in.Title,
		Body:            in.Body,
		Tags:            in.Tags,
		Privacy:         in.Privacy,
		Task:            in.Task,
		PreferredParent: in.PreferredParent,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) getNote(w http.ResponseWriter, r *http.Request) {
	n, err := s.svc.Notes.GetNote(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

type updateNoteRequest struct {
	Title           *string                `json:"title"`
	Body            *string                `json:"body"`
	Tags            *[]string              `json:"tags"`
	Privacy         *domain.PrivacyScope   `json:"privacy"`
	PreferredParent *string                `json:"preferred_parent"`
	Task            *domain.TaskAttributes `json:"task"`
}

func (s *Server) updateNote(w http.ResponseWriter, r *http.Request) {
	var in updateNoteRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	n, err := s.svc.Notes.UpdateNote(r.Context(), r.PathValue("id"), application.UpdateNoteInput{
		Title:           in.Title,
		Body:            in.Body,
		Tags:            in.Tags,
		Privacy:         in.Privacy,
		PreferredParent: in.PreferredParent,
		Task:            in.Task,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// replaceTask applies wholesale task attributes (including clearing optional
// fields): PUT /api/v1/notes/{id}/task.
func (s *Server) replaceTask(w http.ResponseWriter, r *http.Request) {
	var in domain.TaskAttributes
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	n, err := s.svc.Notes.ReplaceTask(r.Context(), r.PathValue("id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) deleteNote(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Notes.SoftDeleteNote(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// convertNoteType changes the note type across the full set:
// PUT /api/v1/notes/{id}/type. Leaving the task type is guarded like demote.
func (s *Server) convertNoteType(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Type domain.NoteType `json:"type"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	n, err := s.svc.Notes.ConvertType(r.Context(), r.PathValue("id"), in.Type)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// restoreNote clears a soft delete (undo): POST /api/v1/notes/{id}/restore.
// Returns the live note; every surviving relation is live again with it.
func (s *Server) restoreNote(w http.ResponseWriter, r *http.Request) {
	n, err := s.svc.Notes.RestoreNote(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

type promoteRequest struct {
	Status     *domain.TaskStatus `json:"status"`
	Importance *int               `json:"importance"`
	EffortMin  *int               `json:"effort_min"`
	DueAt      *time.Time         `json:"due_at"`
	Recurrence *domain.Recurrence `json:"recurrence"`
}

func (s *Server) promoteNote(w http.ResponseWriter, r *http.Request) {
	var in promoteRequest
	if err := decodeJSON(w, r, &in); err != nil {
		return
	}
	n, err := s.svc.Notes.PromoteNote(r.Context(), r.PathValue("id"), domain.TaskAttributes{
		Status:     derefStatus(in.Status),
		Importance: derefInt(in.Importance),
		EffortMin:  derefInt(in.EffortMin),
		DueAt:      in.DueAt,
		Recurrence: in.Recurrence,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) demoteNote(w http.ResponseWriter, r *http.Request) {
	n, err := s.svc.Notes.DemoteNote(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) listNotes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := repository.NoteFilter{Tag: q.Get("tag")}
	if v := q.Get("include_deleted"); v == "true" {
		filter.IncludeDeleted = true
	}
	for _, t := range q["type"] {
		filter.Types = append(filter.Types, domain.NoteType(t))
	}
	for _, st := range q["status"] {
		filter.Statuses = append(filter.Statuses, domain.TaskStatus(st))
	}
	notes, err := s.svc.Notes.ListNotes(r.Context(), filter)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": notes})
}

// deref helpers convert nullable request fields into zero values that the
// application treats as "not provided" (merge semantics).
func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func derefStatus(p *domain.TaskStatus) domain.TaskStatus {
	if p == nil {
		return ""
	}
	return *p
}

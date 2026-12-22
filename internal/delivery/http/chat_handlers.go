package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"workoverlord/internal/repository"
)

func (s *Server) chatStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.svc.Chat.Status(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) chatBootstrap(w http.ResponseWriter, r *http.Request) {
	out, err := s.svc.Chat.Bootstrap(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) chatSessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := s.svc.Chat.Sessions(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) chatNewSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, invalidRichBody(err))
			return
		}
	}
	session, err := s.svc.Chat.NewSession(r.Context(), in.Title)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"session": session})
}

func (s *Server) chatSelectSession(w http.ResponseWriter, r *http.Request) {
	session, err := s.svc.Chat.SelectSession(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": session})
}

func (s *Server) chatModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID         string `json:"id"`
		ProviderID string `json:"provider_id"`
		Variant    string `json:"variant"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeError(w, invalidRichBody(err))
		return
	}
	ref, err := s.svc.Chat.SetModel(r.Context(), repository.ChatModelRef{
		ID: strings.TrimSpace(in.ID), ProviderID: strings.TrimSpace(in.ProviderID), Variant: strings.TrimSpace(in.Variant),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"model": ref})
}

func (s *Server) chatStop(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Chat.Stop(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) chatPermission(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeError(w, invalidRichBody(err))
		return
	}
	switch in.Decision {
	case "once", "always", "reject":
	default:
		writeError(w, invalidRichBody(fmt.Errorf("decision must be once, always or reject")))
		return
	}
	if err := s.svc.Chat.ReplyPermission(r.Context(), r.PathValue("requestID"), in.Decision); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// chatMessages streams normalized chat events as Server-Sent Events. The
// handler owns one in-flight prompt; the UI shows a Stop button that calls
// /api/v1/chat/stop (which interrupts the OpenCode session).
func (s *Server) chatMessages(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text    string                  `json:"text"`
		Context *repository.ChatContext `json:"context"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		writeError(w, invalidRichBody(err))
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		writeError(w, invalidRichBody(fmt.Errorf("message text is required")))
		return
	}
	context := repository.ChatContext{}
	if in.Context != nil {
		context = *in.Context
	}
	fullText, err := s.svc.Chat.ComposePrompt(r.Context(), text, context)
	if err != nil {
		writeError(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, fmt.Errorf("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()

	err = s.svc.Chat.PromptPrepared(r.Context(), fullText, func(ev repository.ChatEvent) {
		payload, err := json.Marshal(ev)
		if err != nil {
			return
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, payload); err != nil {
			return
		}
		flusher.Flush()
	})
	if err != nil && r.Context().Err() == nil {
		payload, _ := json.Marshal(repository.ChatEvent{Type: "error", Error: err.Error()})
		_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", payload)
		flusher.Flush()
	}
}

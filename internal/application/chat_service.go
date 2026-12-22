package application

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// ChatBootstrap is everything the web chat panel needs when it opens.
type ChatBootstrap struct {
	Status   repository.ChatStatus    `json:"status"`
	Session  *repository.ChatSession  `json:"session,omitempty"`
	Sessions []repository.ChatSession `json:"sessions"`
	Models   []repository.ChatModel   `json:"models"`
	Model    *repository.ChatModelRef `json:"model,omitempty"`
	Messages []repository.ChatMessage `json:"messages"`
}

// ChatService is the application boundary for the embedded OpenCode chat.
// It coordinates one persistent session and serializes prompts; all provider
// and process details live behind repository.ChatBackend.
type ChatService struct {
	backend repository.ChatBackend
	store   repository.Store
	tier    domain.AITier
	prompt  sync.Mutex
}

func (s *ChatService) Status(ctx context.Context) (*repository.ChatStatus, error) {
	if s.backend == nil {
		return &repository.ChatStatus{Available: false, Reason: "chat backend is not configured"}, nil
	}
	return s.backend.Status(ctx)
}

func (s *ChatService) Bootstrap(ctx context.Context) (*ChatBootstrap, error) {
	out := &ChatBootstrap{
		Sessions: []repository.ChatSession{},
		Models:   []repository.ChatModel{},
		Messages: []repository.ChatMessage{},
	}
	if s.backend == nil {
		out.Status = repository.ChatStatus{Available: false, Reason: "chat backend is not configured"}
		return out, nil
	}
	status, err := s.backend.Status(ctx)
	if err != nil {
		return nil, err
	}
	if status == nil {
		status = &repository.ChatStatus{Available: false, Reason: "chat status unavailable"}
	}
	out.Status = *status
	if !status.Available {
		return out, nil
	}
	session, err := s.backend.EnsureSession(ctx)
	if err != nil {
		return nil, err
	}
	out.Session = session
	sessions, err := s.backend.Sessions(ctx)
	if err != nil {
		return nil, err
	}
	if sessions != nil {
		out.Sessions = sessions
	}
	models, current, err := s.backend.Models(ctx)
	if err != nil {
		return nil, err
	}
	out.Models = models
	out.Model = current
	if out.Model == nil && session != nil {
		out.Model = session.Model
	}
	messages, err := s.backend.Messages(ctx)
	if err != nil {
		return nil, err
	}
	if messages != nil {
		out.Messages = messages
	}
	return out, nil
}

const maxChatContextNotes = 100

// ComposePrompt validates optional map/note context and prepends the
// server-authored context block to the user's message. Note ids are resolved
// through the store and silently pruned with the same AllowsAI tier used by
// MCP; unknown or hidden notes never enter the model prompt.
func (s *ChatService) ComposePrompt(ctx context.Context, text string, in repository.ChatContext) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("message text is required")
	}
	var lines []string
	if in.MapPoint != nil {
		if math.IsNaN(in.MapPoint.X) || math.IsNaN(in.MapPoint.Y) ||
			math.IsInf(in.MapPoint.X, 0) || math.IsInf(in.MapPoint.Y, 0) {
			return "", fmt.Errorf("%w: map point coordinates must be finite", domain.ErrInvalidChatContext)
		}
		lines = append(lines, fmt.Sprintf("- Map point (world coordinates): x=%.2f, y=%.2f", in.MapPoint.X, in.MapPoint.Y))
	}
	seen := map[string]bool{}
	count := 0
	for _, raw := range in.NoteIDs {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] || count >= maxChatContextNotes {
			continue
		}
		seen[id] = true
		if s.store == nil {
			continue
		}
		n, err := s.store.Get(ctx, id)
		if err != nil || n == nil || n.IsDeleted() || !n.Privacy.AllowsAI(s.tier) {
			continue
		}
		lines = append(lines, fmt.Sprintf("- Note: id=%s, title=%q, type=%s", n.ID, n.Title, n.Type))
		count++
	}
	if len(lines) == 0 {
		return text, nil
	}
	return "Context provided from WorkOverlord:\n" + strings.Join(lines, "\n") +
		"\n\nUser message:\n" + text, nil
}

// Prompt composes context and runs one prompt behind the single-flight guard.
func (s *ChatService) Prompt(ctx context.Context, text string, in repository.ChatContext, emit func(repository.ChatEvent)) error {
	full, err := s.ComposePrompt(ctx, text, in)
	if err != nil {
		return err
	}
	return s.PromptPrepared(ctx, full, emit)
}

// PromptPrepared streams an already-composed prompt. The HTTP handler uses
// ComposePrompt first so validation errors can be returned before SSE headers.
func (s *ChatService) PromptPrepared(ctx context.Context, fullText string, emit func(repository.ChatEvent)) error {
	if s.backend == nil {
		return fmt.Errorf("%w: chat backend is not configured", domain.ErrChatUnavailable)
	}
	if !s.prompt.TryLock() {
		return fmt.Errorf("%w: a reply is already in progress", domain.ErrChatBusy)
	}
	defer s.prompt.Unlock()
	return s.backend.Prompt(ctx, fullText, emit)
}

func (s *ChatService) Sessions(ctx context.Context) ([]repository.ChatSession, error) {
	if s.backend == nil {
		return nil, fmt.Errorf("%w: chat backend is not configured", domain.ErrChatUnavailable)
	}
	sessions, err := s.backend.Sessions(ctx)
	if err != nil {
		return nil, err
	}
	if sessions == nil {
		sessions = []repository.ChatSession{}
	}
	return sessions, nil
}

func (s *ChatService) NewSession(ctx context.Context, title string) (*repository.ChatSession, error) {
	if s.backend == nil {
		return nil, fmt.Errorf("%w: chat backend is not configured", domain.ErrChatUnavailable)
	}
	return s.backend.NewSession(ctx, strings.TrimSpace(title))
}

func (s *ChatService) SelectSession(ctx context.Context, id string) (*repository.ChatSession, error) {
	if s.backend == nil {
		return nil, fmt.Errorf("%w: chat backend is not configured", domain.ErrChatUnavailable)
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("session id is required")
	}
	return s.backend.SelectSession(ctx, id)
}

func (s *ChatService) Stop(ctx context.Context) error {
	if s.backend == nil {
		return fmt.Errorf("%w: chat backend is not configured", domain.ErrChatUnavailable)
	}
	return s.backend.Interrupt(ctx)
}

func (s *ChatService) SetModel(ctx context.Context, ref repository.ChatModelRef) (*repository.ChatModelRef, error) {
	if s.backend == nil {
		return nil, fmt.Errorf("%w: chat backend is not configured", domain.ErrChatUnavailable)
	}
	if ref.ID == "" || ref.ProviderID == "" {
		return nil, fmt.Errorf("model id and provider_id are required")
	}
	if err := s.backend.SetModel(ctx, ref); err != nil {
		return nil, err
	}
	return &ref, nil
}

func (s *ChatService) ReplyPermission(ctx context.Context, requestID, decision string) error {
	if s.backend == nil {
		return fmt.Errorf("%w: chat backend is not configured", domain.ErrChatUnavailable)
	}
	if requestID == "" {
		return fmt.Errorf("permission request id is required")
	}
	switch decision {
	case "once", "always", "reject":
	default:
		return fmt.Errorf("decision must be once, always or reject")
	}
	return s.backend.ReplyPermission(ctx, requestID, decision)
}

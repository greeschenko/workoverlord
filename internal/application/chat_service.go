package application

import (
	"context"
	"fmt"
	"sync"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// ChatBootstrap is everything the web chat panel needs when it opens.
type ChatBootstrap struct {
	Status   repository.ChatStatus    `json:"status"`
	Session  *repository.ChatSession  `json:"session,omitempty"`
	Models   []repository.ChatModel   `json:"models"`
	Model    *repository.ChatModelRef `json:"model,omitempty"`
	Messages []repository.ChatMessage `json:"messages"`
}

// ChatService is the application boundary for the embedded OpenCode chat.
// It coordinates one persistent session and serializes prompts; all provider
// and process details live behind repository.ChatBackend.
type ChatService struct {
	backend repository.ChatBackend
	prompt  sync.Mutex
}

func (s *ChatService) Status(ctx context.Context) (*repository.ChatStatus, error) {
	if s.backend == nil {
		return &repository.ChatStatus{Available: false, Reason: "chat backend is not configured"}, nil
	}
	return s.backend.Status(ctx)
}

func (s *ChatService) Bootstrap(ctx context.Context) (*ChatBootstrap, error) {
	out := &ChatBootstrap{Models: []repository.ChatModel{}, Messages: []repository.ChatMessage{}}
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

func (s *ChatService) Prompt(ctx context.Context, text string, emit func(repository.ChatEvent)) error {
	if s.backend == nil {
		return fmt.Errorf("%w: chat backend is not configured", domain.ErrChatUnavailable)
	}
	if !s.prompt.TryLock() {
		return fmt.Errorf("%w: a reply is already in progress", domain.ErrChatBusy)
	}
	defer s.prompt.Unlock()
	return s.backend.Prompt(ctx, text, emit)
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

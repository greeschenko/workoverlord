package application

import (
	"context"
	"errors"
	"testing"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

type fakeChatBackend struct {
	status      repository.ChatStatus
	session     repository.ChatSession
	models      []repository.ChatModel
	current     *repository.ChatModelRef
	messages    []repository.ChatMessage
	setModel    repository.ChatModelRef
	permission  string
	interrupted bool
	events      []repository.ChatEvent
}

func (f *fakeChatBackend) Status(context.Context) (*repository.ChatStatus, error) {
	s := f.status
	return &s, nil
}
func (f *fakeChatBackend) EnsureSession(context.Context) (*repository.ChatSession, error) {
	s := f.session
	return &s, nil
}
func (f *fakeChatBackend) Models(context.Context) ([]repository.ChatModel, *repository.ChatModelRef, error) {
	return f.models, f.current, nil
}
func (f *fakeChatBackend) SetModel(_ context.Context, ref repository.ChatModelRef) error {
	f.setModel = ref
	return nil
}
func (f *fakeChatBackend) Messages(context.Context) ([]repository.ChatMessage, error) {
	return f.messages, nil
}
func (f *fakeChatBackend) Prompt(_ context.Context, _ string, emit func(repository.ChatEvent)) error {
	for _, ev := range f.events {
		emit(ev)
	}
	return nil
}
func (f *fakeChatBackend) Interrupt(context.Context) error {
	f.interrupted = true
	return nil
}
func (f *fakeChatBackend) ReplyPermission(_ context.Context, id, decision string) error {
	f.permission = id + ":" + decision
	return nil
}

func TestChatServiceUnavailableWithoutBackend(t *testing.T) {
	svc := New(nil, nil)
	status, err := svc.Chat.Status(context.Background())
	if err != nil || status.Available {
		t.Fatalf("nil backend status: %+v err=%v", status, err)
	}
	boot, err := svc.Chat.Bootstrap(context.Background())
	if err != nil || boot.Status.Available || boot.Models == nil || boot.Messages == nil {
		t.Fatalf("nil backend bootstrap: %+v err=%v", boot, err)
	}
	if err := svc.Chat.Prompt(context.Background(), "hi", func(repository.ChatEvent) {}); !errors.Is(err, domain.ErrChatUnavailable) {
		t.Fatalf("prompt without backend: %v", err)
	}
}

func TestChatServiceBootstrapAndCommands(t *testing.T) {
	ref := &repository.ChatModelRef{ID: "m1", ProviderID: "p1"}
	fake := &fakeChatBackend{
		status:   repository.ChatStatus{Available: true, Workspace: "/tmp/chat"},
		session:  repository.ChatSession{ID: "ses_1", Agent: "workoverlord"},
		models:   []repository.ChatModel{{ID: "m1", ProviderID: "p1", ModelID: "m1", Name: "Model 1"}},
		current:  ref,
		messages: []repository.ChatMessage{{ID: "msg1", Role: "user", Text: "hello"}},
	}
	svc := New(nil, nil, WithChatBackend(fake))
	boot, err := svc.Chat.Bootstrap(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !boot.Status.Available || boot.Session == nil || boot.Session.ID != "ses_1" || len(boot.Messages) != 1 || boot.Model != ref {
		t.Fatalf("bootstrap: %+v", boot)
	}
	if _, err := svc.Chat.SetModel(context.Background(), repository.ChatModelRef{ID: "m2", ProviderID: "p2", Variant: "high"}); err != nil {
		t.Fatal(err)
	}
	if fake.setModel.ID != "m2" || fake.setModel.Variant != "high" {
		t.Fatalf("set model not delegated: %+v", fake.setModel)
	}
	if err := svc.Chat.ReplyPermission(context.Background(), "perm1", "once"); err != nil || fake.permission != "perm1:once" {
		t.Fatalf("permission: %q err=%v", fake.permission, err)
	}
	if err := svc.Chat.ReplyPermission(context.Background(), "perm1", "bogus"); err == nil {
		t.Fatal("invalid decision must fail")
	}
	if err := svc.Chat.Stop(context.Background()); err != nil || !fake.interrupted {
		t.Fatalf("stop: interrupted=%v err=%v", fake.interrupted, err)
	}
}

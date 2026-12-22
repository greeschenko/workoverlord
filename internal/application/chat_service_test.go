package application

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/memory"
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
	lastText    string
	sessions    []repository.ChatSession
	newSession  repository.ChatSession
	selectedID  string
}

func (f *fakeChatBackend) Status(context.Context) (*repository.ChatStatus, error) {
	s := f.status
	return &s, nil
}
func (f *fakeChatBackend) EnsureSession(context.Context) (*repository.ChatSession, error) {
	s := f.session
	return &s, nil
}
func (f *fakeChatBackend) Sessions(context.Context) ([]repository.ChatSession, error) {
	out := make([]repository.ChatSession, len(f.sessions))
	copy(out, f.sessions)
	return out, nil
}
func (f *fakeChatBackend) NewSession(_ context.Context, title string) (*repository.ChatSession, error) {
	s := f.newSession
	if s.ID == "" {
		s = repository.ChatSession{ID: "ses_new", Title: title, Agent: "workoverlord"}
	}
	if s.Title == "" {
		s.Title = title
	}
	return &s, nil
}
func (f *fakeChatBackend) SelectSession(_ context.Context, id string) (*repository.ChatSession, error) {
	f.selectedID = id
	for _, s := range f.sessions {
		if s.ID == id {
			cp := s
			return &cp, nil
		}
	}
	return nil, errors.New("not found")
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
func (f *fakeChatBackend) Prompt(_ context.Context, text string, emit func(repository.ChatEvent)) error {
	f.lastText = text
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
	if err := svc.Chat.Prompt(context.Background(), "hi", repository.ChatContext{}, func(repository.ChatEvent) {}); !errors.Is(err, domain.ErrChatUnavailable) {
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
		sessions: []repository.ChatSession{{ID: "ses_1", Title: "WorkOverlord chat"}, {ID: "ses_0", Title: "Older"}},
	}
	svc := New(nil, nil, WithChatBackend(fake))
	boot, err := svc.Chat.Bootstrap(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !boot.Status.Available || boot.Session == nil || boot.Session.ID != "ses_1" || len(boot.Sessions) != 2 || len(boot.Messages) != 1 || boot.Model != ref {
		t.Fatalf("bootstrap: %+v", boot)
	}
	if sessions, err := svc.Chat.Sessions(context.Background()); err != nil || len(sessions) != 2 {
		t.Fatalf("sessions: %+v err=%v", sessions, err)
	}
	if created, err := svc.Chat.NewSession(context.Background(), "Fresh"); err != nil || created.ID != "ses_new" || created.Title != "Fresh" {
		t.Fatalf("new session: %+v err=%v", created, err)
	}
	if selected, err := svc.Chat.SelectSession(context.Background(), "ses_0"); err != nil || selected.ID != "ses_0" || fake.selectedID != "ses_0" {
		t.Fatalf("select session: %+v err=%v", selected, err)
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

func TestChatServiceComposePromptContextAndPrivacy(t *testing.T) {
	store := memory.New()
	pub, _ := domain.NewNote("ctx-public", domain.NoteTypeInfo, "Public context note")
	if err := store.Create(context.Background(), pub); err != nil {
		t.Fatal(err)
	}
	local, _ := domain.NewNote("ctx-local", domain.NoteTypeInfo, "Local context note")
	local.Privacy = domain.PrivacyLocalAI
	if err := store.Create(context.Background(), local); err != nil {
		t.Fatal(err)
	}
	svc := New(store, nil, WithChatBackend(&fakeChatBackend{}))
	full, err := svc.Chat.ComposePrompt(context.Background(), "what is here?", repository.ChatContext{
		MapPoint: &repository.ChatMapPoint{X: -2200, Y: -1920.126},
		NoteIDs:  []string{"ctx-public", "ctx-local", "missing", "ctx-public"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Context provided from WorkOverlord:",
		"Map point (world coordinates): x=-2200.00, y=-1920.13",
		`Note: id=ctx-public, title="Public context note", type=info`,
		"User message:\nwhat is here?",
	} {
		if !strings.Contains(full, want) {
			t.Fatalf("prompt missing %q:\n%s", want, full)
		}
	}
	if strings.Contains(full, "Local context note") || strings.Contains(full, "missing") {
		t.Fatalf("hidden/unknown note leaked into prompt:\n%s", full)
	}

	localSvc := New(store, nil, WithAgentTier(domain.AITierLocal), WithChatBackend(&fakeChatBackend{}))
	full, err = localSvc.Chat.ComposePrompt(context.Background(), "hi", repository.ChatContext{NoteIDs: []string{"ctx-local"}})
	if err != nil || !strings.Contains(full, "Local context note") {
		t.Fatalf("local tier context: %q err=%v", full, err)
	}
	if _, err := svc.Chat.ComposePrompt(context.Background(), "hi", repository.ChatContext{
		MapPoint: &repository.ChatMapPoint{X: math.NaN(), Y: 1},
	}); !errors.Is(err, domain.ErrInvalidChatContext) {
		t.Fatalf("non-finite map point: %v", err)
	}
	fake := &fakeChatBackend{}
	runSvc := New(store, nil, WithChatBackend(fake))
	if err := runSvc.Chat.Prompt(context.Background(), "hello", repository.ChatContext{
		MapPoint: &repository.ChatMapPoint{X: 1, Y: 2},
	}, func(repository.ChatEvent) {}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fake.lastText, "Map point (world coordinates): x=1.00, y=2.00") ||
		!strings.Contains(fake.lastText, "User message:\nhello") {
		t.Fatalf("composed prompt not forwarded: %q", fake.lastText)
	}
}

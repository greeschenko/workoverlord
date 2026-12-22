package repository

import "context"

// ChatStatus is the availability and workspace snapshot of the embedded
// OpenCode chat integration.
type ChatStatus struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Workspace string `json:"workspace,omitempty"`
	SessionID string `json:"session_id,omitempty"`
}

// ChatModelRef identifies one model selection for an OpenCode session.
type ChatModelRef struct {
	ID         string `json:"id"`
	ProviderID string `json:"provider_id"`
	Variant    string `json:"variant,omitempty"`
}

// ChatModel is one selectable model from the OpenCode catalog.
type ChatModel struct {
	ID         string   `json:"id"`
	ProviderID string   `json:"provider_id"`
	ModelID    string   `json:"model_id"`
	Name       string   `json:"name"`
	Variants   []string `json:"variants,omitempty"`
}

type ChatSession struct {
	ID        string        `json:"id"`
	Title     string        `json:"title,omitempty"`
	Agent     string        `json:"agent,omitempty"`
	Model     *ChatModelRef `json:"model,omitempty"`
	CreatedAt int64         `json:"created_at,omitempty"`
	UpdatedAt int64         `json:"updated_at,omitempty"`
}

type ChatTool struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type ChatMessage struct {
	ID        string     `json:"id"`
	Role      string     `json:"role"` // user | assistant
	Text      string     `json:"text"`
	Tools     []ChatTool `json:"tools,omitempty"`
	CreatedAt int64      `json:"created_at,omitempty"`
}

type ChatPermission struct {
	ID        string   `json:"id"`
	Action    string   `json:"action"`
	Message   string   `json:"message,omitempty"`
	Resources []string `json:"resources,omitempty"`
}

// ChatMapPoint is a world coordinate attached from the map.
type ChatMapPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// ChatContext carries optional UI-supplied context for one chat message.
// The application resolves/prunes note ids against the active privacy tier.
type ChatContext struct {
	MapPoint *ChatMapPoint `json:"map_point,omitempty"`
	NoteIDs  []string      `json:"note_ids,omitempty"`
}

// ChatEvent is the normalized stream event sent to the web chat client.
type ChatEvent struct {
	Type       string          `json:"type"` // delta | tool | permission | done | error
	Text       string          `json:"text,omitempty"`
	Tool       *ChatTool       `json:"tool,omitempty"`
	Permission *ChatPermission `json:"permission,omitempty"`
	Error      string          `json:"error,omitempty"`
}

// ChatBackend is the port implemented by the OpenCode process/API adapter.
// The application layer keeps one session per workspace and enforces a single
// in-flight prompt.
type ChatBackend interface {
	Status(ctx context.Context) (*ChatStatus, error)
	EnsureSession(ctx context.Context) (*ChatSession, error)
	Sessions(ctx context.Context) ([]ChatSession, error)
	NewSession(ctx context.Context, title string) (*ChatSession, error)
	SelectSession(ctx context.Context, id string) (*ChatSession, error)
	Models(ctx context.Context) ([]ChatModel, *ChatModelRef, error)
	SetModel(ctx context.Context, ref ChatModelRef) error
	Messages(ctx context.Context) ([]ChatMessage, error)
	Prompt(ctx context.Context, text string, emit func(ChatEvent)) error
	Interrupt(ctx context.Context) error
	ReplyPermission(ctx context.Context, requestID, decision string) error
}

// Package config loads the application configuration from environment
// variables, so the same binary runs as a local process, in Docker, or on a
// VPS without recompilation.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime settings.
type Config struct {
	// Addr is the listen address, e.g. ":8080".
	Addr string
	// DBPath is the SQLite database file. Use ":memory:" for a transient
	// in-memory database.
	DBPath string
	// BlobDir is the directory holding attachment bytes (content-addressed
	// files). It is outside the database so media streams without bloating
	// it and volume-mounts stay simple.
	BlobDir string
	// MaxUploadBytes caps a single uploaded file. 0 means the default.
	MaxUploadBytes int64
	// AttachmentPurgeGraceDays is how long a soft-deleted attachment keeps
	// its row and blob before garbage collection purges them. 0 disables
	// purging (orphan-only mode: only blobs no row references are collected).
	AttachmentPurgeGraceDays int
	// AIProvider selects the proposal provider: none, ollama, openai or stub.
	AIProvider string
	// AITier overrides the provider's default travel tier: local or cloud.
	AITier string
	// OllamaURL / OllamaModel configure the local Ollama provider.
	OllamaURL   string
	OllamaModel string
	// OpenAI-compatible provider configuration (cloud by default).
	OpenAIBaseURL string
	OpenAIModel   string
	OpenAIAPIKey  string
	// AITimeout bounds a provider request.
	AITimeout time.Duration
	// LinkPreview selects external link metadata: on (real HTTP, SSRF-safe),
	// off (URL-only cards) or stub (deterministic previews for tests).
	LinkPreview string
	// MCP exposes WorkOverlord as a Model Context Protocol server at /mcp.
	// MCPDisabled turns it off; MCPToken optionally requires a bearer token;
	// MCPTier is the read privacy tier (default cloud = public-only);
	// MCPWrite enables write tools (default true).
	MCPDisabled bool
	MCPToken    string
	MCPTier     string
	MCPWrite    bool
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		Addr:                     getenv("ADDR", "127.0.0.1:8080"),
		DBPath:                   getenv("DB_PATH", "workoverlord.db"),
		BlobDir:                  getenv("BLOB_DIR", "blobs"),
		MaxUploadBytes:           getenvInt64("MAX_UPLOAD_BYTES", 512<<20),
		AttachmentPurgeGraceDays: getenvInt("ATTACHMENT_PURGE_GRACE_DAYS", 30),
		AIProvider:               getenv("AI_PROVIDER", "none"),
		AITier:                   getenv("AI_TIER", ""),
		OllamaURL:                getenv("OLLAMA_URL", "http://127.0.0.1:11434"),
		OllamaModel:              getenv("OLLAMA_MODEL", "llama3.1"),
		OpenAIBaseURL:            getenv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
		OpenAIModel:              getenv("OPENAI_MODEL", "gpt-4o-mini"),
		OpenAIAPIKey:             getenv("OPENAI_API_KEY", ""),
		AITimeout:                getenvDuration("AI_TIMEOUT", 60*time.Second),
		LinkPreview:              getenv("LINK_PREVIEW", "on"),
		MCPDisabled:              getenvBool("MCP_DISABLED", false),
		MCPToken:                 getenv("MCP_TOKEN", ""),
		MCPTier:                  getenv("MCP_TIER", "cloud"),
		MCPWrite:                 getenvBool("MCP_WRITE", true),
	}
}

func getenvDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvInt64(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

// getenvInt reads an int that may legitimately be zero (the purge grace's
// orphan-only mode) but rejects negative or unparseable values — zero is a
// setting here, not an absence.
func getenvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

// Package config loads the application configuration from environment
// variables, so the same binary runs as a local process, in Docker, or on a
// VPS without recompilation.
package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	// OpenCode chat integration: a managed OpenCode CLI server in a dedicated
	// workspace. Empty OpenCodeBin means discover `opencode` in PATH.
	OpenCodeBin  string
	ChatDir      string
	ChatDisabled bool
	// Automatic rolling backups of the database + blobs.
	BackupDir           string
	BackupIntervalHours int // 0 disables the background scheduler
	BackupKeep          int // 0 keeps every archive (no pruning)
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	dbPath := getenv("DB_PATH", "workoverlord.db")
	return Config{
		Addr:                     getenv("ADDR", "127.0.0.1:8080"),
		DBPath:                   dbPath,
		BlobDir:                  getenv("BLOB_DIR", "blobs"),
		MaxUploadBytes:           getenvInt64("MAX_UPLOAD_BYTES", 512<<20),
		AttachmentPurgeGraceDays: getenvInt("ATTACHMENT_PURGE_GRACE_DAYS", 30),
		LinkPreview:              getenv("LINK_PREVIEW", "on"),
		MCPDisabled:              getenvBool("MCP_DISABLED", false),
		MCPToken:                 getenv("MCP_TOKEN", ""),
		MCPTier:                  getenv("MCP_TIER", "cloud"),
		MCPWrite:                 getenvBool("MCP_WRITE", true),
		OpenCodeBin:              getenv("OPENCODE_BIN", ""),
		ChatDir:                  getenv("CHAT_DIR", defaultChatDir(dbPath)),
		ChatDisabled:             getenvBool("CHAT_DISABLED", false),
		BackupDir:                getenv("BACKUP_DIR", defaultBackupDir(dbPath)),
		BackupIntervalHours:      getenvInt("BACKUP_INTERVAL_HOURS", 24),
		BackupKeep:               getenvInt("BACKUP_KEEP", 14),
	}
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
func defaultBackupDir(dbPath string) string {
	if dbPath == "" || dbPath == ":memory:" {
		return ".workoverlord-backups"
	}
	dir := filepath.Dir(dbPath)
	if dir == "." || dir == "" {
		return "backups"
	}
	return filepath.Join(dir, "backups")
}

func defaultChatDir(dbPath string) string {
	if dbPath == "" || dbPath == ":memory:" {
		return ".workoverlord-chat"
	}
	dir := filepath.Dir(dbPath)
	if dir == "." || dir == "" {
		return ".workoverlord-chat"
	}
	return filepath.Join(dir, ".workoverlord-chat")
}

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

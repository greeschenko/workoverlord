// Package config loads the application configuration from environment
// variables, so the same binary runs as a local process, in Docker, or on a
// VPS without recompilation.
package config

import (
	"os"
	"strconv"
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
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		Addr:           getenv("ADDR", ":8080"),
		DBPath:         getenv("DB_PATH", "workoverlord.db"),
		BlobDir:        getenv("BLOB_DIR", "blobs"),
		MaxUploadBytes: getenvInt64("MAX_UPLOAD_BYTES", 512<<20),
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

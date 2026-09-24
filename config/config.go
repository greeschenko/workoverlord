// Package config loads the application configuration from environment
// variables, so the same binary runs as a local process, in Docker, or on a
// VPS without recompilation.
package config

import "os"

// Config holds runtime settings.
type Config struct {
	// Addr is the listen address, e.g. ":8080".
	Addr string
	// DBPath is the SQLite database file. Use ":memory:" for a transient
	// in-memory database.
	DBPath string
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		Addr:   getenv("ADDR", ":8080"),
		DBPath: getenv("DB_PATH", "workoverlord.db"),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

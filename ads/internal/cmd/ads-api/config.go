package main

import (
	"log/slog"
	"os"
	"time"
)

// Config holds everything the API needs to start.
type Config struct {
	// HTTPAddr is the address the API listens on, for example ":8080".
	HTTPAddr string
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// IdentityURL is the base URL of the identity service.
	IdentityURL string
	// IdentityTimeout bounds every call to the identity service.
	IdentityTimeout time.Duration
}

// Load reads the configuration from the environment.
func Load() Config {
	return Config{
		HTTPAddr:        text("HTTP_ADDR", ":8080"),
		DatabaseURL:     text("DATABASE_URL", "postgres://ads:ads@localhost:5432/ads?sslmode=disable"),
		IdentityURL:     text("IDENTITY_URL", "http://localhost:8081"),
		IdentityTimeout: duration("IDENTITY_TIMEOUT", 2*time.Second),
	}
}

func text(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

// duration reads a duration such as "500ms" or "2s".
// An empty variable gives the fallback. An invalid one gives the fallback too, with a warning.
func duration(name string, fallback time.Duration) time.Duration {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback
	}

	value, err := time.ParseDuration(raw)
	if err != nil {
		slog.Warn("invalid duration, using the default", "variable", name, "value", raw, "default", fallback.String())

		return fallback
	}

	return value
}

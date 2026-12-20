package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDuration(t *testing.T) {
	// captureLogs sends the logs of the test to a buffer, and puts the default logger back at the end.
	captureLogs := func(t *testing.T) *bytes.Buffer {
		t.Helper()
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		return &logs
	}

	t.Run("reads a valid duration", func(t *testing.T) {
		logs := captureLogs(t)
		t.Setenv("IDENTITY_TIMEOUT", "500ms")

		got := duration("IDENTITY_TIMEOUT", 2*time.Second)

		assert.Equal(t, 500*time.Millisecond, got)
		assert.Empty(t, logs.String())
	})

	t.Run("uses the default without a warning when the variable is empty", func(t *testing.T) {
		logs := captureLogs(t)
		t.Setenv("IDENTITY_TIMEOUT", "")

		got := duration("IDENTITY_TIMEOUT", 2*time.Second)

		assert.Equal(t, 2*time.Second, got)
		assert.Empty(t, logs.String())
	})

	t.Run("uses the default and warns when the value is invalid", func(t *testing.T) {
		logs := captureLogs(t)
		t.Setenv("IDENTITY_TIMEOUT", "5") // no unit: "5s" was meant

		got := duration("IDENTITY_TIMEOUT", 2*time.Second)

		assert.Equal(t, 2*time.Second, got)
		var entry map[string]any
		require.NoError(t, json.Unmarshal(logs.Bytes(), &entry))
		assert.Equal(t, "WARN", entry["level"])
		assert.Equal(t, "IDENTITY_TIMEOUT", entry["variable"])
		assert.Equal(t, "5", entry["value"])
		assert.Equal(t, "2s", entry["default"])
	})
}

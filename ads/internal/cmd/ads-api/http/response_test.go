package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteInternalError(t *testing.T) {
	t.Run("sends 500 with no detail and logs the cause with the route", func(t *testing.T) {
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		req := httptest.NewRequest(http.MethodGet, "/ads/1", nil)
		rec := httptest.NewRecorder()

		writeInternalError(rec, req, errors.New("unable to get ad: connection refused"))

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"title":"Internal Server Error","status":500}`, rec.Body.String())

		var entry map[string]any
		require.NoError(t, json.Unmarshal(logs.Bytes(), &entry))
		assert.Equal(t, "ERROR", entry["level"])
		assert.Equal(t, "GET", entry["method"])
		assert.Equal(t, "/ads/1", entry["path"])
		assert.Equal(t, "unable to get ad: connection refused", entry["error"])
	})
}

package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newReadyServer(pingDatabase func(ctx context.Context) error) *httptest.Server {
	return httptest.NewServer(NewRouter(Usecases{PingDatabase: pingDatabase}))
}

func TestHandlerReady(t *testing.T) {
	t.Run("returns 200 when the database answers", func(t *testing.T) {
		srv := newReadyServer(func(_ context.Context) error { return nil })
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ready")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("returns 503 when the database does not answer", func(t *testing.T) {
		srv := newReadyServer(func(_ context.Context) error { return errors.New("connection refused") })
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ready")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		assert.Equal(t, "application/problem+json", resp.Header.Get("Content-Type"))
	})

	t.Run("gives the database at most 1 second", func(t *testing.T) {
		srv := newReadyServer(func(ctx context.Context) error {
			deadline, ok := ctx.Deadline()
			assert.True(t, ok, "the check has no deadline")
			assert.LessOrEqual(t, time.Until(deadline), readyTimeout)
			return nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ready")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("leaves GET /health at 200 when the database does not answer", func(t *testing.T) {
		srv := newReadyServer(func(_ context.Context) error { return errors.New("connection refused") })
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/health")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

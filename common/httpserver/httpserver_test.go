package httpserver

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewServer(t *testing.T) {
	t.Run("limits every phase of a connection", func(t *testing.T) {
		handler := http.NewServeMux()

		server := newServer(":8080", handler)

		assert.Equal(t, ":8080", server.Addr)
		assert.Same(t, handler, server.Handler)
		assert.Equal(t, 5*time.Second, server.ReadHeaderTimeout)
		assert.Equal(t, 2*time.Minute, server.ReadTimeout)
		assert.Equal(t, 2*time.Minute, server.WriteTimeout)
		assert.Equal(t, 2*time.Minute, server.IdleTimeout)
	})
}

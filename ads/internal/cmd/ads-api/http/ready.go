package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

// readyTimeout is how long GET /ready waits for the database before it answers 503.
const readyTimeout = time.Second

// handlerReady serves GET /ready: 200 when the database answers, 503 when it does not.
// GET /health does not check the database, so a database outage stops the traffic but does not restart the API.
func handlerReady(pingDatabase func(ctx context.Context) error) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		if err := pingDatabase(ctx); err != nil {
			slog.Warn("not ready", "error", err)
			problem.Write(rw, http.StatusServiceUnavailable, "")
			return
		}

		rw.WriteHeader(http.StatusOK)
	}
}

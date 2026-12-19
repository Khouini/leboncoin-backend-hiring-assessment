package http

import (
	"log/slog"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

// writeInternalError logs the cause of a 500, then sends a problem body with no detail: the cause stays in the logs.
func writeInternalError(rw http.ResponseWriter, r *http.Request, err error) {
	slog.Error("internal error", "method", r.Method, "path", r.URL.Path, "error", err)
	problem.Write(rw, http.StatusInternalServerError, "")
}

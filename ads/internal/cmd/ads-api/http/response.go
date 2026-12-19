package http

import (
	"log/slog"
	"net/http"
)

// writeInternalError logs the cause of a 500, then sends the status with no body: the cause stays in the logs.
func writeInternalError(rw http.ResponseWriter, r *http.Request, err error) {
	slog.Error("internal error", "method", r.Method, "path", r.URL.Path, "error", err)
	rw.WriteHeader(http.StatusInternalServerError)
}

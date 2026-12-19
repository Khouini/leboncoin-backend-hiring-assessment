package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

type contextKey string

const contextKeyUserID contextKey = "user_id"

// userIDFromHeader extracts the user ID from the Authorization header. Returns an empty string if the header is absent.
// Only RequireAuth reads the header: handlers read the checked user ID with UserIDFromRequest.
func userIDFromHeader(r *http.Request) model.UserID {
	return model.UserID(strings.TrimSpace(r.Header.Get("Authorization")))
}

// RequireAuth rejects requests whose Authorization header is not a valid UUID and makes the authenticated user, in its canonical form, available to the handler through the request context.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		parsed, err := uuid.Parse(string(userIDFromHeader(r)))
		if err != nil {
			problem.Write(rw, http.StatusUnauthorized, "missing or invalid Authorization header")

			return
		}

		userID := model.UserID(parsed.String())
		next.ServeHTTP(rw, r.WithContext(context.WithValue(r.Context(), contextKeyUserID, userID)))
	})
}

// UserIDFromRequest returns the authenticated user set by RequireAuth.
func UserIDFromRequest(r *http.Request) model.UserID {
	userID, _ := r.Context().Value(contextKeyUserID).(model.UserID)

	return userID
}

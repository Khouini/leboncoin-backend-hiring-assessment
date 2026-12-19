package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
)

func TestRequireAuth(t *testing.T) {
	tests := []struct {
		name       string
		header     string
		wantStatus int
		wantUserID model.UserID
	}{
		{name: "missing header", header: "", wantStatus: http.StatusUnauthorized},
		{name: "not a UUID", header: "x", wantStatus: http.StatusUnauthorized},
		{name: "valid UUID", header: "00000000-0000-0000-0000-000000000001", wantStatus: http.StatusOK, wantUserID: "00000000-0000-0000-0000-000000000001"},
		{name: "uppercase UUID is normalized", header: "3F2A0000-0000-0000-0000-00000000ABCD", wantStatus: http.StatusOK, wantUserID: "3f2a0000-0000-0000-0000-00000000abcd"},
		{name: "URN UUID is normalized", header: "urn:uuid:3f2a0000-0000-0000-0000-00000000abcd", wantStatus: http.StatusOK, wantUserID: "3f2a0000-0000-0000-0000-00000000abcd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotUserID model.UserID
			handler := RequireAuth(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				gotUserID = UserIDFromRequest(r)
				rw.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantUserID, gotUserID)
			if tt.wantStatus == http.StatusUnauthorized {
				assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
			}
		})
	}
}

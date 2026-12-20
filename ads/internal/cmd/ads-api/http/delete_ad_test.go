package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func newDeleteAdServer(fn usecase.DeleteAdFunc) *httptest.Server {
	return httptest.NewServer(NewRouter(Usecases{DeleteAd: fn}))
}

func sendDelete(t *testing.T, url, authHeader string) *http.Response {
	t.Helper()

	req, err := http.NewRequest(http.MethodDelete, url, nil)
	require.NoError(t, err)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	return resp
}

func TestHandlerDeleteAd(t *testing.T) {
	const userID = "00000000-0000-0000-0000-000000000001"

	t.Run("returns 204 and passes the ad ID and the authenticated user to the usecase", func(t *testing.T) {
		var receivedID domain.AdID
		var receivedOwner domain.UserID
		srv := newDeleteAdServer(func(_ context.Context, id domain.AdID, ownerID domain.UserID) error {
			receivedID, receivedOwner = id, ownerID
			return nil
		})
		defer srv.Close()

		resp := sendDelete(t, srv.URL+"/ads/42", userID)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusNoContent, resp.StatusCode)
		assert.Equal(t, domain.AdID(42), receivedID)
		assert.Equal(t, domain.UserID(userID), receivedOwner)
	})

	t.Run("returns 401 when Authorization header is missing", func(t *testing.T) {
		srv := newDeleteAdServer(func(_ context.Context, _ domain.AdID, _ domain.UserID) error {
			t.Error("usecase should not be called")
			return nil
		})
		defer srv.Close()

		resp := sendDelete(t, srv.URL+"/ads/42", "")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 400 when adID is not a number", func(t *testing.T) {
		srv := newDeleteAdServer(func(_ context.Context, _ domain.AdID, _ domain.UserID) error {
			t.Error("usecase should not be called")
			return nil
		})
		defer srv.Close()

		resp := sendDelete(t, srv.URL+"/ads/not-a-number", userID)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 404 when the user has no such ad", func(t *testing.T) {
		srv := newDeleteAdServer(func(_ context.Context, _ domain.AdID, _ domain.UserID) error {
			return fmt.Errorf("unable to delete ad: %w", adsdao.ErrNotFound)
		})
		defer srv.Close()

		resp := sendDelete(t, srv.URL+"/ads/99", userID)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		assert.JSONEq(t, `{"title":"Not Found","status":404,"detail":"ad not found"}`, string(body))
	})

	t.Run("returns 500 on unexpected usecase error", func(t *testing.T) {
		srv := newDeleteAdServer(func(_ context.Context, _ domain.AdID, _ domain.UserID) error {
			return errors.New("db down")
		})
		defer srv.Close()

		resp := sendDelete(t, srv.URL+"/ads/1", userID)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

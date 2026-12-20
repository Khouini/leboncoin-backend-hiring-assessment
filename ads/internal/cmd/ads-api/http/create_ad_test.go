package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func newCreateAdServer(fn usecase.CreateAdFunc) *httptest.Server {
	return httptest.NewServer(NewRouter(Usecases{CreateAd: fn}))
}

func postJSON(t *testing.T, url string, body any, authHeader string) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func TestHandlerCreateAd(t *testing.T) {
	validBody := createAdBody{
		Title:      "mountain bike",
		PriceCents: new(int64(15000)),
		PhotoURL:   "https://example.com/bike.jpg",
	}

	t.Run("returns 201 with ID on success", func(t *testing.T) {
		srv := newCreateAdServer(func(_ context.Context, req usecase.CreateAdRequest) (domain.AdID, error) {
			return domain.AdID(7), nil
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads", validBody, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))

		var got createAdResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, int64(7), got.ID)
	})

	t.Run("passes authenticated user ID as owner to the usecase", func(t *testing.T) {
		var received usecase.CreateAdRequest
		srv := newCreateAdServer(func(_ context.Context, req usecase.CreateAdRequest) (domain.AdID, error) {
			received = req
			return domain.AdID(1), nil
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads", validBody, "00000000-0000-0000-0000-000000000042")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, domain.UserID("00000000-0000-0000-0000-000000000042"), received.OwnerID)
		assert.Equal(t, "mountain bike", received.Title)
		assert.Equal(t, int64(15000), received.PriceCents)
		assert.Equal(t, "https://example.com/bike.jpg", received.PhotoURL)
	})

	t.Run("accepts price or the deprecated price_cents", func(t *testing.T) {
		tests := []struct {
			name string
			body string
			want int64
		}{
			{"price", `{"title":"bike","price":19.99}`, 1999},
			{"price_cents", `{"title":"bike","price_cents":1999}`, 1999},
			{"a free ad with price", `{"title":"bike","price":0}`, 0},
			{"a free ad with price_cents", `{"title":"bike","price_cents":0}`, 0},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var received usecase.CreateAdRequest
				srv := newCreateAdServer(func(_ context.Context, req usecase.CreateAdRequest) (domain.AdID, error) {
					received = req
					return domain.AdID(1), nil
				})
				defer srv.Close()

				resp := postJSON(t, srv.URL+"/ads", json.RawMessage(tt.body), "00000000-0000-0000-0000-000000000001")
				defer resp.Body.Close()

				assert.Equal(t, http.StatusCreated, resp.StatusCode)
				assert.Equal(t, tt.want, received.PriceCents)
			})
		}
	})

	t.Run("returns 400 when the price is not clear", func(t *testing.T) {
		tests := []struct {
			name string
			body string
		}{
			{"no price", `{"title":"bike"}`},
			{"both fields", `{"title":"bike","price":19.99,"price_cents":1999}`},
			{"3 decimals", `{"title":"bike","price":19.999}`},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				srv := newCreateAdServer(func(_ context.Context, _ usecase.CreateAdRequest) (domain.AdID, error) {
					t.Error("usecase should not be called")
					return 0, nil
				})
				defer srv.Close()

				resp := postJSON(t, srv.URL+"/ads", json.RawMessage(tt.body), "00000000-0000-0000-0000-000000000001")
				defer resp.Body.Close()

				assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
			})
		}
	})

	t.Run("returns 400 with the reason when a field is invalid", func(t *testing.T) {
		tests := []struct {
			name   string
			body   string
			detail string
		}{
			{"a title of spaces", `{"title":"  ","price":19.99}`, "title is required"},
			{"a title with NUL", `{"title":"bi\u0000ke","price":19.99}`, "title must not contain the NUL character"},
			{"a negative price", `{"title":"bike","price":-1}`, "price must be 0 or more"},
			{"a javascript photo", `{"title":"bike","price":19.99,"photo_url":"javascript:alert(1)"}`, "photo_url must be an http or https URL"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				srv := newCreateAdServer(func(_ context.Context, _ usecase.CreateAdRequest) (domain.AdID, error) {
					t.Error("usecase should not be called")
					return 0, nil
				})
				defer srv.Close()

				resp := postJSON(t, srv.URL+"/ads", json.RawMessage(tt.body), "00000000-0000-0000-0000-000000000001")
				defer resp.Body.Close()

				assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

				var got struct {
					Detail string `json:"detail"`
				}
				require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
				assert.Equal(t, tt.detail, got.Detail)
			})
		}
	})

	t.Run("returns 401 when Authorization header is missing", func(t *testing.T) {
		srv := newCreateAdServer(func(_ context.Context, _ usecase.CreateAdRequest) (domain.AdID, error) {
			t.Fatal("usecase should not be called")
			return 0, nil
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads", validBody, "")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 400 when body is invalid JSON", func(t *testing.T) {
		srv := newCreateAdServer(func(_ context.Context, _ usecase.CreateAdRequest) (domain.AdID, error) {
			t.Fatal("usecase should not be called")
			return 0, nil
		})
		defer srv.Close()

		req, err := http.NewRequest(http.MethodPost, srv.URL+"/ads", bytes.NewBufferString("not json"))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "00000000-0000-0000-0000-000000000001")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 413 when the body is larger than 10 MB", func(t *testing.T) {
		srv := newCreateAdServer(func(_ context.Context, _ usecase.CreateAdRequest) (domain.AdID, error) {
			t.Error("usecase should not be called")
			return 0, nil
		})
		defer srv.Close()

		body := json.RawMessage(`{"title":"` + strings.Repeat("a", maxBodyBytes) + `","price":19.99}`)
		resp := postJSON(t, srv.URL+"/ads", body, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)

		var got struct {
			Detail string `json:"detail"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, "request body must be at most 10 MB", got.Detail)
	})

	t.Run("returns 429 with Retry-After when the quota is reached", func(t *testing.T) {
		srv := newCreateAdServer(func(_ context.Context, _ usecase.CreateAdRequest) (domain.AdID, error) {
			quotaErr := usecase.QuotaExceededError{RetryAfter: time.Hour + 200*time.Millisecond}
			return 0, fmt.Errorf("unable to create ad: %w", quotaErr)
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads", validBody, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
		// Rounded up: after 3600 seconds, the place is not free yet.
		assert.Equal(t, "3601", resp.Header.Get("Retry-After"))

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.JSONEq(t, `{"title":"Too Many Requests","status":429,"detail":"at most 5 ads can be created per 24 hours"}`, string(body))
	})

	t.Run("returns 500 when the usecase errors", func(t *testing.T) {
		srv := newCreateAdServer(func(_ context.Context, _ usecase.CreateAdRequest) (domain.AdID, error) {
			return 0, errors.New("db down")
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads", validBody, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

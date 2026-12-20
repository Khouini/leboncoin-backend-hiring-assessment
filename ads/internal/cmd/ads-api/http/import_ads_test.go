package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func newImportAdsServer(fn usecase.ImportAdsFunc) *httptest.Server {
	return httptest.NewServer(NewRouter(Usecases{ImportAds: fn}))
}

func TestHandlerImportAds(t *testing.T) {
	t.Run("returns 201 with all generated IDs on success", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			return []domain.AdID{10, 11, 12}, nil
		})
		defer srv.Close()

		body := importAdsBody{Ads: []createAdBody{
			{Title: "bike", PriceCents: new(int64(5000)), PhotoURL: "https://example.com/bike.jpg"},
			{Title: "scooter", PriceCents: new(int64(8000)), PhotoURL: "https://example.com/scooter.jpg"},
			{Title: "car", PriceCents: new(int64(200000)), PhotoURL: "https://example.com/car.jpg"},
		}}
		resp := postJSON(t, srv.URL+"/ads/import", body, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		var got importAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, []int64{10, 11, 12}, got.IDs)
	})

	t.Run("passes the authenticated user, the key and every ad to the usecase", func(t *testing.T) {
		var received usecase.ImportAdsRequest
		srv := newImportAdsServer(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			received = req
			return []domain.AdID{1, 2}, nil
		})
		defer srv.Close()

		body := `{"ads":[{"title":"bike","price_cents":5000,"photo_url":"https://example.com/bike.jpg"},` +
			`{"title":"scooter","price_cents":8000,"photo_url":"https://example.com/scooter.jpg"}]}`
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/ads/import", strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Authorization", "00000000-0000-0000-0000-000000000042")
		req.Header.Set("Idempotency-Key", strings.ToUpper("3f2b8c1e-7a4d-4e9b-9c6f-1d2e3a4b5c6d"))

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, usecase.ImportAdsRequest{
			OwnerID:        "00000000-0000-0000-0000-000000000042",
			IdempotencyKey: "3f2b8c1e-7a4d-4e9b-9c6f-1d2e3a4b5c6d",
			Ads: []usecase.AdToImport{
				{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
				{Title: "scooter", PriceCents: 8000, PhotoURL: "https://example.com/scooter.jpg"},
			},
		}, received)
	})

	t.Run("returns 201 with empty IDs when body has no ads", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			return nil, nil
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads/import", importAdsBody{Ads: []createAdBody{}}, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		got, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.JSONEq(t, `{"ids":[]}`, string(got))
	})

	t.Run("returns 401 when Authorization header is missing", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			t.Fatal("usecase should not be called")
			return nil, nil
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads/import", importAdsBody{}, "")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 400 on invalid body", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			t.Fatal("usecase should not be called")
			return nil, nil
		})
		defer srv.Close()

		req, err := http.NewRequest(http.MethodPost, srv.URL+"/ads/import", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "00000000-0000-0000-0000-000000000001")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("accepts an import larger than 1 MB", func(t *testing.T) {
		var received int
		srv := newImportAdsServer(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			received = len(req.Ads)
			return make([]domain.AdID, len(req.Ads)), nil
		})
		defer srv.Close()

		ads := make([]createAdBody, 20000)
		for i := range ads {
			ads[i] = createAdBody{Title: "mountain bike", Price: new(19.99), PhotoURL: "https://example.com/bike.jpg"}
		}
		resp := postJSON(t, srv.URL+"/ads/import", importAdsBody{Ads: ads}, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, 20000, received)
	})

	t.Run("returns 413 and creates nothing when the body is larger than 10 MB", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			t.Error("usecase should not be called")
			return nil, nil
		})
		defer srv.Close()

		body := json.RawMessage(`{"ads":[{"title":"` + strings.Repeat("a", maxBodyBytes) + `","price":19.99}]}`)
		resp := postJSON(t, srv.URL+"/ads/import", body, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)
	})

	t.Run("accepts price or the deprecated price_cents for each ad", func(t *testing.T) {
		var received []int64
		srv := newImportAdsServer(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			for _, ad := range req.Ads {
				received = append(received, ad.PriceCents)
			}
			return []domain.AdID{1, 2}, nil
		})
		defer srv.Close()

		body := json.RawMessage(`{"ads":[{"title":"bike","price":19.99},{"title":"car","price_cents":200000}]}`)
		resp := postJSON(t, srv.URL+"/ads/import", body, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, []int64{1999, 200000}, received)
	})

	t.Run("returns 400 and creates nothing when one ad has no price", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			t.Error("usecase should not be called")
			return nil, nil
		})
		defer srv.Close()

		body := json.RawMessage(`{"ads":[{"title":"bike","price":19.99},{"title":"car"}]}`)
		resp := postJSON(t, srv.URL+"/ads/import", body, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 400 with the position and creates nothing when one ad is invalid", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			t.Error("usecase should not be called")
			return nil, nil
		})
		defer srv.Close()

		body := json.RawMessage(`{"ads":[{"title":"bike","price":19.99},{"title":" ","price":20}]}`)
		resp := postJSON(t, srv.URL+"/ads/import", body, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

		var got struct {
			Detail string `json:"detail"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, "ads[1]: title is required", got.Detail)
	})

	for name, key := range map[string]string{
		"empty":             "",
		"not a UUID":        "import-42",
		"UUID not random":   "00000000-0000-0000-0000-000000000042",
		"UUID of version 1": "6ba7b810-9dad-11d1-80b4-00c04fd430c8",
		"too long":          strings.Repeat("a", 8000),
		"not valid UTF-8":   "a\xff",
	} {
		t.Run("returns 400 on an invalid key: "+name, func(t *testing.T) {
			srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
				t.Error("usecase should not be called")
				return nil, nil
			})
			defer srv.Close()

			req, err := http.NewRequest(http.MethodPost, srv.URL+"/ads/import", strings.NewReader(`{"ads":[]}`))
			require.NoError(t, err)
			req.Header.Set("Authorization", "00000000-0000-0000-0000-000000000001")
			req.Header.Set("Idempotency-Key", key)

			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		})
	}

	t.Run("returns 422 when the key was used with other ads", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			return nil, fmt.Errorf("unable to import ads: %w", usecase.ErrIdempotencyKeyReused)
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads/import", importAdsBody{}, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	})

	t.Run("returns 500 on usecase error", func(t *testing.T) {
		srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
			return nil, errors.New("db down")
		})
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads/import", importAdsBody{}, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func newListAdsServer(fn usecase.ListAdsFunc) *httptest.Server {
	return httptest.NewServer(NewRouter(Usecases{ListAds: fn}))
}

func TestHandlerListAds(t *testing.T) {
	createdAt := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)

	t.Run("returns 200 with ads JSON on success", func(t *testing.T) {
		ads := []domain.Ad{
			{ID: 1, Title: "bike", Price: 5000, PhotoURL: "https://example.com/bike.jpg", UserID: "user-1", CreatedAt: createdAt},
			{ID: 2, Title: "scooter", Price: 12000, PhotoURL: "https://example.com/scooter.jpg", UserID: "user-2", CreatedAt: createdAt},
		}
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			return usecase.ListAdsResult{Ads: ads}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))

		var got listAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		require.Len(t, got.Ads, 2)
		assert.Equal(t, int64(1), got.Ads[0].ID)
		assert.Equal(t, "bike", got.Ads[0].Title)
		assert.Equal(t, 50.0, got.Ads[0].Price)
		assert.Equal(t, int64(5000), got.Ads[0].PriceCents)
		assert.Equal(t, int64(2), got.Ads[1].ID)
	})

	t.Run("returns 200 with empty ads array when no results", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var got listAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Empty(t, got.Ads)
	})

	t.Run("forwards query params to the usecase", func(t *testing.T) {
		var received usecase.ListAdsRequest
		srv := newListAdsServer(func(_ context.Context, req usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			received = req
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?title=bike&user_id=00000000-0000-0000-0000-000000000003&min_price_cents=1000&max_price_cents=50000&limit=20&starting_after=882")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "bike", received.Title)
		assert.Equal(t, domain.UserID("00000000-0000-0000-0000-000000000003"), received.OwnerID)
		assert.Equal(t, int64(1000), received.MinPriceCents)
		assert.Equal(t, int64(50000), received.MaxPriceCents)
		assert.Equal(t, 20, received.Limit)
		assert.Equal(t, domain.AdID(882), received.StartingAfter)
	})

	t.Run("sends has_more and the page of the usecase", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			return usecase.ListAdsResult{Ads: []domain.Ad{{ID: 881}, {ID: 880}}, HasMore: true}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?limit=2&starting_after=882")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var got listAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		require.Len(t, got.Ads, 2)
		assert.Equal(t, int64(881), got.Ads[0].ID)
		assert.Equal(t, int64(880), got.Ads[1].ID)
		assert.True(t, got.HasMore)
	})

	t.Run("canonicalizes user_id", func(t *testing.T) {
		var received usecase.ListAdsRequest
		srv := newListAdsServer(func(_ context.Context, req usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			received = req
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?user_id=AAAAAAAA-0000-0000-0000-000000000003")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, domain.UserID("aaaaaaaa-0000-0000-0000-000000000003"), received.OwnerID)
		assert.Zero(t, received.Limit, "no limit asked: every ad, as before the pagination")
	})

	t.Run("returns 400 on an invalid page or user_id", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			t.Fatal("usecase should not be called")
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		for query, detail := range map[string]string{
			"limit=0":                    "invalid limit: it must be between 1 and 100",
			"limit=101":                  "invalid limit: it must be between 1 and 100",
			"limit=abc":                  "invalid limit: it must be between 1 and 100",
			"limit=3&starting_after=abc": "invalid starting_after",
			"limit=3&starting_after=0":   "invalid starting_after",
			"limit=3&starting_after=-5":  "invalid starting_after",
			"starting_after=98":          "starting_after needs limit",
			"user_id=abc":                "invalid user_id",
			"user_id=user-3":             "invalid user_id",
		} {
			t.Run(query, func(t *testing.T) {
				resp, err := http.Get(srv.URL + "/ads?" + query)
				require.NoError(t, err)
				defer resp.Body.Close()

				assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

				var got struct {
					Detail string `json:"detail"`
				}
				require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
				assert.Equal(t, detail, got.Detail)
			})
		}
	})

	t.Run("returns 400 when min_price_cents is not a number", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			t.Fatal("usecase should not be called")
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?min_price_cents=not-a-number")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 400 when max_price_cents is not a number", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			t.Fatal("usecase should not be called")
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?max_price_cents=abc")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 500 when the usecase errors", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			return usecase.ListAdsResult{}, errors.New("db down")
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

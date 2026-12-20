package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestListAds(t *testing.T) {
	ctx := context.Background()

	t.Run("nominal", func(t *testing.T) {
		t.Run("returns all matching ads", func(t *testing.T) {
			m := mock.New(t)
			want := []domain.Ad{
				{ID: 1, Title: "bike", Price: 5000, UserID: "user-1"},
				{ID: 2, Title: "scooter", Price: 12000, UserID: "user-2"},
			}
			req := adsdao.SearchAdsRequest{Title: "bike"}
			m.On("SearchAds", ctx, req).Return(want, nil)

			got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Title: "bike"})

			require.NoError(t, err)
			assert.Equal(t, usecase.ListAdsResult{Ads: want}, got)
		})

		t.Run("returns empty slice when no ads match", func(t *testing.T) {
			m := mock.New(t)
			m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Title: "ufo"}).Return(nil, nil)

			got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Title: "ufo"})

			require.NoError(t, err)
			assert.Nil(t, got.Ads)
			assert.False(t, got.HasMore)
		})
	})

	t.Run("pagination", func(t *testing.T) {
		ads := func(ids ...domain.AdID) []domain.Ad {
			out := make([]domain.Ad, 0, len(ids))
			for _, id := range ids {
				out = append(out, domain.Ad{ID: id})
			}

			return out
		}

		t.Run("asks one more ad than the page and keeps the page when it comes", func(t *testing.T) {
			m := mock.New(t)
			m.On("SearchAds", ctx, adsdao.SearchAdsRequest{StartingAfter: 98, Limit: 4}).Return(ads(97, 96, 95, 94), nil)

			got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{StartingAfter: 98, Limit: 3})

			require.NoError(t, err)
			assert.Equal(t, usecase.ListAdsResult{Ads: ads(97, 96, 95), HasMore: true}, got)
		})

		t.Run("has no next page when the extra ad does not come", func(t *testing.T) {
			m := mock.New(t)
			m.On("SearchAds", ctx, adsdao.SearchAdsRequest{StartingAfter: 3, Limit: 4}).Return(ads(2, 1), nil)

			got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{StartingAfter: 3, Limit: 3})

			require.NoError(t, err)
			assert.Equal(t, usecase.ListAdsResult{Ads: ads(2, 1)}, got)
		})

		t.Run("has no next page when the last page is exactly full", func(t *testing.T) {
			m := mock.New(t)
			m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Limit: 4}).Return(ads(3, 2, 1), nil)

			got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Limit: 3})

			require.NoError(t, err)
			assert.Equal(t, usecase.ListAdsResult{Ads: ads(3, 2, 1)}, got)
		})

		t.Run("returns every ad without limit, as before the pagination", func(t *testing.T) {
			m := mock.New(t)
			m.On("SearchAds", ctx, adsdao.SearchAdsRequest{}).Return(ads(3, 2, 1), nil)

			got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{})

			require.NoError(t, err)
			assert.Equal(t, usecase.ListAdsResult{Ads: ads(3, 2, 1)}, got)
		})
	})

	t.Run("wraps DAO errors", func(t *testing.T) {
		m := mock.New(t)
		dbErr := errors.New("connection reset")
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{}).Return(nil, dbErr)

		_, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{})

		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
	})
}

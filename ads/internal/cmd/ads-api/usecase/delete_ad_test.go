package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestDeleteAd(t *testing.T) {
	ctx := context.Background()

	t.Run("nominal", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("DeleteAd", ctx, domain.AdID(42), domain.UserID("user-1")).Return(nil)

		err := usecase.NewDeleteAdFunc(m)(ctx, 42, "user-1")

		require.NoError(t, err)
	})

	t.Run("error no ad found for this owner", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("DeleteAd", ctx, domain.AdID(42), domain.UserID("user-2")).Return(adsdao.ErrNotFound)

		err := usecase.NewDeleteAdFunc(m)(ctx, 42, "user-2")

		assert.ErrorIs(t, err, adsdao.ErrNotFound)
	})

	t.Run("error from dao", func(t *testing.T) {
		m := mockdao.New(t)
		dbErr := errors.New("connection reset")
		m.On("DeleteAd", ctx, domain.AdID(42), domain.UserID("user-1")).Return(dbErr)

		err := usecase.NewDeleteAdFunc(m)(ctx, 42, "user-1")

		assert.ErrorIs(t, err, dbErr)
	})
}

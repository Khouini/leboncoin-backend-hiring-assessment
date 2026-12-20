package usecase_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestCreateAd(t *testing.T) {
	const (
		owner  = domain.UserID("user-1")
		period = 24 * time.Hour
	)

	ctx := t.Context()
	boom := errors.New("connection reset")
	noAd := adsdao.ManualCreations{}

	ucReq := usecase.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    owner,
	}
	daoReq := adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    owner,
	}

	// Every test checks the exact calls: the mock fails on a call that is not expected, and on an expected call that is missing.
	newTx := func(t *testing.T) *mock.Mock {
		t.Helper()

		m := mock.New(t)
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)

		return m
	}

	t.Run("creates the ad, records it and commits", func(t *testing.T) {
		m := newTx(t)
		m.On("LockManualCreations", ctx, owner).Return(nil)
		m.On("GetRecentManualCreations", ctx, owner, period).Return(noAd, nil)
		m.On("RecordManualCreation", ctx, owner).Return(nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)
		m.On("Commit").Return(nil)

		got, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.NoError(t, err)
		assert.Equal(t, domain.AdID(7), got)
	})

	t.Run("accepts the 5th ad", func(t *testing.T) {
		m := newTx(t)
		m.On("LockManualCreations", ctx, owner).Return(nil)
		m.On("GetRecentManualCreations", ctx, owner, period).Return(adsdao.ManualCreations{Count: 4, OldestAge: time.Hour}, nil)
		m.On("RecordManualCreation", ctx, owner).Return(nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)
		m.On("Commit").Return(nil)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.NoError(t, err)
	})

	t.Run("refuses the 6th ad until the oldest one is 24 hours old", func(t *testing.T) {
		m := newTx(t)
		m.On("LockManualCreations", ctx, owner).Return(nil)
		m.On("GetRecentManualCreations", ctx, owner, period).Return(adsdao.ManualCreations{Count: 5, OldestAge: 23 * time.Hour}, nil)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		var quotaErr usecase.QuotaExceededError
		require.ErrorAs(t, err, &quotaErr)
		assert.Equal(t, time.Hour, quotaErr.RetryAfter)
	})

	t.Run("returns the error when the transaction cannot be opened", func(t *testing.T) {
		m := mock.New(t)
		m.On("Begin", ctx).Return(boom)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.ErrorIs(t, err, boom)
	})

	// When a step fails, the next ones are not called: newTx expects a Rollback and no Commit.
	t.Run("returns the error of the lock", func(t *testing.T) {
		m := newTx(t)
		m.On("LockManualCreations", ctx, owner).Return(boom)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.ErrorIs(t, err, boom)
	})

	t.Run("returns the error of the count", func(t *testing.T) {
		m := newTx(t)
		m.On("LockManualCreations", ctx, owner).Return(nil)
		m.On("GetRecentManualCreations", ctx, owner, period).Return(noAd, boom)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.ErrorIs(t, err, boom)
	})

	t.Run("returns the error of the record", func(t *testing.T) {
		m := newTx(t)
		m.On("LockManualCreations", ctx, owner).Return(nil)
		m.On("GetRecentManualCreations", ctx, owner, period).Return(noAd, nil)
		m.On("RecordManualCreation", ctx, owner).Return(boom)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.ErrorIs(t, err, boom)
	})

	t.Run("returns the error of the creation", func(t *testing.T) {
		m := newTx(t)
		m.On("LockManualCreations", ctx, owner).Return(nil)
		m.On("GetRecentManualCreations", ctx, owner, period).Return(noAd, nil)
		m.On("RecordManualCreation", ctx, owner).Return(nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(0), boom)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.ErrorIs(t, err, boom)
	})

	t.Run("returns the error of the commit", func(t *testing.T) {
		m := newTx(t)
		m.On("LockManualCreations", ctx, owner).Return(nil)
		m.On("GetRecentManualCreations", ctx, owner, period).Return(noAd, nil)
		m.On("RecordManualCreation", ctx, owner).Return(nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)
		m.On("Commit").Return(boom)

		got, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.ErrorIs(t, err, boom)
		assert.Zero(t, got)
	})
}

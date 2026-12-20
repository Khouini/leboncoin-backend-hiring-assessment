package usecase_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestImportAds(t *testing.T) {
	const (
		owner = domain.UserID("user-1")
		key   = "3f2b8c1e-7a4d-4e9b-9c6f-1d2e3a4b5c6d"
	)

	ctx := t.Context()
	boom := errors.New("connection reset")

	ads := []usecase.AdToImport{
		{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
		{Title: "car", PriceCents: 200000, PhotoURL: "https://example.com/car.jpg"},
	}
	bike := adsdao.CreateAdRequest{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg", OwnerID: owner}
	car := adsdao.CreateAdRequest{Title: "car", PriceCents: 200000, PhotoURL: "https://example.com/car.jpg", OwnerID: owner}

	hash := sha256.Sum256([]byte(`[{"Title":"bike","PriceCents":5000,"PhotoURL":"https://example.com/bike.jpg"},` +
		`{"Title":"car","PriceCents":200000,"PhotoURL":"https://example.com/car.jpg"}]`))
	contentHash := hex.EncodeToString(hash[:])

	withoutKey := usecase.ImportAdsRequest{OwnerID: owner, Ads: ads}
	withKey := usecase.ImportAdsRequest{OwnerID: owner, IdempotencyKey: key, Ads: ads}

	// Every test checks the exact calls: the mock fails on a call that is not expected, and on an expected call that is missing.
	newTx := func(t *testing.T) *mockdao.Mock {
		t.Helper()

		m := mockdao.New(t)
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)

		return m
	}

	t.Run("without key, creates every ad then commits", func(t *testing.T) {
		m := newTx(t)
		m.On("CreateAd", ctx, bike).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, car).Return(domain.AdID(11), nil)
		m.On("Commit").Return(nil)

		got, err := usecase.NewImportAdsFunc(m)(ctx, withoutKey)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	t.Run("rolls back without committing when the second ad fails", func(t *testing.T) {
		m := newTx(t)
		m.On("CreateAd", ctx, bike).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, car).Return(domain.AdID(0), boom)

		got, err := usecase.NewImportAdsFunc(m)(ctx, withoutKey)

		require.ErrorIs(t, err, boom)
		assert.Nil(t, got)
	})

	t.Run("with a new key, reserves it, creates the ads and saves their ids", func(t *testing.T) {
		m := newTx(t)
		m.On("ReserveImport", ctx, owner, key, contentHash).Return(true, nil)
		m.On("CreateAd", ctx, bike).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, car).Return(domain.AdID(11), nil)
		m.On("SaveImportedAdIDs", ctx, owner, key, []domain.AdID{10, 11}).Return(nil)
		m.On("Commit").Return(nil)

		got, err := usecase.NewImportAdsFunc(m)(ctx, withKey)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	t.Run("with a key already used for the same ads, returns their ids and creates nothing", func(t *testing.T) {
		m := newTx(t)
		m.On("ReserveImport", ctx, owner, key, contentHash).Return(false, nil)
		m.On("GetImport", ctx, owner, key).Return(adsdao.Import{ContentHash: contentHash, AdIDs: []domain.AdID{10, 11}}, nil)
		m.On("Commit").Return(nil)

		got, err := usecase.NewImportAdsFunc(m)(ctx, withKey)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	t.Run("with a key already used for other ads, fails and creates nothing", func(t *testing.T) {
		m := newTx(t)
		m.On("ReserveImport", ctx, owner, key, contentHash).Return(false, nil)
		m.On("GetImport", ctx, owner, key).Return(adsdao.Import{ContentHash: "other", AdIDs: []domain.AdID{10}}, nil)

		_, err := usecase.NewImportAdsFunc(m)(ctx, withKey)

		require.ErrorIs(t, err, usecase.ErrIdempotencyKeyReused)
	})

	t.Run("returns the error of the transaction opening", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("Begin", ctx).Return(boom)

		_, err := usecase.NewImportAdsFunc(m)(ctx, withoutKey)

		require.ErrorIs(t, err, boom)
	})

	t.Run("returns the error of the commit", func(t *testing.T) {
		m := newTx(t)
		m.On("CreateAd", ctx, bike).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, car).Return(domain.AdID(11), nil)
		m.On("Commit").Return(boom)

		got, err := usecase.NewImportAdsFunc(m)(ctx, withoutKey)

		require.ErrorIs(t, err, boom)
		assert.Nil(t, got)
	})

	t.Run("returns the error of the key reservation", func(t *testing.T) {
		m := newTx(t)
		m.On("ReserveImport", ctx, owner, key, contentHash).Return(false, boom)

		_, err := usecase.NewImportAdsFunc(m)(ctx, withKey)

		require.ErrorIs(t, err, boom)
	})

	t.Run("returns the error of the previous import reading", func(t *testing.T) {
		m := newTx(t)
		m.On("ReserveImport", ctx, owner, key, contentHash).Return(false, nil)
		m.On("GetImport", ctx, owner, key).Return(adsdao.Import{}, boom)

		_, err := usecase.NewImportAdsFunc(m)(ctx, withKey)

		require.ErrorIs(t, err, boom)
	})

	t.Run("rolls back without committing when the ids cannot be saved", func(t *testing.T) {
		m := newTx(t)
		m.On("ReserveImport", ctx, owner, key, contentHash).Return(true, nil)
		m.On("CreateAd", ctx, bike).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, car).Return(domain.AdID(11), nil)
		m.On("SaveImportedAdIDs", ctx, owner, key, []domain.AdID{10, 11}).Return(boom)

		_, err := usecase.NewImportAdsFunc(m)(ctx, withKey)

		require.ErrorIs(t, err, boom)
	})
}

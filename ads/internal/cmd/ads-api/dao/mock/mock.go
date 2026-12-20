package mock

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// Mock is a testify-based implementation of dao.DAO.
type Mock struct {
	mock.Mock
}

// New returns a mock bound to the given test. Every expectation set on it is verified when the test finishes.
func New(t *testing.T) *Mock {
	t.Helper()

	m := &Mock{}
	m.Test(t)
	t.Cleanup(func() { m.AssertExpectations(t) })

	return m
}

// SearchAds returns the ads and the error set on the mock.
func (m *Mock) SearchAds(ctx context.Context, req adsdao.SearchAdsRequest) ([]domain.Ad, error) {
	args := m.Called(ctx, req)

	ads, _ := args.Get(0).([]domain.Ad)

	return ads, args.Error(1)
}

// GetAdByID returns the ad and the error set on the mock.
func (m *Mock) GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error) {
	args := m.Called(ctx, id)

	ad, _ := args.Get(0).(domain.Ad)

	return ad, args.Error(1)
}

// CreateAd returns the ad and the error set on the mock.
func (m *Mock) CreateAd(ctx context.Context, req adsdao.CreateAdRequest) (domain.AdID, error) {
	args := m.Called(ctx, req)

	adID, _ := args.Get(0).(domain.AdID)

	return adID, args.Error(1)
}

// DeleteAd returns the error set on the mock.
func (m *Mock) DeleteAd(ctx context.Context, id domain.AdID, ownerID domain.UserID) error {
	return m.Called(ctx, id, ownerID).Error(0)
}

// ReserveImport returns the result and the error set on the mock.
func (m *Mock) ReserveImport(ctx context.Context, ownerID domain.UserID, key, contentHash string) (bool, error) {
	args := m.Called(ctx, ownerID, key, contentHash)

	return args.Bool(0), args.Error(1)
}

// SaveImportedAdIDs returns the error set on the mock.
func (m *Mock) SaveImportedAdIDs(ctx context.Context, ownerID domain.UserID, key string, adIDs []domain.AdID) error {
	return m.Called(ctx, ownerID, key, adIDs).Error(0)
}

// GetImport returns the import and the error set on the mock.
func (m *Mock) GetImport(ctx context.Context, ownerID domain.UserID, key string) (adsdao.Import, error) {
	args := m.Called(ctx, ownerID, key)

	previous, _ := args.Get(0).(adsdao.Import)

	return previous, args.Error(1)
}

// LockManualCreations returns the error set on the mock.
func (m *Mock) LockManualCreations(ctx context.Context, ownerID domain.UserID) error {
	return m.Called(ctx, ownerID).Error(0)
}

// GetRecentManualCreations returns the manual creations and the error set on the mock.
func (m *Mock) GetRecentManualCreations(ctx context.Context, ownerID domain.UserID, period time.Duration) (adsdao.ManualCreations, error) {
	args := m.Called(ctx, ownerID, period)

	recent, _ := args.Get(0).(adsdao.ManualCreations)

	return recent, args.Error(1)
}

// RecordManualCreation returns the error set on the mock.
func (m *Mock) RecordManualCreation(ctx context.Context, ownerID domain.UserID) error {
	return m.Called(ctx, ownerID).Error(0)
}

// Begin returns the mock itself as the transaction, so expectations stay set on a single object, and the error set on the mock.
func (m *Mock) Begin(ctx context.Context) (adsdao.Tx, error) {
	args := m.Called(ctx)

	if err := args.Error(0); err != nil {
		return nil, err
	}

	return m, nil
}

// Commit returns the error set on the mock.
func (m *Mock) Commit() error {
	return m.Called().Error(0)
}

// Rollback returns the error set on the mock.
func (m *Mock) Rollback() error {
	return m.Called().Error(0)
}

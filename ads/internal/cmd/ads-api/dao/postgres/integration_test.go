package postgres

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// newPostgresDAO returns a DAO on the real database at TEST_DATABASE_URL. Without that variable the test is skipped,
// except in the CI, where a skipped test would go unnoticed.
func newPostgresDAO(t *testing.T) *DAO {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is not set")
		}

		t.Skip("TEST_DATABASE_URL is not set")
	}

	dao, err := New(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = dao.Close() })

	return dao
}

func TestPostgresDeleteAd(t *testing.T) {
	const (
		alice = domain.UserID("00000000-0000-0000-0000-000000000001")
		bob   = domain.UserID("00000000-0000-0000-0000-000000000002")
	)

	ctx := t.Context()
	dao := newPostgresDAO(t)

	id, err := dao.CreateAd(ctx, adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    alice,
	})
	require.NoError(t, err)

	// Bob is not the owner: nothing is deleted.
	err = dao.DeleteAd(ctx, id, bob)
	require.ErrorIs(t, err, adsdao.ErrNotFound)

	ad, err := dao.GetAdByID(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "mountain bike", ad.Title)

	// Alice is the owner: the ad is gone.
	require.NoError(t, dao.DeleteAd(ctx, id, alice))

	_, err = dao.GetAdByID(ctx, id)
	require.ErrorIs(t, err, adsdao.ErrNotFound)
}

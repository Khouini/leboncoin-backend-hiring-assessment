package postgres

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

// These tests run on a real Postgres, because a mock cannot prove that:
//   - a rollback really removes the ads already inserted;
//   - the primary key stops two requests sent at the same time;
//   - the SQL and the column types are accepted by the database.
//
// To run them:
//
//	docker compose up -d --wait ads-database
//	TEST_DATABASE_URL='postgres://ads:ads@localhost:5432/ads?sslmode=disable' go test -count=1 -run Postgres ./...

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

// newOwner returns a user with no ad, so a test counts only its own ads. Everything this user created is deleted at the end of the test.
func newOwner(t *testing.T, dao *DAO) domain.UserID {
	t.Helper()

	owner := domain.UserID(uuid.NewString())
	t.Cleanup(func() {
		for _, table := range []string{"ads", "ad_imports"} {
			_, err := dao.db.ExecContext(context.Background(), `DELETE FROM `+table+` WHERE user_id = $1::uuid`, string(owner))
			assert.NoError(t, err)
		}
	})

	return owner
}

// countAds returns how many ads the user has in the database.
func countAds(t *testing.T, dao *DAO, owner domain.UserID) int {
	t.Helper()

	ads, err := dao.SearchAds(t.Context(), adsdao.SearchAdsRequest{OwnerID: owner})
	require.NoError(t, err)

	return len(ads)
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

func TestPostgresImportAds(t *testing.T) {
	ctx := t.Context()
	dao := newPostgresDAO(t)
	importAds := usecase.NewImportAdsFunc(dao)

	bike := usecase.AdToImport{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"}
	car := usecase.AdToImport{Title: "car", PriceCents: 200000, PhotoURL: "https://example.com/car.jpg"}
	// Postgres refuses the zero byte in a text, so this ad always fails.
	broken := usecase.AdToImport{Title: "broken\x00", PriceCents: 100, PhotoURL: "https://example.com/broken.jpg"}

	// Every import made with importWithKey sends the same key: only the owner and the ads change.
	importWithKey := func(owner domain.UserID, ads ...usecase.AdToImport) ([]domain.AdID, error) {
		return importAds(ctx, usecase.ImportAdsRequest{
			OwnerID:        owner,
			IdempotencyKey: "3f2b8c1e-7a4d-4e9b-9c6f-1d2e3a4b5c6d",
			Ads:            ads,
		})
	}

	// The bug of task 5: the first ads stayed, and a retry created them again.
	t.Run("creates nothing when one ad fails", func(t *testing.T) {
		owner := newOwner(t, dao)

		_, err := importAds(ctx, usecase.ImportAdsRequest{OwnerID: owner, Ads: []usecase.AdToImport{bike, car, broken}})

		require.Error(t, err)
		assert.Zero(t, countAds(t, dao, owner))
	})

	// The response was lost, so the client sends the same import again.
	t.Run("returns the same ids for the same key", func(t *testing.T) {
		owner := newOwner(t, dao)

		first, err := importWithKey(owner, bike, car)
		require.NoError(t, err)
		require.Len(t, first, 2)

		second, err := importWithKey(owner, bike, car)
		require.NoError(t, err)
		assert.Equal(t, first, second)
		assert.Equal(t, 2, countAds(t, dao, owner))
	})

	// The client reused a key by mistake: the new ads must not be lost silently.
	t.Run("refuses the same key with other ads", func(t *testing.T) {
		owner := newOwner(t, dao)

		_, err := importWithKey(owner, bike)
		require.NoError(t, err)

		_, err = importWithKey(owner, car)
		require.ErrorIs(t, err, usecase.ErrIdempotencyKeyReused)
		assert.Equal(t, 1, countAds(t, dao, owner))
	})

	// The rollback also frees the key, otherwise a failed import could never be retried.
	t.Run("accepts the key again after a failed import", func(t *testing.T) {
		owner := newOwner(t, dao)

		_, err := importWithKey(owner, bike, broken)
		require.Error(t, err)

		_, err = importWithKey(owner, bike, car)
		require.NoError(t, err)
		assert.Equal(t, 2, countAds(t, dao, owner))
	})

	// A user must never receive the ids of another user.
	t.Run("two users can use the same key", func(t *testing.T) {
		alice, bob := newOwner(t, dao), newOwner(t, dao)

		aliceIDs, err := importWithKey(alice, bike)
		require.NoError(t, err)
		bobIDs, err := importWithKey(bob, bike)
		require.NoError(t, err)
		assert.NotEqual(t, aliceIDs, bobIDs)

		aliceRetry, err := importWithKey(alice, bike)
		require.NoError(t, err)
		assert.Equal(t, aliceIDs, aliceRetry)

		bobRetry, err := importWithKey(bob, bike)
		require.NoError(t, err)
		assert.Equal(t, bobIDs, bobRetry)
	})

	// Without the primary key, each request would create its own ads.
	t.Run("imports once when the same key is sent several times at once", func(t *testing.T) {
		const requests = 5

		owner := newOwner(t, dao)

		var (
			wg   sync.WaitGroup
			ids  [requests][]domain.AdID
			errs [requests]error
		)
		for i := range requests {
			wg.Go(func() { ids[i], errs[i] = importWithKey(owner, bike, car) })
		}
		wg.Wait()

		for i := range requests {
			require.NoError(t, errs[i])
			assert.Len(t, ids[i], 2)
			assert.Equal(t, ids[0], ids[i])
		}
		assert.Equal(t, 2, countAds(t, dao, owner))
	})
}

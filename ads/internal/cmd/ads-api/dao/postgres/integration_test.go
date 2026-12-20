package postgres

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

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
//   - the lock of the quota makes the requests of one user wait for each other;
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
		for _, table := range []string{"ads", "ad_imports", "manual_ad_creations"} {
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

func TestPostgresPing(t *testing.T) {
	t.Run("answers while the database is up", func(t *testing.T) {
		dao := newPostgresDAO(t)

		require.NoError(t, dao.Ping(t.Context()))
	})

	t.Run("fails once the connection pool is closed", func(t *testing.T) {
		dao := newPostgresDAO(t)
		require.NoError(t, dao.Close())

		assert.Error(t, dao.Ping(t.Context()))
	})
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

func TestPostgresCreateAdQuota(t *testing.T) {
	ctx := t.Context()
	dao := newPostgresDAO(t)
	createAd := usecase.NewCreateAdFunc(dao)

	createBike := func(owner domain.UserID) (domain.AdID, error) {
		return createAd(ctx, usecase.CreateAdRequest{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg", OwnerID: owner})
	}
	createBikes := func(t *testing.T, owner domain.UserID, count int) {
		t.Helper()

		for range count {
			_, err := createBike(owner)
			require.NoError(t, err)
		}
	}
	// recordCreation acts as if the user had created an ad some time ago.
	recordCreation := func(t *testing.T, owner domain.UserID, age time.Duration) {
		t.Helper()

		const query = `INSERT INTO manual_ad_creations (user_id, created_at) VALUES ($1::uuid, now() - make_interval(secs => $2))`
		_, err := dao.db.ExecContext(ctx, query, string(owner), age.Seconds())
		require.NoError(t, err)
	}

	// The rule of task 6.
	t.Run("accepts 5 ads and refuses the 6th", func(t *testing.T) {
		alice, bob := newOwner(t, dao), newOwner(t, dao)
		createBikes(t, alice, 5)

		_, err := createBike(alice)

		var quotaErr usecase.QuotaExceededError
		require.ErrorAs(t, err, &quotaErr)
		assert.InDelta(t, 24*time.Hour, quotaErr.RetryAfter, float64(time.Minute))
		assert.Equal(t, 5, countAds(t, dao, alice))

		// The quota of Alice does not block Bob.
		createBikes(t, bob, 1)
	})

	// The 24 hours are rolling: they do not start again at midnight.
	t.Run("gives a place back when the oldest ad is 24 hours old", func(t *testing.T) {
		owner := newOwner(t, dao)
		recordCreation(t, owner, 24*time.Hour+time.Minute)
		recordCreation(t, owner, 23*time.Hour)
		createBikes(t, owner, 4)

		_, err := createBike(owner)

		// The ad created 23 hours ago is now the oldest one that counts, so its place is free in 1 hour.
		var quotaErr usecase.QuotaExceededError
		require.ErrorAs(t, err, &quotaErr)
		assert.InDelta(t, time.Hour, quotaErr.RetryAfter, float64(time.Minute))
	})

	// Otherwise a user could publish without limit, by creating and deleting in a loop.
	t.Run("does not give a place back when an ad is deleted", func(t *testing.T) {
		owner := newOwner(t, dao)
		createBikes(t, owner, 4)
		id, err := createBike(owner)
		require.NoError(t, err)
		require.NoError(t, dao.DeleteAd(ctx, id, owner))

		_, err = createBike(owner)

		require.ErrorAs(t, err, new(usecase.QuotaExceededError))
	})

	// The instructions say that the import is a separate process.
	t.Run("ignores the imported ads, and never limits an import", func(t *testing.T) {
		owner := newOwner(t, dao)
		importSixAds := func() error {
			_, err := usecase.NewImportAdsFunc(dao)(ctx, usecase.ImportAdsRequest{OwnerID: owner, Ads: make([]usecase.AdToImport, 6)})
			return err
		}

		require.NoError(t, importSixAds())
		createBikes(t, owner, 5)
		require.NoError(t, importSixAds())

		assert.Equal(t, 17, countAds(t, dao, owner))
	})

	// The place and the ad are in the same transaction: no ad, no place used.
	t.Run("does not use a place when the creation fails", func(t *testing.T) {
		owner := newOwner(t, dao)
		for range 5 {
			// Postgres refuses the zero byte in a text.
			_, err := createAd(ctx, usecase.CreateAdRequest{Title: "broken\x00", OwnerID: owner})
			require.Error(t, err)
		}

		createBikes(t, owner, 5)
	})

	// Without the lock, every request counts 0 ad and all of them pass.
	t.Run("creates 5 ads when 10 requests are sent at once", func(t *testing.T) {
		const requests = 10

		owner := newOwner(t, dao)

		var (
			wg   sync.WaitGroup
			errs [requests]error
		)
		for i := range requests {
			wg.Go(func() { _, errs[i] = createBike(owner) })
		}
		wg.Wait()

		refused := 0
		for _, err := range errs {
			if err != nil {
				require.ErrorAs(t, err, new(usecase.QuotaExceededError))
				refused++
			}
		}
		assert.Equal(t, 5, refused)
		assert.Equal(t, 5, countAds(t, dao, owner))
	})

	// One lock for everybody would make every user of the site wait.
	t.Run("a user does not wait for another one", func(t *testing.T) {
		alice, bob := newOwner(t, dao), newOwner(t, dao)

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback() }()
		require.NoError(t, tx.LockManualCreations(ctx, alice))

		bobCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		_, err = createAd(bobCtx, usecase.CreateAdRequest{Title: "bike", OwnerID: bob})

		require.NoError(t, err)
	})
}

func TestPostgresListAds(t *testing.T) {
	dao := newPostgresDAO(t)
	listAds := usecase.NewListAdsFunc(dao)
	alice := newOwner(t, dao)
	bob := newOwner(t, dao)
	// The seed data and the other tests share the table: a word of its own keeps this test on its own ads.
	word := uuid.NewString()[:8]

	create := func(owner domain.UserID, title string, priceCents int64) domain.AdID {
		t.Helper()

		id, err := dao.CreateAd(t.Context(), adsdao.CreateAdRequest{
			Title:      word + " " + title,
			PriceCents: priceCents,
			PhotoURL:   "https://example.com/photo.jpg",
			OwnerID:    owner,
		})
		require.NoError(t, err)

		return id
	}

	// Alice's 7 ads, in the order they are created, so the newest has the highest id.
	var aliceIDs []domain.AdID
	for i, price := range []int64{1000, 2000, 3000, 4000, 5000, 6000, 7000} {
		title := "lamp"
		if i%2 == 0 {
			title = "Red Bike"
		}

		aliceIDs = append(aliceIDs, create(alice, title, price))
	}

	bobID := create(bob, "Red Bike", 4000)

	ids := func(ads []domain.Ad) []domain.AdID {
		out := make([]domain.AdID, 0, len(ads))
		for _, a := range ads {
			out = append(out, a.ID)
		}

		return out
	}

	// newestFirst returns the ids from the highest to the lowest.
	newestFirst := func(in ...domain.AdID) []domain.AdID {
		out := make([]domain.AdID, 0, len(in))
		for i := len(in) - 1; i >= 0; i-- {
			out = append(out, in[i])
		}

		return out
	}

	t.Run("three pages follow each other with no gap and no duplicate", func(t *testing.T) {
		var seen []domain.AdID
		var hasMore []bool
		req := usecase.ListAdsRequest{OwnerID: alice, Limit: 3}

		for range 3 {
			page, err := listAds(t.Context(), req)
			require.NoError(t, err)

			seen = append(seen, ids(page.Ads)...)
			hasMore = append(hasMore, page.HasMore)
			req.StartingAfter = page.Ads[len(page.Ads)-1].ID
		}

		assert.Equal(t, newestFirst(aliceIDs...), seen)
		assert.Equal(t, []bool{true, true, false}, hasMore)
	})

	t.Run("a deleted ad still works as the cursor", func(t *testing.T) {
		cursor := create(alice, "sold", 100)
		require.NoError(t, dao.DeleteAd(t.Context(), cursor, alice))

		page, err := listAds(t.Context(), usecase.ListAdsRequest{OwnerID: alice, Limit: 2, StartingAfter: cursor})

		require.NoError(t, err)
		assert.Equal(t, newestFirst(aliceIDs[5:]...), ids(page.Ads))
		assert.True(t, page.HasMore)
	})

	t.Run("without limit every ad comes, newest first, as before the pagination", func(t *testing.T) {
		page, err := listAds(t.Context(), usecase.ListAdsRequest{OwnerID: alice})

		require.NoError(t, err)
		assert.Equal(t, newestFirst(aliceIDs...), ids(page.Ads))
		assert.False(t, page.HasMore)
	})

	t.Run("each filter keeps only its ads", func(t *testing.T) {
		for name, tc := range map[string]struct {
			req  usecase.ListAdsRequest
			want []domain.AdID
		}{
			"owner":                       {usecase.ListAdsRequest{OwnerID: bob}, []domain.AdID{bobID}},
			"title, case-insensitive":     {usecase.ListAdsRequest{Title: word + " red bike"}, newestFirst(aliceIDs[0], aliceIDs[2], aliceIDs[4], aliceIDs[6], bobID)},
			"title and owner":             {usecase.ListAdsRequest{OwnerID: alice, Title: "bike"}, newestFirst(aliceIDs[0], aliceIDs[2], aliceIDs[4], aliceIDs[6])},
			"min and max price, included": {usecase.ListAdsRequest{OwnerID: alice, MinPriceCents: 3000, MaxPriceCents: 5000}, newestFirst(aliceIDs[2:5]...)},
			"title with a page":           {usecase.ListAdsRequest{Title: word + " red bike", Limit: 2, StartingAfter: bobID}, newestFirst(aliceIDs[4], aliceIDs[6])},
		} {
			t.Run(name, func(t *testing.T) {
				page, err := listAds(t.Context(), tc.req)

				require.NoError(t, err)
				assert.Equal(t, tc.want, ids(page.Ads))
			})
		}
	})
}

package postgres

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

var adCols = []string{"id", "title", "price_cents", "photo_url", "user_id", "created_at"}

func newMockDAO(t *testing.T) (*DAO, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return &DAO{db: db}, mock
}

func TestSearchAds(t *testing.T) {
	ctx := context.Background()
	createdAt := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("returns matching ads", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		rows := sqlmock.NewRows(adCols).
			AddRow(int64(1), "bike", int64(5000), "https://example.com/bike.jpg", "user-1", createdAt).
			AddRow(int64(2), "scooter", int64(12000), "https://example.com/scooter.jpg", "user-2", createdAt)
		mock.ExpectQuery("SELECT").
			WithArgs(nil, int64(0), int64(0), "", int64(0), nil).
			WillReturnRows(rows)

		got, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{})

		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, domain.AdID(1), got[0].ID)
		assert.Equal(t, "bike", got[0].Title)
		assert.Equal(t, int64(5000), got[0].Price)
		assert.Equal(t, domain.AdID(2), got[1].ID)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("sends the owner, the cursor and the limit", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		owner := "00000000-0000-0000-0000-000000000002"
		mock.ExpectQuery("ORDER BY id DESC").
			WithArgs(owner, int64(0), int64(0), "", int64(882), 21).
			WillReturnRows(sqlmock.NewRows(adCols))

		_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{OwnerID: domain.UserID(owner), StartingAfter: 882, Limit: 21})

		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns nil when no ads match", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT").
			WithArgs(nil, int64(0), int64(0), "bike", int64(0), nil).
			WillReturnRows(sqlmock.NewRows(adCols))

		got, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{Title: "bike"})

		require.NoError(t, err)
		assert.Nil(t, got)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error when query fails", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("db down")
		mock.ExpectQuery("SELECT").
			WithArgs(nil, int64(0), int64(0), "", int64(0), nil).
			WillReturnError(boom)

		_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{})

		require.Error(t, err)
		assert.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestGetAdByID(t *testing.T) {
	ctx := context.Background()
	createdAt := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("returns ad on success", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		rows := sqlmock.NewRows(adCols).
			AddRow(int64(42), "mountain bike", int64(15000), "https://example.com/bike.jpg", "user-1", createdAt)
		mock.ExpectQuery("SELECT").
			WithArgs(int64(42)).
			WillReturnRows(rows)

		got, err := dao.GetAdByID(ctx, 42)

		require.NoError(t, err)
		assert.Equal(t, domain.AdID(42), got.ID)
		assert.Equal(t, "mountain bike", got.Title)
		assert.Equal(t, int64(15000), got.Price)
		assert.Equal(t, domain.UserID("user-1"), got.UserID)
		assert.Equal(t, createdAt, got.CreatedAt)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns ErrNotFound when no row", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT").
			WithArgs(int64(99)).
			WillReturnRows(sqlmock.NewRows(adCols))

		_, err := dao.GetAdByID(ctx, 99)

		require.Error(t, err)
		assert.ErrorIs(t, err, adsdao.ErrNotFound)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error on query failure", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("connection reset")
		mock.ExpectQuery("SELECT").
			WithArgs(int64(1)).
			WillReturnError(boom)

		_, err := dao.GetAdByID(ctx, 1)

		require.Error(t, err)
		assert.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestCreateAd(t *testing.T) {
	ctx := context.Background()
	req := adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}

	t.Run("returns generated ID on success", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))

		got, err := dao.CreateAd(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, domain.AdID(7), got)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns ErrUnknownOwner on FK violation", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		pgErr := &pgconn.PgError{Code: "23503"}
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnError(pgErr)

		_, err := dao.CreateAd(ctx, req)

		require.Error(t, err)
		assert.ErrorIs(t, err, adsdao.ErrUnknownOwner)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error on other failures", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("db down")
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnError(boom)

		_, err := dao.CreateAd(ctx, req)

		require.Error(t, err)
		assert.ErrorIs(t, err, boom)
		assert.NotErrorIs(t, err, adsdao.ErrUnknownOwner)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestDeleteAd(t *testing.T) {
	ctx := context.Background()
	const query = `DELETE FROM ads WHERE id = \$1 AND user_id = \$2::uuid`

	t.Run("deletes the ad of its owner", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec(query).
			WithArgs(int64(42), "user-1").
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := dao.DeleteAd(ctx, 42, "user-1")

		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns ErrNotFound when no row is deleted", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec(query).
			WithArgs(int64(42), "user-2").
			WillReturnResult(sqlmock.NewResult(0, 0))

		err := dao.DeleteAd(ctx, 42, "user-2")

		assert.ErrorIs(t, err, adsdao.ErrNotFound)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error on query failure", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("connection reset")
		mock.ExpectExec(query).
			WithArgs(int64(42), "user-1").
			WillReturnError(boom)

		err := dao.DeleteAd(ctx, 42, "user-1")

		assert.ErrorIs(t, err, boom)
		assert.NotErrorIs(t, err, adsdao.ErrNotFound)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error when the deleted rows cannot be counted", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("no count")
		mock.ExpectExec(query).
			WithArgs(int64(42), "user-1").
			WillReturnResult(sqlmock.NewErrorResult(boom))

		err := dao.DeleteAd(ctx, 42, "user-1")

		assert.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestTransaction(t *testing.T) {
	ctx := context.Background()
	req := adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}

	t.Run("commits every call made on the transaction", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(2)))
		mock.ExpectCommit()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		first, err := tx.CreateAd(ctx, req)
		require.NoError(t, err)
		second, err := tx.CreateAd(ctx, req)
		require.NoError(t, err)

		require.NoError(t, tx.Commit())
		assert.Equal(t, domain.AdID(1), first)
		assert.Equal(t, domain.AdID(2), second)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rolls back without committing", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))
		mock.ExpectRollback()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		_, err = tx.CreateAd(ctx, req)
		require.NoError(t, err)

		require.NoError(t, tx.Rollback())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error when the transaction cannot be opened", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("db down")
		mock.ExpectBegin().WillReturnError(boom)

		tx, err := dao.Begin(ctx)

		require.Error(t, err)
		assert.ErrorIs(t, err, boom)
		assert.Nil(t, tx)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rollback after commit does nothing", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)
		require.NoError(t, tx.Commit())

		require.NoError(t, tx.Rollback())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rejects a nested transaction", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		_, nestedErr := tx.(*DAO).Begin(ctx)

		require.Error(t, nestedErr)
		require.NoError(t, tx.Rollback())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("refuses commit and rollback outside a transaction", func(t *testing.T) {
		dao, _ := newMockDAO(t)

		require.Error(t, dao.Commit())
		require.Error(t, dao.Rollback())
	})
}

// anyValue lets sqlmock accept a slice, as the Postgres driver does.
type anyValue struct{}

func (anyValue) ConvertValue(v any) (driver.Value, error) { return v, nil }

// The results of these queries are checked on a real Postgres, in integration_test.go.
func TestImportErrors(t *testing.T) {
	const (
		owner = domain.UserID("00000000-0000-0000-0000-000000000001")
		key   = "3f2b8c1e-7a4d-4e9b-9c6f-1d2e3a4b5c6d"
	)

	ctx := t.Context()
	boom := errors.New("connection reset")

	newDAO := func(t *testing.T) (*DAO, sqlmock.Sqlmock) {
		t.Helper()

		db, mock, err := sqlmock.New(sqlmock.ValueConverterOption(anyValue{}))
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })

		return &DAO{db: db}, mock
	}

	t.Run("ReserveImport returns the query error", func(t *testing.T) {
		dao, mock := newDAO(t)
		mock.ExpectExec("INSERT INTO ad_imports").WithArgs(string(owner), key, "hash").WillReturnError(boom)

		reserved, err := dao.ReserveImport(ctx, owner, key, "hash")

		require.ErrorIs(t, err, boom)
		assert.False(t, reserved)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("ReserveImport returns the error of the row count", func(t *testing.T) {
		dao, mock := newDAO(t)
		mock.ExpectExec("INSERT INTO ad_imports").WithArgs(string(owner), key, "hash").WillReturnResult(sqlmock.NewErrorResult(boom))

		reserved, err := dao.ReserveImport(ctx, owner, key, "hash")

		require.ErrorIs(t, err, boom)
		assert.False(t, reserved)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("SaveImportedAdIDs returns the query error", func(t *testing.T) {
		dao, mock := newDAO(t)
		adIDs := []domain.AdID{1, 2}
		mock.ExpectExec("UPDATE ad_imports").WithArgs(string(owner), key, adIDs).WillReturnError(boom)

		err := dao.SaveImportedAdIDs(ctx, owner, key, adIDs)

		require.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("GetImport returns the query error", func(t *testing.T) {
		dao, mock := newDAO(t)
		mock.ExpectQuery("SELECT content_hash, ad_ids FROM ad_imports").WithArgs(string(owner), key).WillReturnError(boom)

		_, err := dao.GetImport(ctx, owner, key)

		require.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

// The results of these queries are checked on a real Postgres, in integration_test.go.
func TestManualCreationsErrors(t *testing.T) {
	const owner = domain.UserID("00000000-0000-0000-0000-000000000001")

	ctx := t.Context()
	boom := errors.New("connection reset")

	t.Run("LockManualCreations returns the query error", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs(string(owner)).WillReturnError(boom)

		err := dao.LockManualCreations(ctx, owner)

		require.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("GetRecentManualCreations returns the query error", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("FROM manual_ad_creations").WithArgs(string(owner), float64(86400)).WillReturnError(boom)

		_, err := dao.GetRecentManualCreations(ctx, owner, 24*time.Hour)

		require.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("RecordManualCreation returns the query error", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("INSERT INTO manual_ad_creations").WithArgs(string(owner)).WillReturnError(boom)

		err := dao.RecordManualCreation(ctx, owner)

		require.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

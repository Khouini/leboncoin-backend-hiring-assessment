package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	_ "github.com/jackc/pgx/v5/stdlib"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const adColumns = `id, title, price_cents, photo_url, user_id::text, created_at`

// DAO is a PostgreSQL-backed ad store.
type DAO struct {
	db *sql.DB
	// tx is set when the DAO is scoped to a transaction opened by WithTx.
	tx *sql.Tx
}

// queryRunner is the subset of *sql.DB and *sql.Tx the queries need.
type queryRunner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// New opens a connection pool to the given DSN and checks that the database is reachable. The caller is responsible for calling Close.
func New(ctx context.Context, dsn string) (*DAO, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("unable to open database: %w", err)
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	dao := &DAO{db: db}
	if err := dao.Ping(ctx); err != nil {
		_ = db.Close()

		return nil, err
	}

	return dao, nil
}

// Ping checks that the database answers. New uses it at startup, and GET /ready on every call.
func (d *DAO) Ping(ctx context.Context) error {
	if err := d.db.PingContext(ctx); err != nil {
		return fmt.Errorf("unable to reach database: %w", err)
	}

	return nil
}

// Close releases the connection pool.
func (d *DAO) Close() error {
	if err := d.db.Close(); err != nil {
		return fmt.Errorf("unable to close database: %w", err)
	}

	return nil
}

// runner returns the transaction the DAO is scoped to, or the connection pool.
func (d *DAO) runner() queryRunner {
	if d.tx != nil {
		return d.tx
	}

	return d.db
}

// Begin opens a transaction. Every call made on the returned Tx is part of it, and the caller must end it with Commit or Rollback.
func (d *DAO) Begin(ctx context.Context) (adsdao.Tx, error) {
	if d.tx != nil {
		return nil, errors.New("unable to open a nested transaction")
	}

	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("unable to begin transaction: %w", err)
	}

	return &DAO{db: d.db, tx: tx}, nil
}

// Commit applies every change made through the transaction.
func (d *DAO) Commit() error {
	if d.tx == nil {
		return errors.New("unable to commit outside a transaction")
	}

	if err := d.tx.Commit(); err != nil {
		return fmt.Errorf("unable to commit transaction: %w", err)
	}

	return nil
}

// Rollback discards every change made through the transaction. Calling it on an already committed transaction does nothing, so `defer func() { _ = tx.Rollback() }()` is a safe guard.
func (d *DAO) Rollback() error {
	if d.tx == nil {
		return errors.New("unable to roll back outside a transaction")
	}

	if err := d.tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return fmt.Errorf("unable to roll back transaction: %w", err)
	}

	return nil
}

// SearchAds returns the ads matching the filters, the newest first (highest id first).
func (d *DAO) SearchAds(ctx context.Context, req adsdao.SearchAdsRequest) ([]domain.Ad, error) {
	// user_id is compared as a UUID, not as text, so the index on (user_id, id) can be used.
	// A NULL limit returns every row.
	const query = `
		SELECT ` + adColumns + `
		FROM ads
		WHERE ($1::uuid IS NULL OR user_id = $1::uuid)
		  AND ($2 = 0 OR price_cents >= $2)
		  AND ($3 = 0 OR price_cents <= $3)
		  AND ($4 = '' OR title ILIKE '%' || $4 || '%')
		  AND ($5 = 0 OR id < $5)
		ORDER BY id DESC
		LIMIT $6`

	var ownerID, limit any // nil is sent as NULL: no owner filter, no limit.
	if req.OwnerID != "" {
		ownerID = string(req.OwnerID)
	}

	if req.Limit > 0 {
		limit = req.Limit
	}

	rows, err := d.runner().QueryContext(ctx, query,
		ownerID,
		req.MinPriceCents,
		req.MaxPriceCents,
		req.Title,
		int64(req.StartingAfter),
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("unable to search ads: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ads []domain.Ad
	for rows.Next() {
		var ad domain.Ad
		if err := rows.Scan(&ad.ID, &ad.Title, &ad.Price, &ad.PhotoURL, &ad.UserID, &ad.CreatedAt); err != nil {
			return nil, fmt.Errorf("unable to scan ad: %w", err)
		}

		ads = append(ads, ad)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("unable to read ads: %w", err)
	}

	return ads, nil
}

// GetAdByID returns a single ad, or dao.ErrNotFound.
func (d *DAO) GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error) {
	const query = `SELECT ` + adColumns + ` FROM ads WHERE id = $1`

	ad, err := scanAd(d.runner().QueryRowContext(ctx, query, int64(id)))
	if err != nil {
		return domain.Ad{}, fmt.Errorf("unable to get ad: %w", err)
	}

	return ad, nil
}

// CreateAd inserts an ad and returns its generated identifier.
func (d *DAO) CreateAd(ctx context.Context, req adsdao.CreateAdRequest) (domain.AdID, error) {
	const query = `
		INSERT INTO ads (title, price_cents, photo_url, user_id)
		VALUES ($1, $2, $3, $4::uuid)
		RETURNING id`

	var id domain.AdID
	err := d.runner().QueryRowContext(ctx, query, req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return 0, fmt.Errorf("unable to create ad: %w", adsdao.ErrUnknownOwner)
		}

		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	return id, nil
}

// DeleteAd deletes an ad owned by ownerID, or returns dao.ErrNotFound. One query checks the owner and deletes, so nothing can change in between.
func (d *DAO) DeleteAd(ctx context.Context, id domain.AdID, ownerID domain.UserID) error {
	const query = `DELETE FROM ads WHERE id = $1 AND user_id = $2::uuid`

	result, err := d.runner().ExecContext(ctx, query, int64(id), string(ownerID))
	if err != nil {
		return fmt.Errorf("unable to delete ad: %w", err)
	}

	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("unable to count deleted ads: %w", err)
	}

	if deleted == 0 {
		return fmt.Errorf("unable to delete ad: %w", adsdao.ErrNotFound)
	}

	return nil
}

// ReserveImport records that the user starts an import with this key. It returns false when the key is already used.
// The primary key of ad_imports makes a second transaction with the same key wait for the end of the first.
func (d *DAO) ReserveImport(ctx context.Context, ownerID domain.UserID, key, contentHash string) (bool, error) {
	const query = `
		INSERT INTO ad_imports (user_id, idempotency_key, content_hash)
		VALUES ($1::uuid, $2::uuid, $3)
		ON CONFLICT (user_id, idempotency_key) DO NOTHING`

	result, err := d.runner().ExecContext(ctx, query, string(ownerID), key, contentHash)
	if err != nil {
		return false, fmt.Errorf("unable to reserve import: %w", err)
	}

	reserved, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("unable to count reserved imports: %w", err)
	}

	return reserved == 1, nil
}

// SaveImportedAdIDs stores the ids created by the import reserved with this key.
func (d *DAO) SaveImportedAdIDs(ctx context.Context, ownerID domain.UserID, key string, adIDs []domain.AdID) error {
	const query = `UPDATE ad_imports SET ad_ids = $3 WHERE user_id = $1::uuid AND idempotency_key = $2::uuid`

	if _, err := d.runner().ExecContext(ctx, query, string(ownerID), key, adIDs); err != nil {
		return fmt.Errorf("unable to save imported ad ids: %w", err)
	}

	return nil
}

// GetImport returns the import the user made with this key.
func (d *DAO) GetImport(ctx context.Context, ownerID domain.UserID, key string) (adsdao.Import, error) {
	const query = `SELECT content_hash, ad_ids FROM ad_imports WHERE user_id = $1::uuid AND idempotency_key = $2::uuid`

	var (
		contentHash string
		ids         []int64
	)
	// database/sql cannot read a Postgres array by itself: pgtype does it.
	idsScanner := pgtype.NewMap().SQLScanner(&ids)

	err := d.runner().QueryRowContext(ctx, query, string(ownerID), key).Scan(&contentHash, idsScanner)
	if err != nil {
		return adsdao.Import{}, fmt.Errorf("unable to get import: %w", err)
	}

	adIDs := make([]domain.AdID, 0, len(ids))
	for _, id := range ids {
		adIDs = append(adIDs, domain.AdID(id))
	}

	return adsdao.Import{ContentHash: contentHash, AdIDs: adIDs}, nil
}

// LockManualCreations makes the other transactions creating an ad by hand for this user wait for the end of this one.
// Postgres releases the lock by itself on Commit or Rollback. The other users do not wait.
func (d *DAO) LockManualCreations(ctx context.Context, ownerID domain.UserID) error {
	// The lock is identified by a number, so the user id is turned into one.
	const query = `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`

	if _, err := d.runner().ExecContext(ctx, query, string(ownerID)); err != nil {
		return fmt.Errorf("unable to lock manual creations: %w", err)
	}

	return nil
}

// GetRecentManualCreations returns what the user created by hand during the last period, deleted ads included.
// Every date comes from Postgres, so the clocks of the API servers do not matter.
func (d *DAO) GetRecentManualCreations(ctx context.Context, ownerID domain.UserID, period time.Duration) (adsdao.ManualCreations, error) {
	const query = `
		SELECT count(*), COALESCE(min(created_at), now()), now()
		FROM manual_ad_creations
		WHERE user_id = $1::uuid
		  AND created_at > now() - make_interval(secs => $2)`

	var (
		count       int
		oldest, now time.Time
	)
	err := d.runner().QueryRowContext(ctx, query, string(ownerID), period.Seconds()).Scan(&count, &oldest, &now)
	if err != nil {
		return adsdao.ManualCreations{}, fmt.Errorf("unable to get recent manual creations: %w", err)
	}

	return adsdao.ManualCreations{Count: count, OldestAge: now.Sub(oldest)}, nil
}

// RecordManualCreation records that the user creates an ad by hand now.
func (d *DAO) RecordManualCreation(ctx context.Context, ownerID domain.UserID) error {
	const query = `INSERT INTO manual_ad_creations (user_id) VALUES ($1::uuid)`

	if _, err := d.runner().ExecContext(ctx, query, string(ownerID)); err != nil {
		return fmt.Errorf("unable to record manual creation: %w", err)
	}

	return nil
}

func scanAd(row *sql.Row) (domain.Ad, error) {
	var ad domain.Ad
	if err := row.Scan(&ad.ID, &ad.Title, &ad.Price, &ad.PhotoURL, &ad.UserID, &ad.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Ad{}, adsdao.ErrNotFound
		}

		return domain.Ad{}, err
	}

	return ad, nil
}

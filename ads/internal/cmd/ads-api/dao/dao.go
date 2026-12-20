package dao

import (
	"context"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// Store reads and writes ads. It is implemented both by the DAO, where every call is its own transaction, and by a Tx opened from it.
type Store interface {
	// CreateAd inserts an ad and returns its generated identifier.
	CreateAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error)
	// GetAdByID returns a single ad, or ErrNotFound.
	GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error)
	// SearchAds returns the ads matching the filters, the newest first (highest id first).
	SearchAds(ctx context.Context, req SearchAdsRequest) ([]domain.Ad, error)
	// DeleteAd deletes an ad owned by ownerID, or returns ErrNotFound when this owner has no such ad.
	DeleteAd(ctx context.Context, id domain.AdID, ownerID domain.UserID) error
}

// DAO stores and retrieves ads.
type DAO interface {
	Store
	// Begin opens a transaction. Every call made on the returned Tx is part of it, and the caller must end it with Commit or Rollback.
	Begin(ctx context.Context) (Tx, error)
}

// Tx is a Store scoped to an opened transaction.
type Tx interface {
	Store
	// ReserveImport records that the user starts an import with this key. It returns false when the key is already used.
	// While another transaction holds the same key, it waits for that transaction to end.
	ReserveImport(ctx context.Context, ownerID domain.UserID, key, contentHash string) (bool, error)
	// SaveImportedAdIDs stores the ids created by the import reserved with this key.
	SaveImportedAdIDs(ctx context.Context, ownerID domain.UserID, key string, adIDs []domain.AdID) error
	// GetImport returns the import the user made with this key.
	GetImport(ctx context.Context, ownerID domain.UserID, key string) (Import, error)
	// LockManualCreations makes the other transactions creating an ad by hand for this user wait for the end of this one.
	LockManualCreations(ctx context.Context, ownerID domain.UserID) error
	// GetRecentManualCreations returns what the user created by hand during the last period, deleted ads included.
	GetRecentManualCreations(ctx context.Context, ownerID domain.UserID, period time.Duration) (ManualCreations, error)
	// RecordManualCreation records that the user creates an ad by hand now.
	RecordManualCreation(ctx context.Context, ownerID domain.UserID) error
	// Commit applies every change made through the transaction.
	Commit() error
	// Rollback discards every change made through the transaction. Calling it on an already committed transaction does nothing, so `defer func() { _ = tx.Rollback() }()` is a safe guard.
	Rollback() error
}

// SearchAdsRequest describes an ad search. Zero values mean "no filter on this field".
type SearchAdsRequest struct {
	OwnerID       domain.UserID
	MinPriceCents int64
	MaxPriceCents int64
	Title         string
	// StartingAfter returns only the ads that come after this one in the list, so with a lower id. 0 starts from the newest ad.
	StartingAfter domain.AdID
	// Limit is the maximum number of ads returned. 0 returns every matching ad.
	Limit int
}

// CreateAdRequest carries the data needed to create an ad.
type CreateAdRequest struct {
	Title      string
	PriceCents int64
	PhotoURL   string
	OwnerID    domain.UserID
}

// Import is a bulk import already made with an idempotency key.
type Import struct {
	// ContentHash tells whether a retry carries the same ads.
	ContentHash string
	AdIDs       []domain.AdID
}

// ManualCreations sums up the ads a user created by hand during a period.
type ManualCreations struct {
	Count int
	// OldestAge is the time elapsed since the oldest of them, and 0 when there is none.
	OldestAge time.Duration
}

const (
	// ErrNotFound is returned when no ad matches the requested identifier.
	ErrNotFound sentinelError = "ad not found"
	// ErrUnknownOwner is returned when an ad references a user that does not exist.
	ErrUnknownOwner sentinelError = "unknown owner"
)

type sentinelError string

// Error implements the error interface.
func (e sentinelError) Error() string { return string(e) }

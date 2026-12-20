package usecase

import (
	"context"
	"fmt"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const (
	// maxManualAds is how many ads a user can create by hand per manualAdsPeriod.
	maxManualAds    = 5
	manualAdsPeriod = 24 * time.Hour
)

type (
	// CreateAdFunc creates an ad owned by the calling user. It returns a QuotaExceededError when this user created too many ads recently.
	CreateAdFunc func(ctx context.Context, req CreateAdRequest) (domain.AdID, error)

	// CreateAdRequest describes the ad to create. OwnerID is the authenticated user: a caller can never create an ad on behalf of someone else.
	CreateAdRequest struct {
		Title      string
		PriceCents int64
		PhotoURL   string
		OwnerID    domain.UserID
	}

	// QuotaExceededError is returned when the user already created the maximum number of ads of the last 24 hours.
	QuotaExceededError struct {
		// RetryAfter is the time left before the user can create an ad again.
		RetryAfter time.Duration
	}

	createAd struct {
		adDAO adsdao.DAO
	}
)

// Error implements the error interface.
func (e QuotaExceededError) Error() string {
	return fmt.Sprintf("at most %d ads can be created per %.0f hours", maxManualAds, manualAdsPeriod.Hours())
}

// NewCreateAdFunc returns a CreateAdFunc backed by the given DAO.
func NewCreateAdFunc(adDAO adsdao.DAO) CreateAdFunc {
	return createAd{adDAO: adDAO}.createAd
}

func (uc createAd) createAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error) {
	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}
	// Any return before Commit discards everything. After Commit, it does nothing.
	defer func() { _ = tx.Rollback() }()

	if err := takeQuotaPlace(ctx, tx, req.OwnerID); err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	adID, err := tx.CreateAd(ctx, adsdao.CreateAdRequest{
		Title:      req.Title,
		PriceCents: req.PriceCents,
		PhotoURL:   req.PhotoURL,
		OwnerID:    req.OwnerID,
	})
	if err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	return adID, nil
}

// takeQuotaPlace uses one of the places of the user, or returns a QuotaExceededError when none is left.
// The place is part of the transaction: when the ad is not created, the place is not used.
func takeQuotaPlace(ctx context.Context, tx adsdao.Tx, ownerID domain.UserID) error {
	// The lock comes before the count: without it, requests sent at the same time all count the same ads, and all pass.
	if err := tx.LockManualCreations(ctx, ownerID); err != nil {
		return err
	}

	recent, err := tx.GetRecentManualCreations(ctx, ownerID, manualAdsPeriod)
	if err != nil {
		return err
	}

	if recent.Count >= maxManualAds {
		// The next place is free when the oldest creation leaves the last 24 hours.
		return QuotaExceededError{RetryAfter: manualAdsPeriod - recent.OldestAge}
	}

	return tx.RecordManualCreation(ctx, ownerID)
}

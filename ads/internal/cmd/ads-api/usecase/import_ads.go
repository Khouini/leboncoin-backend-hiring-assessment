package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// ErrIdempotencyKeyReused is returned when the user already imported other ads with the same idempotency key.
var ErrIdempotencyKeyReused = errors.New("idempotency key already used with other ads")

type (
	// ImportAdsFunc creates every ad of the import, or none of them.
	// Called again with the same idempotency key and the same ads, it returns the ids of the first import and creates nothing.
	ImportAdsFunc func(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error)

	// ImportAdsRequest describes the ads to import. OwnerID is the authenticated user, owner of every ad.
	ImportAdsRequest struct {
		OwnerID domain.UserID
		// IdempotencyKey is chosen by the client, and empty when it sent none.
		IdempotencyKey string
		Ads            []AdToImport
	}

	// AdToImport is one ad of an import.
	AdToImport struct {
		Title      string
		PriceCents int64
		PhotoURL   string
	}

	importAds struct {
		adDAO adsdao.DAO
	}
)

// NewImportAdsFunc returns an ImportAdsFunc backed by the given DAO.
func NewImportAdsFunc(adDAO adsdao.DAO) ImportAdsFunc {
	return importAds{adDAO: adDAO}.importAds
}

func (uc importAds) importAds(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error) {
	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("unable to import ads: %w", err)
	}
	// Any return before Commit discards everything. After Commit, it does nothing.
	defer func() { _ = tx.Rollback() }()

	var adIDs []domain.AdID
	if req.IdempotencyKey == "" {
		adIDs, err = createAds(ctx, tx, req)
	} else {
		adIDs, err = createAdsOnce(ctx, tx, req)
	}
	if err != nil {
		return nil, fmt.Errorf("unable to import ads: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("unable to import ads: %w", err)
	}

	return adIDs, nil
}

// createAdsOnce creates the ads the first time a key is used. The next times, it returns the ids of the first import.
func createAdsOnce(ctx context.Context, tx adsdao.Tx, req ImportAdsRequest) ([]domain.AdID, error) {
	contentHash, err := hashAds(req.Ads)
	if err != nil {
		return nil, err
	}

	// The key is reserved before the ads are created: a second request with the same key waits here for the end of the first.
	isFirstImport, err := tx.ReserveImport(ctx, req.OwnerID, req.IdempotencyKey, contentHash)
	if err != nil {
		return nil, err
	}

	if !isFirstImport {
		return previousAdIDs(ctx, tx, req, contentHash)
	}

	adIDs, err := createAds(ctx, tx, req)
	if err != nil {
		return nil, err
	}

	if err := tx.SaveImportedAdIDs(ctx, req.OwnerID, req.IdempotencyKey, adIDs); err != nil {
		return nil, err
	}

	return adIDs, nil
}

func previousAdIDs(ctx context.Context, tx adsdao.Tx, req ImportAdsRequest, contentHash string) ([]domain.AdID, error) {
	previous, err := tx.GetImport(ctx, req.OwnerID, req.IdempotencyKey)
	if err != nil {
		return nil, err
	}

	if previous.ContentHash != contentHash {
		return nil, ErrIdempotencyKeyReused
	}

	return previous.AdIDs, nil
}

func createAds(ctx context.Context, tx adsdao.Tx, req ImportAdsRequest) ([]domain.AdID, error) {
	adIDs := make([]domain.AdID, 0, len(req.Ads))

	for i, ad := range req.Ads {
		adID, err := tx.CreateAd(ctx, adsdao.CreateAdRequest{
			Title:      ad.Title,
			PriceCents: ad.PriceCents,
			PhotoURL:   ad.PhotoURL,
			OwnerID:    req.OwnerID,
		})
		if err != nil {
			return nil, fmt.Errorf("ads[%d]: %w", i, err)
		}

		adIDs = append(adIDs, adID)
	}

	return adIDs, nil
}

// hashAds returns a short fingerprint of the ads, to compare two imports without storing their content twice.
func hashAds(ads []AdToImport) (string, error) {
	content, err := json.Marshal(ads)
	if err != nil {
		return "", fmt.Errorf("unable to hash ads: %w", err)
	}

	hash := sha256.Sum256(content)

	return hex.EncodeToString(hash[:]), nil
}

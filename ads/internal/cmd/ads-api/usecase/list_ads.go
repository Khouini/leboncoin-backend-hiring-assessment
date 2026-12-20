package usecase

import (
	"context"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// MaxAdsPerPage is the largest page a client can ask for.
const MaxAdsPerPage = 100

type (
	// ListAdsFunc returns the ads matching the filters, the newest first.
	ListAdsFunc func(ctx context.Context, req ListAdsRequest) (ListAdsResult, error)

	// ListAdsRequest describes which ads to return.
	ListAdsRequest struct {
		OwnerID       domain.UserID
		MinPriceCents int64
		MaxPriceCents int64
		Title         string
		// StartingAfter is the id of the last ad of the previous page. 0 starts from the newest ad.
		StartingAfter domain.AdID
		// Limit is the size of the page, from 1 to MaxAdsPerPage. 0 returns every matching ad, as before the pagination.
		Limit int
	}

	// ListAdsResult is one page of ads.
	ListAdsResult struct {
		Ads []domain.Ad
		// HasMore tells whether another page follows. It is always false when no limit was asked.
		HasMore bool
	}

	listAds struct {
		adDAO adsdao.DAO
	}
)

// NewListAdsFunc returns a new ListAdsFunc.
func NewListAdsFunc(adDAO adsdao.DAO) ListAdsFunc {
	return listAds{adDAO: adDAO}.listAds
}

func (uc listAds) listAds(ctx context.Context, req ListAdsRequest) (ListAdsResult, error) {
	search := adsdao.SearchAdsRequest{
		OwnerID:       req.OwnerID,
		MinPriceCents: req.MinPriceCents,
		MaxPriceCents: req.MaxPriceCents,
		Title:         req.Title,
		StartingAfter: req.StartingAfter,
	}

	if req.Limit > 0 {
		// One more ad than the page tells whether another page follows, without a second query.
		search.Limit = req.Limit + 1
	}

	ads, err := uc.adDAO.SearchAds(ctx, search)
	if err != nil {
		return ListAdsResult{}, fmt.Errorf("unable to search ads: %w", err)
	}

	if req.Limit > 0 && len(ads) > req.Limit {
		return ListAdsResult{Ads: ads[:req.Limit], HasMore: true}, nil
	}

	return ListAdsResult{Ads: ads}, nil
}

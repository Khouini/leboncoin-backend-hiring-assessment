package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

type importAdsBody struct {
	Ads []createAdBody `json:"ads"`
}

type importAdsResponse struct {
	IDs []int64 `json:"ids"`
}

// handlerImportAds serves POST /ads/import.
func handlerImportAds(importAds usecase.ImportAdsFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		idempotencyKey, err := idempotencyKeyFromRequest(r)
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, err.Error())
			return
		}

		var body importAdsBody
		if err := decodeBody(r, &body); err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid JSON body")
			return
		}

		ads, err := adsFromBody(body)
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, err.Error())
			return
		}

		adIDs, err := importAds(r.Context(), usecase.ImportAdsRequest{
			OwnerID:        middleware.UserIDFromRequest(r),
			IdempotencyKey: idempotencyKey,
			Ads:            ads,
		})
		if err != nil {
			if errors.Is(err, usecase.ErrIdempotencyKeyReused) {
				problem.Write(rw, http.StatusUnprocessableEntity, usecase.ErrIdempotencyKeyReused.Error())
			} else {
				writeInternalError(rw, r, err)
			}

			return
		}

		ids := make([]int64, 0, len(adIDs))
		for _, adID := range adIDs {
			ids = append(ids, int64(adID))
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(importAdsResponse{IDs: ids})
	}
}

// adsFromBody checks and converts every ad of the body. It stops at the first invalid ad and gives its position.
func adsFromBody(body importAdsBody) ([]usecase.AdToImport, error) {
	ads := make([]usecase.AdToImport, 0, len(body.Ads))

	for i, item := range body.Ads {
		ad, err := adFromBody(item)
		if err != nil {
			return nil, fmt.Errorf("ads[%d]: %w", i, err)
		}

		ads = append(ads, usecase.AdToImport{
			Title:      ad.Title,
			PriceCents: ad.PriceCents,
			PhotoURL:   ad.PhotoURL,
		})
	}

	return ads, nil
}

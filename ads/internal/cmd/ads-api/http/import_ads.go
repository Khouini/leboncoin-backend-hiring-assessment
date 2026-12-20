package http

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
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

func handlerImportAds(createAd usecase.CreateAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		var body importAdsBody
		if err := decodeBody(r, &body); err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid JSON body")
			return
		}

		ownerID := domain.UserID(middleware.UserIDFromRequest(r))
		reqs := make([]usecase.CreateAdRequest, 0, len(body.Ads))

		// Every price is checked before the first ad is created, so a 400 leaves nothing in the database.
		for i, item := range body.Ads {
			priceCents, err := priceFromBody(item)
			if err != nil {
				problem.Write(rw, http.StatusBadRequest, fmt.Sprintf("ads[%d]: %v", i, err))
				return
			}

			reqs = append(reqs, usecase.CreateAdRequest{
				Title:      item.Title,
				PriceCents: priceCents,
				PhotoURL:   item.PhotoURL,
				OwnerID:    ownerID,
			})
		}

		ids := make([]int64, 0, len(reqs))

		for _, req := range reqs {
			adID, err := createAd(r.Context(), req)
			if err != nil {
				writeInternalError(rw, r, err)
				return
			}

			ids = append(ids, int64(adID))
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(importAdsResponse{IDs: ids})
	}
}

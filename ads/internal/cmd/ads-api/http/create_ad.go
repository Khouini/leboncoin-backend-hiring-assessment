package http

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

type createAdBody struct {
	Title      string   `json:"title"`
	Price      *float64 `json:"price"`
	PriceCents *int64   `json:"price_cents"` // deprecated, use price
	PhotoURL   string   `json:"photo_url"`
}

type createAdResponse struct {
	ID int64 `json:"id"`
}

// handlerCreateAd serves POST /ads.
func handlerCreateAd(createAd usecase.CreateAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		var body createAdBody
		if err := decodeBody(r, &body); err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid JSON body")
			return
		}

		priceCents, err := priceFromBody(body)
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, err.Error())
			return
		}

		adID, err := createAd(r.Context(), usecase.CreateAdRequest{
			Title:      body.Title,
			PriceCents: priceCents,
			PhotoURL:   body.PhotoURL,
			OwnerID:    middleware.UserIDFromRequest(r),
		})
		if err != nil {
			var quotaErr usecase.QuotaExceededError
			if errors.As(err, &quotaErr) {
				writeQuotaExceeded(rw, quotaErr)
			} else {
				writeInternalError(rw, r, err)
			}

			return
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(createAdResponse{ID: int64(adID)})
	}
}

// writeQuotaExceeded sends a 429 and tells the client how many seconds to wait. They are rounded up, so a client that waits exactly this long is accepted.
func writeQuotaExceeded(rw http.ResponseWriter, quotaErr usecase.QuotaExceededError) {
	retryAfterSeconds := int(math.Ceil(quotaErr.RetryAfter.Seconds()))

	rw.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
	problem.Write(rw, http.StatusTooManyRequests, quotaErr.Error())
}

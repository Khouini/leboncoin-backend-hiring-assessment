package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

type listAdsItem struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	Price      float64   `json:"price"`
	PriceCents int64     `json:"price_cents"` // deprecated, use price
	PhotoURL   string    `json:"photo_url"`
	UserID     string    `json:"user_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type listAdsResponse struct {
	Ads []listAdsItem `json:"ads"`
	// HasMore tells whether another page follows. It is always false without limit.
	HasMore bool `json:"has_more"`
}

func adToListAdsItem(a domain.Ad) listAdsItem {
	return listAdsItem{
		ID:         int64(a.ID),
		Title:      a.Title,
		Price:      centsToPrice(a.Price),
		PriceCents: a.Price,
		PhotoURL:   a.PhotoURL,
		UserID:     a.UserID.String(),
		CreatedAt:  a.CreatedAt.UTC(),
	}
}

func handlerListAds(listAds usecase.ListAdsFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		req, err := listAdsRequestFromQuery(r.URL.Query())
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, err.Error())
			return
		}

		result, err := listAds(r.Context(), req)
		if err != nil {
			writeInternalError(rw, r, err)
			return
		}

		items := make([]listAdsItem, 0, len(result.Ads))
		for _, a := range result.Ads {
			items = append(items, adToListAdsItem(a))
		}

		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(listAdsResponse{Ads: items, HasMore: result.HasMore})
	}
}

// listAdsRequestFromQuery reads the filters and the page asked in the query string.
// Its error is the message of the 400 sent to the client.
func listAdsRequestFromQuery(q url.Values) (usecase.ListAdsRequest, error) {
	req := usecase.ListAdsRequest{
		Title: q.Get("title"),
	}

	if raw := q.Get("user_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return usecase.ListAdsRequest{}, errors.New("invalid user_id")
		}

		req.OwnerID = domain.UserID(parsed.String())
	}

	if raw := q.Get("min_price_cents"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return usecase.ListAdsRequest{}, errors.New("invalid min_price_cents")
		}

		req.MinPriceCents = v
	}

	if raw := q.Get("max_price_cents"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return usecase.ListAdsRequest{}, errors.New("invalid max_price_cents")
		}

		req.MaxPriceCents = v
	}

	if raw := q.Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > usecase.MaxAdsPerPage {
			return usecase.ListAdsRequest{}, fmt.Errorf("invalid limit: it must be between 1 and %d", usecase.MaxAdsPerPage)
		}

		req.Limit = v
	}

	if raw := q.Get("starting_after"); raw != "" {
		if req.Limit == 0 {
			return usecase.ListAdsRequest{}, errors.New("starting_after needs limit")
		}

		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 1 {
			return usecase.ListAdsRequest{}, errors.New("invalid starting_after")
		}

		req.StartingAfter = domain.AdID(v)
	}

	return req, nil
}

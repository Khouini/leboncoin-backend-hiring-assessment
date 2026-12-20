package http

import (
	"context"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

// Usecases groups the functions the HTTP layer depends on: the business functions, and the readiness check.
type Usecases struct {
	ListAds   usecase.ListAdsFunc
	GetAd     usecase.GetAdByIDFunc
	CreateAd  usecase.CreateAdFunc
	DeleteAd  usecase.DeleteAdFunc
	ImportAds usecase.ImportAdsFunc

	// PingDatabase checks that the database answers. GET /ready uses it.
	PingDatabase func(ctx context.Context) error
}

// NewRouter wires the routes of the API.
func NewRouter(usecases Usecases) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /ads", handlerListAds(usecases.ListAds))
	mux.Handle("GET /ads/{adID}", handlerGetAd(usecases.GetAd))
	mux.Handle("POST /ads", middleware.RequireAuth(handlerCreateAd(usecases.CreateAd)))
	mux.Handle("DELETE /ads/{adID}", middleware.RequireAuth(handlerDeleteAd(usecases.DeleteAd)))
	mux.Handle("POST /ads/import", middleware.RequireAuth(handlerImportAds(usecases.ImportAds)))

	mux.HandleFunc("GET /health", func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /ready", handlerReady(usecases.PingDatabase))

	return mux
}

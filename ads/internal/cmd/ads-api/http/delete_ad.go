package http

import (
	"errors"
	"net/http"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

// handlerDeleteAd serves DELETE /ads/{adID}.
func handlerDeleteAd(deleteAd usecase.DeleteAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		adID, err := adIDFromURL(r)
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid ad id")

			return
		}

		if err := deleteAd(r.Context(), adID, middleware.UserIDFromRequest(r)); err != nil {
			if errors.Is(err, adsdao.ErrNotFound) {
				problem.Write(rw, http.StatusNotFound, "ad not found")
			} else {
				writeInternalError(rw, r, err)
			}

			return
		}

		rw.WriteHeader(http.StatusNoContent)
	}
}

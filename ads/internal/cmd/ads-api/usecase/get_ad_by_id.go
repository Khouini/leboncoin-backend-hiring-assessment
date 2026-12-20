package usecase

import (
	"context"
	"fmt"
	"log/slog"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
)

type (
	// AdWithUsername is an ad with the username of its owner, which the identity service holds.
	AdWithUsername struct {
		domain.Ad
		// Username is empty when the identity service does not know the owner or does not answer.
		Username string
	}

	// GetAdByIDFunc returns a single ad with the username of its owner.
	// It fails with adsdao.ErrNotFound when no ad matches the identifier.
	GetAdByIDFunc func(ctx context.Context, id domain.AdID) (AdWithUsername, error)

	getAdByID struct {
		adDAO      adsdao.DAO
		userClient usersclient.UserClient
	}
)

// NewGetAdByIDFunc returns a GetAdByIDFunc backed by the given DAO and the given client of the identity service.
func NewGetAdByIDFunc(adDAO adsdao.DAO, userClient usersclient.UserClient) GetAdByIDFunc {
	return getAdByID{adDAO: adDAO, userClient: userClient}.getAdByID
}

func (uc getAdByID) getAdByID(ctx context.Context, id domain.AdID) (AdWithUsername, error) {
	found, err := uc.adDAO.GetAdByID(ctx, id)
	if err != nil {
		return AdWithUsername{}, fmt.Errorf("unable to get ad %s: %w", id, err)
	}

	owner, err := uc.userClient.GetUserByID(ctx, found.UserID)
	if err != nil {
		// The ad matters more than the username: it is returned without it.
		slog.Warn("unable to get the username of the ad owner", "ad_id", id, "user_id", found.UserID, "error", err)

		return AdWithUsername{Ad: found}, nil
	}

	return AdWithUsername{Ad: found, Username: owner.Nickname}, nil
}

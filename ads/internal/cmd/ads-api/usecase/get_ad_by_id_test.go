package usecase_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	usersapi "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
	mockusers "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/mock"
)

func TestGetAdByID(t *testing.T) {
	ctx := t.Context()

	t.Run("nominal", func(t *testing.T) {
		m := mockdao.New(t)
		userClient := mockusers.New(t)
		want := domain.Ad{ID: 42, Title: "bike", Price: 5000, UserID: "user-1"}
		m.On("GetAdByID", ctx, domain.AdID(42)).Return(want, nil)
		userClient.On("GetUserByID", ctx, domain.UserID("user-1")).Return(usersclient.User{UserID: "user-1", Nickname: "alice"}, nil)

		got, err := usecase.NewGetAdByIDFunc(m, userClient)(ctx, 42)

		require.NoError(t, err)
		assert.Equal(t, usecase.AdWithUsername{Ad: want, Username: "alice"}, got)
	})

	for name, usersErr := range map[string]error{
		"unknown owner":             usersapi.ErrNotFound,
		"identity service down":     errors.New("connection refused"),
		"identity service too slow": context.DeadlineExceeded,
	} {
		t.Run("returns the ad without username and logs the cause: "+name, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })

			m := mockdao.New(t)
			userClient := mockusers.New(t)
			want := domain.Ad{ID: 42, Title: "bike", Price: 5000, UserID: "user-1"}
			m.On("GetAdByID", ctx, domain.AdID(42)).Return(want, nil)
			userClient.On("GetUserByID", ctx, domain.UserID("user-1")).Return(usersclient.User{}, usersErr)

			got, err := usecase.NewGetAdByIDFunc(m, userClient)(ctx, 42)

			require.NoError(t, err)
			assert.Equal(t, usecase.AdWithUsername{Ad: want}, got)

			var entry map[string]any
			require.NoError(t, json.Unmarshal(logs.Bytes(), &entry))
			assert.Equal(t, "WARN", entry["level"])
			assert.Equal(t, usersErr.Error(), entry["error"])
		})
	}

	t.Run("error no ad found", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("GetAdByID", ctx, domain.AdID(99)).Return(domain.Ad{}, adsdao.ErrNotFound)

		_, err := usecase.NewGetAdByIDFunc(m, mockusers.New(t))(ctx, 99)

		require.Error(t, err)
		assert.ErrorIs(t, err, adsdao.ErrNotFound)
	})

	t.Run("error from dao", func(t *testing.T) {
		m := mockdao.New(t)
		dbErr := errors.New("connection reset")
		m.On("GetAdByID", ctx, domain.AdID(1)).Return(domain.Ad{}, dbErr)

		_, err := usecase.NewGetAdByIDFunc(m, mockusers.New(t))(ctx, 1)

		assert.ErrorIs(t, err, dbErr)
	})
}

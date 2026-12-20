package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

var errIdempotencyKey = errors.New("Idempotency-Key must be a random UUID (version 4)")

func adIDFromURL(r *http.Request) (domain.AdID, error) {
	raw := r.PathValue("adID")

	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("ad id %q is not a number", raw)
	}

	return domain.AdID(id), nil
}

// idempotencyKeyFromRequest returns the key sent by the client, or an empty string when it sent none.
// Only a random UUID is accepted: a hand-written key such as "import-1" could be used again by mistake for another import.
func idempotencyKeyFromRequest(r *http.Request) (string, error) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) == 0 {
		return "", nil
	}

	parsed, err := uuid.Parse(values[0])
	if err != nil || parsed.Version() != 4 {
		return "", errIdempotencyKey
	}

	return parsed.String(), nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("unable to decode request body: %w", err)
	}

	return nil
}

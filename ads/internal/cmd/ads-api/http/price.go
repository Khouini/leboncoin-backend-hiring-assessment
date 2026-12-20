package http

import (
	"errors"
	"math"
)

// maxPriceCents is 2^53: above it, a float64 can no longer hold every cent.
const maxPriceCents = 1 << 53

var (
	errPriceFields   = errors.New("send either price or price_cents")
	errPriceValue    = errors.New("price has more than 2 decimals or is too large")
	errPriceNegative = errors.New("price must be 0 or more")
)

// centsToPrice converts the stored cents to the price in euros shown in the API.
func centsToPrice(cents int64) float64 {
	return float64(cents) / 100
}

// priceToCents converts a price in euros to cents: 19.99 becomes 1999.
func priceToCents(price float64) (int64, error) {
	// 19.99*100 is 1998.9999999999998 in float64, so it is rounded to 1999.
	cents := math.Round(price * 100)

	// 19.999 is rounded to 2000 cents, and 2000 cents is 20, not 19.999.
	hasTooManyDecimals := cents/100 != price
	isTooLarge := math.Abs(cents) > maxPriceCents

	if hasTooManyDecimals || isTooLarge {
		return 0, errPriceValue
	}

	return int64(cents), nil
}

// priceFromBody returns the cents of the one field the client sent: price, or the deprecated price_cents.
func priceFromBody(body createAdBody) (int64, error) {
	if (body.Price == nil) == (body.PriceCents == nil) {
		return 0, errPriceFields
	}

	// 0 is accepted: it is a free ad.
	isNegative := (body.Price != nil && *body.Price < 0) || (body.PriceCents != nil && *body.PriceCents < 0)
	if isNegative {
		return 0, errPriceNegative
	}

	if body.PriceCents != nil {
		return *body.PriceCents, nil
	}

	return priceToCents(*body.Price)
}

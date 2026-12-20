package http

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPriceConversion(t *testing.T) {
	tests := []struct {
		name  string
		price float64
		cents int64
	}{
		{"rounds 1998.9999999999998 to 1999", 19.99, 1999},
		{"rounds 28.999999999999996 to 29", 0.29, 29},
		{"one cent", 0.01, 1},
		{"free", 0, 0},
		{"no decimals", 250, 25000},
		{"one decimal", 12.5, 1250},
		{"large price", 123456789.99, 12345678999},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cents, err := priceToCents(tt.price)
			require.NoError(t, err)
			assert.Equal(t, tt.cents, cents)
			assert.Equal(t, tt.price, centsToPrice(tt.cents))
		})
	}
}

func TestPriceToCents_Refuses(t *testing.T) {
	tests := []struct {
		name  string
		price float64
	}{
		{"3 decimals", 19.999},
		{"less than one cent", 0.001},
		{"too large for an int64", 1e17},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := priceToCents(tt.price)
			assert.ErrorIs(t, err, errPriceValue)
		})
	}
}

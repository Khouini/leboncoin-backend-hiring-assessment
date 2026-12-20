package http

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdFromBody_Accepts(t *testing.T) {
	tests := []struct {
		name string
		body createAdBody
		want adFields
	}{
		{"https photo", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "https://example.com/bike.jpg"}, adFields{Title: "bike", PriceCents: 1999, PhotoURL: "https://example.com/bike.jpg"}},
		{"http photo", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "http://example.com/bike.jpg"}, adFields{Title: "bike", PriceCents: 1999, PhotoURL: "http://example.com/bike.jpg"}},
		{"scheme in capitals", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "HTTPS://example.com/bike.jpg"}, adFields{Title: "bike", PriceCents: 1999, PhotoURL: "HTTPS://example.com/bike.jpg"}},
		{"no photo, as before", createAdBody{Title: "bike", Price: new(19.99)}, adFields{Title: "bike", PriceCents: 1999}},
		{"a free ad", createAdBody{Title: "bike", Price: new(0.0)}, adFields{Title: "bike", PriceCents: 0}},
		{"a free ad with price_cents", createAdBody{Title: "bike", PriceCents: new(int64(0))}, adFields{Title: "bike", PriceCents: 0}},
		{"spaces around the title", createAdBody{Title: "  bike  ", PriceCents: new(int64(500))}, adFields{Title: "  bike  ", PriceCents: 500}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := adFromBody(tt.body)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestAdFromBody_Refuses(t *testing.T) {
	tests := []struct {
		name string
		body createAdBody
		err  error
	}{
		{"no title", createAdBody{Price: new(19.99)}, errTitleRequired},
		{"a title of spaces", createAdBody{Title: " \t\n", Price: new(19.99)}, errTitleRequired},
		{"a title with NUL", createAdBody{Title: "bi\u0000ke", Price: new(19.99)}, errTitleNUL},
		{"a negative price", createAdBody{Title: "bike", Price: new(-0.5)}, errPriceNegative},
		{"a negative price_cents", createAdBody{Title: "bike", PriceCents: new(int64(-50))}, errPriceNegative},
		{"a photo that is not a URL", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "abc"}, errPhotoURL},
		{"a javascript photo", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "javascript:alert(1)"}, errPhotoURL},
		{"an ftp photo", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "ftp://example.com/bike.jpg"}, errPhotoURL},
		{"a photo with no host", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "https://"}, errPhotoURL},
		{"a relative photo", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "/photos/bike.jpg"}, errPhotoURL},
		{"a photo with NUL", createAdBody{Title: "bike", Price: new(19.99), PhotoURL: "https://example.com/\u0000.jpg"}, errPhotoURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := adFromBody(tt.body)
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

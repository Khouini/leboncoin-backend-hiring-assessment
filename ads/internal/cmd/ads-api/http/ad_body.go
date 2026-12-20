package http

import (
	"errors"
	"net/url"
	"strings"
)

var (
	errTitleRequired = errors.New("title is required")
	errTitleNUL      = errors.New("title must not contain the NUL character")
	errPhotoURL      = errors.New("photo_url must be an http or https URL")
)

// adFields are the fields of one ad, checked and ready for the usecase.
type adFields struct {
	Title      string
	PriceCents int64
	PhotoURL   string
}

// adFromBody checks every field of one ad and returns it with its price in cents. POST /ads and POST /ads/import both use it.
func adFromBody(body createAdBody) (adFields, error) {
	if err := checkTitle(body.Title); err != nil {
		return adFields{}, err
	}

	priceCents, err := priceFromBody(body)
	if err != nil {
		return adFields{}, err
	}

	if err := checkPhotoURL(body.PhotoURL); err != nil {
		return adFields{}, err
	}

	return adFields{Title: body.Title, PriceCents: priceCents, PhotoURL: body.PhotoURL}, nil
}

// checkTitle refuses a title made only of spaces, and the NUL character, which Postgres cannot store in a text column.
func checkTitle(title string) error {
	if strings.TrimSpace(title) == "" {
		return errTitleRequired
	}

	if strings.ContainsRune(title, 0) {
		return errTitleNUL
	}

	return nil
}

// checkPhotoURL accepts only an absolute http or https URL, so "javascript:" or "abc" is never shown as a photo.
// An empty photo_url is still accepted: clients already create ads without a photo.
func checkPhotoURL(photoURL string) error {
	if photoURL == "" {
		return nil
	}

	// url.Parse also refuses control characters, such as NUL.
	parsed, err := url.Parse(photoURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errPhotoURL
	}

	return nil
}

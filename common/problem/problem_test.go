package problem

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWrite(t *testing.T) {
	t.Run("writes the status, the content type and the problem body", func(t *testing.T) {
		rec := httptest.NewRecorder()

		Write(rec, http.StatusNotFound, "ad not found")

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
		assert.JSONEq(t, `{"title":"Not Found","status":404,"detail":"ad not found"}`, rec.Body.String())
	})

	t.Run("omits detail when it is empty", func(t *testing.T) {
		rec := httptest.NewRecorder()

		Write(rec, http.StatusInternalServerError, "")

		assert.JSONEq(t, `{"title":"Internal Server Error","status":500}`, rec.Body.String())
	})
}

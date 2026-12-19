// Package problem writes HTTP error responses as RFC 9457 problem details.
package problem

import (
	"encoding/json"
	"net/http"
)

type details struct {
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Write sends status with an RFC 9457 body. detail tells the client what is wrong in its request;
// leave it empty when the cause is internal, so that no internal detail reaches the client.
func Write(rw http.ResponseWriter, status int, detail string) {
	rw.Header().Set("Content-Type", "application/problem+json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(details{Title: http.StatusText(status), Status: status, Detail: detail})
}

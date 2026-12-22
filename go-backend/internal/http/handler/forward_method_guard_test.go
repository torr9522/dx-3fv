package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-backend/internal/http/response"
)

func TestForwardMutatorsRejectNonPostMethods(t *testing.T) {
	h := New(nil, "secret")
	cases := []struct {
		name string
		fn   http.HandlerFunc
	}{
		{"delete", h.forwardDelete},
		{"forceDelete", h.forwardForceDelete},
		{"pause", h.forwardPause},
		{"resetFlow", h.forwardResetFlow},
		{"resume", h.forwardResume},
		{"updateOrder", h.forwardUpdateOrder},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/forward/"+tc.name, nil)
			rec := httptest.NewRecorder()
			tc.fn(rec, req)
			var out response.R
			if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if out.Code == 0 {
				t.Fatalf("expected GET to be rejected for %s", tc.name)
			}
		})
	}
}

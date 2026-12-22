package contract_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"go-backend/internal/http/handler"
	"go-backend/internal/store/repo"
)

func TestFlowEndpointsStringResponses(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "flow_contract.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	h := handler.New(r, "secret")
	mux := http.NewServeMux()
	h.Register(mux)

	tests := []struct {
		name       string
		method     string
		path       string
		statusCode int
		expected   string
	}{
		{name: "flow test", method: http.MethodGet, path: "/flow/test", statusCode: http.StatusOK, expected: "test"},
		{name: "flow config", method: http.MethodPost, path: "/flow/config?secret=abc", statusCode: http.StatusOK, expected: "ok"},
		{name: "flow upload unknown secret", method: http.MethodPost, path: "/flow/upload?secret=abc", statusCode: http.StatusOK, expected: "ok"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, req)

			if res.Code != tc.statusCode {
				t.Fatalf("expected status %d, got %d", tc.statusCode, res.Code)
			}
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if string(body) != tc.expected {
				t.Fatalf("expected %q, got %q", tc.expected, string(body))
			}
		})
	}

	t.Run("flow upload fails closed when repository unavailable", func(t *testing.T) {
		nilHandler := handler.New(nil, "secret")
		nilMux := http.NewServeMux()
		nilHandler.Register(nilMux)

		req := httptest.NewRequest(http.MethodPost, "/flow/upload?secret=abc", nil)
		res := httptest.NewRecorder()
		nilMux.ServeHTTP(res, req)

		if res.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 retry when repo is unavailable, got %d", res.Code)
		}
	})
}

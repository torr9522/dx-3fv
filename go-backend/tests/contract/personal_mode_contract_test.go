package contract_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

func TestDX3FV0158_PersonalModeContract(t *testing.T) {
	// Explicitly test real default (unset env = personal mode enabled)
	t.Setenv(middleware.PersonalModeEnvKey, "")

	r, err := repo.Open(filepath.Join(t.TempDir(), "personal-mode.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer r.Close()

	secret := "dx3fv-0158-secret"
	h := handler.New(r, secret)
	router := httpserver.NewRouter(h, secret)

	adminToken, err := auth.GenerateToken(1, "admin_user", 0, secret)
	if err != nil {
		t.Fatalf("generate admin token: %v", err)
	}

	blockedPaths := []string{
		"/api/v1/federation/share/list",
		"/api/v1/federation/connect",
		"/api/v1/open_api/sub_store",
		"/api/v1/license/activate",
		"/api/v1/user/create",
		"/api/v1/group/user/list",
		"/api/v1/group/tunnel/list",
		"/api/v1/tunnel/user/assign",
	}
	for _, p := range blockedPaths {
		req := httptest.NewRequest(http.MethodPost, p, bytes.NewBufferString(`{}`))
		req.Header.Set("Authorization", adminToken)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected HTTP 403 for blocked commercial route %s, got %d (%s)", p, rr.Code, rr.Body.String())
		}
		var payload struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil || payload.Code != 403 {
			t.Fatalf("expected JSON code 403 for %s, got %s", p, rr.Body.String())
		}
	}

	// Core admin/personal routes remain fully operational
	allowedPaths := []string{
		"/api/v1/user/package",
		"/api/v1/node/list",
		"/api/v1/tunnel/list",
		"/api/v1/forward/list",
		"/api/v1/forward-page-group/list",
		"/api/v1/ix-route/list",
		"/api/v1/ix-path/list",
		"/api/v1/config/list",
	}
	for _, p := range allowedPaths {
		req := httptest.NewRequest(http.MethodPost, p, bytes.NewBufferString(`{}`))
		req.Header.Set("Authorization", adminToken)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected HTTP 200 for core route %s, got %d (%s)", p, rr.Code, rr.Body.String())
		}
	}
}

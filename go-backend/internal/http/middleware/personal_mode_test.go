package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPersonalModeGate_DefaultBlocksCommercialAndAllowsCore(t *testing.T) {
	t.Setenv(PersonalModeEnvKey, "")

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := PersonalModeGate(next)

	blocked := []string{
		"/api/v1/federation/share/list",
		"/api/v1/federation/connect",
		"/api/v1/federation/runtime/command",
		"/api/v1/open_api/sub_store",
		"/api/v1/license/activate",
		"/api/v1/user/create",
		"/api/v1/user/delete",
		"/api/v1/user/update",
		"/api/v1/group/user/create",
		"/api/v1/group/tunnel/list",
		"/api/v1/group/permission/assign",
		"/api/v1/tunnel/user/assign",
		"/api/v1/monitor/permission/assign",
	}
	for _, path := range blocked {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for %s in personal mode, got %d", path, rr.Code)
		}
	}

	allowed := []string{
		"/api/v1/user/login",
		"/api/v1/user/updatePassword",
		"/api/v1/user/package",
		"/api/v1/user/passkey/status",
		"/api/v1/node/list",
		"/api/v1/tunnel/list",
		"/api/v1/tunnel/user/tunnel",
		"/api/v1/forward/list",
		"/api/v1/forward-page-group/list",
		"/api/v1/ix-route/list",
		"/api/v1/ix-path/list",
		"/api/v1/ix-port/pool/list",
		"/api/v1/traffic/reset-all",
		"/api/v1/config/list",
		"/api/v1/backup/export",
		"/api/v1/monitor/nodes",
		"/flow/upload",
		"/system-info",
	}
	for _, path := range allowed {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 for allowed route %s, got %d", path, rr.Code)
		}
	}
}

func TestPersonalModeGate_CanBeDisabledViaEnv(t *testing.T) {
	t.Setenv(PersonalModeEnvKey, "false")
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := PersonalModeGate(next)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/federation/share/list", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 when personal mode disabled, got %d", rr.Code)
	}
}

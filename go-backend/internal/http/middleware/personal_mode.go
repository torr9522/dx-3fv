package middleware

import (
	"net/http"
	"os"
	"strings"

	"go-backend/internal/http/response"
)

const PersonalModeEnvKey = "DX3FV_PERSONAL_MODE"

var personalModeBlockedPrefixes = []string{
	"/api/v1/federation/",
	"/api/v1/open_api/",
	"/api/v1/group/user/",
	"/api/v1/group/tunnel/",
	"/api/v1/group/permission/",
	"/api/v1/monitor/permission/",
}

var personalModeBlockedExact = map[string]struct{}{
	"/api/v1/license/activate":       {},
	"/api/v1/user/create":            {},
	"/api/v1/user/update":            {},
	"/api/v1/user/delete":            {},
	"/api/v1/user/reset":             {},
	"/api/v1/user/quota/reset":       {},
	"/api/v1/user/groups":            {},
	"/api/v1/user/update-order":      {},
	"/api/v1/tunnel/user/assign":     {},
	"/api/v1/tunnel/user/batch-assign": {},
	"/api/v1/tunnel/user/remove":     {},
	"/api/v1/tunnel/user/update":     {},
}

// PersonalModeEnabled defaults to true for single-admin self-use deployments.
// Set DX3FV_PERSONAL_MODE=false (or 0/off) to re-enable commercial/multi-tenant endpoints.
func PersonalModeEnabled() bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(PersonalModeEnvKey)))
	return raw != "false" && raw != "0" && raw != "off"
}

func IsPersonalModeBlockedPath(path string) bool {
	if _, blocked := personalModeBlockedExact[path]; blocked {
		return true
	}
	for _, prefix := range personalModeBlockedPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// PersonalModeGate rejects unused multi-tenant, commercial license, and external federation/OpenAPI
// routes while keeping admin auth, Agent WS/flow endpoints, and all core forwarding APIs open.
func PersonalModeGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if PersonalModeEnabled() && IsPersonalModeBlockedPath(r.URL.Path) {
			w.WriteHeader(http.StatusForbidden)
			response.WriteJSON(w, response.Err(http.StatusForbidden, "当前为个人自用模式，该商业或第三方接口已关闭"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

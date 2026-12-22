package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
	"go-backend/internal/security"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestIsSafeRemoteAddrBlocksMetadataUnspecifiedCGNATAndMulticast(t *testing.T) {
	prev := DisableSafeRemoteAddrCheckForTesting
	DisableSafeRemoteAddrCheckForTesting = false
	defer func() { DisableSafeRemoteAddrCheckForTesting = prev }()

	blocked := []string{
		"127.0.0.1:80",
		"10.0.0.1:443",
		"192.168.1.1:8080",
		"0.0.0.0:80",
		"[::]:80",
		"169.254.169.254:80",
		"[fe80::1]:80",
		"100.64.0.1:443",
		"100.127.255.254:443",
		"224.0.0.1:5353",
		"[::ffff:169.254.169.254]:80",
	}
	for _, addr := range blocked {
		if err := IsSafeRemoteAddr(addr); err == nil {
			t.Fatalf("expected %q to be rejected by IsSafeRemoteAddr", addr)
		}
	}

	allowed := []string{
		"1.1.1.1:443",
		"8.8.8.8:53",
		"100.63.255.254:443",
		"100.128.0.1:443",
	}
	for _, addr := range allowed {
		if err := IsSafeRemoteAddr(addr); err != nil {
			t.Fatalf("expected public addr %q to be allowed, got: %v", addr, err)
		}
	}
}

func TestParseForwardedForWalksRightToLeftSkippingTrustedProxies(t *testing.T) {
	ip := parseForwardedFor("1.2.3.4, 203.0.113.9, 127.0.0.1, 10.0.0.2")
	if ip == nil || ip.String() != "203.0.113.9" {
		t.Fatalf("expected right-most untrusted client IP 203.0.113.9, got %v", ip)
	}
	fallback := parseForwardedFor("10.0.0.5, 127.0.0.1")
	if fallback == nil || fallback.String() != "10.0.0.5" {
		t.Fatalf("expected fallback leftmost IP 10.0.0.5 when all hops trusted, got %v", fallback)
	}
}

func TestSecurityHardeningAuthzRateLimitAndProxyConfig(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "security.db")
	r, err := repo.Open(dbPath)
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	jwtSecret := "test-jwt-secret-0096"
	h := New(r, jwtSecret)
	mux := http.NewServeMux()
	h.Register(mux)
	router := middleware.JWT(middleware.AuthOptions{
		JWTSecret:        jwtSecret,
		GetUserAuthState: r.GetUserAuthState,
	})(mux)

	now := time.Now().UnixMilli()
	adminHash, err := security.HashPassword("AdminPass123!")
	if err != nil {
		t.Fatalf("hash admin password: %v", err)
	}
	userHash, err := security.HashPassword("UserPass123!")
	if err != nil {
		t.Fatalf("hash user password: %v", err)
	}

	if err := r.DB().Create(&model.User{
		ID:          11,
		User:        "admin_sec",
		Pwd:         adminHash,
		RoleID:      0,
		Status:      1,
		CreatedTime: now,
	}).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := r.DB().Create(&model.User{
		ID:          12,
		User:        "normal_sec",
		Pwd:         userHash,
		RoleID:      1,
		Status:      1,
		CreatedTime: now,
	}).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := r.DB().Create(&model.Forward{
		ID:          101,
		UserID:      11,
		UserName:    "admin_sec",
		Name:        "admin-fwd",
		TunnelID:    0,
		RemoteAddr:  "1.1.1.1:443",
		Status:      1,
		Inx:         1,
		CreatedTime: now,
	}).Error; err != nil {
		t.Fatalf("create admin forward: %v", err)
	}

	userToken, err := auth.GenerateTokenAt(12, "normal_sec", 1, jwtSecret, time.Now().Add(time.Second))
	if err != nil {
		t.Fatalf("generate user token: %v", err)
	}

	// 1. Non-admin cannot reset user quota
	req := httptest.NewRequest(http.MethodPost, "/api/v1/user/quota/reset", bytes.NewBufferString(`{"userId":1,"scope":"daily"}`))
	req.Header.Set("Authorization", userToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var res response.R
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode quota reset: %v", err)
	}
	if res.Code != 403 {
		t.Fatalf("expected 403 for non-admin /api/v1/user/quota/reset, got %d (%s)", res.Code, res.Msg)
	}

	// 2. Non-admin cannot query /api/v1/user/groups
	req = httptest.NewRequest(http.MethodPost, "/api/v1/user/groups", bytes.NewBufferString(`{"id":1}`))
	req.Header.Set("Authorization", userToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	res = response.R{}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode user groups: %v", err)
	}
	if res.Code != 403 {
		t.Fatalf("expected 403 for non-admin /api/v1/user/groups, got %d (%s)", res.Code, res.Msg)
	}

	// 3. Non-admin cannot reorder admin's forward (IDOR prevention)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/forward/update-order", bytes.NewBufferString(`{"forwards":[{"id":101,"inx":99}]}`))
	req.Header.Set("Authorization", userToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	res = response.R{}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode forward update-order: %v", err)
	}
	if res.Code != 403 {
		t.Fatalf("expected 403 for IDOR forward/update-order, got %d (%s)", res.Code, res.Msg)
	}

	// 4. Non-admin with monitor grant cannot create SSRF internal monitor target
	if err := r.InsertMonitorPermission(12, now); err != nil {
		t.Fatalf("insert monitor permission: %v", err)
	}
	prevDisable := DisableSafeRemoteAddrCheckForTesting
	DisableSafeRemoteAddrCheckForTesting = false
	defer func() { DisableSafeRemoteAddrCheckForTesting = prevDisable }()

	req = httptest.NewRequest(http.MethodPost, "/api/v1/monitor/services/create", bytes.NewBufferString(`{"name":"meta","type":"tcp","target":"169.254.169.254:80","intervalSec":60,"timeoutSec":5,"nodeId":0,"enabled":1}`))
	req.Header.Set("Authorization", userToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	res = response.R{}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode monitor create: %v", err)
	}
	if res.Code == 0 {
		t.Fatalf("expected SSRF internal monitor target to be rejected for non-admin")
	}

	// 5. github_proxy_enabled only enables on strict "true"
	if err := r.DB().Exec(`INSERT INTO vite_config(name, value, time) VALUES(?, ?, ?)`, "github_proxy_enabled", "", now).Error; err != nil {
		t.Fatalf("insert github_proxy_enabled: %v", err)
	}
	if enabled, _ := h.getGithubProxyConfig(); enabled {
		t.Fatalf("expected empty github_proxy_enabled to be false")
	}
	if err := r.DB().Exec(`UPDATE vite_config SET value = ? WHERE name = ?`, "true", "github_proxy_enabled").Error; err != nil {
		t.Fatalf("update github_proxy_enabled: %v", err)
	}
	if enabled, _ := h.getGithubProxyConfig(); !enabled {
		t.Fatalf("expected 'true' github_proxy_enabled to be true")
	}

	// 6. Login rate limiting triggers after 10 failures from the same IP
	for i := 0; i < loginRateLimitMaxFailures; i++ {
		lreq := httptest.NewRequest(http.MethodPost, "/api/v1/user/login", bytes.NewBufferString(`{"username":"admin_sec","password":"wrong"}`))
		lreq.RemoteAddr = "198.51.100.42:55555"
		lreq.Header.Set("Content-Type", "application/json")
		lrec := httptest.NewRecorder()
		router.ServeHTTP(lrec, lreq)
		var lres response.R
		_ = json.NewDecoder(lrec.Body).Decode(&lres)
		if lres.Code == 429 {
			t.Fatalf("rate limited too early on attempt %d", i+1)
		}
	}
	blockedReq := httptest.NewRequest(http.MethodPost, "/api/v1/user/login", bytes.NewBufferString(`{"username":"admin_sec","password":"AdminPass123!"}`))
	blockedReq.RemoteAddr = "198.51.100.42:55556"
	blockedReq.Header.Set("Content-Type", "application/json")
	blockedRec := httptest.NewRecorder()
	router.ServeHTTP(blockedRec, blockedReq)
	var blockedRes response.R
	if err := json.NewDecoder(blockedRec.Body).Decode(&blockedRes); err != nil {
		t.Fatalf("decode rate limit response: %v", err)
	}
	if blockedRes.Code != 429 {
		t.Fatalf("expected 429 after %d login failures, got %d (%s)", loginRateLimitMaxFailures, blockedRes.Code, blockedRes.Msg)
	}
}

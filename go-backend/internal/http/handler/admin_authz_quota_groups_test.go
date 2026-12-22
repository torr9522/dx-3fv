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

func TestQuotaResetAndUserGroupsRequireAdmin(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "authz.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	secret := "test-secret-0109"
	h := New(r, secret)
	mux := http.NewServeMux()
	h.Register(mux)
	router := middleware.JWT(middleware.AuthOptions{JWTSecret: secret, GetUserAuthState: r.GetUserAuthState})(mux)

	hash, _ := security.HashPassword("UserPass123!")
	_ = r.DB().Create(&model.User{ID: 12, User: "u12", Pwd: hash, RoleID: 1, Status: 1, CreatedTime: time.Now().UnixMilli()}).Error
	tok, _ := auth.GenerateTokenAt(12, "u12", 1, secret, time.Now().Add(time.Second))

	for _, tc := range []struct{ path, body string }{
		{"/api/v1/user/quota/reset", `{"userId":1,"scope":"daily"}`},
		{"/api/v1/user/groups", `{"id":1}`},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBufferString(tc.body))
		req.Header.Set("Authorization", tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var res response.R
		_ = json.NewDecoder(rec.Body).Decode(&res)
		if res.Code != 403 {
			t.Fatalf("expected 403 for non-admin %s, got %d (%s)", tc.path, res.Code, res.Msg)
		}
	}
}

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

func TestForwardUpdateOrderRejectsCrossUserIDOR(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "idor.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	secret := "test-secret-0110"
	h := New(r, secret)
	mux := http.NewServeMux()
	h.Register(mux)
	router := middleware.JWT(middleware.AuthOptions{JWTSecret: secret, GetUserAuthState: r.GetUserAuthState})(mux)

	now := time.Now().UnixMilli()
	hash, _ := security.HashPassword("UserPass123!")
	_ = r.DB().Create(&model.User{ID: 12, User: "u12", Pwd: hash, RoleID: 1, Status: 1, CreatedTime: now}).Error
	_ = r.DB().Create(&model.Forward{ID: 101, UserID: 1, UserName: "admin_user", Name: "adm", TunnelID: 0, RemoteAddr: "1.1.1.1:443", Status: 1, Inx: 1, CreatedTime: now}).Error
	tok, _ := auth.GenerateTokenAt(12, "u12", 1, secret, time.Now().Add(time.Second))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/forward/update-order", bytes.NewBufferString(`{"forwards":[{"id":101,"inx":9}]}`))
	req.Header.Set("Authorization", tok)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var res response.R
	_ = json.NewDecoder(rec.Body).Decode(&res)
	if res.Code != 403 {
		t.Fatalf("expected 403 for cross-user forward reorder, got %d (%s)", res.Code, res.Msg)
	}
}

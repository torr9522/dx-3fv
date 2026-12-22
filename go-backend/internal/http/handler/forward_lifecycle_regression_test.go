package handler

import (
	"bytes"
	"database/sql"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDirectForwardResumeRespectsUserQuotaAndStatus(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test-secret")

	// Create disabled user and a direct forward (tunnel_id = 0)
	now := time.Now().UnixMilli()
	u := &model.User{User: "u_disabled", Pwd: "x", RoleID: 1, Status: 0, Flow: 100, CreatedTime: now, UpdatedTime: sql.NullInt64{Int64: now, Valid: true}}
	if err := r.DB().Create(u).Error; err != nil {
		t.Fatal(err)
	}
	fwd := &model.Forward{UserID: u.ID, UserName: u.User, Name: "direct1", TunnelID: 0, RemoteAddr: "1.1.1.1:80", Status: 0, CreatedTime: now, UpdatedTime: now}
	if err := r.DB().Create(fwd).Error; err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]int64{"id": fwd.ID})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/forward/resume", bytes.NewReader(body))
	ctx := context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", RoleID: 0, User: "admin"})
	rr := httptest.NewRecorder()
	h.forwardResume(rr, req.WithContext(ctx))

	var resp map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["code"].(float64) == 0 {
		t.Fatalf("expected disabled user direct forward resume to be blocked, got %+v", resp)
	}

	// Verify GET method rejected on forwardPause
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/forward/pause", nil)
	getRR := httptest.NewRecorder()
	h.forwardPause(getRR, getReq.WithContext(ctx))
	var getResp map[string]interface{}
	_ = json.Unmarshal(getRR.Body.Bytes(), &getResp)
	if getResp["code"].(float64) == 0 {
		t.Fatalf("expected GET /api/v1/forward/pause to be rejected")
	}
}

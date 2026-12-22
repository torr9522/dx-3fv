package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0277IXPortPoolUpdateAcceptsFullFrontendPayloadAndOptionalStatus(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "ix-pool-update.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	node := &model.Node{Name: "IX-Test", Secret: "sec-ix-0277", ServerIP: "198.51.100.10", Status: 1, Role: repo.NodeRoleIX}
	if err := r.DB().Create(node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}
	pool := &model.IXPortPool{NodeID: node.ID, Name: "Pool-A", Kind: repo.IXPoolKindNAT, RangeStart: 35000, RangeEnd: 35020, Status: 1}
	if err := r.CreateIXPortPool(pool); err != nil {
		t.Fatalf("create pool: %v", err)
	}

	secret := "test-jwt-secret-0277"
	h := New(r, secret)
	mux := http.NewServeMux()
	h.Register(mux)
	router := middleware.JWT(middleware.AuthOptions{JWTSecret: secret, GetUserAuthState: r.GetUserAuthState})(mux)

	token, err := auth.GenerateToken(1, "admin_user", 0, secret)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	callUpdate := func(payload map[string]interface{}) (int, string, *model.IXPortPool) {
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/ix-port/pool/update", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var resp struct {
			Code int               `json:"code"`
			Msg  string            `json:"msg"`
			Data *model.IXPortPool `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response (%s): %v", rec.Body.String(), err)
		}
		return resp.Code, resp.Msg, resp.Data
	}

	// 1. Exact full frontend payload (spread ...selectedPool)
	code, msg, updated := callUpdate(map[string]interface{}{
		"id":          pool.ID,
		"nodeId":      pool.NodeID,
		"name":        "Pool-A-Edited",
		"kind":        pool.Kind,
		"rangeStart":  35000,
		"rangeEnd":    35030,
		"nextPort":    pool.NextPort,
		"status":      1,
		"createdTime": pool.CreatedTime,
		"updatedTime": pool.UpdatedTime,
	})
	if code != 0 || updated == nil || updated.Name != "Pool-A-Edited" || updated.RangeEnd != 35030 || updated.Status != 1 {
		t.Fatalf("full frontend payload update failed: code=%d msg=%s data=%+v", code, msg, updated)
	}

	// 2. Explicit status=0 disable works
	code, msg, updated = callUpdate(map[string]interface{}{
		"id":         pool.ID,
		"name":       "Pool-A-Disabled",
		"rangeStart": 35000,
		"rangeEnd":   35030,
		"status":     0,
	})
	if code != 0 || updated == nil || updated.Status != 0 {
		t.Fatalf("explicit status=0 failed: code=%d msg=%s data=%+v", code, msg, updated)
	}

	// 3. Omitting status preserves existing status (0)
	code, msg, updated = callUpdate(map[string]interface{}{
		"id":         pool.ID,
		"name":       "Pool-A-KeepStatus",
		"rangeStart": 35000,
		"rangeEnd":   35030,
	})
	if code != 0 || updated == nil || updated.Status != 0 {
		t.Fatalf("omitted status did not preserve status=0: code=%d msg=%s data=%+v", code, msg, updated)
	}
}

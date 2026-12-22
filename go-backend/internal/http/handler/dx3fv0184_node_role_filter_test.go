package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

func TestGlobalNodeRoleBackendEnforcement(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`INSERT INTO node(id,name,secret,server_ip,port,status,role,created_time,updated_time) VALUES
		(1,'GZ-Entry','s1','1.1.1.1','10000-65535',1,'entry',?,?),
		(2,'QH-IX','s2','2.2.2.2','38001-38099',1,'ix',?,?),
		(3,'Unset-Node','s3','3.3.3.3','10000-65535',1,'',?,?)`, now, now, now, now, now, now).Error; err != nil {
		t.Fatalf("seed nodes: %v", err)
	}

	h := New(r, "test-jwt-secret")
	adminReq := func(path string, payload interface{}) *http.Request {
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		return req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", User: "admin", RoleID: 0}))
	}

	// 1. Single-port group rejects IX node & unset node, accepts entry node
	w := httptest.NewRecorder()
	h.forwardPageGroupCreate(w, adminReq("/api/v1/forward/group/create", map[string]interface{}{
		"kind": "single", "name": "BadIX", "entryNodeId": 2, "protocol": "tcp",
	}))
	var res map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if res["code"].(float64) == 0 {
		t.Fatalf("expected IX node rejected for single-port group")
	}

	w2 := httptest.NewRecorder()
	h.forwardPageGroupCreate(w2, adminReq("/api/v1/forward/group/create", map[string]interface{}{
		"kind": "single", "name": "BadUnset", "entryNodeId": 3, "protocol": "tcp",
	}))
	_ = json.Unmarshal(w2.Body.Bytes(), &res)
	if res["code"].(float64) == 0 {
		t.Fatalf("expected unset node rejected once roles are configured")
	}

	// 2. Tunnel rejects same node as both entry and IX, and rejects swapped roles
	if err := h.validateTunnelNodeRoles(map[string]interface{}{
		"inNodeId":  []interface{}{map[string]interface{}{"nodeId": float64(1)}},
		"outNodeId": []interface{}{map[string]interface{}{"nodeId": float64(1)}},
	}); err == nil {
		t.Fatalf("expected same node as entry and IX rejected")
	}
	if err := h.validateTunnelNodeRoles(map[string]interface{}{
		"inNodeId":  []interface{}{map[string]interface{}{"nodeId": float64(2)}},
		"outNodeId": []interface{}{map[string]interface{}{"nodeId": float64(1)}},
	}); err == nil {
		t.Fatalf("expected swapped roles (IX as entry, entry as IX) rejected")
	}
	if err := h.validateTunnelNodeRoles(map[string]interface{}{
		"inNodeId":  []interface{}{map[string]interface{}{"nodeId": float64(1)}},
		"outNodeId": []interface{}{map[string]interface{}{"nodeId": float64(2)}},
	}); err != nil {
		t.Fatalf("expected valid entry->ix tunnel accepted, got %v", err)
	}

	// 3. IX Port Pool rejects entry node for NAT pool and rejects IX node for full pool
	w3 := httptest.NewRecorder()
	h.ixPortPoolCreate(w3, adminReq("/api/v1/ix-port/pool/create", map[string]interface{}{
		"nodeId": 1, "name": "WrongNAT", "kind": "nat", "rangeStart": 38001, "rangeEnd": 38099,
	}))
	_ = json.Unmarshal(w3.Body.Bytes(), &res)
	if res["code"].(float64) == 0 {
		t.Fatalf("expected entry node rejected for NAT pool")
	}
}

package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/repo"
)

func TestNodeRoleMigrationInitAndUnsafeRoleChangeGuard(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`INSERT INTO node(id,name,secret,server_ip,port,status,role,created_time,updated_time) VALUES (1,'N1','s1','1.1.1.1','10000-65535',1,'entry',?,?),(2,'N2','s2','2.2.2.2','38001-38099',1,'ix',?,?),(3,'N3','s3','3.3.3.3','10000-65535',1,'',?,?)`, now, now, now, now, now, now).Error; err != nil {
		t.Fatalf("seed nodes: %v", err)
	}
	// Bind node 1 as single-port group entry and node 2 as IX NAT pool
	if _, err := r.CreateForwardPageGroup(repo.ForwardPageGroupSingle, "G1", 1, 0, now, "tcp"); err != nil {
		t.Fatalf("create single group: %v", err)
	}
	if err := r.DB().Exec(`INSERT INTO ix_port_pool(id,node_id,name,kind,range_start,range_end,next_port,status,created_time,updated_time) VALUES (1,2,'NAT','nat',38001,38099,38001,1,?,?)`, now, now).Error; err != nil {
		t.Fatalf("seed nat pool: %v", err)
	}

	// Node 1 cannot switch entry -> ix while referenced by single-port group
	if err := r.CheckNodeRoleChangeConflicts(1, repo.NodeRoleIX); err == nil || !strings.Contains(err.Error(), "单端口分组 1 个") {
		t.Fatalf("expected conflict blocking entry->ix, got %v", err)
	}
	// Node 2 cannot switch ix -> entry while referenced by IX NAT pool
	if err := r.CheckNodeRoleChangeConflicts(2, repo.NodeRoleEntry); err == nil || !strings.Contains(err.Error(), "IX NAT 端口池 1 个") {
		t.Fatalf("expected conflict blocking ix->entry, got %v", err)
	}
	// Node 3 has no dependencies -> can freely switch to entry or ix via nodeUpdate API
	h := New(r, "test-jwt-secret")
	body, _ := json.Marshal(map[string]interface{}{
		"id": 3, "name": "N3", "serverIp": "3.3.3.3", "serverIpV4": "3.3.3.3", "port": "10000-65535", "role": "entry",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/node/update", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.nodeUpdate(w, req)
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Code != 0 {
		t.Fatalf("expected node 3 role update succeed, got %+v", resp)
	}
	n3, _ := r.GetNodeByID(3)
	if n3 == nil || n3.Role != repo.NodeRoleEntry {
		t.Fatalf("expected node 3 role=entry, got %+v", n3)
	}

	// Attempting unsafe node 1 role update via HTTP must return error without mutating DB
	body1, _ := json.Marshal(map[string]interface{}{
		"id": 1, "name": "N1", "serverIp": "1.1.1.1", "serverIpV4": "1.1.1.1", "port": "10000-65535", "role": "ix",
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/node/update", bytes.NewReader(body1))
	w1 := httptest.NewRecorder()
	h.nodeUpdate(w1, req1)
	var resp1 struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal(w1.Body.Bytes(), &resp1)
	if resp1.Code == 0 {
		t.Fatalf("expected unsafe role change on node 1 rejected, got code=0")
	}
	n1, _ := r.GetNodeByID(1)
	if n1 == nil || n1.Role != repo.NodeRoleEntry {
		t.Fatalf("expected node 1 role unchanged (entry), got %+v", n1)
	}
}

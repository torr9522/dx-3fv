package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

func TestDX3FV0224NodeDeleteDependencyGuard(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`INSERT INTO node(id,name,secret,server_ip,port,status,role,created_time,updated_time) VALUES
		(1,'Entry-Used-Group','s1','1.1.1.1','10000-65535',1,'entry',?,?),
		(2,'IX-Used-Pool','s2','2.2.2.2','38001-38099',1,'ix',?,?),
		(3,'Entry-Free','s3','3.3.3.3','10000-65535',1,'entry',?,?),
		(4,'Entry-Used-Tunnel','s4','4.4.4.4','10000-65535',1,'entry',?,?)`,
		now, now, now, now, now, now, now, now).Error; err != nil {
		t.Fatalf("seed nodes: %v", err)
	}

	// Reference node 1 via single-port group
	if err := r.DB().Exec(`INSERT INTO forward_page_group(id,kind,name,entry_node_id,protocol,created_time,updated_time) VALUES
		(1,'single','Single-G1',1,'tcp',?,?)`, now, now).Error; err != nil {
		t.Fatalf("seed single group: %v", err)
	}
	// Reference node 2 via IX NAT port pool
	if err := r.DB().Exec(`INSERT INTO ix_port_pool(id,node_id,kind,name,created_time,updated_time) VALUES
		(1,2,'nat','IX-NAT-Pool',?,?)`, now, now).Error; err != nil {
		t.Fatalf("seed ix_port_pool: %v", err)
	}
	// Reference node 4 via real tunnel chain_tunnel
	if err := r.DB().Exec(`INSERT INTO tunnel(id,name,traffic_ratio,type,protocol,flow,created_time,updated_time,status,in_ip,inx) VALUES
		(10,'T10',1,2,'tcp',1,?,?,1,'4.4.4.4',0)`, now, now).Error; err != nil {
		t.Fatalf("seed tunnel: %v", err)
	}
	if err := r.DB().Exec(`INSERT INTO chain_tunnel(tunnel_id,chain_type,node_id,port,strategy,inx,protocol) VALUES
		(10,'1',4,0,'round',1,'tcp')`).Error; err != nil {
		t.Fatalf("seed chain_tunnel: %v", err)
	}

	h := New(r, "test-jwt-secret")
	post := func(path string, payload interface{}) map[string]interface{} {
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req = req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", User: "admin", RoleID: 0}))
		w := httptest.NewRecorder()
		switch path {
		case "/api/v1/node/delete":
			h.nodeDelete(w, req)
		case "/api/v1/node/batch-delete":
			h.nodeBatchDelete(w, req)
		default:
			t.Fatalf("unsupported path: %s", path)
		}
		var out map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode response %s: %v", w.Body.String(), err)
		}
		return out
	}

	// 1. Single delete blocked for node 1 (single group)
	res1 := post("/api/v1/node/delete", map[string]interface{}{"id": 1})
	if res1["code"].(float64) == 0 {
		t.Fatalf("expected node 1 delete blocked, got %v", res1)
	}
	if !strings.Contains(res1["msg"].(string), "单端口分组") {
		t.Fatalf("expected Chinese dependency reason for node 1, got %v", res1["msg"])
	}

	// 2. Single delete blocked for node 2 (IX port pool)
	res2 := post("/api/v1/node/delete", map[string]interface{}{"id": 2})
	if res2["code"].(float64) == 0 || !strings.Contains(res2["msg"].(string), "端口池") {
		t.Fatalf("expected node 2 delete blocked by port pool, got %v", res2)
	}

	// 3. Single delete blocked for node 4 (real tunnel)
	res4 := post("/api/v1/node/delete", map[string]interface{}{"id": 4})
	if res4["code"].(float64) == 0 || !strings.Contains(res4["msg"].(string), "真实隧道") {
		t.Fatalf("expected node 4 delete blocked by tunnel, got %v", res4)
	}

	// 4. Batch delete containing [3 (free), 1 (used)] must reject atomically without deleting node 3
	resBatch := post("/api/v1/node/batch-delete", map[string]interface{}{"ids": []int64{3, 1}})
	if resBatch["code"].(float64) == 0 {
		t.Fatalf("expected batch delete rejected when any node is referenced, got %v", resBatch)
	}
	var cnt int64
	_ = r.DB().Raw("SELECT COUNT(*) FROM node WHERE id = 3").Scan(&cnt).Error
	if cnt != 1 {
		t.Fatalf("expected free node 3 preserved after atomic batch-delete rejection, cnt=%d", cnt)
	}

	// 5. Free node 3 can be deleted cleanly
	res3 := post("/api/v1/node/delete", map[string]interface{}{"id": 3})
	if res3["code"].(float64) != 0 {
		t.Fatalf("expected unreferenced node 3 deleted cleanly, got %v", res3)
	}

	// 6. After removing node 1 reference, node 1 can be deleted cleanly
	if err := r.DB().Exec("DELETE FROM forward_page_group WHERE id = 1").Error; err != nil {
		t.Fatalf("cleanup single group: %v", err)
	}
	res1After := post("/api/v1/node/delete", map[string]interface{}{"id": 1})
	if res1After["code"].(float64) != 0 {
		t.Fatalf("expected node 1 deleted cleanly after releasing group reference, got %v", res1After)
	}
}

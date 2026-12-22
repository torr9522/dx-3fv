package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"context"
	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

func TestNodeEventLogDedupIsolationRecoveryPruneAndAPI(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	now := time.Now().UnixMilli()
	// Seed 2 nodes
	if err := r.DB().Exec(`INSERT INTO node(id,name,secret,server_ip,port,status,created_time,updated_time) VALUES (1,'GZ2','sec1','1.1.1.1','10000-65535',1,?,?),(2,'QHIX2','sec2','2.2.2.2','38001-38099',1,?,?)`, now, now, now, now).Error; err != nil {
		t.Fatalf("seed nodes: %v", err)
	}

	// Error storm dedup within 5 min + secret scrubbing
	for i := 0; i < 4; i++ {
		if err := r.RecordNodeEvent(1, "node_disconnected", "error", "连接中断", "管理连接意外断开，正在等待重新连接", "websocket: close 1006 secret=mytopsecret999", now+int64(i*1000)); err != nil {
			t.Fatalf("record event: %v", err)
		}
	}
	// Separate event on node 2 (must stay isolated)
	if err := r.RecordNodeEvent(2, "node_connected", "info", "节点上线", "节点已建立管理连接。", "", now); err != nil {
		t.Fatalf("record node2: %v", err)
	}
	// Old event (> 7 days) on node 1
	oldTs := now - 8*24*60*60*1000
	if err := r.RecordNodeEvent(1, "node_connected", "info", "旧上线", "8天前记录", "", oldTs); err != nil {
		t.Fatalf("record old: %v", err)
	}

	items1, total1, err := r.ListNodeEventLogs(1, 1, 20)
	if err != nil {
		t.Fatalf("list node 1: %v", err)
	}
	if total1 != 2 {
		t.Fatalf("expected 2 deduplicated rows for node 1, got %d", total1)
	}
	if items1[0].Occurrences != 4 {
		t.Fatalf("expected occurrences=4, got %d", items1[0].Occurrences)
	}
	if strings.Contains(items1[0].TechnicalDetail, "mytopsecret999") {
		t.Fatalf("secret leaked in technical detail: %q", items1[0].TechnicalDetail)
	}

	// Recovery marks prior disconnect recovered=1
	nRec, err := r.MarkNodeEventsRecovered(1, []string{"node_disconnected"}, now+5000)
	if err != nil || nRec != 1 {
		t.Fatalf("expected 1 recovered event, got n=%d err=%v", nRec, err)
	}

	// 7-day prune removes 8-day-old row while keeping fresh row
	pruned, err := r.PruneNodeEventLogs(now - 7*24*60*60*1000)
	if err != nil || pruned != 1 {
		t.Fatalf("expected 1 pruned event, got %d err=%v", pruned, err)
	}

	// API endpoint returns strictly node 1 events
	h := New(r, "test-jwt-secret")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/node/logs?nodeId=1&page=1&pageSize=20", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", User: "admin", RoleID: 0}))
	w := httptest.NewRecorder()
	h.nodeLogsList(w, req)
	var resp struct {
		Code int `json:"code"`
		Data struct {
			NodeID int64 `json:"nodeId"`
			Total  int64 `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode api resp: %v", err)
	}
	if resp.Code != 0 || resp.Data.NodeID != 1 || resp.Data.Total != 1 {
		t.Fatalf("unexpected api resp: %+v", resp)
	}
}

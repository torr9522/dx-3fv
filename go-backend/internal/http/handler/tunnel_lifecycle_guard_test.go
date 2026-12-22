package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestThreeLayerTunnelLifecycleProtection(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "lifecycle.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	db := r.DB()

	db.Create(&model.Node{ID: 1, Name: "GZ2", ServerIP: "198.51.100.10", Port: "10000-65535", Status: 1, Role: repo.NodeRoleEntry})
	db.Create(&model.Node{ID: 2, Name: "QHIX2", ServerIP: "203.0.113.20", Port: "38001-38099", Status: 1, Role: repo.NodeRoleIX})
	db.Create(&model.Node{ID: 3, Name: "QHIX3", ServerIP: "138.252.163.138", Port: "38001-38099", Status: 1, Role: repo.NodeRoleIX})
	db.Create(&model.Tunnel{ID: 5, Name: "Real-Tunnel-5", Type: 2, Status: 1, Flow: 1, TrafficRatio: 1, Protocol: "tcp", IPPreference: "v4"})
	db.Create(&model.ChainTunnel{TunnelID: 5, ChainType: "1", NodeID: 1, Protocol: sql.NullString{String: "tcp", Valid: true}})
	db.Create(&model.ChainTunnel{TunnelID: 5, ChainType: "3", NodeID: 2, Port: sql.NullInt64{Int64: 38052, Valid: true}, Protocol: sql.NullString{String: "tcp", Valid: true}, ConnectIP: sql.NullString{String: "203.0.113.20", Valid: true}})

	grp, err := r.CreateForwardPageGroup(repo.ForwardPageGroupTunnel, "Group-5", 0, 5, 1000, "tcp+udp")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	db.Create(&model.Forward{ID: 50, Name: "Biz-50", TunnelID: 5, PageGroupID: grp.ID, Status: 1})

	h := New(r, "secret")

	// 1. Delete non-empty business group -> BLOCKED
	if err := r.DeleteForwardPageGroup(grp.ID); err != repo.ErrForwardPageGroupNotEmpty {
		t.Fatalf("expected ErrForwardPageGroupNotEmpty, got %v", err)
	}

	// 2. Delete real tunnel while group + business exist -> BLOCKED
	rec := httptest.NewRecorder()
	h.tunnelDelete(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tunnel/delete", strings.NewReader(`{"id":5}`)))
	var resp response.R
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Code == 0 || !strings.Contains(resp.Msg, "1 个业务分组") || !strings.Contains(resp.Msg, "1 条业务") {
		t.Fatalf("expected delete blocked with group+forward counts, got %s", rec.Body.String())
	}

	// 3. Structural edit (changing IX port 38052 -> 38053) while dependent -> BLOCKED
	rec = httptest.NewRecorder()
	editStructural := `{"id":5,"name":"Real-Tunnel-5","type":2,"inNodeId":[{"nodeId":1}],"outNodeId":[{"nodeId":2,"port":38053,"protocol":"tcp","connectIp":"203.0.113.20"}]}`
	h.tunnelUpdate(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tunnel/update", strings.NewReader(editStructural)))
	resp = response.R{}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Code == 0 || !strings.Contains(resp.Msg, "不可直接修改") {
		t.Fatalf("expected structural edit blocked, got %s", rec.Body.String())
	}

	// 4. Rename-only edit while dependent -> ALLOWED with zero disruption
	rec = httptest.NewRecorder()
	editRename := `{"id":5,"name":"Real-Tunnel-5-Renamed","type":2,"inNodeId":[{"nodeId":1}],"outNodeId":[{"nodeId":2,"port":38052,"protocol":"tcp","connectIp":"203.0.113.20"}]}`
	h.tunnelUpdate(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tunnel/update", strings.NewReader(editRename)))
	resp = response.R{}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Code != 0 {
		t.Fatalf("expected rename-only edit to succeed, got %s", rec.Body.String())
	}

	// 5. Delete business -> real tunnel & fixed IX port 38052 remain intact; deleting real tunnel STILL blocked by empty group!
	if err := r.DeleteForwardCascade(50); err != nil {
		t.Fatalf("delete forward: %v", err)
	}
	rec = httptest.NewRecorder()
	h.tunnelDelete(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tunnel/delete", strings.NewReader(`{"id":5}`)))
	resp = response.R{}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Code == 0 || !strings.Contains(resp.Msg, "1 个业务分组") {
		t.Fatalf("expected delete STILL blocked by empty group, got %s", rec.Body.String())
	}

	// 6. Delete empty business group -> SUCCEEDS, and real tunnel + fixed IX port 38052 SURVIVE!
	if err := r.DeleteForwardPageGroup(grp.ID); err != nil {
		t.Fatalf("delete empty group: %v", err)
	}
	items, err := r.ListTunnels()
	if err != nil || len(items) != 1 || items[0]["ixPort"] != 38052 {
		t.Fatalf("expected real tunnel and fixed port 38052 to survive empty group delete, got %#v", items)
	}

	// 7. Now 0 groups and 0 businesses -> delete real tunnel SUCCEEDS!
	rec = httptest.NewRecorder()
	h.tunnelDelete(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tunnel/delete", strings.NewReader(`{"id":5}`)))
	resp = response.R{}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Code != 0 && !strings.Contains(resp.Msg, "隧道配置已删除") {
		t.Fatalf("expected unreferenced tunnel delete to succeed (or queue runtime cleanup for offline test nodes), got %s", rec.Body.String())
	}
	items, _ = r.ListTunnels()
	if len(items) != 0 {
		t.Fatalf("expected 0 tunnels after delete, got %d", len(items))
	}
}

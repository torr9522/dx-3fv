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

	"go-backend/internal/metrics"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

func TestRound19PlanALandingRoleIsolationAndDirection(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "r19_plan_a.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	now := time.Now().UnixMilli()

	// Seed entry, ix, and landing nodes
	if err := r.DB().Create(&model.Node{ID: 1, Name: "GZ-Entry", Secret: "sec-1", ServerIP: "198.51.100.1", Port: "10001-65535", Role: repo.NodeRoleEntry, Status: 1, SpeedtestPort: 51001}).Error; err != nil {
		t.Fatalf("seed entry: %v", err)
	}
	if err := r.DB().Create(&model.Node{ID: 2, Name: "QH-IX", Secret: "sec-2", ServerIP: "198.51.100.2", Port: "1000-65535", Role: repo.NodeRoleIX, Status: 1, SpeedtestPort: 38099}).Error; err != nil {
		t.Fatalf("seed ix: %v", err)
	}
	if err := r.DB().Create(&model.Node{ID: 3, Name: "JP-Landing", Secret: "sec-3", ServerIP: "203.0.113.10", Port: "", Role: repo.NodeRoleLanding, Status: 1, SpeedtestPort: 52001}).Error; err != nil {
		t.Fatalf("seed landing: %v", err)
	}
	if err := r.DB().Create(&model.Node{ID: 4, Name: "SG-Landing", Secret: "sec-4", ServerIP: "203.0.113.20", Port: "", Role: repo.NodeRoleLanding, Status: 1, SpeedtestPort: 52002}).Error; err != nil {
		t.Fatalf("seed landing 2: %v", err)
	}

	h := New(r, "test-jwt-secret")

	// 1. Role normalization & labels
	if norm, err := repo.NormalizeNodeRole("landing"); err != nil || norm != repo.NodeRoleLanding {
		t.Fatalf("expected landing normalized, got %q err=%v", norm, err)
	}
	if lbl := repo.NodeRoleLabelChinese(repo.NodeRoleLanding); lbl != "落地" {
		t.Fatalf("expected 落地 label, got %q", lbl)
	}

	// 2. Landing node rejected from ALL forwarding slots (entry, ix, tunnel)
	if err := h.validateNodeRoleForSlot(3, repo.NodeRoleEntry); err == nil || !strings.Contains(err.Error(), "落地") {
		t.Fatalf("expected landing rejected as entry, got %v", err)
	}
	if err := h.validateNodeRoleForSlot(3, repo.NodeRoleIX); err == nil || !strings.Contains(err.Error(), "落地") {
		t.Fatalf("expected landing rejected as ix, got %v", err)
	}
	if err := h.validateTunnelNodeRoles(map[string]interface{}{
		"inNodeId":  []interface{}{map[string]interface{}{"nodeId": float64(3)}},
		"outNodeId": []interface{}{map[string]interface{}{"nodeId": float64(2)}},
	}); err == nil {
		t.Fatalf("expected tunnel with landing inNodeId rejected")
	}
	if err := h.validateTunnelNodeRoles(map[string]interface{}{
		"inNodeId":  []interface{}{map[string]interface{}{"nodeId": float64(1)}},
		"outNodeId": []interface{}{map[string]interface{}{"nodeId": float64(3)}},
	}); err == nil {
		t.Fatalf("expected tunnel with landing outNodeId rejected")
	}

	// 3. Landing cannot switch back to entry/ix/unset via normal nodeUpdate
	for _, target := range []string{repo.NodeRoleEntry, repo.NodeRoleIX, repo.NodeRoleUnset} {
		if err := r.CheckNodeRoleChangeConflicts(3, target); err == nil || !strings.Contains(err.Error(), "落地角色主机禁止通过常规编辑切换为转发节点") {
			t.Fatalf("expected landing->%q blocked, got %v", target, err)
		}
	}

	// 4. Entry node with forward dependency cannot switch to landing
	if err := r.DB().Exec(`INSERT INTO forward(id,user_id,user_name,name,tunnel_id,remote_addr,status,created_time,updated_time) VALUES (1,1,'admin','test-sf',0,'203.0.113.10:443',1,?,?)`, now, now).Error; err != nil {
		t.Fatalf("seed forward: %v", err)
	}
	if err := r.DB().Exec(`INSERT INTO forward_port(id,forward_id,node_id,port) VALUES (1,1,1,31001)`).Error; err != nil {
		t.Fatalf("seed forward_port: %v", err)
	}
	if err := r.CheckNodeRoleChangeConflicts(1, repo.NodeRoleLanding); err == nil {
		t.Fatalf("expected entry with forward blocked from switching to landing")
	}

	// 5. Creating a landing node via HTTP API succeeds WITHOUT port range
	createBody, _ := json.Marshal(map[string]interface{}{
		"name": "US-Landing", "serverIp": "203.0.113.30", "serverIpV4": "203.0.113.30", "role": "landing", "port": "",
	})
	creq := httptest.NewRequest(http.MethodPost, "/api/v1/node/create", bytes.NewReader(createBody))
	cw := httptest.NewRecorder()
	h.nodeCreate(cw, creq)
	var cresp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal(cw.Body.Bytes(), &cresp)
	if cresp.Code != 0 {
		t.Fatalf("expected landing nodeCreate without port succeed, got %+v", cresp)
	}

	// 6. Auto speedtest port allocation works on landing node with empty port
	stPort, err := r.ConfigureNodeSpeedtestPort(3, "auto", 0, nil)
	if err != nil || stPort < 10001 || stPort > 65535 {
		t.Fatalf("expected landing auto speedtest port in 10001..65535, got %d err=%v", stPort, err)
	}

	// 7. WS command allowlist blocks ALL forwarding/probe commands on landing, allows speedtest/portprobe
	for _, blocked := range []string{"AddService", "UpdateService", "DeleteService", "PauseService", "ResumeService", "AddChains", "AddLimiters", "SetProtocol", "TcpPing", "UdpPing", "CheckService", "EchoProbe", "ServiceMonitorCheck"} {
		if ws.IsLandingNodeCommandAllowed(blocked) {
			t.Fatalf("expected %s blocked for landing", blocked)
		}
	}
	for _, allowed := range []string{"SpeedtestListen", "SpeedtestRun", "SpeedtestStop", "PortProbe", "UpgradeAgent", "RollbackAgent", "Ping"} {
		if !ws.IsLandingNodeCommandAllowed(allowed) {
			t.Fatalf("expected %s allowed for landing", allowed)
		}
	}

	// 8. Landing metric stays in memory cache (0 node_metric DB rows) and attaches to nodeList
	h.recordLatestNodeMetric(3, metrics.SystemInfo{CPUUsage: 42.5, MemoryUsage: 51.2, DiskUsage: 33.1, NetInSpeed: 1024, NetOutSpeed: 2048})
	if h.isLandingNode(3) {
		// Verify node_metric table has 0 rows for landing node 3
		var cnt int64
		_ = r.DB().Model(&model.NodeMetric{}).Where("node_id = ?", 3).Count(&cnt).Error
		if cnt != 0 {
			t.Fatalf("expected 0 DB node_metric rows for landing, got %d", cnt)
		}
	} else {
		t.Fatalf("expected node 3 detected as landing")
	}
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/node/list", nil)
	lw := httptest.NewRecorder()
	h.nodeList(lw, lreq)
	if !strings.Contains(lw.Body.String(), `"latestMetric"`) || !strings.Contains(lw.Body.String(), `"cpu_usage":42.5`) {
		t.Fatalf("expected nodeList to include cached latestMetric, body=%s", lw.Body.String())
	}

	// 9. Deleting landing node 3 (same IP 203.0.113.10 as forward 1 remote_addr!) MUST NOT delete forward 1
	if err := h.deleteNodeByID(3); err != nil {
		t.Fatalf("delete landing node 3 failed: %v", err)
	}
	var fwdCnt int64
	_ = r.DB().Model(&model.Forward{}).Where("id = 1").Count(&fwdCnt).Error
	if fwdCnt != 1 {
		t.Fatalf("deleting landing node must NOT delete same-IP forward 1!")
	}

	// 10. Speedtest direction matrix across all 6 role combinations
	nEntry := &model.Node{ID: 1, Name: "GZ", Role: repo.NodeRoleEntry, ServerIP: "198.51.100.1", SpeedtestPort: 51001}
	nEntry2 := &model.Node{ID: 11, Name: "GZ2", Role: repo.NodeRoleEntry, ServerIP: "198.51.100.11", SpeedtestPort: 51011}
	nIX := &model.Node{ID: 2, Name: "IX", Role: repo.NodeRoleIX, ServerIP: "198.51.100.2", SpeedtestPort: 38099}
	nIX2 := &model.Node{ID: 12, Name: "IX2", Role: repo.NodeRoleIX, ServerIP: "198.51.100.12", SpeedtestPort: 38098}
	nLand1 := &model.Node{ID: 3, Name: "JP", Role: repo.NodeRoleLanding, ServerIP: "203.0.113.10", SpeedtestPort: 52001}
	nLand2 := &model.Node{ID: 4, Name: "SG", Role: repo.NodeRoleLanding, ServerIP: "203.0.113.20", SpeedtestPort: 52002}

	cases := []struct {
		name       string
		src, dst   *model.Node
		wantDial   int64
		wantListen int64
		wantSwap   bool
	}{
		{"entry->ix", nEntry, nIX, 1, 2, false},
		{"ix->entry (IX listens)", nIX, nEntry, 1, 2, true},
		{"ix->landing (IX dials landing!)", nIX, nLand1, 2, 3, false},
		{"landing->ix (IX still dials landing!)", nLand1, nIX, 2, 3, true},
		{"entry->landing (entry dials landing)", nEntry, nLand1, 1, 3, false},
		{"landing->entry (entry dials landing)", nLand1, nEntry, 1, 3, true},
		{"entry->entry", nEntry, nEntry2, 1, 11, false},
		{"ix->ix", nIX, nIX2, 2, 12, false},
		{"landing->landing", nLand1, nLand2, 3, 4, false},
	}
	for _, tc := range cases {
		d, l, sw, err := selectSpeedtestDirection(tc.src, tc.dst)
		if err != nil {
			t.Fatalf("%s unexpected err: %v", tc.name, err)
		}
		if d.ID != tc.wantDial || l.ID != tc.wantListen || sw != tc.wantSwap {
			t.Fatalf("%s got dial=%d listen=%d swap=%v, want dial=%d listen=%d swap=%v", tc.name, d.ID, l.ID, sw, tc.wantDial, tc.wantListen, tc.wantSwap)
		}
	}
}

package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestR27BLockLeakTimeoutIsolationAndSystemConfigGuard(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "r27b_locks.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer r.Close()
	h := New(r, "r27b-secret")

	// 1. 100-cycle concurrent acquire/release across all 3 lock maps -> ZERO leaked map entries
	var wg sync.WaitGroup
	for i := int64(1); i <= 100; i++ {
		wg.Add(3)
		go func(id int64) {
			defer wg.Done()
			u := h.lockForwardLifecycle(id)
			u()
		}(i)
		go func(id int64) {
			defer wg.Done()
			u := h.lockTunnelLifecycle(id, id+1)
			u()
		}(i)
		go func(id int64) {
			defer wg.Done()
			u := h.lockIXRouteLifecycle(id)
			u()
		}(i)
	}
	wg.Wait()

	h.forwardLifecycleMu.Lock()
	fwdLeft := len(h.forwardLifecycleLocks)
	h.forwardLifecycleMu.Unlock()
	h.tunnelLifecycleMu.Lock()
	tunLeft := len(h.tunnelLifecycleLocks)
	h.tunnelLifecycleMu.Unlock()
	h.ixRouteLifecycleMu.Lock()
	ixLeft := len(h.ixRouteLifecycleLocks)
	h.ixRouteLifecycleMu.Unlock()
	if fwdLeft != 0 || tunLeft != 0 || ixLeft != 0 {
		t.Fatalf("lock map leak detected: fwd=%d tun=%d ix=%d", fwdLeft, tunLeft, ixLeft)
	}

	// 2. Isolation: hold forward #1 lock for 300ms simulating hung Agent; forward #2 & DB write must complete < 100ms
	u1 := h.lockForwardLifecycle(1)
	done1 := make(chan struct{})
	go func() {
		time.Sleep(300 * time.Millisecond)
		u1()
		close(done1)
	}()

	t0 := time.Now()
	u2 := h.lockForwardLifecycle(2)
	if err := r.UpsertConfig("r27b_probe", "ok", time.Now().UnixMilli()); err != nil {
		t.Fatalf("db write blocked while forward 1 locked: %v", err)
	}
	u2()
	if elapsed := time.Since(t0); elapsed > 100*time.Millisecond {
		t.Fatalf("forward #2 or DB write was blocked by forward #1 lock: %v", elapsed)
	}
	<-done1

	// 3. System-managed config HTTP guard: POST /api/v1/config/update MUST reject ix_nat_managed_node_ids
	reqBody := strings.NewReader(`{"ix_nat_managed_node_ids":"[]"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/config/update", reqBody)
	rec := httptest.NewRecorder()
	h.updateConfigs(rec, req)
	var resp map[string]interface{}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if code, _ := resp["code"].(float64); code == 0 {
		t.Fatalf("expected /api/v1/config/update to reject ix_nat_managed_node_ids, got %s", rec.Body.String())
	}
}

func TestR27BPureTCPPausedAndActiveLegacyUDPCleanupOwnership(t *testing.T) {
	a := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	if err := a.h.repo.DB().Model(&model.Node{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"port": "20000-29999", "status": 1,
	}).Error; err != nil {
		t.Fatal(err)
	}

	for _, spec := range []struct {
		id     int64
		proto  string
		status int
		port   int
	}{
		{101, "tcp", 0, 25101},     // Case J: paused pure TCP
		{102, "tcp+udp", 1, 25102}, // Case B: dual protocol (must NEVER emit DeleteService!)
		{103, "tcp", 1, 25103},     // Case C: active pure TCP
		{104, "", 1, 25104},        // Case N: empty legacy protocol (defaults tcp+udp, ZERO DeleteService!)
	} {
		if err := a.h.repo.DB().Exec(
			`INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, protocol) VALUES(?, 1, 'admin_user', 'f', 0, '198.51.100.2:443', 'fifo', 0, 0, ?, ?, ?, 0, ?)`,
			spec.id, now, now, spec.status, spec.proto,
		).Error; err != nil {
			t.Fatalf("create fwd %d: %v", spec.id, err)
		}
		if err := a.h.repo.DB().Exec(`INSERT INTO forward_port(forward_id, node_id, port, in_ip) VALUES(?, 1, ?, '')`, spec.id, spec.port).Error; err != nil {
			t.Fatalf("create fp %d: %v", spec.id, err)
		}
	}

	for _, fid := range []int64{101, 102, 103, 104} {
		if err := a.h.redeploySingleForwardLocked(fid); err != nil {
			t.Fatalf("redeploy %d: %v", fid, err)
		}
	}

	delCmds := a.commandsOfType("DeleteService")
	var deleted []string
	for _, cmd := range delCmds {
		raw, _ := json.Marshal(cmd.Data)
		var payload struct {
			Services []string `json:"services"`
		}
		_ = json.Unmarshal(raw, &payload)
		deleted = append(deleted, payload.Services...)
	}

	has101, has103, has102or104 := false, false, false
	for _, name := range deleted {
		if name == "101_1_0_udp" {
			has101 = true
		}
		if name == "103_1_0_udp" {
			has103 = true
		}
		if strings.HasPrefix(name, "102_") || strings.HasPrefix(name, "104_") {
			has102or104 = true
		}
	}
	if !has101 || !has103 || has102or104 {
		t.Fatalf("unexpected DeleteService targets: got=%v (want 101_1_0_udp & 103_1_0_udp, NEVER 102_*/104_*)", deleted)
	}

	// Verify resumeForwardServices on paused pure TCP 101 ALSO cleans exact 101_1_0_udp
	beforeCnt := len(a.commandsOfType("DeleteService"))
	fwd101, _ := a.h.getForwardRecord(101)
	if err := a.h.resumeForwardServices(fwd101); err != nil {
		t.Fatalf("resumeForwardServices 101: %v", err)
	}
	afterCmds := a.commandsOfType("DeleteService")
	if len(afterCmds) != beforeCnt+1 {
		t.Fatalf("expected 1 DeleteService on resume of paused pure-TCP forward, got %d new", len(afterCmds)-beforeCnt)
	}
	rawLast, _ := json.Marshal(afterCmds[len(afterCmds)-1].Data)
	if !strings.Contains(string(rawLast), "101_1_0_udp") {
		t.Fatalf("expected exact 101_1_0_udp cleanup on resume, got %s", string(rawLast))
	}
}

package handler

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/repo"
)

func TestRound20LegacyEmptyPortPolicyAndGZEntryBounds(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "r20_empty_port.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	h := New(r, "r20-test-jwt")
	now := time.Now().UnixMilli()

	if err := r.DB().Exec(`INSERT INTO node(id, name, secret, server_ip, server_ip_v4, port, role, status, created_time, updated_time)
		VALUES(701, 'LEGACY-EMPTY-ENTRY', 'sec-701', '198.51.100.71', '198.51.100.71', '', 'entry', 1, ?, ?)`, now, now).Error; err != nil {
		t.Fatalf("insert legacy node: %v", err)
	}
	if err := r.ValidateNodeAllowedEntryPort(701, 20001); err == nil || !strings.Contains(err.Error(), "未配置合法可用端口范围") {
		t.Fatalf("expected legacy empty node.Port to reject ValidateNodeAllowedEntryPort, got %v", err)
	}
	if err := r.CheckForwardPortAvailability(701, 20001, 0); err == nil || !strings.Contains(err.Error(), "未配置合法可用端口范围") {
		t.Fatalf("expected legacy empty node.Port to reject CheckForwardPortAvailability, got %v", err)
	}
	for _, portVal := range []int{0, 20001} {
		rec := ixPortRequestRecorder(t, h.forwardCreate, "/api/v1/forward/create", map[string]interface{}{
			"entryNodeId": 701, "name": "f-legacy-block", "inPort": portVal, "remoteAddr": "203.0.113.10:443", "protocol": "tcp",
		})
		var resp struct{ Code int; Msg string }
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Code == 0 {
			t.Fatalf("expected forwardCreate(inPort=%d) on empty node.Port to be rejected, got code=0", portVal)
		}
	}

	recClear := ixPortRequestRecorder(t, h.nodeUpdate, "/api/v1/node/update", map[string]interface{}{
		"id": 701, "name": "LEGACY-EMPTY-ENTRY", "serverIp": "198.51.100.71", "serverIpV4": "198.51.100.71", "role": "entry", "port": "",
	})
	var respClear struct{ Code int; Msg string }
	_ = json.Unmarshal(recClear.Body.Bytes(), &respClear)
	if respClear.Code == 0 {
		t.Fatalf("expected clearing entry node port to fail")
	}

	recRepair := ixPortRequestRecorder(t, h.nodeUpdate, "/api/v1/node/update", map[string]interface{}{
		"id": 701, "name": "GZ-REPAIRED", "serverIp": "198.51.100.71", "serverIpV4": "198.51.100.71", "role": "entry", "port": "10001-65535",
	})
	var respRepair struct{ Code int; Msg string }
	_ = json.Unmarshal(recRepair.Body.Bytes(), &respRepair)
	if respRepair.Code != 0 {
		t.Fatalf("expected repairing legacy node port to 10001-65535 to succeed, got %+v", respRepair)
	}

	if err := r.ValidateNodeAllowedEntryPort(701, 9999); err == nil {
		t.Fatalf("expected GZ entry port 9999 to be rejected")
	}
	if err := r.ValidateNodeAllowedEntryPort(701, 10000); err == nil {
		t.Fatalf("expected GZ entry port 10000 to be rejected")
	}
	if err := r.ValidateNodeAllowedEntryPort(701, 10001); err != nil {
		t.Fatalf("expected GZ entry port 10001 to be allowed, got %v", err)
	}
	if err := r.ValidateNodeAllowedEntryPort(701, 65535); err != nil {
		t.Fatalf("expected GZ entry port 65535 to be allowed, got %v", err)
	}
	for _, badSpec := range []string{"", "   ", "abc", "0-100", "-1-100", "1000-65536", "20000-10000"} {
		if err := repo.ValidatePortRangeSpec(badSpec); err == nil {
			t.Fatalf("expected ValidatePortRangeSpec(%q) to fail", badSpec)
		}
	}

	recLand := ixPortRequestRecorder(t, h.nodeCreate, "/api/v1/node/create", map[string]interface{}{
		"name": "LANDING-NO-PORT", "serverIp": "203.0.113.99", "serverIpV4": "203.0.113.99", "role": "landing", "port": "",
	})
	var respLand struct{ Code int; Msg string }
	_ = json.Unmarshal(recLand.Body.Bytes(), &respLand)
	if respLand.Code != 0 {
		t.Fatalf("expected landing node with empty port to succeed, got %+v", respLand)
	}

	if err := validateLocalNodePort(&nodeRecord{ID: 702, Name: "Empty", PortRange: "", IsRemote: 0}, 20000); err == nil {
		t.Fatalf("expected validateLocalNodePort to reject empty local portRange")
	}
	if err := validateLocalNodePort(&nodeRecord{ID: 703, Name: "Remote", PortRange: "", IsRemote: 1}, 20000); err != nil {
		t.Fatalf("expected remote node to remain compatible with empty local PortRange, got %v", err)
	}
}

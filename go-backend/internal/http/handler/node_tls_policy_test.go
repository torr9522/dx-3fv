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

func TestIsTLSBusinessTransportProtocol(t *testing.T) {
	for _, p := range []string{"tls", "TLS", "wss", "mtls", "mwss", "quic", "grpc"} {
		if !isTLSBusinessTransportProtocol(p) {
			t.Fatalf("expected %q to be classified as TLS business transport", p)
		}
	}
	for _, p := range []string{"", "tcp", "TCP", "udp", "mtcp", "kcp"} {
		if isTLSBusinessTransportProtocol(p) {
			t.Fatalf("expected %q NOT to be classified as TLS business transport", p)
		}
	}
}

func TestNodeBusinessTLSPolicyBlocksTunnelCreateAndUpdate(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("repo.Open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`INSERT INTO node(id, name, secret, server_ip, server_ip_v4, port, http, tls, socks, created_time, status, tcp_listen_addr, udp_listen_addr, inx) VALUES
		(1, 'GZ2-Entry', 'sec1', '198.51.100.10', '198.51.100.10', '10000-20000', 0, 0, 0, ?, 1, '0.0.0.0', '0.0.0.0', 0),
		(2, 'QHIX2-Exit', 'sec2', '203.0.113.20', '203.0.113.20', '38001-38099', 0, 0, 0, ?, 1, '0.0.0.0', '0.0.0.0', 1)`, now, now).Error; err != nil {
		t.Fatalf("insert nodes: %v", err)
	}

	h := New(r, "test-jwt-secret")
	if err := h.setNodeForbidBusinessTLS(1, true, now); err != nil {
		t.Fatalf("setNodeForbidBusinessTLS: %v", err)
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/node/list", bytes.NewBufferString("{}"))
	h.nodeList(rr, req)
	var listResp struct {
		Code int                      `json:"code"`
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &listResp); err != nil || listResp.Code != 0 {
		t.Fatalf("nodeList failed: %s", rr.Body.String())
	}
	for _, n := range listResp.Data {
		id := asInt64(n["id"], 0)
		forbid := asBool(n["forbidBusinessTls"], false)
		if id == 1 && !forbid {
			t.Fatalf("expected node 1 forbidBusinessTls=true")
		}
		if id == 2 && forbid {
			t.Fatalf("expected node 2 forbidBusinessTls=false")
		}
	}

	stateTLS := &tunnelCreateState{
		Nodes: map[int64]*nodeRecord{
			1: {ID: 1, Name: "GZ2-Entry"},
			2: {ID: 2, Name: "QHIX2-Exit"},
		},
		InNodes:  []tunnelRuntimeNode{{NodeID: 1, Protocol: "tcp"}},
		OutNodes: []tunnelRuntimeNode{{NodeID: 2, Protocol: "tls"}},
	}
	if err := h.validateTunnelNodeBusinessTLSPolicy(stateTLS); err == nil || !strings.Contains(err.Error(), "GZ2-Entry") {
		t.Fatalf("expected TLS tunnel error naming GZ2-Entry, got %v", err)
	}

	for _, proto := range []string{"wss", "mtls", "mwss"} {
		stateTLS.OutNodes[0].Protocol = proto
		if err := h.validateTunnelNodeBusinessTLSPolicy(stateTLS); err == nil {
			t.Fatalf("expected %s tunnel to be rejected on restricted node", proto)
		}
	}

	stateTCP := &tunnelCreateState{
		Nodes: map[int64]*nodeRecord{
			1: {ID: 1, Name: "GZ2-Entry"},
			2: {ID: 2, Name: "QHIX2-Exit"},
		},
		InNodes:  []tunnelRuntimeNode{{NodeID: 1, Protocol: "tcp"}},
		OutNodes: []tunnelRuntimeNode{{NodeID: 2, Protocol: "tcp"}},
	}
	if err := h.validateTunnelNodeBusinessTLSPolicy(stateTCP); err != nil {
		t.Fatalf("expected non-TLS TCP tunnel to pass, got %v", err)
	}
}

func TestValidateTunnelNodeBusinessTLSPolicyTxDoesNotDeadlockSQLite(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("repo.Open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	h := New(r, "test-jwt-secret")
	if err := h.setNodeForbidBusinessTLS(1, true, now); err != nil {
		t.Fatalf("setNodeForbidBusinessTLS: %v", err)
	}

	tx := r.BeginTx()
	if tx.Error != nil {
		t.Fatalf("BeginTx: %v", tx.Error)
	}
	defer tx.Rollback()

	state := &tunnelCreateState{
		Nodes:    map[int64]*nodeRecord{1: {ID: 1, Name: "GZ2-Entry"}},
		InNodes:  []tunnelRuntimeNode{{NodeID: 1, Protocol: "tcp"}},
		OutNodes: []tunnelRuntimeNode{{NodeID: 2, Protocol: "tls"}},
	}
	if err := h.validateTunnelNodeBusinessTLSPolicyTx(tx, state); err == nil {
		t.Fatalf("expected TLS rejection inside active SQLite transaction")
	}
}

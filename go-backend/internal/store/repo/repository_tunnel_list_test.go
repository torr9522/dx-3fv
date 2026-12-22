package repo

import (
	"database/sql"
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
)

func TestListTunnelsIncludesFixedPortConnectIPAndDependencySummary(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "tunnel_list.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	db := r.DB()
	if err := db.Create(&model.Node{ID: 1, Name: "GZ2-测试前置", ServerIP: "198.51.100.10", ServerIPV4: sql.NullString{String: "198.51.100.10", Valid: true}, Port: "10000-65535", Status: 1}).Error; err != nil {
		t.Fatalf("create entry node: %v", err)
	}
	if err := db.Create(&model.Node{ID: 2, Name: "QHIX2-前海NAT", ServerIP: "203.0.113.20", ServerIPV4: sql.NullString{String: "203.0.113.20", Valid: true}, Port: "38001-38099", Status: 1}).Error; err != nil {
		t.Fatalf("create ix node: %v", err)
	}
	if err := db.Create(&model.Tunnel{ID: 2, Name: "GZ2经前海IX2非TLS隧道", Type: 2, Status: 1, Inx: 0, Protocol: "tcp", IPPreference: "v4"}).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}
	if err := db.Create(&model.ChainTunnel{TunnelID: 2, ChainType: "1", NodeID: 1, Protocol: sql.NullString{String: "tcp", Valid: true}}).Error; err != nil {
		t.Fatalf("create entry chain: %v", err)
	}
	if err := db.Create(&model.ChainTunnel{TunnelID: 2, ChainType: "3", NodeID: 2, Port: sql.NullInt64{Int64: 38051, Valid: true}, Protocol: sql.NullString{String: "tcp", Valid: true}}).Error; err != nil {
		t.Fatalf("create exit chain: %v", err)
	}
	if _, err := r.CreateForwardPageGroup(ForwardPageGroupTunnel, "前海隧道组", 0, 2, 1000, "tcp+udp"); err != nil {
		t.Fatalf("create group: %v", err)
	}
	if err := db.Create(&model.Forward{ID: 10, Name: "biz1", TunnelID: 2, Status: 1}).Error; err != nil {
		t.Fatalf("create forward: %v", err)
	}

	items, err := r.ListTunnels()
	if err != nil {
		t.Fatalf("ListTunnels: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 tunnel, got %d", len(items))
	}
	item := items[0]
	if item["ixPort"] != 38051 {
		t.Fatalf("expected ixPort=38051, got %v", item["ixPort"])
	}
	if item["ixConnectIp"] != "203.0.113.20" {
		t.Fatalf("expected ixConnectIp=203.0.113.20, got %v", item["ixConnectIp"])
	}
	if item["entryNodeName"] != "GZ2-测试前置" || item["ixNodeName"] != "QHIX2-前海NAT" {
		t.Fatalf("unexpected node names: entry=%v ix=%v", item["entryNodeName"], item["ixNodeName"])
	}
	if item["forwardCount"] != int64(1) {
		t.Fatalf("expected forwardCount=1, got %v", item["forwardCount"])
	}
	if item["groupCount"] != 1 {
		t.Fatalf("expected groupCount=1, got %v", item["groupCount"])
	}
	outs, _ := item["outNodeId"].([]map[string]interface{})
	if len(outs) != 1 || outs[0]["port"] != 38051 {
		t.Fatalf("expected outNodeId[0].port=38051, got %#v", outs)
	}
}

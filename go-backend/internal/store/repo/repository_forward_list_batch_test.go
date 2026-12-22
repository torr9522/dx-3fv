package repo

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0165_ListForwardsBatchMatchesSingleLookup(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "batch.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	node := &model.Node{Name: "gz", Secret: "s1", ServerIP: "10.0.0.1", ServerIPV4: sql.NullString{String: "10.0.0.1", Valid: true}, Port: "10000-65535", CreatedTime: now, Status: 1}
	if err := r.DB().Create(node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}
	tun := &model.Tunnel{Name: "t1", Type: 2, Protocol: "tcp", Flow: 1, TrafficRatio: 1.0, CreatedTime: now, Status: 1}
	if err := r.DB().Create(tun).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}

	for i := 1; i <= 50; i++ {
		tid := int64(0)
		if i%2 == 0 {
			tid = tun.ID
		}
		fwd := &model.Forward{
			UserID: 1, UserName: "admin_user", Name: fmt.Sprintf("f-%d", i),
			TunnelID: tid, Protocol: "tcp+udp", RemoteAddr: "192.0.2.1:41001",
			Strategy: "fifo", CreatedTime: now + int64(i), Status: 1,
		}
		if err := r.DB().Create(fwd).Error; err != nil {
			t.Fatalf("create forward %d: %v", i, err)
		}
		fp := &model.ForwardPort{ForwardID: fwd.ID, NodeID: node.ID, Port: 20000 + i}
		if err := r.DB().Create(fp).Error; err != nil {
			t.Fatalf("create forward_port %d: %v", i, err)
		}
	}

	items, err := r.ListForwards()
	if err != nil {
		t.Fatalf("ListForwards failed: %v", err)
	}
	if len(items) != 50 {
		t.Fatalf("expected 50 items, got %d", len(items))
	}
	for _, item := range items {
		fid := item["id"].(int64)
		tid := item["tunnelId"].(int64)
		expIP, expPort, expEntryIP, err := resolveForwardIngress(r.db, fid, tid)
		if err != nil {
			t.Fatalf("resolveForwardIngress failed: %v", err)
		}
		if item["inIp"] != expIP {
			t.Fatalf("fwd %d inIp mismatch: got %v want %q", fid, item["inIp"], expIP)
		}
		if item["inPort"] != expPort.Int64 {
			t.Fatalf("fwd %d inPort mismatch: got %v want %d", fid, item["inPort"], expPort.Int64)
		}
		if tid == 0 {
			if item["entryNodeId"] != node.ID {
				t.Fatalf("fwd %d entryNodeId mismatch: got %v want %d", fid, item["entryNodeId"], node.ID)
			}
			if item["entryIp"] != expEntryIP {
				t.Fatalf("fwd %d entryIp mismatch: got %v want %q", fid, item["entryIp"], expEntryIP)
			}
		}
	}
}

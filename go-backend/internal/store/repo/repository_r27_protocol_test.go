package repo

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestR27ListForwardsByTunnelPreservesProtocol(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "r27_proto.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer r.Close()

	now := time.Now().UnixMilli()
	node := model.Node{
		Name: "r27-entry", Secret: "s1", ServerIP: "10.0.0.1",
		ServerIPV4: sql.NullString{String: "10.0.0.1", Valid: true},
		Port: "10001-65535", Role: NodeRoleEntry, Status: 1,
		CreatedTime: now, UpdatedTime: sql.NullInt64{Int64: now, Valid: true},
	}
	if err := r.db.Create(&node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}
	tun := model.Tunnel{
		Name: "r27-tun", Type: 2, Flow: 1, Status: 1, CreatedTime: now, UpdatedTime: now,
	}
	if err := r.db.Create(&tun).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}
	grp, err := r.CreateForwardPageGroup("tunnel", "G-TCP", 0, tun.ID, now, "tcp")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	fid, err := r.CreateForwardWithProtocolTx(1, "admin", "r27-tcp-only", tun.ID, "tcp", "10.0.0.2:443", "fifo", now, 1, []int64{node.ID}, 22101, "", nil, 0, 0, nil, 0, 0, 0, true)
	if err != nil {
		t.Fatalf("create forward: %v", err)
	}
	if err := r.SetForwardPageGroupID(fid, grp.ID); err != nil {
		t.Fatalf("set page group: %v", err)
	}

	byTun, err := r.ListForwardsByTunnel(tun.ID)
	if err != nil {
		t.Fatalf("ListForwardsByTunnel: %v", err)
	}
	if len(byTun) != 1 || byTun[0].Protocol != "tcp" || byTun[0].PageGroupID != grp.ID {
		t.Fatalf("ListForwardsByTunnel lost protocol/group: got %+v", byTun)
	}

	byNode, err := r.ListActiveForwardsByNode(node.ID)
	if err != nil {
		t.Fatalf("ListActiveForwardsByNode: %v", err)
	}
	if len(byNode) != 1 || byNode[0].Protocol != "tcp" || byNode[0].PageGroupID != grp.ID {
		t.Fatalf("ListActiveForwardsByNode lost protocol/group: got %+v", byNode)
	}
}

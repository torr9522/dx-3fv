package repo

import (
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
)

func TestNodeLivenessGenerationRejectsSupersededDisconnect(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "node-liveness.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	node := model.Node{
		ID: 7, Name: "agent-node", Secret: "secret", ServerIP: "127.0.0.1",
		Port: "10000-20000", CreatedTime: 1, Status: 1, ForwardMode: "agent",
		TCPListenAddr: "[::]", UDPListenAddr: "[::]",
	}
	if err := r.DB().Create(&node).Error; err != nil {
		t.Fatalf("seed node: %v", err)
	}
	if err := r.InitializeLocalNodeLiveness(1000); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	storedNode, err := r.GetNodeByID(node.ID)
	if err != nil || storedNode == nil || storedNode.Status != 0 {
		t.Fatalf("startup must distrust persisted online: node=%#v err=%v", storedNode, err)
	}

	first, err := r.BeginNodeSession(node.ID, 2000, "v1", 1, 1, 1)
	if err != nil {
		t.Fatalf("begin first: %v", err)
	}
	second, err := r.BeginNodeSession(node.ID, 3000, "v1", 1, 1, 1)
	if err != nil {
		t.Fatalf("begin second: %v", err)
	}
	if second <= first {
		t.Fatalf("generations not monotonic: first=%d second=%d", first, second)
	}
	accepted, err := r.EndNodeSession(node.ID, first, 4000, "offline", "old socket closed")
	if err != nil || accepted {
		t.Fatalf("superseded disconnect accepted=%v err=%v", accepted, err)
	}
	storedNode, _ = r.GetNodeByID(node.ID)
	if storedNode == nil || storedNode.Status != 1 {
		t.Fatalf("old disconnect changed current session: %#v", storedNode)
	}

	accepted, err = r.EndNodeSession(node.ID, second, 5000, "timeout", "read timeout")
	if err != nil || !accepted {
		t.Fatalf("current disconnect accepted=%v err=%v", accepted, err)
	}
	touched, err := r.TouchNodeSession(node.ID, second, 6000)
	if err != nil || touched {
		t.Fatalf("late heartbeat revived ended session: touched=%v err=%v", touched, err)
	}
	liveness, err := r.ListNodeLiveness()
	if err != nil || len(liveness) != 1 || liveness[0].State != "timeout" {
		t.Fatalf("liveness=%#v err=%v", liveness, err)
	}
}

func TestInitializeLocalNodeLivenessDoesNotDisableNftablesNode(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "node-liveness-nft.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	node := model.Node{
		ID: 8, Name: "nft-node", Secret: "secret", ServerIP: "127.0.0.1",
		Port: "10000-20000", CreatedTime: 1, Status: 1, ForwardMode: "nftables",
		TCPListenAddr: "[::]", UDPListenAddr: "[::]",
	}
	if err := r.DB().Create(&node).Error; err != nil {
		t.Fatalf("seed node: %v", err)
	}
	if err := r.InitializeLocalNodeLiveness(1000); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	stored, _ := r.GetNodeByID(node.ID)
	if stored == nil || stored.Status != 1 {
		t.Fatalf("nftables node was disabled: %#v", stored)
	}
}

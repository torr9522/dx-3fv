package handler

import (
	"path/filepath"
	"strings"
	"testing"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0230Schema21AndDedicatedSpeedtestPort(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "r14_0230.db")
	r, err := repo.Open(dbPath)
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	// Verify idempotent re-open on Schema 21
	if err := r.Close(); err != nil {
		t.Fatalf("close repo: %v", err)
	}
	r, err = repo.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen repo: %v", err)
	}
	defer r.Close()

	// Create entry node & IX NAT node
	now := int64(1700000000000)
	if err := r.CreateNode("GZ-Entry", "sec-gz", "1.2.3.4", "1.2.3.4", nil, "10000-10010", nil, "dev", nil, nil, nil, 0, 0, 0, now, 1, "0.0.0.0", "0.0.0.0", 0, 0, nil, nil, nil, nil, "agent"); err != nil {
		t.Fatalf("create gz node: %v", err)
	}
	if err := r.CreateNode("IX-NAT", "sec-ix", "5.6.7.8", "5.6.7.8", nil, "38001-38010", nil, "dev", nil, nil, nil, 0, 0, 0, now, 1, "0.0.0.0", "0.0.0.0", 1, 0, nil, nil, nil, nil, "agent"); err != nil {
		t.Fatalf("create ix node: %v", err)
	}
	gz, err := r.GetNodeBySecret("sec-gz")
	if err != nil || gz == nil {
		t.Fatalf("get gz: %v", err)
	}
	ix, err := r.GetNodeBySecret("sec-ix")
	if err != nil || ix == nil {
		t.Fatalf("get ix: %v", err)
	}
	if err := r.DB().Model(&model.Node{}).Where("id = ?", gz.ID).Update("role", "entry").Error; err != nil {
		t.Fatalf("set gz role: %v", err)
	}
	if err := r.DB().Model(&model.Node{}).Where("id = ?", ix.ID).Update("role", "ix").Error; err != nil {
		t.Fatalf("set ix role: %v", err)
	}

	// Setup IX NAT pool 38001-38005 with 38001 excluded (SSH/reserved), 38002-38005 verified TCP+UDP
	pool := &model.IXPortPool{NodeID: ix.ID, Name: "NAT", Kind: repo.IXPoolKindNAT, RangeStart: 38001, RangeEnd: 38005, NextPort: 38001, Status: 1}
	if err := r.CreateIXPortPool(pool); err != nil {
		t.Fatalf("create ix pool: %v", err)
	}
	for p := 38001; p <= 38005; p++ {
		res := &model.IXPortResource{
			PoolID: pool.ID, NodeID: ix.ID, PublicPort: p, InternalPort: p,
			TCPMapped: true, UDPMapped: true, VerificationStatus: "verified",
			Excluded: p == 38001, ReservedReason: map[bool]string{true: "SSH"}[p == 38001],
		}
		if err := r.SaveIXPortResource(res); err != nil {
			t.Fatalf("save ix res %d: %v", p, err)
		}
	}

	// 1. Reject system/SSH ports
	if _, err := r.ConfigureNodeSpeedtestPort(gz.ID, "manual", 22, nil); err == nil {
		t.Fatal("expected error for SSH port 22")
	}
	if _, err := r.ConfigureNodeSpeedtestPort(gz.ID, "manual", 80, nil); err == nil {
		t.Fatal("expected error for port < 1024")
	}
	// 2. Reject excluded IX NAT port 38001 & out-of-range 38099
	if _, err := r.ConfigureNodeSpeedtestPort(ix.ID, "manual", 38001, nil); err == nil || !strings.Contains(err.Error(), "排除") {
		t.Fatalf("expected excluded error for 38001, got: %v", err)
	}
	if _, err := r.ConfigureNodeSpeedtestPort(ix.ID, "manual", 38099, nil); err == nil {
		t.Fatal("expected range error for 38099")
	}

	// 3. Auto-allocate on IX & Entry (with live busy port 38005 skipped)
	ixPort, err := r.ConfigureNodeSpeedtestPort(ix.ID, "auto", 0, func(ports []int) (map[int]bool, error) {
		return map[int]bool{38005: true}, nil
	})
	if err != nil {
		t.Fatalf("auto allocate ix speedtest port: %v", err)
	}
	if ixPort != 38004 {
		t.Fatalf("expected ix speedtest port 38004 (skipping live busy 38005), got %d", ixPort)
	}

	gzPort, err := r.ConfigureNodeSpeedtestPort(gz.ID, "manual", 10005, nil)
	if err != nil || gzPort != 10005 {
		t.Fatalf("manual allocate gz speedtest port 10005: %v (%d)", err, gzPort)
	}

	// 4. Verify business IX allocator skips ixPort (38004)
	if _, err := r.AllocateIXPorts(repo.IXPortAllocationRequest{
		PoolID: pool.ID, OwnerType: "ix_route", OwnerID: 99, RequestedPort: 38004, Protocols: []string{"tcp"},
	}); err == nil {
		t.Fatal("expected business IX allocator to reject port reserved for speedtest")
	}

	// 5. Verify entry PickNodePortTx skips gzPort (10005)
	for i := 0; i < 20; i++ {
		alloc := map[int64]int{}
		p, err := r.PickRandomNodePortTx(r.DB(), gz.ID, alloc, 0)
		if err != nil {
			t.Fatalf("PickRandomNodePortTx: %v", err)
		}
		if p == 10005 {
			t.Fatalf("PickRandomNodePortTx stole speedtest port 10005!")
		}
	}

	// 6. Verify ListNodes exposes speedtestPort, egressIp, portUsage
	nodes, err := r.ListNodes()
	if err != nil || len(nodes) != 2 {
		t.Fatalf("ListNodes: %v (len=%d)", err, len(nodes))
	}
	foundIX := false
	for _, item := range nodes {
		if item["id"] == ix.ID {
			foundIX = true
			if item["speedtestPort"] != 38004 {
				t.Fatalf("expected ListNodes ix speedtestPort=38004, got %v", item["speedtestPort"])
			}
			if item["portUsage"] == nil {
				t.Fatalf("expected ListNodes ix portUsage non-nil")
			}
		}
	}
	if !foundIX {
		t.Fatal("ix node not found in ListNodes")
	}

	// 7. Verify clear releases speedtest port
	cleared, err := r.ConfigureNodeSpeedtestPort(ix.ID, "clear", 0, nil)
	if err != nil || cleared != 0 {
		t.Fatalf("clear speedtest port: %v (%d)", err, cleared)
	}
	if _, err := r.AllocateIXPorts(repo.IXPortAllocationRequest{
		PoolID: pool.ID, OwnerType: "ix_route", OwnerID: 100, RequestedPort: 38004, Protocols: []string{"tcp"},
	}); err != nil {
		t.Fatalf("expected 38004 allocatable after clear, got: %v", err)
	}
}

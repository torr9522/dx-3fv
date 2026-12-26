package repo

import (
	"database/sql"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// TestR27DX3FVR2602FullMatrixAToR verifies all 18 models (A..R) from Round 27 Section 8.2.
func TestR27DX3FVR2602FullMatrixAToR(t *testing.T) {
	r := openIXPortTestRepo(t)
	now := time.Now().UnixMilli()
	nullNow := sql.NullInt64{Int64: now, Valid: true}

	mkNode := func(name, role, portSpec string) *model.Node {
		n := &model.Node{Name: name, Secret: "sec-" + name, ServerIP: "203.0.113.10", Port: portSpec, Role: role, Status: 1, CreatedTime: now, UpdatedTime: nullNow}
		if err := r.db.Create(n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}

	// A. Fresh entry, no pool -> normal allocatable, HasAnyNATPool=false
	nA := mkNode("mA-entry", NodeRoleEntry, "10001-65535")
	resA, err := r.ResolveNodeAllocatablePortsTx(r.db, nA.ID, NodePortResolveOptions{})
	if err != nil || resA.HasAnyNATPool || !resA.AvailableSet[41490] || resA.AvailableSet[10000] || resA.AvailableSet[9999] {
		t.Fatalf("Model A failed: err=%v nat=%v avail41490=%v avail10000=%v", err, resA.HasAnyNATPool, resA.AvailableSet[41490], resA.AvailableSet[10000])
	}

	// B/C/D/E/F/G/I/J. Entry with full pool + 0, 1, N resources, paused/deleted routes, old leases, speedtest set/release/reallocate
	nEntry := mkNode("mBtoJ-gz1", NodeRoleEntry, "10001-65535")
	fullPool := createIXTestPool(t, r, nEntry.ID, "gz1-full", IXPoolKindFull, 1, 65535)
	// Model B: full pool, 0 resources
	resB, _ := r.ResolveNodeAllocatablePortsTx(r.db, nEntry.ID, NodePortResolveOptions{})
	if resB.HasAnyNATPool || !resB.AvailableSet[41490] {
		t.Fatalf("Model B failed: nat=%v notice=%q", resB.HasAnyNATPool, resB.NATStatusNotice)
	}
	// Model C/D: add 1 and multiple resources under full pool
	for _, pt := range []int{20001, 20002, 20003} {
		if err := r.SaveIXPortResource(&model.IXPortResource{
			PoolID: fullPool.ID, NodeID: nEntry.ID, PublicIP: "203.0.113.10", PublicPort: pt,
			InternalIP: "0.0.0.0", InternalPort: pt, TCPMapped: true, UDPMapped: true, VerificationStatus: "verified",
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Model E/F/G: add active/paused/deleted ix_route + active & released leases
	ixPeer := mkNode("m-ix-peer", NodeRoleIX, "34700-34799")
	ixPool := createIXTestPool(t, r, ixPeer.ID, "ix-nat", IXPoolKindNAT, 34700, 34799)
	prof := &model.IXPathProfile{Name: "p-gz1-ix", EntryNodeID: nEntry.ID, IXNodeID: ixPeer.ID, EntryPoolID: fullPool.ID, IXPoolID: ixPool.ID, ProtocolMode: "tcp_udp", Status: 1, CreatedTime: now, UpdatedTime: now}
	if err := r.CreateIXPathProfile(prof); err != nil {
		t.Fatal(err)
	}
	for i, st := range []string{"active", "paused", "deleted"} {
		rt := &model.IXRoute{PathProfileID: prof.ID, Name: "rt-" + st, EntryPort: 20001 + i, IXPublicPort: 34701 + i, IXInternalPort: 34701 + i, LandingHost: "198.51.100.9", LandingPort: 443, ProtocolMode: "tcp_udp", DesiredState: st, ObservedState: st, CreatedTime: now, UpdatedTime: now}
		if err := r.db.Create(rt).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := r.db.Create(&model.IXPortLease{PoolID: fullPool.ID, NodeID: nEntry.ID, OwnerType: "ix_route_entry", OwnerID: 1, InternalPort: 20001, Protocol: "tcp", LeaseKey: "k-r27-1", State: "active", CreatedTime: now, UpdatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.db.Create(&model.IXPortLease{PoolID: fullPool.ID, NodeID: nEntry.ID, OwnerType: "ix_route_entry", OwnerID: 3, InternalPort: 20003, Protocol: "tcp", LeaseKey: "k-r27-3", State: "released", CreatedTime: now, UpdatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	// Custom SSH on nEntry (22222) must stay excluded
	if err := r.db.Create(&model.NodeSSHConfig{NodeID: nEntry.ID, Host: "203.0.113.10", Port: 22222, Username: "root", AuthType: "password", CreatedTime: now, UpdatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	resCD, err := r.ResolveNodeAllocatablePortsTx(r.db, nEntry.ID, NodePortResolveOptions{})
	if err != nil || resCD.HasAnyNATPool || resCD.NATStatusNotice != "" {
		t.Fatalf("Models C..G failed: err=%v nat=%v notice=%q", err, resCD.HasAnyNATPool, resCD.NATStatusNotice)
	}
	if resCD.AvailableSet[20001] || resCD.AvailableSet[22222] || !resCD.AvailableSet[20003] || !resCD.AvailableSet[41490] {
		t.Fatalf("Models C..G port availability wrong: 20001=%v 22222=%v 20003=%v 41490=%v", resCD.AvailableSet[20001], resCD.AvailableSet[22222], resCD.AvailableSet[20003], resCD.AvailableSet[41490])
	}
	// Models I/J: set manual speedtest port, reject SSH 22222, release, auto-allocate!
	if _, err := r.ConfigureNodeSpeedtestPort(nEntry.ID, "manual", 22222, nil); err == nil {
		t.Fatalf("expected SSH port 22222 rejected as speedtest port")
	}
	stPort, err := r.ConfigureNodeSpeedtestPort(nEntry.ID, "manual", 41490, nil)
	if err != nil || stPort != 41490 {
		t.Fatalf("Model I manual speedtest set failed: port=%d err=%v", stPort, err)
	}
	if _, err := r.ConfigureNodeSpeedtestPort(nEntry.ID, "clear", 0, nil); err != nil {
		t.Fatalf("Model J clear speedtest failed: %v", err)
	}
	autoPort, err := r.ConfigureNodeSpeedtestPort(nEntry.ID, "auto", 0, nil)
	if err != nil || autoPort < 10001 || autoPort == 20001 || autoPort == 22222 {
		t.Fatalf("Model J auto speedtest reallocate failed: port=%d err=%v", autoPort, err)
	}

	// H. Entry with discontiguous port ranges
	nH := mkNode("mH-disc-entry", NodeRoleEntry, "15000-15010,25000-25010")
	resH, _ := r.ResolveNodeAllocatablePortsTx(r.db, nH.ID, NodePortResolveOptions{})
	if !resH.AvailableSet[15005] || !resH.AvailableSet[25005] || resH.AvailableSet[20000] {
		t.Fatalf("Model H discontiguous ranges failed")
	}

	// K. Public IX (no NAT pool) -> normal node.Port works
	nK := mkNode("mK-pub-ix", NodeRoleIX, "30000-30099")
	resK, _ := r.ResolveNodeAllocatablePortsTx(r.db, nK.ID, NodePortResolveOptions{})
	if resK.HasAnyNATPool || !resK.AvailableSet[30050] {
		t.Fatalf("Model K public IX failed")
	}

	// L & M. NAT IX active vs all pools disabled
	nL := mkNode("mL-nat-ix", NodeRoleIX, "1000-65535")
	pL := createIXTestPool(t, r, nL.ID, "nat-L", IXPoolKindNAT, 5000, 5099)
	if err := r.SaveIXPortResource(&model.IXPortResource{PoolID: pL.ID, NodeID: nL.ID, PublicIP: "198.51.100.20", PublicPort: 5010, InternalIP: "0.0.0.0", InternalPort: 5010, TCPMapped: true, UDPMapped: true, VerificationStatus: "verified"}); err != nil {
		t.Fatal(err)
	}
	resL, _ := r.ResolveNodeAllocatablePortsTx(r.db, nL.ID, NodePortResolveOptions{})
	if !resL.HasAnyNATPool || !resL.AvailableSet[5010] || resL.AvailableSet[25000] {
		t.Fatalf("Model L low NAT IX failed")
	}
	r.db.Model(&model.IXPortPool{}).Where("id = ?", pL.ID).Update("status", 0)
	resM, _ := r.ResolveNodeAllocatablePortsTx(r.db, nL.ID, NodePortResolveOptions{})
	if !resM.HasAnyNATPool || len(resM.AvailableSet) != 0 || resM.NATStatusNotice == "" {
		t.Fatalf("Model M disabled NAT pool must stay fail-closed: nat=%v avail=%d", resM.HasAnyNATPool, len(resM.AvailableSet))
	}

	// N. True orphan NAT resource (pool_id points to non-existent pool 99999) -> MUST remain fail-closed!
	nN := mkNode("mN-orphan", NodeRoleIX, "1000-65535")
	if err := r.db.Create(&model.IXPortResource{PoolID: 99999, NodeID: nN.ID, PublicIP: "198.51.100.30", PublicPort: 34711, InternalIP: "0.0.0.0", InternalPort: 34711, TCPMapped: true, VerificationStatus: "verified"}).Error; err != nil {
		t.Fatal(err)
	}
	resN, _ := r.ResolveNodeAllocatablePortsTx(r.db, nN.ID, NodePortResolveOptions{})
	if !resN.HasAnyNATPool || len(resN.AvailableSet) != 0 {
		t.Fatalf("Model N real orphan NAT resource MUST fail closed")
	}

	// O. Landing role -> normal speedtest port allocation works within node.Port
	nO := mkNode("mO-landing", NodeRoleLanding, "52000-52099")
	stO, err := r.ConfigureNodeSpeedtestPort(nO.ID, "auto", 0, nil)
	if err != nil || stO < 52000 || stO > 52099 {
		t.Fatalf("Model O landing speedtest failed: port=%d err=%v", stO, err)
	}

	// P. Node with BOTH valid full pool AND real orphan NAT resource (pool_id=88888) -> MUST still fail closed!
	nP := mkNode("mP-mixed", NodeRoleEntry, "10001-65535")
	_ = createIXTestPool(t, r, nP.ID, "p-full", IXPoolKindFull, 1, 65535)
	if err := r.db.Create(&model.IXPortResource{PoolID: 88888, NodeID: nP.ID, PublicIP: "203.0.113.50", PublicPort: 34722, InternalIP: "0.0.0.0", InternalPort: 34722, TCPMapped: true, VerificationStatus: "verified"}).Error; err != nil {
		t.Fatal(err)
	}
	resP, _ := r.ResolveNodeAllocatablePortsTx(r.db, nP.ID, NodePortResolveOptions{})
	if !resP.HasAnyNATPool || len(resP.AvailableSet) != 0 {
		t.Fatalf("Model P mixed valid full + real orphan resource MUST fail closed")
	}

	// Q. Resource referencing a DIFFERENT node's full pool -> MUST fail closed!
	nQ := mkNode("mQ-wrong-node-pool", NodeRoleIX, "1000-65535")
	if err := r.db.Create(&model.IXPortResource{PoolID: fullPool.ID, NodeID: nQ.ID, PublicIP: "198.51.100.40", PublicPort: 34733, InternalIP: "0.0.0.0", InternalPort: 34733, TCPMapped: true, VerificationStatus: "verified"}).Error; err != nil {
		t.Fatal(err)
	}
	resQ, _ := r.ResolveNodeAllocatablePortsTx(r.db, nQ.ID, NodePortResolveOptions{})
	if !resQ.HasAnyNATPool || len(resQ.AvailableSet) != 0 {
		t.Fatalf("Model Q cross-node pool_id resource MUST fail closed")
	}

	// R. Excluded resource inside valid full pool -> NOT misclassified as NAT, excluded port remains blocked!
	nR := mkNode("mR-excl-full", NodeRoleEntry, "10001-65535")
	pR := createIXTestPool(t, r, nR.ID, "r-full", IXPoolKindFull, 1, 65535)
	if err := r.SaveIXPortResource(&model.IXPortResource{PoolID: pR.ID, NodeID: nR.ID, PublicIP: "203.0.113.60", PublicPort: 20500, InternalIP: "0.0.0.0", InternalPort: 20500, Excluded: true, ReservedReason: "custom-reserve", TCPMapped: true, VerificationStatus: "verified"}); err != nil {
		t.Fatal(err)
	}
	resR, _ := r.ResolveNodeAllocatablePortsTx(r.db, nR.ID, NodePortResolveOptions{})
	if resR.HasAnyNATPool || resR.AvailableSet[20500] || !resR.AvailableSet[20501] {
		t.Fatalf("Model R failed: nat=%v avail20500=%v avail20501=%v", resR.HasAnyNATPool, resR.AvailableSet[20500], resR.AvailableSet[20501])
	}
}

package handler

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestRound25CustomSSHGuardOnForwardAndMultiport(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "r25_ssh.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer r.Close()

	node := model.Node{Name: "gz-ssh", Role: repo.NodeRoleEntry, Port: "10001-65535", Status: 1}
	if err := r.DB().Create(&node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}
	if err := r.DB().Create(&model.NodeSSHConfig{NodeID: node.ID, Port: 22222}).Error; err != nil {
		t.Fatalf("create ssh config: %v", err)
	}

	// DX3FV-R25-01: custom SSH port 22222 must be blocked on forward availability check
	if err := r.CheckForwardPortAvailabilityTx(r.DB(), node.ID, 22222, 0); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatalf("expected custom SSH port 22222 blocked on forward, got: %v", err)
	}
	if err := r.CheckForwardPortAvailabilityTx(r.DB(), node.ID, 22223, 0); err != nil {
		t.Fatalf("expected non-SSH port 22223 allowed, got: %v", err)
	}

	// DX3FV-R25-01: custom SSH port on NAT pool must be blocked on manual AND skipped on auto multiport lease
	ix := model.Node{Name: "ix-ssh", Role: repo.NodeRoleIX, Port: "11949-11988", Status: 1}
	if err := r.DB().Create(&ix).Error; err != nil {
		t.Fatalf("create ix: %v", err)
	}
	if err := r.DB().Create(&model.NodeSSHConfig{NodeID: ix.ID, Port: 11949}).Error; err != nil {
		t.Fatalf("create ix ssh: %v", err)
	}
	pool := model.IXPortPool{NodeID: ix.ID, Name: "bb", Kind: repo.IXPoolKindNAT, RangeStart: 11949, RangeEnd: 11951, Status: 1}
	if err := r.DB().Create(&pool).Error; err != nil {
		t.Fatalf("create pool: %v", err)
	}
	for _, p := range []int{11949, 11950} {
		if err := r.DB().Create(&model.IXPortResource{
			PoolID: pool.ID, NodeID: ix.ID, PublicPort: p, InternalPort: p,
			TCPMapped: true, UDPMapped: false, VerificationStatus: "verified",
		}).Error; err != nil {
			t.Fatalf("create res %d: %v", p, err)
		}
	}
	if _, err := r.AllocateIXPorts(repo.IXPortAllocationRequest{
		PoolID: pool.ID, OwnerType: "ix_route", OwnerID: 101, RequestedPort: 11949, Manual: true, Protocols: []string{"tcp"},
	}); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatalf("expected manual custom SSH port 11949 blocked on AllocateIXPorts, got: %v", err)
	}
	// Blindbox TCP-only: UDP request must be rejected
	if _, err := r.AllocateIXPorts(repo.IXPortAllocationRequest{
		PoolID: pool.ID, OwnerType: "ix_route", OwnerID: 102, RequestedPort: 11950, Manual: true, Protocols: []string{"udp"},
	}); err == nil || !strings.Contains(err.Error(), "UDP") {
		t.Fatalf("expected UDP rejected on TCP-only NAT pool, got: %v", err)
	}
	// Auto allocate must skip SSH 11949 and pick 11950
	alloc, err := r.AllocateIXPorts(repo.IXPortAllocationRequest{
		PoolID: pool.ID, OwnerType: "ix_route", OwnerID: 103, RequestedPort: 0, Protocols: []string{"tcp"},
	})
	if err != nil || alloc.Resource.PublicPort != 11950 {
		t.Fatalf("expected auto allocate 11950 skipping SSH 11949, got alloc=%+v err=%v", alloc, err)
	}
}

func TestRound25OrphanNATFailClosedAndPublicIXAndGZ10001(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "r25_nat.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer r.Close()

	// 1. Orphan ix_port_resource without NAT pool must fail closed (DX3FV-R25-02)
	orphanIX := model.Node{Name: "orphan-nat-ix", Role: repo.NodeRoleIX, Port: "1000-65535", Status: 1}
	if err := r.DB().Create(&orphanIX).Error; err != nil {
		t.Fatalf("create orphanIX: %v", err)
	}
	if err := r.DB().Create(&model.IXPortResource{
		PoolID: 99999, NodeID: orphanIX.ID, PublicPort: 34701, InternalPort: 34701,
		TCPMapped: true, VerificationStatus: "verified",
	}).Error; err != nil {
		t.Fatalf("create orphan res: %v", err)
	}
	if err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), orphanIX.ID, 25000, 0); err == nil || !strings.Contains(err.Error(), "残留") {
		t.Fatalf("expected orphan NAT IX to fail closed, got: %v", err)
	}
	if _, err := r.PickRandomNodePortTx(r.DB(), orphanIX.ID, map[int64]int{}, 0); err == nil {
		t.Fatalf("expected PickRandomNodePortTx on orphan NAT IX to fail closed")
	}

	// 2. Genuine public IX (zero NAT pools and zero NAT resources) works normally
	pubIX := model.Node{Name: "public-ix", Role: repo.NodeRoleIX, Port: "20000-20010", Status: 1}
	if err := r.DB().Create(&pubIX).Error; err != nil {
		t.Fatalf("create pubIX: %v", err)
	}
	picked, err := r.PickRandomNodePortTx(r.DB(), pubIX.ID, map[int64]int{}, 0)
	if err != nil || picked < 20000 || picked > 20010 {
		t.Fatalf("expected public IX port in 20000-20010, got %d err=%v", picked, err)
	}

	// 3. GZ entry node (10001-65535): 9999 and 10000 forbidden, 10001 allowed
	gz := model.Node{Name: "gz1", Role: repo.NodeRoleEntry, Port: "10001-65535", Status: 1}
	if err := r.DB().Create(&gz).Error; err != nil {
		t.Fatalf("create gz: %v", err)
	}
	for _, bad := range []int{9999, 10000} {
		if err := r.CheckForwardPortAvailabilityTx(r.DB(), gz.ID, bad, 0); err == nil {
			t.Fatalf("expected GZ entry port %d rejected, got nil", bad)
		}
	}
	if err := r.CheckForwardPortAvailabilityTx(r.DB(), gz.ID, 10001, 0); err != nil {
		t.Fatalf("expected GZ entry port 10001 allowed, got: %v", err)
	}

	// 4. Explicit low NAT IX (5000-5099) NOT blocked by GZ >10000 rule
	lowIX := model.Node{Name: "low-nat-ix", Role: repo.NodeRoleIX, Port: "5000-5099", Status: 1}
	if err := r.DB().Create(&lowIX).Error; err != nil {
		t.Fatalf("create lowIX: %v", err)
	}
	lowPool := model.IXPortPool{NodeID: lowIX.ID, Name: "low", Kind: repo.IXPoolKindNAT, RangeStart: 5000, RangeEnd: 5005, Status: 1}
	if err := r.DB().Create(&lowPool).Error; err != nil {
		t.Fatalf("create lowPool: %v", err)
	}
	if err := r.DB().Create(&model.IXPortResource{
		PoolID: lowPool.ID, NodeID: lowIX.ID, PublicPort: 5001, InternalPort: 5001,
		TCPMapped: true, VerificationStatus: "verified",
	}).Error; err != nil {
		t.Fatalf("create low res: %v", err)
	}
	lowPicked, err := r.PickRandomNodePortTx(r.DB(), lowIX.ID, map[int64]int{}, 0)
	if err != nil || lowPicked != 5001 {
		t.Fatalf("expected low NAT pick 5001, got %d err=%v", lowPicked, err)
	}
}

func TestRound25QIXLastPortConcurrencyAndSpeedtestProbeRaces(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "r25_conc.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer r.Close()

	h := New(r, "r25-jwt")
	entry := model.Node{Name: "gz2", Role: repo.NodeRoleEntry, ServerIP: "10.0.0.1", Port: "52000-59999", Status: 1}
	qix := model.Node{Name: "QIX", Role: repo.NodeRoleIX, ServerIP: "10.0.0.2", Port: "56661,56665,56667,56668", SpeedtestPort: 56668, Status: 1}
	if err := r.DB().Create(&entry).Error; err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if err := r.DB().Create(&qix).Error; err != nil {
		t.Fatalf("create qix: %v", err)
	}
	pool := model.IXPortPool{NodeID: qix.ID, Name: "qix", Kind: repo.IXPoolKindNAT, RangeStart: 56661, RangeEnd: 56668, Status: 1}
	if err := r.DB().Create(&pool).Error; err != nil {
		t.Fatalf("create pool: %v", err)
	}
	for _, p := range []int{56661, 56665, 56667, 56668} {
		if err := r.DB().Create(&model.IXPortResource{
			PoolID: pool.ID, NodeID: qix.ID, PublicPort: p, InternalPort: p,
			TCPMapped: true, UDPMapped: true, VerificationStatus: "verified",
		}).Error; err != nil {
			t.Fatalf("create qix res %d: %v", p, err)
		}
	}
	// Mark 56661 and 56665 occupied by existing tunnels -> ONLY 56667 is free!
	for idx, p := range []int{56661, 56665} {
		tun := model.Tunnel{Name: fmt.Sprintf("existing-%d", idx), Type: 2, Status: 1, Protocol: "tcp"}
		if err := r.DB().Create(&tun).Error; err != nil {
			t.Fatalf("create tun: %v", err)
		}
		if err := r.DB().Create(&model.ChainTunnel{TunnelID: tun.ID, ChainType: "3", NodeID: qix.ID, Port: sql.NullInt64{Int64: int64(p), Valid: true}, Inx: sql.NullInt64{Int64: 1, Valid: true}}).Error; err != nil {
			t.Fatalf("create ct: %v", err)
		}
	}

	// Race 1: 4 concurrent auto + 1 manual requests all competing for QIX's single free port 56667
	var wg sync.WaitGroup
	var wins int32
	startCh := make(chan struct{})
	for i := 0; i < 5; i++ {
		wg.Add(1)
		isManual := i == 0
		go func(idx int, manual bool) {
			defer wg.Done()
			<-startCh
			tx := r.BeginTx()
			if tx.Error != nil {
				return
			}
			defer tx.Rollback()
			outItem := map[string]interface{}{"nodeId": qix.ID, "protocol": "tcp"}
			if manual {
				outItem["port"] = 56667
			}
			req := map[string]interface{}{
				"inNodeId":  []interface{}{map[string]interface{}{"nodeId": entry.ID, "protocol": "tcp"}},
				"outNodeId": []interface{}{outItem},
			}
			st, perr := h.prepareTunnelCreateState(tx, req, 2, 0)
			if perr != nil {
				return
			}
			if len(st.OutNodes) != 1 || st.OutNodes[0].Port != 56667 {
				t.Errorf("unexpected allocated port: %+v", st.OutNodes)
				return
			}
			tun := model.Tunnel{Name: fmt.Sprintf("race-%d", idx), Type: 2, Status: 1, Protocol: "tcp"}
			if err := tx.Create(&tun).Error; err != nil {
				return
			}
			if err := tx.Create(&model.ChainTunnel{TunnelID: tun.ID, ChainType: "3", NodeID: qix.ID, Port: sql.NullInt64{Int64: 56667, Valid: true}, Inx: sql.NullInt64{Int64: 1, Valid: true}}).Error; err != nil {
				return
			}
			if err := tx.Commit().Error; err == nil {
				atomic.AddInt32(&wins, 1)
			}
		}(i, isManual)
	}
	close(startCh)
	wg.Wait()
	if wins != 1 {
		t.Fatalf("expected strictly 1 winner for QIX last port 56667 across 5 concurrent callers, got %d", wins)
	}

	// Race 2: ConfigureNodeSpeedtestPort PortProbe outside lock while another tx grabs the port mid-probe
	qix2 := model.Node{Name: "QIX2", Role: repo.NodeRoleIX, ServerIP: "10.0.0.3", Port: "56667", Status: 1}
	if err := r.DB().Create(&qix2).Error; err != nil {
		t.Fatalf("create qix2: %v", err)
	}
	p2 := model.IXPortPool{NodeID: qix2.ID, Name: "qix2", Kind: repo.IXPoolKindNAT, RangeStart: 56667, RangeEnd: 56667, Status: 1}
	if err := r.DB().Create(&p2).Error; err != nil {
		t.Fatalf("create p2: %v", err)
	}
	if err := r.DB().Create(&model.IXPortResource{
		PoolID: p2.ID, NodeID: qix2.ID, PublicPort: 56667, InternalPort: 56667,
		TCPMapped: true, VerificationStatus: "verified",
	}).Error; err != nil {
		t.Fatalf("create p2 res: %v", err)
	}
	_, stErr := r.ConfigureNodeSpeedtestPort(qix2.ID, "auto", 0, func(ports []int) (map[int]bool, error) {
		// Simulate concurrent tunnel claiming 56667 while PortProbe is in flight!
		tun := model.Tunnel{Name: "mid-probe-grab", Type: 2, Status: 1, Protocol: "tcp"}
		if err := r.DB().Create(&tun).Error; err != nil {
			return nil, err
		}
		if err := r.DB().Create(&model.ChainTunnel{TunnelID: tun.ID, ChainType: "3", NodeID: qix2.ID, Port: sql.NullInt64{Int64: 56667, Valid: true}, Inx: sql.NullInt64{Int64: 1, Valid: true}}).Error; err != nil {
			return nil, err
		}
		return map[int]bool{}, nil
	})
	if stErr == nil {
		t.Fatalf("expected ConfigureNodeSpeedtestPort to reject when port 56667 was claimed during PortProbe")
	}

	// Race 3: NAT pool disabled during PortProbe must reject inside re-verify write tx
	qix3 := model.Node{Name: "QIX3", Role: repo.NodeRoleIX, ServerIP: "10.0.0.4", Port: "1000-65535", Status: 1}
	if err := r.DB().Create(&qix3).Error; err != nil {
		t.Fatalf("create qix3: %v", err)
	}
	p3 := model.IXPortPool{NodeID: qix3.ID, Name: "qix3", Kind: repo.IXPoolKindNAT, RangeStart: 56668, RangeEnd: 56668, Status: 1}
	if err := r.DB().Create(&p3).Error; err != nil {
		t.Fatalf("create p3: %v", err)
	}
	if err := r.DB().Create(&model.IXPortResource{
		PoolID: p3.ID, NodeID: qix3.ID, PublicPort: 56668, InternalPort: 56668,
		TCPMapped: true, VerificationStatus: "verified",
	}).Error; err != nil {
		t.Fatalf("create p3 res: %v", err)
	}
	_, stErr3 := r.ConfigureNodeSpeedtestPort(qix3.ID, "auto", 0, func(ports []int) (map[int]bool, error) {
		if err := r.DB().Model(&model.IXPortPool{}).Where("id = ?", p3.ID).Update("status", 0).Error; err != nil {
			return nil, err
		}
		return map[int]bool{}, nil
	})
	if stErr3 == nil {
		t.Fatalf("expected ConfigureNodeSpeedtestPort to reject when NAT pool was disabled during PortProbe")
	}
}

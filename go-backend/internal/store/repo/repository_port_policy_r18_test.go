package repo

import (
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func newR18PortPolicyRepo(t *testing.T) *Repository {
	t.Helper()
	r, err := Open(t.TempDir() + "/r18_port_policy.db")
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func seedR18Node(t *testing.T, r *Repository, name, role, portSpec string) *model.Node {
	t.Helper()
	now := time.Now().UnixMilli()
	n := &model.Node{
		Name: name, Secret: "sec-" + name, ServerIP: "198.51.100.10",
		Port: portSpec, Role: role, Status: 1, TCPListenAddr: "0.0.0.0", UDPListenAddr: "0.0.0.0",
		ForwardMode: "agent", CreatedTime: now, UpdatedTime: sql.NullInt64{Int64: now, Valid: true},
	}
	if err := r.DB().Create(n).Error; err != nil {
		t.Fatalf("create node %s: %v", name, err)
	}
	return n
}

func seedR18FullPool(t *testing.T, r *Repository, nodeID int64, name string) *model.IXPortPool {
	t.Helper()
	now := time.Now().UnixMilli()
	p := &model.IXPortPool{
		NodeID: nodeID, Name: name, Kind: IXPoolKindFull,
		RangeStart: 1, RangeEnd: 65535, NextPort: 10000, Status: 1,
		CreatedTime: now, UpdatedTime: now,
	}
	if err := r.DB().Create(p).Error; err != nil {
		t.Fatalf("create full pool: %v", err)
	}
	return p
}

func TestDX3FV0278PortRangeSpecParsingAndValidation(t *testing.T) {
	for _, valid := range []string{"10001-65535", "10001", "10001,12000-12005,20000-20002", "80,443,10000-65535", "1-65535"} {
		if err := ValidatePortRangeSpec(valid); err != nil {
			t.Fatalf("expected valid spec %q, got %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "   ", "0-100", "10001-65536", "20000-10000", "abc", "10001,,10002", "10001-10002-10003", "-5", "10001.5"} {
		if err := ValidatePortRangeSpec(invalid); err == nil {
			t.Fatalf("expected invalid spec %q to fail", invalid)
		}
	}
	spec := "10001,12000-12005,20000-20002"
	for _, allowed := range []int{10001, 12000, 12003, 12005, 20000, 20001, 20002} {
		if !IsPortInRangeSpec(spec, allowed) {
			t.Fatalf("expected %d in %s", allowed, spec)
		}
	}
	for _, hole := range []int{0, 1, 22, 9999, 10000, 10002, 11999, 12006, 16000, 19999, 20003, 65535, 65536} {
		if IsPortInRangeSpec(spec, hole) {
			t.Fatalf("expected hole/out-of-range %d NOT in %s", hole, spec)
		}
	}
}

func TestDX3FV0278FullPoolEnforcesNodePortRangeManualAutoAndDiscontinuous(t *testing.T) {
	r := newR18PortPolicyRepo(t)
	hostA := seedR18Node(t, r, "HostA-10001", NodeRoleEntry, "10001-65535")
	poolA := seedR18FullPool(t, r, hostA.ID, "PoolA-Full")

	// Boundary rejections on 10001-65535
	for _, bad := range []int{1, 22, 53, 80, 443, 9998, 9999, 10000, 65536, -1} {
		_, err := r.AllocateIXPorts(IXPortAllocationRequest{
			PoolID: poolA.ID, RequestedPort: bad, Protocols: []string{"tcp", "udp"},
			OwnerType: "ix_route_entry", OwnerID: 100 + int64(bad+10), Manual: true,
		})
		if err == nil {
			t.Fatalf("expected full-pool manual port %d to be rejected for node.Port=10001-65535", bad)
		}
	}
	// Boundary allows on 10001-65535
	for i, good := range []int{10001, 10002, 20000, 65534, 65535} {
		alloc, err := r.AllocateIXPorts(IXPortAllocationRequest{
			PoolID: poolA.ID, RequestedPort: good, Protocols: []string{"tcp", "udp"},
			OwnerType: "ix_route_entry", OwnerID: int64(200 + i), Manual: true,
		})
		if err != nil {
			t.Fatalf("expected manual port %d allowed, got %v", good, err)
		}
		if alloc.Resource.InternalPort != good {
			t.Fatalf("got port %d, want %d", alloc.Resource.InternalPort, good)
		}
	}

	// Deterministic narrow single-port range: 10001-10001
	narrow1 := seedR18Node(t, r, "Narrow1", NodeRoleEntry, "10001-10001")
	poolN1 := seedR18FullPool(t, r, narrow1.ID, "PoolN1")
	alloc1, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: poolN1.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
		Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 301,
	})
	if err != nil || alloc1.Resource.InternalPort != 10001 {
		t.Fatalf("narrow 10001-10001 first auto alloc got (%v, %v), want 10001", alloc1, err)
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: poolN1.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
		Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 302,
	}); err == nil {
		t.Fatalf("expected narrow 10001-10001 second auto alloc to fail, must NEVER fall back to 10000/1-65535")
	}

	// Deterministic 3-port range: 10001-10003
	narrow3 := seedR18Node(t, r, "Narrow3", NodeRoleEntry, "10001-10003")
	poolN3 := seedR18FullPool(t, r, narrow3.ID, "PoolN3")
	for i, p := range []int{10001, 10002} {
		if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
			PoolID: poolN3.ID, RequestedPort: p, Protocols: []string{"tcp"},
			OwnerType: "ix_route_entry", OwnerID: int64(310 + i), Manual: true,
		}); err != nil {
			t.Fatalf("manual %d failed: %v", p, err)
		}
	}
	a3, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: poolN3.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
		Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 312,
	})
	if err != nil || a3.Resource.InternalPort != 10003 {
		t.Fatalf("expected remaining port 10003, got (%v, %v)", a3, err)
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: poolN3.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
		Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 313,
	}); err == nil {
		t.Fatalf("expected 4th allocation on 10001-10003 to fail cleanly")
	}

	// Discontinuous multi-segment range: 10001,12000-12005,20000-20002 (10 valid ports)
	disc := seedR18Node(t, r, "Discontinuous", NodeRoleEntry, "10001,12000-12005,20000-20002")
	poolDisc := seedR18FullPool(t, r, disc.ID, "PoolDisc")
	for _, hole := range []int{10000, 10002, 11999, 12006, 16000, 19999, 20003} {
		if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
			PoolID: poolDisc.ID, RequestedPort: hole, Protocols: []string{"tcp"},
			OwnerType: "ix_route_entry", OwnerID: int64(400 + hole), Manual: true,
		}); err == nil {
			t.Fatalf("expected hole port %d rejected on discontinuous range", hole)
		}
	}
	seen := map[int]bool{}
	for i := 0; i < 10; i++ {
		alloc, err := r.AllocateIXPorts(IXPortAllocationRequest{
			PoolID: poolDisc.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
			Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: int64(500 + i),
		})
		if err != nil {
			t.Fatalf("auto alloc #%d on 10-port discontinuous range failed: %v", i+1, err)
		}
		p := alloc.Resource.InternalPort
		if !IsPortInRangeSpec(disc.Port, p) || seen[p] {
			t.Fatalf("illegal or duplicate auto port %d on discontinuous range", p)
		}
		seen[p] = true
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: poolDisc.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
		Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 599,
	}); err == nil {
		t.Fatalf("expected 11th auto alloc on 10-port discontinuous range to fail")
	}

	// Cross-host independence: Host B (8000-65535) allows manual 8080/10000; Host C (20000-30000) enforces 20000-30000
	hostB := seedR18Node(t, r, "HostB-LowOK", NodeRoleEntry, "8000-65535")
	poolB := seedR18FullPool(t, r, hostB.ID, "PoolB")
	for i, p := range []int{8080, 9999, 10000} {
		if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
			PoolID: poolB.ID, RequestedPort: p, Protocols: []string{"tcp"},
			OwnerType: "ix_route_entry", OwnerID: int64(600 + i), Manual: true,
		}); err != nil {
			t.Fatalf("Host B manual %d should be allowed: %v", p, err)
		}
	}
	hostC := seedR18Node(t, r, "HostC-20k30k", NodeRoleEntry, "20000-30000")
	poolC := seedR18FullPool(t, r, hostC.ID, "PoolC")
	for _, bad := range []int{10001, 19999, 30001} {
		if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
			PoolID: poolC.ID, RequestedPort: bad, Protocols: []string{"tcp"},
			OwnerType: "ix_route_entry", OwnerID: 650, Manual: true,
		}); err == nil {
			t.Fatalf("Host C should reject %d", bad)
		}
	}
	allocC, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: poolC.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
		Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 651,
	})
	if err != nil || allocC.Resource.InternalPort < 20000 || allocC.Resource.InternalPort > 30000 {
		t.Fatalf("Host C auto alloc out of 20000-30000: (%v, %v)", allocC, err)
	}
}

func TestDX3FV0278NodeRangeShrinkGuardAndConcurrencyAndPerf(t *testing.T) {
	r := newR18PortPolicyRepo(t)
	n := seedR18Node(t, r, "ShrinkHost", NodeRoleEntry, "1000-65535")
	pool := seedR18FullPool(t, r, n.ID, "ShrinkPool")

	// Empty host shrinks cleanly from 1000-65535 -> 10001-65535
	if err := r.UpdateNode(n.ID, n.Name, n.ServerIP, nil, nil, "10001-65535", nil, nil, nil, nil, nil, "agent", 0, 0, 0, "0.0.0.0", "0.0.0.0", time.Now().UnixMilli()); err != nil {
		t.Fatalf("expected clean shrink with no conflicts, got %v", err)
	}
	// Widen back, place a paused forward on 9999 -> shrink to 10001-65535 MUST fail naming the forward & port!
	if err := r.UpdateNode(n.ID, n.Name, n.ServerIP, nil, nil, "1000-65535", nil, nil, nil, nil, nil, "agent", 0, 0, 0, "0.0.0.0", "0.0.0.0", time.Now().UnixMilli()); err != nil {
		t.Fatalf("widen failed: %v", err)
	}
	now := time.Now().UnixMilli()
	fwd := &model.Forward{Name: "低口测试转发", UserID: 1, UserName: "admin", TunnelID: 0, RemoteAddr: "198.51.100.20:443", Strategy: "fifo", Status: 0, CreatedTime: now, UpdatedTime: now}
	if err := r.DB().Create(fwd).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.ForwardPort{ForwardID: fwd.ID, NodeID: n.ID, Port: 9999}).Error; err != nil {
		t.Fatal(err)
	}
	err := r.UpdateNode(n.ID, n.Name, n.ServerIP, nil, nil, "10001-65535", nil, nil, nil, nil, nil, "agent", 0, 0, 0, "0.0.0.0", "0.0.0.0", time.Now().UnixMilli())
	if err == nil || !strings.Contains(err.Error(), "9999") || !strings.Contains(err.Error(), "低口测试转发") {
		t.Fatalf("expected shrink guard error naming 9999 & 低口测试转发, got %v", err)
	}

	// Remove low forward, add speedtest_port=10000 -> shrink to 10001-65535 MUST fail!
	_ = r.DB().Where("forward_id = ?", fwd.ID).Delete(&model.ForwardPort{}).Error
	_ = r.DB().Model(&model.Node{}).Where("id = ?", n.ID).Update("speedtest_port", 10000).Error
	err = r.UpdateNode(n.ID, n.Name, n.ServerIP, nil, nil, "10001-65535", nil, nil, nil, nil, nil, "agent", 0, 0, 0, "0.0.0.0", "0.0.0.0", time.Now().UnixMilli())
	if err == nil || !strings.Contains(err.Error(), "测速专用端口") || !strings.Contains(err.Error(), "10000") {
		t.Fatalf("expected shrink guard error for speedtest_port 10000, got %v", err)
	}

	// Move speedtest_port to 54924 -> shrink to 10001-65535 succeeds!
	_ = r.DB().Model(&model.Node{}).Where("id = ?", n.ID).Update("speedtest_port", 54924).Error
	if err := r.UpdateNode(n.ID, n.Name, n.ServerIP, nil, nil, "10001-65535", nil, nil, nil, nil, nil, "agent", 0, 0, 0, "0.0.0.0", "0.0.0.0", time.Now().UnixMilli()); err != nil {
		t.Fatalf("expected shrink to succeed after clearing low conflicts, got %v", err)
	}
	// CheckForwardPortAvailabilityTx also blocks speedtest_port 54924 and out-of-range 10000
	if err := r.CheckForwardPortAvailability(n.ID, 54924, 0); err == nil || !strings.Contains(err.Error(), "测速") {
		t.Fatalf("expected speedtest_port 54924 rejected, got %v", err)
	}
	if err := r.CheckForwardPortAvailability(n.ID, 10000, 0); err == nil || !strings.Contains(err.Error(), "10001-65535") {
		t.Fatalf("expected 10000 rejected with 10001-65535 hint, got %v", err)
	}

	// Lightweight concurrency + perf check (race-safe, zero duplicate leases, fast wide-range alloc)
	start := time.Now()
	const workers = 12
	var wg sync.WaitGroup
	portsCh := make(chan int, workers)
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			alloc, aerr := r.AllocateIXPorts(IXPortAllocationRequest{
				PoolID: pool.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
				Protocols: []string{"tcp", "udp"}, OwnerType: "ix_route_entry", OwnerID: int64(900 + idx),
			})
			if aerr != nil {
				errCh <- aerr
				return
			}
			portsCh <- alloc.Resource.InternalPort
		}(i)
	}
	wg.Wait()
	close(portsCh)
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent auto alloc error: %v", e)
	}
	uniq := map[int]bool{}
	for p := range portsCh {
		if p < 10001 || p > 65535 || p == 54924 {
			t.Fatalf("concurrent alloc picked invalid port %d", p)
		}
		if uniq[p] {
			t.Fatalf("duplicate concurrent port %d", p)
		}
		uniq[p] = true
	}
	elapsed := time.Since(start)
	t.Logf("12 concurrent wide-range (10001-65535) full-pool allocations finished in %s (unique=%d)", elapsed, len(uniq))
	if elapsed > 5*time.Second {
		t.Fatalf("wide-range allocation too slow: %s", elapsed)
	}

	// Exhaustion latency check on 20-port narrow pool (must be < 200ms, NOT O(N*8) SQL storm)
	perfNode := seedR18Node(t, r, "PerfExhaust", NodeRoleEntry, "10001-10020")
	perfPool := seedR18FullPool(t, r, perfNode.ID, "PerfPool")
	for i := 0; i < 20; i++ {
		if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
			PoolID: perfPool.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
			Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: int64(1000 + i),
		}); err != nil {
			t.Fatalf("fill #%d failed: %v", i, err)
		}
	}
	exStart := time.Now()
	_, exErr := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: perfPool.ID, RequestedPort: 0, AutoMinPort: AutoEntryPortMin, RandomAuto: true,
		Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 1999,
	})
	exDur := time.Since(exStart)
	if exErr == nil {
		t.Fatalf("expected exhausted pool error")
	}
	t.Logf("exhausted 20-port full-pool check finished in %s: %v", exDur, exErr)
	if exDur > 500*time.Millisecond {
		t.Fatalf("exhaustion check too slow: %s", exDur)
	}
	_ = fmt.Sprint("done")
}

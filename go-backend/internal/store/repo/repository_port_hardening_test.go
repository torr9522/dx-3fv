package repo

import (
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0156_PortAllocationHardening(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "dx3fv-0156.db")
	r, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer r.Close()

	now := time.Now().UnixMilli()
	node := &model.Node{
		Name:   "gz2-test",
		Secret: "sec-gz2",
		ServerIP: "10.0.0.1",
		Port:   "1-65535",
		Status: 1,
	}
	if err := r.DB().Create(node).Error; err != nil {
		t.Fatalf("create entry node: %v", err)
	}
	natNode := &model.Node{
		Name:   "qhix2-nat",
		Secret: "sec-nat",
		ServerIP: "10.0.0.2",
		Port:   "38000-38010",
		Status: 1,
	}
	if err := r.DB().Create(natNode).Error; err != nil {
		t.Fatalf("create nat node: %v", err)
	}

	fullPool := &model.IXPortPool{NodeID: node.ID, Name: "gz2-full", Kind: IXPoolKindFull, RangeStart: 1, RangeEnd: 65535, Status: 1}
	if err := r.CreateIXPortPool(fullPool); err != nil {
		t.Fatalf("create full pool: %v", err)
	}
	natPool := &model.IXPortPool{NodeID: natNode.ID, Name: "qhix2-nat", Kind: IXPoolKindNAT, RangeStart: 38000, RangeEnd: 38005, Status: 1}
	if err := r.CreateIXPortPool(natPool); err != nil {
		t.Fatalf("create nat pool: %v", err)
	}

	// 38000 SSH excluded; 38001 TCP+UDP verified; 38002 TCP-only verified; 38003 unverified; 38004-38005 TCP+UDP verified
	resources := []*model.IXPortResource{
		{PoolID: natPool.ID, NodeID: natNode.ID, PublicPort: 38000, InternalPort: 38000, TCPMapped: true, UDPMapped: true, Excluded: true, ReservedReason: "SSH", VerificationStatus: "verified"},
		{PoolID: natPool.ID, NodeID: natNode.ID, PublicPort: 38001, InternalPort: 38001, TCPMapped: true, UDPMapped: true, VerificationStatus: "verified"},
		{PoolID: natPool.ID, NodeID: natNode.ID, PublicPort: 38002, InternalPort: 38002, TCPMapped: true, UDPMapped: false, VerificationStatus: "verified"},
		{PoolID: natPool.ID, NodeID: natNode.ID, PublicPort: 38003, InternalPort: 38003, TCPMapped: true, UDPMapped: true, VerificationStatus: "unverified"},
		{PoolID: natPool.ID, NodeID: natNode.ID, PublicPort: 38004, InternalPort: 38004, TCPMapped: true, UDPMapped: true, VerificationStatus: "verified"},
		{PoolID: natPool.ID, NodeID: natNode.ID, PublicPort: 38005, InternalPort: 38005, TCPMapped: true, UDPMapped: true, VerificationStatus: "verified"},
	}
	for _, res := range resources {
		if err := r.SaveIXPortResource(res); err != nil {
			t.Fatalf("save nat resource %d: %v", res.PublicPort, err)
		}
	}

	// 1. SSH port 22 rejected for direct forward & full pool
	if err := r.CheckForwardPortAvailability(node.ID, 22, 0); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatalf("expected SSH error on port 22, got %v", err)
	}
	if _, err := r.CreateDirectForwardTx(1, "admin", "ssh-try", "tcp", "1.1.1.1:80", "fifo", now, 1, node.ID, 22, "", nil, 0, 0, nil, 0, 0, 0, false); err == nil {
		t.Fatalf("expected manual direct forward on port 22 to fail")
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: fullPool.ID, RequestedPort: 22, Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 1, Manual: true}); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatalf("expected SSH error on full pool port 22, got %v", err)
	}

	// 2. Excluded NAT port 38000 rejected for BOTH direct forward AND IX pool (never auto-substituted)
	if err := r.CheckForwardPortAvailability(natNode.ID, 38000, 0); err == nil || !strings.Contains(err.Error(), "保留或排除") {
		t.Fatalf("expected excluded error on 38000, got %v", err)
	}
	if _, err := r.CreateDirectForwardTx(1, "admin", "nat-ssh", "tcp", "1.1.1.1:80", "fifo", now, 2, natNode.ID, 38000, "", nil, 0, 0, nil, 0, 0, 0, false); err == nil {
		t.Fatalf("expected manual direct forward on excluded 38000 to fail")
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: natPool.ID, RequestedPort: 38000, Protocols: []string{"tcp"}, OwnerType: "ix_route_ix", OwnerID: 1, Manual: true}); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatalf("expected excluded SSH error on NAT 38000, got %v", err)
	}

	// 3. NAT manual port out-of-range, unverified, protocol mismatch -> clear error, no substitution
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: natPool.ID, RequestedPort: 38099, Protocols: []string{"tcp"}, OwnerType: "ix_route_ix", OwnerID: 2, Manual: true}); err == nil || !strings.Contains(err.Error(), "超出") {
		t.Fatalf("expected out-of-range error on 38099, got %v", err)
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: natPool.ID, RequestedPort: 38003, Protocols: []string{"tcp"}, OwnerType: "ix_route_ix", OwnerID: 3, Manual: true}); err == nil || !strings.Contains(err.Error(), "校验") {
		t.Fatalf("expected unverified error on 38003, got %v", err)
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: natPool.ID, RequestedPort: 38002, Protocols: []string{"tcp", "udp"}, OwnerType: "ix_route_ix", OwnerID: 4, Manual: true}); err == nil || !strings.Contains(err.Error(), "UDP") {
		t.Fatalf("expected UDP mismatch error on 38002, got %v", err)
	}

	// 4. pending_release lease MUST block re-allocation in BOTH AllocateIXPorts AND CheckForwardPortAvailability/CreateDirectForwardTx
	alloc1, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: fullPool.ID, RequestedPort: 45100, Protocols: []string{"tcp", "udp"}, OwnerType: "ix_route_entry", OwnerID: 10, Manual: true})
	if err != nil || alloc1.Resource.InternalPort != 45100 {
		t.Fatalf("allocate 45100: %v", err)
	}
	if err := r.RequestIXPortLeaseRelease("ix_route_entry", 10); err != nil {
		t.Fatalf("request release: %v", err)
	}
	if err := r.CheckForwardPortAvailability(node.ID, 45100, 0); err == nil || !strings.Contains(err.Error(), "租约") {
		t.Fatalf("expected pending_release lease conflict on forward check, got %v", err)
	}
	if _, err := r.CreateDirectForwardTx(1, "admin", "collide-pending-release", "tcp", "1.1.1.1:80", "fifo", now, 3, node.ID, 45100, "", nil, 0, 0, nil, 0, 0, 0, false); err == nil {
		t.Fatalf("expected direct forward on pending_release port 45100 to fail")
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: fullPool.ID, RequestedPort: 45100, Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 11, Manual: true}); err == nil {
		t.Fatalf("expected IX allocation on pending_release port 45100 to fail")
	}
	// Complete release -> port becomes available again!
	if err := r.CompleteIXPortLeaseRelease("ix_route_entry", 10); err != nil {
		t.Fatalf("complete release: %v", err)
	}
	if err := r.CheckForwardPortAvailability(node.ID, 45100, 0); err != nil {
		t.Fatalf("expected 45100 available after complete release, got %v", err)
	}

	// 5. TunnelRuntimeCleanup and PeerShareRuntime(release_pending=1) block AllocateIXPorts
	if err := r.DB().Create(&model.TunnelRuntimeCleanup{TunnelID: 99, NodeID: node.ID, Kind: "service", Port: 45200}).Error; err != nil {
		t.Fatalf("insert pending cleanup: %v", err)
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: fullPool.ID, RequestedPort: 45200, Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 12, Manual: true}); err == nil {
		t.Fatalf("expected pending cleanup port 45200 to block AllocateIXPorts")
	}
	if err := r.DB().Create(&model.PeerShareRuntime{ShareID: 1, NodeID: node.ID, Role: "forward", ResourceKey: "test-45201", Port: 45201, Status: 0, ReleasePending: 1, CreatedTime: now, UpdatedTime: now}).Error; err != nil {
		t.Fatalf("insert peer share runtime: %v", err)
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: fullPool.ID, RequestedPort: 45201, Protocols: []string{"tcp"}, OwnerType: "ix_route_entry", OwnerID: 13, Manual: true}); err == nil {
		t.Fatalf("expected release_pending PeerShareRuntime 45201 to block AllocateIXPorts")
	}
	if err := r.CheckForwardPortAvailability(node.ID, 45201, 0); err == nil {
		t.Fatalf("expected release_pending PeerShareRuntime 45201 to block CheckForwardPortAvailability")
	}

	// 6. ChainTunnel blocks CheckForwardPortAvailability
	if err := r.DB().Create(&model.ChainTunnel{TunnelID: 55, ChainType: "2", NodeID: node.ID, Port: sql.NullInt64{Int64: 45202, Valid: true}}).Error; err != nil {
		t.Fatalf("insert chain tunnel: %v", err)
	}
	if err := r.CheckForwardPortAvailability(node.ID, 45202, 0); err == nil || !strings.Contains(err.Error(), "隧道") {
		t.Fatalf("expected chain tunnel conflict on 45202, got %v", err)
	}

	// 7. Concurrent NAT auto-allocation on SQLite (3 valid TCP+UDP ports: 38001, 38004, 38005; launch 6 goroutines)
	var wg sync.WaitGroup
	var mu sync.Mutex
	gotPorts := map[int]int{}
	errCount := 0
	for i := 0; i < 6; i++ {
		wg.Add(1)
		ownerID := int64(100 + i)
		go func() {
			defer wg.Done()
			alloc, allocErr := r.AllocateIXPorts(IXPortAllocationRequest{
				PoolID:    natPool.ID,
				Protocols: []string{"tcp", "udp"},
				OwnerType: "ix_route_ix",
				OwnerID:   ownerID,
			})
			mu.Lock()
			defer mu.Unlock()
			if allocErr != nil {
				errCount++
				return
			}
			gotPorts[alloc.Resource.PublicPort]++
		}()
	}
	wg.Wait()
	if len(gotPorts) != 3 {
		t.Fatalf("expected exactly 3 unique allocated NAT ports, got %v (errs=%d)", gotPorts, errCount)
	}
	for port, cnt := range gotPorts {
		if cnt != 1 {
			t.Fatalf("duplicate allocation on NAT port %d: count=%d", port, cnt)
		}
		if port != 38001 && port != 38004 && port != 38005 {
			t.Fatalf("unexpected NAT port allocated: %d", port)
		}
	}
	if errCount != 3 {
		t.Fatalf("expected exactly 3 exhaustion errors after pool full, got %d", errCount)
	}
}

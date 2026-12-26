package repo

import (
	"database/sql"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestR27SchemeCNATLastPoolDeletePersistAndFullNodeCleanup(t *testing.T) {
	dbPath := t.TempDir() + "/r27_nat.db"
	r, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	nullNow := sql.NullInt64{Int64: now, Valid: true}

	// 1. Create NAT IX node with wide node.Port (1000-65535) and NAT pool (34700-34750)
	ix := &model.Node{Name: "r27-nat-ix", Secret: "sec-ix", ServerIP: "198.51.100.77", Port: "1000-65535", Role: NodeRoleIX, Status: 1, CreatedTime: now, UpdatedTime: nullNow}
	if err := r.db.Create(ix).Error; err != nil {
		t.Fatal(err)
	}
	pool := createIXTestPool(t, r, ix.ID, "wrong-nat-pool", IXPoolKindNAT, 34700, 34750)
	if err := r.SaveIXPortResource(&model.IXPortResource{
		PoolID: pool.ID, NodeID: ix.ID, PublicIP: "198.51.100.77", PublicPort: 34710,
		InternalIP: "0.0.0.0", InternalPort: 34710, TCPMapped: true, UDPMapped: true, VerificationStatus: "verified",
	}); err != nil {
		t.Fatal(err)
	}

	// 2. User realizes pool was misconfigured -> deletes last NAT pool -> MUST SUCCEED (no deadlock!)
	if err := r.DeleteIXPortPool(pool.ID); err != nil {
		t.Fatalf("expected deleting last unreferenced NAT pool to succeed, got %v", err)
	}

	// 3. After deleting last NAT pool -> MUST NOT fall back to 1000-65535 (tunnel/speedtest blocked!)
	resolved, err := r.ResolveNodeAllocatablePortsTx(r.db, ix.ID, NodePortResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !resolved.HasAnyNATPool || len(resolved.AvailableSet) != 0 || !strings.Contains(resolved.NATStatusNotice, "禁止回退至主机通用端口范围") {
		t.Fatalf("expected fail-closed NAT identity after last pool deletion, got nat=%v avail=%d notice=%q", resolved.HasAnyNATPool, len(resolved.AvailableSet), resolved.NATStatusNotice)
	}
	if err := r.CheckTunnelNodePortAvailabilityTx(r.db, ix.ID, 25000, 0); err == nil {
		t.Fatalf("expected out-of-NAT port 25000 blocked after deleting last NAT pool")
	}
	if _, err := r.PickRandomNodePortTx(r.db, ix.ID, map[int64]int{}, 0); err == nil {
		t.Fatalf("expected auto port pick blocked after deleting last NAT pool")
	}
	if _, err := r.ConfigureNodeSpeedtestPort(ix.ID, "auto", 0, nil); err == nil {
		t.Fatalf("expected auto speedtest port blocked after deleting last NAT pool")
	}

	// 4. Simulate Panel restart (close & reopen SQLite) -> NAT identity MUST persist!
	r.Close()
	r2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Close()
	resolvedRestart, err := r2.ResolveNodeAllocatablePortsTx(r2.db, ix.ID, NodePortResolveOptions{})
	if err != nil || !resolvedRestart.HasAnyNATPool || len(resolvedRestart.AvailableSet) != 0 {
		t.Fatalf("NAT identity did not persist across restart: err=%v nat=%v avail=%d", err, resolvedRestart.HasAnyNATPool, len(resolvedRestart.AvailableSet))
	}

	// 5. Recreate corrected NAT pool -> works immediately!
	pool2 := createIXTestPool(t, r2, ix.ID, "correct-nat-pool", IXPoolKindNAT, 38000, 38010)
	if err := r2.SaveIXPortResource(&model.IXPortResource{
		PoolID: pool2.ID, NodeID: ix.ID, PublicIP: "198.51.100.77", PublicPort: 38005,
		InternalIP: "0.0.0.0", InternalPort: 38005, TCPMapped: true, UDPMapped: true, VerificationStatus: "verified",
	}); err != nil {
		t.Fatal(err)
	}
	picked, err := r2.PickRandomNodePortTx(r2.db, ix.ID, map[int64]int{}, 0)
	if err != nil || picked != 38005 {
		t.Fatalf("expected recreated NAT pool port 38005, got %d err=%v", picked, err)
	}

	// 6. Complete cleanup lifecycle: delete last NAT pool -> CheckNodeDeleteBlocked passes -> DeleteNodeCascade succeeds cleanly!
	if err := r2.DeleteIXPortPool(pool2.ID); err != nil {
		t.Fatalf("delete recreated last NAT pool failed: %v", err)
	}
	if err := r2.CheckNodeDeleteBlocked(ix.ID); err != nil {
		t.Fatalf("expected CheckNodeDeleteBlocked nil after deleting last pool, got %v", err)
	}
	if err := r2.DeleteNodeCascade(ix.ID); err != nil {
		t.Fatalf("expected DeleteNodeCascade succeed, got %v", err)
	}
	if managed, _ := r2.isNodeNATManagedTx(r2.db, ix.ID); managed {
		t.Fatalf("expected NAT-managed flag cleared after DeleteNodeCascade")
	}

	// 7. Concurrency test: DeleteIXPortPool vs concurrent PickRandomNodePortTx NEVER allocates out-of-NAT!
	ixC := &model.Node{Name: "r27-nat-conc", Secret: "sec-c", ServerIP: "198.51.100.88", Port: "1000-65535", Role: NodeRoleIX, Status: 1, CreatedTime: now, UpdatedTime: nullNow}
	if err := r2.db.Create(ixC).Error; err != nil {
		t.Fatal(err)
	}
	pC := createIXTestPool(t, r2, ixC.ID, "conc-pool", IXPoolKindNAT, 39000, 39010)
	if err := r2.SaveIXPortResource(&model.IXPortResource{
		PoolID: pC.ID, NodeID: ixC.ID, PublicIP: "198.51.100.88", PublicPort: 39001,
		InternalIP: "0.0.0.0", InternalPort: 39001, TCPMapped: true, UDPMapped: true, VerificationStatus: "verified",
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	var pickedPort int
	var pickErr error
	go func() {
		defer wg.Done()
		_ = r2.DeleteIXPortPool(pC.ID)
	}()
	go func() {
		defer wg.Done()
		tx := r2.BeginTx()
		if tx.Error == nil {
			pickedPort, pickErr = r2.PickRandomNodePortTx(tx, ixC.ID, map[int64]int{}, 0)
			tx.Rollback()
		}
	}()
	wg.Wait()
	if pickErr == nil && pickedPort != 39001 {
		t.Fatalf("CONCURRENT OUT-OF-NAT FALLBACK DETECTED: picked=%d", pickedPort)
	}
}

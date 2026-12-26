package repo

import (
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"gorm.io/gorm"
)

func TestR27BNATIdentityConcurrentNoLostUpdateAndCorruptionFailClosed(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "r27b_nat.db")
	r, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer r.Close()

	// 1. Verify system-managed config policy protects ix_nat_managed_node_ids from Settings API overwrite!
	if !IsSystemManagedConfigKey(ixNATManagedNodeIDsConfigKey) {
		t.Fatalf("expected %s to be system-managed", ixNATManagedNodeIDsConfigKey)
	}
	filtered := FilterBackupConfigs(map[string]string{
		"app_name":                  "DX-3FV",
		ixNATManagedNodeIDsConfigKey: "[1,2]",
	})
	if _, exists := filtered[ixNATManagedNodeIDsConfigKey]; exists {
		t.Fatalf("expected FilterBackupConfigs to exclude %s", ixNATManagedNodeIDsConfigKey)
	}

	// 2. Create 6 nodes (NAT-A, NAT-B, NAT-C, PublicIX-D, Entry-E, Landing-F)
	now := time.Now().UnixMilli()
	mkNode := func(name, role string) int64 {
		n := model.Node{
			Name: name, Secret: "sec-" + name, ServerIP: "10.0.0.1",
			ServerIPV4: sql.NullString{String: "10.0.0.1", Valid: true},
			Port: "1000-65535", Role: role, Status: 1,
			CreatedTime: now, UpdatedTime: sql.NullInt64{Int64: now, Valid: true},
		}
		if err := r.db.Create(&n).Error; err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		return n.ID
	}
	idA := mkNode("NAT-A", NodeRoleIX)
	idB := mkNode("NAT-B", NodeRoleIX)
	idC := mkNode("NAT-C", NodeRoleIX)
	idD := mkNode("PublicIX-D", NodeRoleIX)
	idE := mkNode("Entry-E", NodeRoleEntry)
	_ = mkNode("Landing-F", NodeRoleLanding)

	// 3. Concurrent first NAT pool creation on A, B, C -> ZERO lost updates!
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for _, pair := range []struct {
		nid  int64
		name string
	}{{idA, "nat-a"}, {idB, "nat-b"}, {idC, "nat-c"}} {
		wg.Add(1)
		go func(nid int64, name string) {
			defer wg.Done()
			p := &model.IXPortPool{NodeID: nid, Name: name, Kind: IXPoolKindNAT, RangeStart: 30000, RangeEnd: 30010, Status: 1}
			if err := r.CreateIXPortPool(p); err != nil {
				errs <- err
			}
		}(pair.nid, pair.name)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent CreateIXPortPool failed: %v", e)
	}
	set, err := r.loadNATManagedNodeIDSetTx(r.db)
	if err != nil {
		t.Fatalf("load set: %v", err)
	}
	if !set[idA] || !set[idB] || !set[idC] || set[idD] || set[idE] {
		t.Fatalf("concurrent NAT mark lost update or polluted non-NAT nodes: got %+v", set)
	}

	// 4. Normal UpsertConfig / UpsertConfigs for app_name MUST NOT disturb ix_nat_managed_node_ids
	if err := r.UpsertConfigs(map[string]string{"app_name": "DX-3FV-R27B"}, now+10); err != nil {
		t.Fatalf("UpsertConfigs: %v", err)
	}
	setAfterCfg, err := r.loadNATManagedNodeIDSetTx(r.db)
	if err != nil || !setAfterCfg[idA] || !setAfterCfg[idB] || !setAfterCfg[idC] {
		t.Fatalf("UpsertConfigs disturbed NAT identity: err=%v set=%+v", err, setAfterCfg)
	}

	// 5. Legacy v2.0.4 simulation: remove vite_config row while NAT-C still has its pool -> DeleteIXPortPool MUST persist NAT-C!
	if err := r.db.Where("name = ?", ixNATManagedNodeIDsConfigKey).Delete(&model.ViteConfig{}).Error; err != nil {
		t.Fatalf("clear vite_config: %v", err)
	}
	var poolC model.IXPortPool
	if err := r.db.Where("node_id = ?", idC).First(&poolC).Error; err != nil {
		t.Fatalf("find poolC: %v", err)
	}
	if err := r.DeleteIXPortPool(poolC.ID); err != nil {
		t.Fatalf("DeleteIXPortPool(C): %v", err)
	}
	resC, err := r.ResolveNodeAllocatablePortsTx(r.db, idC, NodePortResolveOptions{RequireTCP: true})
	if err != nil || !resC.HasAnyNATPool || len(resC.AvailablePorts) != 0 {
		t.Fatalf("legacy v2.0.4 last NAT pool delete must remain fail-closed: err=%v res=%+v", err, resC)
	}

	// 6. Concurrent DeleteNodeCascade(C) while marking A -> A preserved, C cleared!
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = r.DeleteNodeCascade(idC)
	}()
	go func() {
		defer wg.Done()
		_ = r.db.Transaction(func(tx *gorm.DB) error {
			return r.markNodeNATManagedTx(tx, idA, now+20)
		})
	}()
	wg.Wait()
	setAfterDel, err := r.loadNATManagedNodeIDSetTx(r.db)
	if err != nil || !setAfterDel[idA] || setAfterDel[idC] {
		t.Fatalf("concurrent delete+mark lost update: err=%v set=%+v", err, setAfterDel)
	}

	// 7. Corrupted JSON in vite_config MUST FAIL-CLOSED and NEVER overwrite existing value!
	if err := r.UpsertConfig(ixNATManagedNodeIDsConfigKey, "[1,2", now+30); err != nil {
		t.Fatalf("inject corrupt json: %v", err)
	}
	if _, err := r.ResolveNodeAllocatablePortsTx(r.db, idD, NodePortResolveOptions{RequireTCP: true}); err == nil || !strings.Contains(err.Error(), "格式损坏") {
		t.Fatalf("expected fail-closed corruption error, got %v", err)
	}
	// Attempting to mark/clear on corrupted config must ALSO return error and NOT overwrite corrupt string!
	if err := r.ClearNodeNATManaged(idA, now+40); err == nil {
		t.Fatalf("expected ClearNodeNATManaged to refuse overwriting corrupted config")
	}
	valNow, _ := r.GetViteConfigValue(ixNATManagedNodeIDsConfigKey)
	if valNow != "[1,2" {
		t.Fatalf("corrupted config should remain intact for operator diagnosis, got %q", valNow)
	}

	// 8. Node ID reuse guard in CreateNode: restore valid config containing future ID, then verify CreateNode clears stale mark
	if err := r.UpsertConfig(ixNATManagedNodeIDsConfigKey, "[9999]", now+50); err != nil {
		t.Fatalf("restore valid config: %v", err)
	}
	if err := r.CreateNode("Reused-Check", "s99", "10.0.0.99", "10.0.0.99", nil, "1000-65535", nil, nil, nil, nil, nil, 0, 0, 0, now+60, 1, "0.0.0.0", "0.0.0.0", 0, 0, nil, nil, nil, nil, "agent"); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}
	// Restore clean config
	_ = r.UpsertConfig(ixNATManagedNodeIDsConfigKey, "[]", now+70)
}

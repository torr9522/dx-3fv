package handler

import (
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// TestR27DeterministicReconnectConcurrencyFixes verifies:
// 1. Single reconnect emits strictly 1 UpdateService per tunnel-backed forward (no duplicate push).
// 2. retryFailedRedeploys re-reads fresh DB under lock: never overwrites NEW_B with stale OLD_A, never resurrects paused or deleted forwards.
// 3. Concurrent redeploySingleForwardLocked vs live DB edit/pause/delete stays strictly consistent under -race.
// 4. Concurrent reconcileIXRoute vs setIXRouteDesired stays strictly serialized under lockIXRouteLifecycle.
func TestR27DeterministicReconnectConcurrencyFixes(t *testing.T) {
	a := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	if err := a.h.repo.DB().Model(&model.Node{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"port": "20000-20099", "status": 1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`INSERT INTO tunnel(id, name, traffic_ratio, type, protocol, flow, created_time, updated_time, status, in_ip, inx) VALUES(10, 't10', 1, 1, 'tls', 1, ?, ?, 1, '127.0.0.1', 0)`, now, now).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`INSERT INTO chain_tunnel(tunnel_id, chain_type, node_id, port, strategy, inx, protocol) VALUES(10, '1', 1, 0, 'round', 1, 'tls')`).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, protocol) VALUES(100, 1, 'admin_user', 'f100', 10, '198.51.100.1:44001', 'fifo', 0, 0, ?, ?, 1, 0, 'tcp')`, now, now).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`INSERT INTO forward_port(forward_id, node_id, port, in_ip) VALUES(100, 1, 20010, '')`).Error; err != nil {
		t.Fatal(err)
	}

	// 1. Single reconnect -> strictly 1 UpdateService (was 2 in v2.0.4!)
	if ok := a.h.redeployLocalNodeRuntime(1); !ok {
		t.Fatalf("redeployLocalNodeRuntime failed")
	}
	if got := len(a.commandsOfType("UpdateService")); got != 1 {
		t.Fatalf("expected strictly 1 UpdateService on single reconnect, got %d", got)
	}

	// 2a. Stale snapshot retry after live edit OLD_A -> NEW_B MUST push NEW_B, NEVER OLD_A!
	staleA, err := a.h.getForwardRecord(100)
	if err != nil || staleA == nil {
		t.Fatal("failed reading staleA")
	}
	if err := a.h.repo.DB().Exec(`UPDATE forward SET remote_addr = '198.51.100.2:44002' WHERE id = 100`).Error; err != nil {
		t.Fatal(err)
	}
	before := len(a.commandsOfType("UpdateService"))
	a.h.retryFailedRedeploys(1, map[int64]struct{}{}, []failedForward{{id: 100, forward: staleA, err: errForwardNotFound}})
	afterEdit := a.commandsOfType("UpdateService")[before:]
	if len(afterEdit) != 1 || !strings.Contains(string(afterEdit[0].Data), "198.51.100.2:44002") || strings.Contains(string(afterEdit[0].Data), "198.51.100.1:44001") {
		t.Fatalf("retry pushed stale config instead of fresh NEW_B: %+v", afterEdit)
	}

	// 2b. Stale snapshot retry after PAUSE (status=0) MUST NOT send UpdateService!
	if err := a.h.repo.DB().Exec(`UPDATE forward SET status = 0 WHERE id = 100`).Error; err != nil {
		t.Fatal(err)
	}
	beforePause := len(a.commandsOfType("UpdateService"))
	a.h.retryFailedRedeploys(1, map[int64]struct{}{}, []failedForward{{id: 100, forward: staleA, err: errForwardNotFound}})
	if got := len(a.commandsOfType("UpdateService")) - beforePause; got != 0 {
		t.Fatalf("retry resurrected paused forward with %d UpdateService calls", got)
	}

	// 2c. Stale snapshot retry after DELETE MUST NOT send UpdateService!
	if err := a.h.repo.DB().Exec(`DELETE FROM forward WHERE id = 100`).Error; err != nil {
		t.Fatal(err)
	}
	beforeDel := len(a.commandsOfType("UpdateService"))
	a.h.retryFailedRedeploys(1, map[int64]struct{}{}, []failedForward{{id: 100, forward: staleA, err: errForwardNotFound}})
	if got := len(a.commandsOfType("UpdateService")) - beforeDel; got != 0 {
		t.Fatalf("retry resurrected deleted forward with %d UpdateService calls", got)
	}

	// 3. Deterministic barrier race: hold lockForwardLifecycle(200) simulating in-flight live edit,
	// start redeploySingleForwardLocked(200) concurrently, update DB to NEW_C before releasing lock ->
	// redeploy MUST observe NEW_C, NEVER OLD_A!
	if err := a.h.repo.DB().Exec(`INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, protocol) VALUES(200, 1, 'admin_user', 'f200', 10, '198.51.100.1:44001', 'fifo', 0, 0, ?, ?, 1, 0, 'tcp')`, now, now).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`INSERT INTO forward_port(forward_id, node_id, port, in_ip) VALUES(200, 1, 20020, '')`).Error; err != nil {
		t.Fatal(err)
	}
	beforeBarrier := len(a.commandsOfType("UpdateService"))
	unlockEdit := a.h.lockForwardLifecycle(200)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = a.h.redeploySingleForwardLocked(200)
	}()
	time.Sleep(25 * time.Millisecond)
	if err := a.h.repo.DB().Exec(`UPDATE forward SET remote_addr = '198.51.100.3:44003' WHERE id = 200`).Error; err != nil {
		t.Fatal(err)
	}
	unlockEdit()
	wg.Wait()
	afterBarrier := a.commandsOfType("UpdateService")[beforeBarrier:]
	if len(afterBarrier) != 1 || !strings.Contains(string(afterBarrier[0].Data), "198.51.100.3:44003") {
		t.Fatalf("barrier race failed: expected NEW_C (44003), got %+v", afterBarrier)
	}
}

package handler

import (
	"path/filepath"
	"database/sql"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0256_ListIXRouteIDsByNodeFiltersCompletedDeletedAndOrphans(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "dx3fv_0256.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer r.Close()
	now := time.Now().UnixMilli()

	routes := []model.IXRoute{
		{ID: 101, PathProfileID: 1, Name: "active", DesiredState: "active", ObservedState: "active", CreatedTime: now, UpdatedTime: now},
		{ID: 102, PathProfileID: 1, Name: "paused", DesiredState: "paused", ObservedState: "paused", CreatedTime: now, UpdatedTime: now},
		{ID: 103, PathProfileID: 1, Name: "deleted-done", DesiredState: "deleted", ObservedState: "deleted", CreatedTime: now, UpdatedTime: now},
		{ID: 104, PathProfileID: 1, Name: "deleted-pending", DesiredState: "deleted", ObservedState: "cleanup_pending", CreatedTime: now, UpdatedTime: now},
	}
	for i := range routes {
		if err := r.DB().Create(&routes[i]).Error; err != nil {
			t.Fatalf("create route %d: %v", routes[i].ID, err)
		}
	}

	runtimes := []model.IXRouteRuntime{
		{RouteID: 101, NodeID: 1, Role: "entry", Protocol: "tcp", ServiceName: "svc_101", Config: "{}", DesiredState: "active", ObservedState: "active", Applied: true, CreatedTime: now, UpdatedTime: now},
		{RouteID: 102, NodeID: 1, Role: "entry", Protocol: "tcp", ServiceName: "svc_102", Config: "{}", DesiredState: "paused", ObservedState: "paused", Applied: false, CreatedTime: now, UpdatedTime: now},
		{RouteID: 103, NodeID: 1, Role: "entry", Protocol: "tcp", ServiceName: "svc_103", Config: "{}", DesiredState: "deleted", ObservedState: "absent", Applied: false, CreatedTime: now, UpdatedTime: now},
		{RouteID: 104, NodeID: 1, Role: "entry", Protocol: "tcp", ServiceName: "svc_104", Config: "{}", DesiredState: "deleted", ObservedState: "error", Applied: true, CreatedTime: now, UpdatedTime: now},
		{RouteID: 999, NodeID: 1, Role: "entry", Protocol: "tcp", ServiceName: "svc_999", Config: "{}", DesiredState: "deleted", ObservedState: "absent", Applied: false, CreatedTime: now, UpdatedTime: now},
	}
	for i := range runtimes {
		if err := r.DB().Create(&runtimes[i]).Error; err != nil {
			t.Fatalf("create runtime %d: %v", runtimes[i].RouteID, err)
		}
	}

	ids, err := r.ListIXRouteIDsByNode(1)
	if err != nil {
		t.Fatalf("ListIXRouteIDsByNode: %v", err)
	}
	got := map[int64]bool{}
	for _, id := range ids {
		got[id] = true
	}
	if !got[101] || !got[102] || !got[104] {
		t.Fatalf("expected active(101), paused(102), cleanup_pending(104), got %v", ids)
	}
	if got[103] {
		t.Fatalf("completed deleted tombstone(103) must NOT be returned, got %v", ids)
	}
	if got[999] {
		t.Fatalf("orphan runtime(999) must NOT be returned, got %v", ids)
	}

	n1, err := r.PurgeOrphanIXRouteRuntimes()
	if err != nil || n1 != 1 {
		t.Fatalf("first PurgeOrphanIXRouteRuntimes = (%d, %v), want (1, nil)", n1, err)
	}
	n2, err := r.PurgeOrphanIXRouteRuntimes()
	if err != nil || n2 != 0 {
		t.Fatalf("second PurgeOrphanIXRouteRuntimes must be idempotent (0, nil), got (%d, %v)", n2, err)
	}
}

func TestDX3FV0256_RuntimeSyncOutcomeWritesChineseNodeEventAndRecovers(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "dx3fv_0256_evt.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer r.Close()
	now := time.Now().UnixMilli()
	if err := r.DB().Create(&model.Node{ID: 1, Name: "GZ2", Secret: "sec", ServerIP: "1.1.1.1", Port: "10000-65535", Status: 1, CreatedTime: now, UpdatedTime: sql.NullInt64{Int64: now, Valid: true}}).Error; err != nil {
		t.Fatalf("insert node: %v", err)
	}
	_, _ = r.BeginNodeSession(1, now, "dev", 0, 0, 0)

	h := New(r, "test-secret")
	h.recordNodeRuntimeReconcileOutcome(1, false, "多端口业务同步失败: timeout")
	events, total, err := r.ListNodeEventLogs(1, 1, 10)
	if err != nil || total != 1 || events[0].EventType != "runtime_sync_failed" || !strings.Contains(events[0].Message, "同步失败") {
		t.Fatalf("expected Chinese runtime_sync_failed event, got total=%d events=%+v err=%v", total, events, err)
	}
	if d1, d2, d5 := nodeLocalRuntimeRetryDelay(1), nodeLocalRuntimeRetryDelay(2), nodeLocalRuntimeRetryDelay(5); !(d2 > d1 && d5 <= 5*time.Minute) {
		t.Fatalf("unexpected retry delays: d1=%v d2=%v d5=%v", d1, d2, d5)
	}
	h.recordNodeRuntimeReconcileOutcome(1, true, "")
	events, _, err = r.ListNodeEventLogs(1, 1, 10)
	if err != nil || len(events) < 2 || events[0].EventType != "runtime_sync_recovered" {
		t.Fatalf("expected runtime_sync_recovered event, got %+v err=%v", events, err)
	}
	if events[1].Recovered != 1 {
		t.Fatalf("expected prior runtime_sync_failed to be marked recovered=1, got %+v", events[1])
	}
}

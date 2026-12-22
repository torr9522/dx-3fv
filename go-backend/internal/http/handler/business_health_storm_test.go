package handler

import (
	"context"
	"errors"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestBusinessHealthRoundScopeDoTCPPingRespectsContext(t *testing.T) {
	scope := newBusinessHealthRoundScope(1)
	started := make(chan struct{})
	release := make(chan struct{})

	go func() {
		_, _ = scope.doTCPPing(context.Background(), 1, "198.51.100.1", 41001, func() (map[string]interface{}, error) {
			close(started)
			<-release
			return map[string]interface{}{"success": true}, nil
		})
	}()
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	_, err := scope.doTCPPing(ctx, 1, "198.51.100.2", 41002, func() (map[string]interface{}, error) {
		return map[string]interface{}{"success": true}, nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded waiting on per-node semaphore, got %v", err)
	}
	if time.Since(t0) > 500*time.Millisecond {
		t.Fatalf("doTCPPing did not unblock promptly on ctx cancel")
	}
	close(release)
	// Key must not be poisoned by the cancelled caller.
	data, err := scope.doTCPPing(context.Background(), 1, "198.51.100.2", 41002, func() (map[string]interface{}, error) {
		return map[string]interface{}{"success": true}, nil
	})
	if err != nil || data["success"] != true {
		t.Fatalf("expected subsequent caller on same key to succeed, got data=%v err=%v", data, err)
	}
}

func TestBusinessHealthRecoveringFailureReturnsToTimeout(t *testing.T) {
	now := time.Now().UnixMilli()
	prev := &model.BusinessHealth{
		BusinessType:  businessHealthTypeForward,
		BusinessID:    77,
		Status:        businessHealthStatusRecovering,
		SuccessStreak: 1,
		FailureStreak: 0,
		CreatedTime:   now - 60_000,
	}
	snap, err := buildBusinessHealthSnapshot(prev, businessHealthTarget{
		businessType: businessHealthTypeForward,
		businessID:   77,
	}, failedBusinessObservation("landing", errors.New("timeout"), nil), 10, now)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != businessHealthStatusTimeout {
		t.Fatalf("recovering -> fail must return to timeout, got %q (failureStreak=%d)", snap.Status, snap.FailureStreak)
	}
}

func TestOnNodeOfflineSyncsFaultIncidentWhenTimeoutReached(t *testing.T) {
	a := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	if err := a.h.repo.DB().Exec(`
		INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, protocol, traffic_limit_bytes, limit_paused)
		VALUES(301, 1, 'admin_user', 'offline-incident-fwd', 0, '198.51.100.3:41001', 'fifo', 0, 0, ?, ?, 1, 0, 'tcp', 0, 0)
	`, now, now).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`
		INSERT INTO forward_port(id, forward_id, node_id, port, in_ip) VALUES(1, 301, 1, 20001, '')
	`).Error; err != nil {
		t.Fatal(err)
	}
	// Seed prior degraded state (FailureStreak=1) so node offline pushes it to timeout (FailureStreak=2).
	if _, err := a.h.repo.SaveBusinessHealthIfNewer(&model.BusinessHealth{
		BusinessType:  businessHealthTypeForward,
		BusinessID:    301,
		Status:        businessHealthStatusDegraded,
		FailureStreak: 1,
		Generation:    1,
		CheckedTime:   now - 5000,
		CreatedTime:   now - 5000,
		UpdatedTime:   now - 5000,
	}); err != nil {
		t.Fatal(err)
	}
	a.h.onNodeOffline(1)
	hRow, err := a.h.repo.GetBusinessHealth(businessHealthTypeForward, 301)
	if err != nil || hRow == nil || hRow.Status != businessHealthStatusTimeout {
		t.Fatalf("expected timeout status after offline on degraded forward, got %+v err=%v", hRow, err)
	}
	var activeCount int64
	if err := a.h.repo.DB().Model(&model.BusinessFaultIncident{}).
		Where("business_type = ? AND business_id = ? AND status = ?", businessHealthTypeForward, 301, "active").
		Count(&activeCount).Error; err != nil {
		t.Fatal(err)
	}
	if activeCount != 1 {
		t.Fatalf("expected active business_fault_incident synced on node offline timeout, got count=%d", activeCount)
	}
}

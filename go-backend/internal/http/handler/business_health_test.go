package handler

import (
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestBuildBusinessHealthSnapshotFailureAndRecoveryHysteresis(t *testing.T) {
	target := businessHealthTarget{businessType: businessHealthTypeForward, businessID: 9}
	failure := businessProbeObservation{result: "fail", failureStage: "landing", failureReason: "timeout", details: []interface{}{}}

	first, err := buildBusinessHealthSnapshot(nil, target, failure, 1, 1000)
	if err != nil {
		t.Fatalf("first failure: %v", err)
	}
	if first.Status != businessHealthStatusDegraded || first.FailureStreak != 1 {
		t.Fatalf("first failure = %#v", first)
	}

	second, err := buildBusinessHealthSnapshot(first, target, failure, 2, 2000)
	if err != nil {
		t.Fatalf("second failure: %v", err)
	}
	if second.Status != businessHealthStatusTimeout || second.FailureStreak != 2 {
		t.Fatalf("second failure = %#v", second)
	}

	pass := businessProbeObservation{result: "pass", latencyMS: 12.5, details: map[string]interface{}{"ok": true}}
	recovering, err := buildBusinessHealthSnapshot(second, target, pass, 3, 3000)
	if err != nil {
		t.Fatalf("first recovery: %v", err)
	}
	if recovering.Status != businessHealthStatusRecovering || recovering.SuccessStreak != 1 {
		t.Fatalf("first recovery = %#v", recovering)
	}

	healthy, err := buildBusinessHealthSnapshot(recovering, target, pass, 4, 4000)
	if err != nil {
		t.Fatalf("second recovery: %v", err)
	}
	if healthy.Status != businessHealthStatusHealthy || healthy.SuccessStreak != 2 || healthy.RecoveredTime != 4000 {
		t.Fatalf("second recovery = %#v", healthy)
	}
}

func TestBuildBusinessHealthSnapshotKeepsUDPUnverifiedDistinct(t *testing.T) {
	target := businessHealthTarget{businessType: businessHealthTypeIXRoute, businessID: 5}
	item, err := buildBusinessHealthSnapshot(nil, target, businessProbeObservation{
		result: "unverified", details: []model.IXRouteDiagnosis{},
	}, 1, 1000)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if item.Status != businessHealthStatusUnverified || item.Status == businessHealthStatusHealthy {
		t.Fatalf("unexpected status: %s", item.Status)
	}
}

func TestObservationFromForwardDiagnosisReturnsPartialForTCPPassUDPUnverified(t *testing.T) {
	payload := map[string]interface{}{"results": []map[string]interface{}{
		{"status": "PASS", "success": true, "averageTime": 10.0},
		{"status": "UNVERIFIED", "success": false},
	}}
	observation := observationFromForwardDiagnosis(payload)
	if observation.result != "partial" {
		t.Fatalf("result = %q", observation.result)
	}
}

func TestAutomaticBusinessProbeDoesNotChangeTrafficCounters(t *testing.T) {
	agent := newCleanupAgent(t)
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "TcpPing" {
			return map[string]interface{}{"success": true, "averageTime": 4.5, "packetLoss": 0.0}
		}
		return nil
	}
	now := time.Now().UnixMilli()
	forward := model.Forward{
		ID: 90, UserID: 1, UserName: "admin_user", Name: "health-flow-isolation",
		TunnelID: 0, Protocol: "tcp", RemoteAddr: "192.0.2.90:443", Strategy: "fifo",
		InFlow: 1234, OutFlow: 5678, CreatedTime: now, UpdatedTime: now, Status: 1,
	}
	if err := agent.h.repo.DB().Create(&forward).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: forward.ID, NodeID: 1, Port: 39090}).Error; err != nil {
		t.Fatal(err)
	}

	target := businessHealthTarget{businessType: businessHealthTypeForward, businessID: forward.ID, forward: &model.ForwardRecord{
		ID: forward.ID, UserID: forward.UserID, UserName: forward.UserName, Name: forward.Name,
		TunnelID: forward.TunnelID, Protocol: forward.Protocol, RemoteAddr: forward.RemoteAddr,
		Strategy: forward.Strategy, Status: forward.Status,
	}}
	agent.h.checkBusinessHealthTarget(t.Context(), target)

	var stored model.Forward
	if err := agent.h.repo.DB().First(&stored, forward.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.InFlow != forward.InFlow || stored.OutFlow != forward.OutFlow {
		t.Fatalf("health probe changed traffic from %d/%d to %d/%d", forward.InFlow, forward.OutFlow, stored.InFlow, stored.OutFlow)
	}
	if health, err := agent.h.repo.GetBusinessHealth(businessHealthTypeForward, forward.ID); err != nil || health == nil {
		t.Fatalf("health snapshot missing after probe: health=%#v err=%v", health, err)
	}
}

func TestNodeOfflineOnlyDegradesDependentBusiness(t *testing.T) {
	agent := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	if err := agent.h.repo.DB().Create(&model.Node{ID: 2, Name: "other-node", Secret: "other", ServerIP: "127.0.0.2", Port: "30001", Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	forwards := []model.Forward{
		{ID: 91, UserID: 1, UserName: "admin_user", Name: "dependent", Protocol: "tcp", RemoteAddr: "192.0.2.91:443", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
		{ID: 92, UserID: 1, UserName: "admin_user", Name: "independent", Protocol: "tcp", RemoteAddr: "192.0.2.92:443", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
	}
	if err := agent.h.repo.DB().Create(&forwards).Error; err != nil {
		t.Fatal(err)
	}
	ports := []model.ForwardPort{{ForwardID: 91, NodeID: 1, Port: 39091}, {ForwardID: 92, NodeID: 2, Port: 39092}}
	if err := agent.h.repo.DB().Create(&ports).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{91, 92} {
		item := &model.BusinessHealth{BusinessType: businessHealthTypeForward, BusinessID: id, Status: businessHealthStatusHealthy, DetailsJSON: `{}`, Generation: id, CheckedTime: now, LastSuccessTime: now, CreatedTime: now, UpdatedTime: now}
		if _, err := agent.h.repo.SaveBusinessHealthIfNewer(item); err != nil {
			t.Fatal(err)
		}
	}

	agent.h.onNodeOffline(1)
	dependent, err := agent.h.repo.GetBusinessHealth(businessHealthTypeForward, 91)
	if err != nil {
		t.Fatal(err)
	}
	independent, err := agent.h.repo.GetBusinessHealth(businessHealthTypeForward, 92)
	if err != nil {
		t.Fatal(err)
	}
	if dependent == nil || dependent.Status != businessHealthStatusDegraded || dependent.FailureStage != "agent" {
		t.Fatalf("dependent health=%#v", dependent)
	}
	if independent == nil || independent.Status != businessHealthStatusHealthy || independent.Generation != 92 {
		t.Fatalf("independent health changed=%#v", independent)
	}
}

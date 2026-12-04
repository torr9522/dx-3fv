package handler

import (
	"testing"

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

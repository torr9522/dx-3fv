package handler

import (
	"errors"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0257_PerNodeLimitStaysBelowAgentCap(t *testing.T) {
	if businessHealthPerNodeLimit <= 0 || businessHealthPerNodeLimit > 6 {
		t.Fatalf("businessHealthPerNodeLimit=%d must be in [1,6] (< Agent maxConcurrentTCPPings=8)", businessHealthPerNodeLimit)
	}
}

func TestDX3FV0257_TransientProbeBusyAndReconcileRaceDoNotMarkFault(t *testing.T) {
	busyObs := failedBusinessObservation("gz_to_ix", errors.New("TCP探测任务过多，请稍后重试"), nil)
	if busyObs.result != "transient_skip" {
		t.Fatalf("expected transient_skip for Agent TCPPing busy, got %+v", busyObs)
	}
	reconcileObs := failedBusinessObservation("runtime", errors.New("只有已生效的多端口业务可以诊断"), nil)
	if reconcileObs.result != "transient_skip" {
		t.Fatalf("expected transient_skip for IX reconcile race, got %+v", reconcileObs)
	}
	fwdBusy := observationFromForwardDiagnosis(map[string]interface{}{
		"results": []map[string]interface{}{
			{"protocol": "tcp", "status": "FAIL", "success": false, "message": "TCP探测任务过多，请稍后重试"},
		},
	})
	if fwdBusy.result != "transient_skip" {
		t.Fatalf("expected forward diagnosis TCPPing busy to become transient_skip, got %+v", fwdBusy)
	}
	ixBusy := observationFromIXDiagnosis(&ixRouteDiagnosisResult{
		Legs: []ixRouteProbeLeg{
			{Protocol: "tcp", Leg: "gz_to_ix", Status: ixProbeFail, Error: "TCP探测任务过多，请稍后重试"},
		},
	})
	if ixBusy.result != "transient_skip" {
		t.Fatalf("expected IX diagnosis TCPPing busy to become transient_skip, got %+v", ixBusy)
	}

	realFail := failedBusinessObservation("landing", errors.New("dial tcp 192.0.2.1:443: connection refused"), nil)
	if realFail.result != "fail" {
		t.Fatalf("real network failure must stay fail, got %+v", realFail)
	}
}

func TestDX3FV0257_TimeoutClearsOldRecoveredTimeAndStaleStillTriggers(t *testing.T) {
	target := businessHealthTarget{businessType: businessHealthTypeForward, businessID: 13}
	now := time.Now().UnixMilli()
	prev := &model.BusinessHealth{
		BusinessType:  businessHealthTypeForward,
		BusinessID:    13,
		Status:        businessHealthStatusDegraded,
		FailureStreak: 1,
		RecoveredTime: now - 3600_000,
		CheckedTime:   now - 60_000,
		CreatedTime:   now - 7200_000,
	}
	snap, err := buildBusinessHealthSnapshot(prev, target, failedBusinessObservation("landing", errors.New("i/o timeout"), nil), 20, now)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != businessHealthStatusTimeout || snap.RecoveredTime != 0 {
		t.Fatalf("new timeout must clear stale RecoveredTime, got status=%s recoveredTime=%d", snap.Status, snap.RecoveredTime)
	}
	staleItem := model.BusinessHealth{Status: businessHealthStatusHealthy, CheckedTime: now - 200_000}
	eff, stale := computeEffectiveBusinessHealthStatus(staleItem, true, false, now)
	if eff != businessHealthStatusStale || !stale {
		t.Fatalf("expected stale after 200s without fresh check, got eff=%s stale=%v", eff, stale)
	}
}

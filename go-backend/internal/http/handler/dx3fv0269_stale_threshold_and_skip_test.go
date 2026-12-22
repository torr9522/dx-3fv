package handler

import (
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0269StaleThresholdScalesFor500TargetsAndNeverFakeGreens(t *testing.T) {
	// 24 active businesses -> 1 round -> default 180s stale threshold
	if got := effectiveBusinessHealthStaleThreshold(24); got != 180*time.Second {
		t.Fatalf("expected 180s for 24 targets, got %v", got)
	}
	// 500 active businesses -> batch 120 -> 5 rounds -> (5+2)*60s = 420s
	th500 := effectiveBusinessHealthStaleThreshold(500)
	if th500 != 420*time.Second {
		t.Fatalf("expected 420s for 500 targets, got %v", th500)
	}

	now := time.Now().UnixMilli()
	// 1) Normal scale: skipped >180s MUST flip healthy -> stale (never stays green forever)
	skippedHealthy := model.BusinessHealth{
		Status:          businessHealthStatusHealthy,
		CheckedTime:     now - (185 * time.Second).Milliseconds(),
		LastSuccessTime: now - (185 * time.Second).Milliseconds(),
	}
	eff, stale := computeEffectiveBusinessHealthStatusWithThreshold(skippedHealthy, true, false, now, effectiveBusinessHealthStaleThreshold(24))
	if !stale || eff != businessHealthStatusStale {
		t.Fatalf("expected stale after 185s skip at 24 targets, got eff=%s stale=%v", eff, stale)
	}

	// 2) Historical timeout fault MUST NOT be auto-cleared or turned healthy/stale by skip
	faulted := model.BusinessHealth{
		Status:        businessHealthStatusTimeout,
		FailureStreak: 2,
		CheckedTime:   now - (600 * time.Second).Milliseconds(),
	}
	effF, staleF := computeEffectiveBusinessHealthStatusWithThreshold(faulted, true, false, now, effectiveBusinessHealthStaleThreshold(24))
	if staleF || effF != businessHealthStatusTimeout {
		t.Fatalf("expected historical timeout preserved under skip, got eff=%s stale=%v", effF, staleF)
	}

	// 3) 500-target normal 5-round rotation (300s age) MUST remain healthy (zero false stale)
	rotHealthy := model.BusinessHealth{
		Status:      businessHealthStatusHealthy,
		CheckedTime: now - (300 * time.Second).Milliseconds(),
	}
	eff500, stale500 := computeEffectiveBusinessHealthStatusWithThreshold(rotHealthy, true, false, now, th500)
	if stale500 || eff500 != businessHealthStatusHealthy {
		t.Fatalf("expected 300s age healthy under 500-target rotation, got eff=%s stale=%v", eff500, stale500)
	}

	// 4) 500-target genuinely stuck/skipped >420s MUST flip to stale
	stuck500 := model.BusinessHealth{
		Status:      businessHealthStatusHealthy,
		CheckedTime: now - (430 * time.Second).Milliseconds(),
	}
	effStuck, staleStuck := computeEffectiveBusinessHealthStatusWithThreshold(stuck500, true, false, now, th500)
	if !staleStuck || effStuck != businessHealthStatusStale {
		t.Fatalf("expected stale past 420s at 500 targets, got eff=%s stale=%v", effStuck, staleStuck)
	}

	// 5) Real failure progression after recovery from skip still hits degraded -> timeout -> healthy
	prev := &model.BusinessHealth{Status: businessHealthStatusHealthy, LastSuccessTime: now - 5000}
	s1, err := buildBusinessHealthSnapshot(prev, businessHealthTarget{businessType: "forward", businessID: 99}, failedBusinessObservation("tcp", errForTest("timeout"), nil), 1, now)
	if err != nil || s1.Status != businessHealthStatusDegraded || s1.LastSuccessTime != prev.LastSuccessTime {
		t.Fatalf("1st failure expected degraded with preserved LastSuccessTime, got %+v err=%v", s1, err)
	}
	s2, err := buildBusinessHealthSnapshot(s1, businessHealthTarget{businessType: "forward", businessID: 99}, failedBusinessObservation("tcp", errForTest("timeout"), nil), 2, now+1000)
	if err != nil || s2.Status != businessHealthStatusTimeout || s2.FailureStreak != 2 {
		t.Fatalf("2nd failure expected timeout streak=2, got %+v err=%v", s2, err)
	}
}

type errForTest string
func (e errForTest) Error() string { return string(e) }

package handler

import (
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0263RapidABASwitchInvalidatesSignatureOnlyForEditedBusiness(t *testing.T) {
	h := &Handler{}
	v1Before := h.readConfigVersionKey("forward:10")
	v2Before := h.readConfigVersionKey("forward:20")

	// Simulate A -> B -> A rapid switch on forward:10
	h.bumpBusinessConfigVersion(businessHealthTypeForward, 10)
	h.bumpBusinessConfigVersion(businessHealthTypeForward, 10)

	if h.readConfigVersionKey("forward:10") == v1Before {
		t.Fatalf("expected forward:10 config version to advance on A->B->A switch")
	}
	if h.readConfigVersionKey("forward:20") != v2Before {
		t.Fatalf("unrelated forward:20 config version must NOT change when forward:10 is edited")
	}

	// Simulate shared tunnel 2 update: tunnel version bumps independently
	tBefore := h.readConfigVersionKey("tunnel:2")
	h.bumpTunnelConfigVersion(2)
	if h.readConfigVersionKey("tunnel:2") == tBefore {
		t.Fatalf("expected tunnel:2 version to bump")
	}
}

func TestDX3FV0263PreProbeGenerationPreventsOlderSlowProbeOverwrite(t *testing.T) {
	// Capture generation BEFORE slow probe starts
	slowProbeGen := nextBusinessHealthGeneration()
	// Newer fast probe starts later and gets strictly larger generation
	newerProbeGen := nextBusinessHealthGeneration()
	if !(newerProbeGen > slowProbeGen) {
		t.Fatalf("expected newerProbeGen (%d) > slowProbeGen (%d)", newerProbeGen, slowProbeGen)
	}
}

func TestDX3FV0263RepeatedTransientSkipEventuallyTurnsStaleNotForeverGreen(t *testing.T) {
	now := time.Now().UnixMilli()
	// Healthy sample from 200s ago (>180s stale threshold), never updated because of repeated transient_skip
	item := model.BusinessHealth{
		BusinessType: businessHealthTypeForward,
		BusinessID:   1,
		Status:       businessHealthStatusHealthy,
		CheckedTime:  now - 200_000,
	}
	eff, stale := computeEffectiveBusinessHealthStatus(item, true, false, now)
	if eff != businessHealthStatusStale || !stale {
		t.Fatalf("expected stale after >180s without valid check, got eff=%s stale=%v", eff, stale)
	}
	// Paused business must ALWAYS report paused, never stale/healthy
	effP, staleP := computeEffectiveBusinessHealthStatus(item, false, false, now)
	if effP != businessHealthStatusPaused || staleP {
		t.Fatalf("expected paused for disabled business, got eff=%s stale=%v", effP, staleP)
	}
}

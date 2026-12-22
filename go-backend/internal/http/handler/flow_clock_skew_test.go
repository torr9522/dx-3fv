package handler

import (
	"strconv"
	"testing"
	"time"
)

func TestResolveEffectiveFlowReportCreatedAtClockSkew(t *testing.T) {
	serverNow := time.UnixMilli(1_800_000_000_000)
	resetAt := serverNow.UnixMilli() - 30_000 // panel reset 30s ago

	// 1. Agent clock 10 minutes SLOW sending a fresh report (age=0):
	// must map to serverNow (> resetAt) so post-reset traffic is NOT dropped.
	slowAgentNow := serverNow.UnixMilli() - 600_000
	got := resolveEffectiveFlowReportCreatedAt(
		strconv.FormatInt(slowAgentNow, 10),
		strconv.FormatInt(slowAgentNow, 10),
		serverNow,
	)
	if got <= resetAt {
		t.Fatalf("slow agent fresh report mapped to %d <= resetAt %d (would drop post-reset traffic)", got, resetAt)
	}

	// 2. Agent clock 10 minutes FAST draining an outbox batch created 120s ago (before resetAt):
	// age=120s -> effective=serverNow-120s < resetAt so pre-reset outbox is NOT resurrected.
	fastAgentSent := serverNow.UnixMilli() + 600_000
	fastAgentCreated := fastAgentSent - 120_000
	got = resolveEffectiveFlowReportCreatedAt(
		strconv.FormatInt(fastAgentCreated, 10),
		strconv.FormatInt(fastAgentSent, 10),
		serverNow,
	)
	if got >= resetAt {
		t.Fatalf("fast agent pre-reset outbox mapped to %d >= resetAt %d (would resurrect old traffic)", got, resetAt)
	}

	// 3. Agent clock 10 minutes FAST sending post-reset outbox created 5s ago (after resetAt):
	got = resolveEffectiveFlowReportCreatedAt(
		strconv.FormatInt(fastAgentSent-5_000, 10),
		strconv.FormatInt(fastAgentSent, 10),
		serverNow,
	)
	if got <= resetAt {
		t.Fatalf("post-reset outbox mapped to %d <= resetAt %d", got, resetAt)
	}

	// 4. Legacy agent without Sent-At and clock in the future: clamped to serverNow.
	got = resolveEffectiveFlowReportCreatedAt(
		strconv.FormatInt(serverNow.UnixMilli()+600_000, 10),
		"",
		serverNow,
	)
	if got != serverNow.UnixMilli() {
		t.Fatalf("legacy future timestamp=%d want=%d", got, serverNow.UnixMilli())
	}
}

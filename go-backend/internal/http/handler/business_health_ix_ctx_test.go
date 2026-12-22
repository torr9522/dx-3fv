package handler

import (
	"context"
	"testing"
)

func TestTCPConnectIXLegHonorsCanceledContext(t *testing.T) {
	h := &Handler{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	leg := h.tcpConnectIXLegWithContext(ctx, 1, "gz_to_ix", "GZ", "IX", "198.51.100.10", 38001)
	if leg.Status != ixProbeFail {
		t.Fatalf("expected FAIL on canceled ctx, got %s", leg.Status)
	}
	if leg.Error == "" {
		t.Fatalf("expected timeout error reason on canceled ctx")
	}
}

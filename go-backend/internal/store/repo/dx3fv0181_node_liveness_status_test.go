package repo

import (
	"strings"
	"testing"

	"go-backend/internal/store/model"
)

func TestComputeNodeLivenessViewSeparatesRecoveredWS1006FromLiveFault(t *testing.T) {
	// Historical WS 1006 occurred BEFORE current online session started -> activeError must be empty!
	recovered := ComputeNodeLivenessView(model.NodeLiveness{
		NodeID:         1,
		State:          "online",
		ConnectedSince: 20000,
		LastErrorTime:  10000,
		LastError:      "websocket: close 1006 (abnormal closure): unexpected EOF",
		RuntimeState:   "running",
	})
	if got := recovered["activeError"].(string); got != "" {
		t.Fatalf("expected empty activeError for recovered online node, got %q", got)
	}
	if !recovered["hasRecoveredHistory"].(bool) {
		t.Fatalf("expected hasRecoveredHistory=true")
	}

	// Currently offline with WS 1006 -> activeError must be concise Chinese, never raw English stack!
	offline := ComputeNodeLivenessView(model.NodeLiveness{
		NodeID:         2,
		State:          "offline",
		ConnectedSince: 0,
		LastErrorTime:  30000,
		LastError:      "websocket: close 1006 (abnormal closure): unexpected EOF",
		RuntimeState:   "stopped",
	})
	gotOff := offline["activeError"].(string)
	if gotOff == "" || strings.Contains(gotOff, "1006") || strings.Contains(gotOff, "EOF") {
		t.Fatalf("expected concise Chinese activeError without raw WS 1006, got %q", gotOff)
	}

	// Sanitizer scrubs secrets/tokens.
	san := SanitizeNodeTechnicalDetail("connect failed secret=supersecret123456&token=abc999 Bearer jwt.token.val")
	if strings.Contains(san, "supersecret") || strings.Contains(san, "jwt.token.val") {
		t.Fatalf("sanitizer leaked secret: %q", san)
	}
}

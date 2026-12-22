package socket

import "testing"

func TestDX3FV0264AgentTCPPingYieldsToPendingMutations(t *testing.T) {
	w := NewWebSocketReporter("ws://127.0.0.1:1/ws", "test-secret")
	defer w.cancel()

	acquired := 0
	for i := 0; i < maxConcurrentTCPPings; i++ {
		if !w.tryAcquireTCPPingSlot() {
			t.Fatalf("expected slot %d to succeed when no mutations pending", i+1)
		}
		acquired++
	}
	for i := 0; i < acquired; i++ {
		w.releaseTCPPingSlot()
	}

	w.mutationPending.Store(1)
	mutAcquired := 0
	for i := 0; i < maxConcurrentTCPPings; i++ {
		if w.tryAcquireTCPPingSlot() {
			mutAcquired++
		}
	}
	if mutAcquired != maxConcurrentTCPPingsDuringMutation {
		t.Fatalf("expected %d TcpPing slots while mutation pending, got %d", maxConcurrentTCPPingsDuringMutation, mutAcquired)
	}
	for i := 0; i < mutAcquired; i++ {
		w.releaseTCPPingSlot()
	}

	w.mutationPending.Store(0)
	if !w.tryAcquireTCPPingSlot() {
		t.Fatalf("expected slot to be available after mutation completes")
	}
	w.releaseTCPPingSlot()
}

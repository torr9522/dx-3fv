package ws

import "testing"

func TestFailPendingForNodeGenerationPreservesCurrentGeneration(t *testing.T) {
	s := NewServer(nil, "secret")
	chOld := make(chan CommandResult, 1)
	chNew := make(chan CommandResult, 1)
	s.mu.Lock()
	s.pending["old"] = pendingRequest{nodeID: 1, generation: 10, ch: chOld}
	s.pending["new"] = pendingRequest{nodeID: 1, generation: 11, ch: chNew}
	s.mu.Unlock()

	s.failPendingForNodeGeneration(1, 10, "节点连接已重建")

	res, ok := <-chOld
	if !ok || res.Success {
		t.Fatalf("expected old generation pending command to fail fast, got ok=%v res=%+v", ok, res)
	}
	s.mu.RLock()
	_, stillPresent := s.pending["new"]
	s.mu.RUnlock()
	if !stillPresent {
		t.Fatalf("expected new generation pending command to remain active")
	}
}

package ws

import (
	"testing"
	"time"
)

func TestFailPendingForNodeGenerationIsolatesGenerations(t *testing.T) {
	s := NewServer(nil, "secret")
	oldCh := make(chan CommandResult, 1)
	newCh := make(chan CommandResult, 1)
	s.mu.Lock()
	s.pending["req-old"] = pendingRequest{nodeID: 1, generation: 1, ch: oldCh}
	s.pending["req-new"] = pendingRequest{nodeID: 1, generation: 2, ch: newCh}
	s.mu.Unlock()

	s.failPendingForNodeGeneration(1, 1, "节点连接已重建")

	select {
	case res := <-oldCh:
		if res.Success || res.Message != "节点连接已重建" {
			t.Fatalf("unexpected old gen result: %+v", res)
		}
	case <-time.After(time.Second):
		t.Fatalf("old generation pending request was not failed immediately")
	}

	s.mu.RLock()
	_, newStillPending := s.pending["req-new"]
	s.mu.RUnlock()
	if !newStillPending {
		t.Fatalf("new generation pending request should not have been removed")
	}
}

package ws

import (
	"testing"
	"time"
)

func TestDX3FV0258_SlowClientQueueNeverBlocksBroadcast(t *testing.T) {
	s := &Server{
		admins:   make(map[*adminSession]struct{}),
		monitors: make(map[*monitorSession]struct{}),
		nodes:    make(map[int64]*nodeSession),
	}
	slow := &adminSession{
		userID: 1,
		send:   make(chan outboundBroadcast, 2),
		done:   make(chan struct{}),
	}
	fast := &adminSession{
		userID: 2,
		send:   make(chan outboundBroadcast, 64),
		done:   make(chan struct{}),
	}
	s.admins[slow] = struct{}{}
	s.admins[fast] = struct{}{}

	start := time.Now()
	for i := 0; i < 50; i++ {
		s.broadcastTyped(1, "metric", `{"cpu_usage":1}`)
	}
	s.broadcastStatus(1, 1)
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("broadcast blocked on slow client: elapsed=%v", elapsed)
	}
	if len(fast.send) != 51 {
		t.Fatalf("fast client expected 51 messages, got %d", len(fast.send))
	}
	if len(slow.send) != 2 {
		t.Fatalf("slow client queue must stay bounded at cap=2, got %d", len(slow.send))
	}
}

func TestDX3FV0258_TryResolvePendingConsumesCommandResponses(t *testing.T) {
	s := &Server{
		pending: make(map[string]pendingRequest),
	}
	ch := make(chan CommandResult, 1)
	s.pending["req-1"] = pendingRequest{nodeID: 1, ch: ch}

	if !s.tryResolvePending(1, `{"type":"UpdateServiceResponse","success":true,"message":"OK","requestId":"req-1"}`) {
		t.Fatalf("expected matched command response to return true")
	}
	if !s.tryResolvePending(1, `{"type":"DeleteServiceResponse","success":true,"message":"OK","requestId":"late-req"}`) {
		t.Fatalf("expected late *Response frame to still be consumed and not broadcast")
	}
	if s.tryResolvePending(1, `{"type":"metric","data":{"cpu_usage":1}}`) {
		t.Fatalf("metric message must not be treated as pending command response")
	}
}

func TestDX3FV0258_NodeLastActivityAgeTracksFreshness(t *testing.T) {
	s := &Server{
		nodes: make(map[int64]*nodeSession),
	}
	ns := &nodeSession{nodeID: 7, generation: 1}
	ns.lastRecvMs.Store(time.Now().Add(-3 * time.Second).UnixMilli())
	s.nodes[7] = ns

	age, ok := s.NodeLastActivityAge(7)
	if !ok || age < 2*time.Second || age > 5*time.Second {
		t.Fatalf("unexpected NodeLastActivityAge = (%v, %v)", age, ok)
	}
	if _, ok := s.NodeLastActivityAge(999); ok {
		t.Fatalf("offline node should report ok=false")
	}
}

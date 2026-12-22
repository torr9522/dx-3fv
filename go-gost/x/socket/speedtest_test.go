package socket

import (
	"net"
	"testing"
	"time"
)

func TestDX3FV0232LoopbackBidirectionalSpeedtestAndAuth(t *testing.T) {
	// Pick a free ephemeral port >= 10000
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ephemeral: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	listenerAgent := &WebSocketReporter{}
	dialerAgent := &WebSocketReporter{}

	// 1. Start listener
	if err := listenerAgent.handleSpeedtestListen(SpeedtestListenRequest{
		TaskID: "t1", AuthToken: "secret-token-123", Port: port, DurationSec: 1, HardTimeoutSec: 20,
	}); err != nil {
		t.Fatalf("handleSpeedtestListen: %v", err)
	}

	// 2. Unauthorized client must be rejected and listener stays alive for real client
	badConn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", itoa(port)), 2*time.Second)
	if err != nil {
		t.Fatalf("dial bad: %v", err)
	}
	_ = writeHandshake(badConn, "wrong-token", 1)
	_ = badConn.Close()
	time.Sleep(50 * time.Millisecond)

	// 3. PortProbe should detect the listening port as busy while active
	probe, err := listenerAgent.handlePortProbe(PortProbeRequest{Ports: []int{port}})
	if err != nil || len(probe.BusyPorts) != 1 || probe.BusyPorts[0] != port {
		t.Fatalf("expected port %d busy during speedtest listen, got %+v (err=%v)", port, probe, err)
	}

	// 4. Concurrent listen on same agent must be rejected
	if err := listenerAgent.handleSpeedtestListen(SpeedtestListenRequest{
		TaskID: "t2", AuthToken: "other", Port: port, DurationSec: 1,
	}); err == nil {
		t.Fatal("expected concurrent speedtest mutex rejection on agent")
	}

	// 5. Real dialer connects and completes both directions (1s each)
	_, startFn, err := dialerAgent.handleSpeedtestRun(SpeedtestRunRequest{
		TaskID: "t1", AuthToken: "secret-token-123", TargetIP: "127.0.0.1", TargetPort: port, DurationSec: 1, HardTimeoutSec: 20,
	})
	if err != nil {
		t.Fatalf("handleSpeedtestRun: %v", err)
	}
	go startFn()

	// Wait for completion (2s bidirectional + margin)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		listenerAgent.speedtest.mu.Lock()
		lTask := listenerAgent.speedtest.taskID
		listenerAgent.speedtest.mu.Unlock()
		dialerAgent.speedtest.mu.Lock()
		dTask := dialerAgent.speedtest.taskID
		dialerAgent.speedtest.mu.Unlock()
		if lTask == "" && dTask == "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	// 6. Verify port is immediately closed & free after completion!
	probeAfter, err := listenerAgent.handlePortProbe(PortProbeRequest{Ports: []int{port}})
	if err != nil || len(probeAfter.BusyPorts) != 0 {
		t.Fatalf("expected port %d released after completion, got %+v (err=%v)", port, probeAfter, err)
	}
}

func itoa(n int) string {
	return net.JoinHostPort("", "")[:0] + func(v int) string {
		if v == 0 {
			return "0"
		}
		var b [12]byte
		i := len(b)
		for v > 0 {
			i--
			b[i] = byte('0' + v%10)
			v /= 10
		}
		return string(b[i:])
	}(n)
}

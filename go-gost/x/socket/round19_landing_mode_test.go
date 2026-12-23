package socket

import "testing"

func TestRound19PlanBLandingCommandAllowlistAndSkipConnEnum(t *testing.T) {
	for _, blocked := range []string{
		"AddService", "UpdateService", "DeleteService", "PauseService", "ResumeService",
		"AddChains", "UpdateChains", "DeleteChains",
		"AddLimiters", "AddCLimiters", "SetProtocol",
		"TcpPing", "UdpPing", "EchoProbe", "CheckService", "ServiceMonitorCheck",
	} {
		if IsLandingAgentCommandAllowed(blocked) {
			t.Fatalf("expected %s blocked locally in landing mode", blocked)
		}
	}
	for _, allowed := range []string{
		"SpeedtestListen", "SpeedtestRun", "SpeedtestStop", "PortProbe", "UpgradeAgent", "RollbackAgent", "Ping", "Heartbeat",
	} {
		if !IsLandingAgentCommandAllowed(allowed) {
			t.Fatalf("expected %s allowed in landing mode", allowed)
		}
	}

	r := NewWebSocketReporter("https://127.0.0.1:1", "sec")
	r.landingMode = true
	info := r.collectSystemInfo()
	if info.TCPConns != 0 || info.UDPConns != 0 {
		t.Fatalf("expected landingMode to skip /proc/net socket enumeration (TCPConns=0, UDPConns=0), got tcp=%d udp=%d", info.TCPConns, info.UDPConns)
	}
}

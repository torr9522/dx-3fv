package socket

import (
	"strings"
	"testing"
)

func TestDX3FV0159_AgentLogNoiseSuppressionAndSecretRedaction(t *testing.T) {
	t.Setenv("DX3FV_VERBOSE_LOG", "")
	if isVerboseAgentLogEnabled() {
		t.Fatalf("expected verbose agent log disabled by default")
	}
	for _, noisy := range []string{"TcpPing", "UdpPing", "GetService", "Ping", "Heartbeat"} {
		if shouldLogIncomingCommand(noisy) {
			t.Fatalf("expected routine probe command %s to be suppressed by default", noisy)
		}
	}
	for _, important := range []string{"AddService", "UpdateService", "DeleteService", "PauseService", "ResumeService", "UpgradeAgent", "RollbackAgent"} {
		if !shouldLogIncomingCommand(important) {
			t.Fatalf("expected mutation/lifecycle command %s to remain logged", important)
		}
	}
	redacted := sanitizeCommandLogJSON([]byte(`{"type":"UpgradeAgent","data":{"downloadUrl":"https://panel.example/pkg?secret=supersecret123","secret":"topsecret"}}`))
	if strings.Contains(redacted, "supersecret123") || strings.Contains(redacted, "topsecret") {
		t.Fatalf("expected secrets redacted from command log, got: %s", redacted)
	}

	t.Setenv("DX3FV_VERBOSE_LOG", "1")
	if !isVerboseAgentLogEnabled() || !shouldLogIncomingCommand("TcpPing") {
		t.Fatalf("expected DX3FV_VERBOSE_LOG=1 to enable verbose TcpPing logging")
	}
}

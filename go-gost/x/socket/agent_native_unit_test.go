package socket

import (
	"strings"
	"testing"
)

func TestManagedAgentRestartScriptDetectsNativeAndLegacyUnits(t *testing.T) {
	mgr := agentServiceManager{kind: "systemd", control: "/usr/bin/systemctl"}
	nativeScript := buildManagedAgentRestartScript(mgr, "/tmp/a.new", "/opt/dx-3fv-agent/current/dx-3fv-agent", false)
	if !strings.Contains(nativeScript, "stop dx-3fv-agent") || !strings.Contains(nativeScript, "start dx-3fv-agent") {
		t.Fatalf("expected dx-3fv-agent systemd unit, got: %s", nativeScript)
	}
	legacyScript := buildManagedAgentRestartScript(mgr, "/tmp/a.new", "/etc/flux_agent/flux_agent", false)
	if !strings.Contains(legacyScript, "stop flux_agent") || !strings.Contains(legacyScript, "start flux_agent") {
		t.Fatalf("expected flux_agent compat unit, got: %s", legacyScript)
	}
}

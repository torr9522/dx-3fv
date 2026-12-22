package handler

import "testing"

func TestBuildTunnelServicePayloadUsesTCPListenAddrForNATPublicConnectIP(t *testing.T) {
	node := &nodeRecord{
		ID:            2,
		Name:          "QHIX2-前海NAT",
		ServerIP:      "203.0.113.20",
		ServerIPv4:    "203.0.113.20",
		TCPListenAddr: "0.0.0.0",
	}
	chainNode := tunnelRuntimeNode{
		NodeID:    2,
		ChainType: 3,
		Port:      38052,
		Protocol:  "tcp",
		ConnectIP: "203.0.113.20",
	}
	svcs := buildTunnelChainServiceConfig(4, chainNode, node, 0)
	if len(svcs) != 1 {
		t.Fatalf("expected 1 service, got %d", len(svcs))
	}
	addr, _ := svcs[0]["addr"].(string)
	if addr != "0.0.0.0:38052" {
		t.Fatalf("expected NAT listener addr 0.0.0.0:38052, got %q", addr)
	}
}

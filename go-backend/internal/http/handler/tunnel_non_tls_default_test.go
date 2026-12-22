package handler

import "testing"

func TestTunnelProtocolDefaultsToNonTLSTCP(t *testing.T) {
	if isTCPTunnelProtocol("") {
		t.Fatalf("empty protocol (defaulting to tcp) must preserve non-TLS no-nodelay contract")
	}
	if isTCPTunnelProtocol("tcp") {
		t.Fatalf("plain tcp protocol must preserve GOST relay non-TLS no-nodelay contract")
	}
	if isTLSTunnelProtocol("") {
		t.Fatalf("empty protocol must never implicitly fall back to tls")
	}
	if !isTLSTunnelProtocol("tls") {
		t.Fatalf("explicit tls protocol must remain recognized for compatibility")
	}
	node := &nodeRecord{ID: 2, Name: "exit", ServerIP: "198.51.100.2"}
	svcs := buildTunnelChainServiceConfig(9, tunnelRuntimeNode{
		NodeID:    2,
		Port:      38051,
		Protocol:  "",
		ChainType: 3,
	}, node, 1)
	if len(svcs) != 1 {
		t.Fatalf("expected 1 chain service, got %d", len(svcs))
	}
	listener, _ := svcs[0]["listener"].(map[string]interface{})
	if listener["type"] != "tcp" {
		t.Fatalf("listener type=%v want tcp", listener["type"])
	}
	handlerCfg, _ := svcs[0]["handler"].(map[string]interface{})
	meta, _ := handlerCfg["metadata"].(map[string]interface{})
	if _, hasNodelay := meta["nodelay"]; hasNodelay {
		t.Fatalf("plain tcp tunnel must not set GOST relay nodelay, got %#v", meta)
	}
}

package socket

import (
	"net"
	"testing"

	"github.com/go-gost/core/service"
	"github.com/go-gost/x/registry"
)

type stubCheckService struct{}

func (s *stubCheckService) Addr() net.Addr { return nil }
func (s *stubCheckService) Serve() error   { return nil }
func (s *stubCheckService) Close() error   { return nil }

func TestDX3FV0171_TcpPingHostAndCheckService(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			_ = c.Close()
		}
	}()

	addr := ln.Addr().(*net.TCPAddr)
	avg, loss, okCount, err := tcpPingHost("127.0.0.1", addr.Port, 5, 1000)
	if err != nil {
		t.Fatalf("tcpPingHost failed: %v", err)
	}
	if okCount != 5 || loss != 0 || avg <= 0 {
		t.Fatalf("unexpected tcpPingHost result: avg=%v loss=%v ok=%d", avg, loss, okCount)
	}

	// Verify CheckService reports registered vs missing services cleanly without loopback dial.
	svcName := "dx3fv_0171_test_svc_tcp"
	registry.ServiceRegistry().Unregister(svcName)
	defer registry.ServiceRegistry().Unregister(svcName)
	if err := registry.ServiceRegistry().Register(svcName, service.Service(&stubCheckService{})); err != nil {
		t.Fatal(err)
	}
	rep := &WebSocketReporter{}
	resp, err := rep.handleCheckService(map[string]interface{}{
		"names": []string{svcName, "dx3fv_0171_missing_svc_tcp"},
	})
	if err != nil {
		t.Fatalf("handleCheckService failed: %v", err)
	}
	if !resp.Statuses[svcName] || resp.Statuses["dx3fv_0171_missing_svc_tcp"] {
		t.Fatalf("unexpected CheckService statuses: %+v", resp.Statuses)
	}
}

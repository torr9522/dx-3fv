package socket

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	corelogger "github.com/go-gost/core/logger"
	"github.com/go-gost/x/config"
	xlogger "github.com/go-gost/x/logger"
	_ "github.com/go-gost/x/connector/http"
	_ "github.com/go-gost/x/dialer/tcp"
	_ "github.com/go-gost/x/handler/forward/local"
	_ "github.com/go-gost/x/listener/tcp"
	_ "github.com/go-gost/x/listener/udp"
	"github.com/go-gost/x/registry"
)

func startTaggedEchoTCP(t *testing.T, tag string, blackhole bool) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen %s: %v", tag, err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				if blackhole {
					buf := make([]byte, 1024)
					for {
						if _, err := conn.Read(buf); err != nil {
							return
						}
					}
				}
				sc := bufio.NewScanner(conn)
				for sc.Scan() {
					_, _ = fmt.Fprintf(conn, "OK:%s:%s\n", tag, sc.Text())
				}
			}(c)
		}
	}()
	return ln.Addr().String(), func() { _ = ln.Close() }
}

func reserveFreeTCPAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func makeTCPForwardCfg(name, listenAddr, targetAddr string) config.ServiceConfig {
	return config.ServiceConfig{
		Name:     name,
		Addr:     listenAddr,
		Handler:  &config.HandlerConfig{Type: "tcp"},
		Listener: &config.ListenerConfig{Type: "tcp"},
		Forwarder: &config.ForwarderConfig{
			Nodes: []*config.ForwardNodeConfig{
				{Name: "target", Addr: targetAddr},
			},
		},
	}
}

func pingConn(c net.Conn, msg string, timeout time.Duration) (string, error) {
	_ = c.SetDeadline(time.Now().Add(timeout))
	if _, err := fmt.Fprintf(c, "%s\n", msg); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	return strings.TrimSpace(line), err
}

func TestDX3FV0227ActiveConnLifecycleOnSwitchPauseDeleteAndFailure(t *testing.T) {
	corelogger.SetDefault(xlogger.Nop())
	origCfg := config.Global()
	t.Cleanup(func() {
		config.Set(origCfg)
	})
	config.Set(&config.Config{})

	oldAddr, closeOld := startTaggedEchoTCP(t, "OLD", false)
	defer closeOld()
	newAddr, closeNew := startTaggedEchoTCP(t, "NEW", false)
	defer closeNew()
	bhAddr, closeBH := startTaggedEchoTCP(t, "BH", true)
	defer closeBH()

	listenA := reserveFreeTCPAddr(t)
	listenB := reserveFreeTCPAddr(t)
	svcA := "dx3fv_0227_svc_a"
	svcB := "dx3fv_0227_svc_b"
	defer func() {
		registry.ServiceRegistry().Unregister(svcA)
		registry.ServiceRegistry().Unregister(svcB)
	}()

	if err := updateServices(updateServicesRequest{
		Data: []config.ServiceConfig{
			makeTCPForwardCfg(svcA, listenA, oldAddr),
			makeTCPForwardCfg(svcB, listenB, oldAddr),
		},
	}); err != nil {
		t.Fatalf("create services: %v", err)
	}

	connA, err := net.DialTimeout("tcp", listenA, 2*time.Second)
	if err != nil {
		t.Fatalf("dial A: %v", err)
	}
	defer connA.Close()
	connB, err := net.DialTimeout("tcp", listenB, 2*time.Second)
	if err != nil {
		t.Fatalf("dial B: %v", err)
	}
	defer connB.Close()

	if got, err := pingConn(connA, "p1", 2*time.Second); err != nil || got != "OK:OLD:p1" {
		t.Fatalf("pre A: got=%q err=%v", got, err)
	}
	if got, err := pingConn(connB, "p1", 2*time.Second); err != nil || got != "OK:OLD:p1" {
		t.Fatalf("pre B: got=%q err=%v", got, err)
	}

	// 1. Unchanged update must NOT terminate connA
	if err := updateServices(updateServicesRequest{Data: []config.ServiceConfig{makeTCPForwardCfg(svcA, listenA, oldAddr)}}); err != nil {
		t.Fatalf("unchanged update: %v", err)
	}
	if got, err := pingConn(connA, "unchanged", 2*time.Second); err != nil || got != "OK:OLD:unchanged" {
		t.Fatalf("unchanged update broke connA: got=%q err=%v", got, err)
	}

	// 2. Failed update must NOT terminate connA and must restore listener
	badCfg := makeTCPForwardCfg(svcA, listenA, newAddr)
	badCfg.Handler = &config.HandlerConfig{Type: "nonexistent_handler_type"}
	if err := updateServices(updateServicesRequest{Data: []config.ServiceConfig{badCfg}}); err == nil {
		t.Fatalf("expected invalid handler update to fail")
	}
	if got, err := pingConn(connA, "after_fail", 2*time.Second); err != nil || got != "OK:OLD:after_fail" {
		t.Fatalf("failed update broke existing connA: got=%q err=%v", got, err)
	}

	// 3. Valid landing switch (OLD -> NEW) on svcA MUST immediately terminate connA,
	//    route new connections on listenA to NEW, AND keep connB (same OLD target) alive!
	if err := updateServices(updateServicesRequest{Data: []config.ServiceConfig{makeTCPForwardCfg(svcA, listenA, newAddr)}}); err != nil {
		t.Fatalf("switch A to NEW: %v", err)
	}
	if got, err := pingConn(connA, "stale", 500*time.Millisecond); err == nil {
		t.Fatalf("expected old connA terminated after landing switch, but still got %q", got)
	}
	connA2, err := net.DialTimeout("tcp", listenA, 2*time.Second)
	if err != nil {
		t.Fatalf("dial A2: %v", err)
	}
	defer connA2.Close()
	if got, err := pingConn(connA2, "fresh", 2*time.Second); err != nil || got != "OK:NEW:fresh" {
		t.Fatalf("new connA2 expected NEW, got=%q err=%v", got, err)
	}
	if got, err := pingConn(connB, "still_alive", 2*time.Second); err != nil || got != "OK:OLD:still_alive" {
		t.Fatalf("sibling svcB (same OLD target) was disrupted: got=%q err=%v", got, err)
	}

	// 4. Pause svcA MUST immediately terminate active connA2 without tcpkill, while svcB stays alive
	if err := pauseServices(pauseServicesRequest{Services: []string{svcA}}); err != nil {
		t.Fatalf("pause svcA: %v", err)
	}
	if got, err := pingConn(connA2, "after_pause", 500*time.Millisecond); err == nil {
		t.Fatalf("expected connA2 terminated after pause, got %q", got)
	}
	if got, err := pingConn(connB, "after_pause_B", 2*time.Second); err != nil || got != "OK:OLD:after_pause_B" {
		t.Fatalf("pause svcA disrupted svcB: got=%q err=%v", got, err)
	}

	// 5. Switch from silently blackholed landing to NEW MUST terminate hanging conn immediately
	if err := updateServices(updateServicesRequest{Data: []config.ServiceConfig{makeTCPForwardCfg(svcA, listenA, bhAddr)}}); err != nil {
		t.Fatalf("switch A to BH: %v", err)
	}
	connBH, err := net.DialTimeout("tcp", listenA, 2*time.Second)
	if err != nil {
		t.Fatalf("dial BH: %v", err)
	}
	defer connBH.Close()
	_, _ = fmt.Fprintf(connBH, "hang\n")
	readDone := make(chan error, 1)
	go func() {
		buf := make([]byte, 64)
		_, rerr := connBH.Read(buf)
		readDone <- rerr
	}()
	time.Sleep(50 * time.Millisecond)
	if err := updateServices(updateServicesRequest{Data: []config.ServiceConfig{makeTCPForwardCfg(svcA, listenA, newAddr)}}); err != nil {
		t.Fatalf("switch BH to NEW: %v", err)
	}
	select {
	case rerr := <-readDone:
		if rerr == nil {
			t.Fatalf("expected error/EOF on blackholed conn after switch")
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("blackholed old TCP connection was not terminated promptly on landing switch")
	}

	// 6. Delete svcB MUST immediately terminate active connB
	if err := deleteServices(deleteServicesRequest{Services: []string{svcB}}); err != nil {
		t.Fatalf("delete svcB: %v", err)
	}
	if got, err := pingConn(connB, "after_delete", 500*time.Millisecond); err == nil {
		t.Fatalf("expected connB terminated after delete, got %q", got)
	}
}

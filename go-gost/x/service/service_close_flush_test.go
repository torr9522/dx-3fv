package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/go-gost/core/observer/stats"
	xstats "github.com/go-gost/x/observer/stats"
)

func TestServiceCloseAndContextCancelFlushPendingTrafficWithoutDoubleCounting(t *testing.T) {
	mgr := GetGlobalTrafficManager()
	svcName := "dx3fv_0151_close_flush_test_svc"

	// Clean any prior map entry for this synthetic service name
	mgr.mu.Lock()
	delete(mgr.serviceTraffic, svcName)
	mgr.mu.Unlock()
	defer func() {
		mgr.mu.Lock()
		delete(mgr.serviceTraffic, svcName)
		mgr.mu.Unlock()
	}()

	st := xstats.NewStats(true)
	st.Add(stats.KindInputBytes, 146)
	st.Add(stats.KindOutputBytes, 32768)

	svc := &defaultService{
		name: svcName,
		status: &Status{
			stats: st,
		},
	}

	// Simulate concurrent Close() and observer ctx.Done() cancellation after service unregistration.
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-ctx.Done()
		svc.flushPendingTraffic(true)
	}()
	go func() {
		defer wg.Done()
		cancel()
		_ = svc.Close()
	}()
	wg.Wait()

	// Verify exact byte count flushed once (no loss, no double-count).
	mgr.mu.RLock()
	tr := mgr.serviceTraffic[svcName]
	mgr.mu.RUnlock()
	if tr == nil {
		t.Fatalf("expected pending traffic flushed on close for %s, got nil", svcName)
	}
	tr.mu.Lock()
	up, down := tr.UpBytes, tr.DownBytes
	tr.mu.Unlock()
	if up != 32768 || down != 146 {
		t.Fatalf("expected flushed (up=32768, down=146), got (up=%d, down=%d)", up, down)
	}

	// Verify stats were zeroed so subsequent close calls do not double-count.
	_ = svc.Close()
	time.Sleep(10 * time.Millisecond)
	tr.mu.Lock()
	up2, down2 := tr.UpBytes, tr.DownBytes
	tr.mu.Unlock()
	if up2 != 32768 || down2 != 146 {
		t.Fatalf("double-count on repeated Close: got (up=%d, down=%d)", up2, down2)
	}
}

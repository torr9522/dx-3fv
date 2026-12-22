package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/go-gost/x/config"
)

func TestGlobalTrafficManagerStopFlushesBufferedTrafficToOutbox(t *testing.T) {
	origPersist := config.PersistPath()
	defer config.SetPersistPath(origPersist)

	dir := t.TempDir()
	config.SetPersistPath(filepath.Join(dir, "gost.json"))

	ctx, cancel := context.WithCancel(context.Background())
	mgr := &GlobalTrafficManager{
		serviceTraffic: map[string]*ServiceTraffic{
			"1_1_tcp": {ServiceName: "1_1_tcp", UpBytes: 4096, DownBytes: 8192},
		},
		ctx:    ctx,
		cancel: cancel,
	}

	mgr.Stop()

	q, err := loadTrafficOutboxQueue()
	if err != nil {
		t.Fatalf("loadTrafficOutboxQueue failed: %v", err)
	}
	if len(q.Batches) != 1 || len(q.Batches[0].Items) != 1 {
		t.Fatalf("expected 1 flushed outbox batch with 1 item, got %+v", q)
	}
	item := q.Batches[0].Items[0]
	if item.N != "1_1_tcp" || item.U != 4096 || item.D != 8192 {
		t.Fatalf("unexpected flushed item: %+v", item)
	}
	up, down := mgr.GetServiceTraffic("1_1_tcp")
	if up != 0 || down != 0 {
		t.Fatalf("expected in-memory counters zeroed after flush, got up=%d down=%d", up, down)
	}
}

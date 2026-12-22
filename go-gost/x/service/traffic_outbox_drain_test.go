package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/go-gost/x/config"
)

func TestCollectAndReportDrainsBacklogUnderContinuousTraffic(t *testing.T) {
	dir := t.TempDir()
	prevPersist := config.PersistPath()
	config.SetPersistPath(filepath.Join(dir, "gost.json"))
	defer config.SetPersistPath(prevPersist)

	var received atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	origURL := httpReportURL
	httpReportURL = srv.URL + "/flow/upload?secret=test-secret"
	defer func() { httpReportURL = origURL }()

	for i := 0; i < 5; i++ {
		if _, err := newTrafficOutbox([]TrafficReportItem{{N: "1_1_0_tcp", U: 100, D: 200}}); err != nil {
			t.Fatal(err)
		}
	}

	m := &GlobalTrafficManager{
		ctx:            context.Background(),
		serviceTraffic: map[string]*ServiceTraffic{"1_1_0_tcp": {ServiceName: "1_1_0_tcp", UpBytes: 50, DownBytes: 60}},
	}
	m.collectAndReport()

	if got := received.Load(); got != 6 {
		t.Fatalf("expected all 5 backlogged + 1 live batch (6) sent in one tick, got %d", got)
	}
	rem, err := loadTrafficOutbox()
	if err != nil {
		t.Fatal(err)
	}
	if rem != nil {
		t.Fatalf("expected outbox queue completely drained, still had report %s", rem.ReportID)
	}
}

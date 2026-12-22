package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-gost/x/config"
)

func TestTrafficOutboxQuarantinesCorruptJSON(t *testing.T) {
	dir := t.TempDir()
	origPersist := config.PersistPath()
	config.SetPersistPath(filepath.Join(dir, "gost.json"))
	t.Cleanup(func() { config.SetPersistPath(origPersist) })

	outboxFile := trafficOutboxPath()
	if err := os.WriteFile(outboxFile, []byte("{corrupt-json"), 0600); err != nil {
		t.Fatal(err)
	}
	queue, err := loadTrafficOutboxQueue()
	if err != nil {
		t.Fatalf("corrupt outbox must not wedge loader: %v", err)
	}
	if len(queue.Batches) != 0 {
		t.Fatalf("expected empty queue after quarantine, got %d", len(queue.Batches))
	}
	matches, _ := filepath.Glob(outboxFile + ".corrupt.*")
	if len(matches) != 1 {
		t.Fatalf("expected 1 quarantined file, got %v", matches)
	}
	if _, err := newTrafficOutbox([]TrafficReportItem{{N: "svc1", U: 10, D: 20}}); err != nil {
		t.Fatalf("newTrafficOutbox after quarantine failed: %v", err)
	}
}

func TestTrafficOutboxSkipsInvalidEntriesWithoutBlockingValidBatches(t *testing.T) {
	dir := t.TempDir()
	origPersist := config.PersistPath()
	config.SetPersistPath(filepath.Join(dir, "gost.json"))
	t.Cleanup(func() { config.SetPersistPath(origPersist) })

	raw := `{"batches":[{"reportId":"","items":[]},{"reportId":"0123456789abcdef0123456789abcdef","items":[{"n":"svc2","u":5,"d":7}],"createdTime":1700000000000}]}`
	if err := os.WriteFile(trafficOutboxPath(), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	queue, err := loadTrafficOutboxQueue()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(queue.Batches) != 1 || queue.Batches[0].ReportID != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("expected valid batch preserved, got %#v", queue.Batches)
	}
}

package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPersistSkipsIdenticalDiskWrite(t *testing.T) {
	origPath := PersistPath()
	defer SetPersistPath(origPath)

	dir := t.TempDir()
	path := filepath.Join(dir, "gost.json")
	SetPersistPath(path)
	EnablePersist()

	Set(&Config{Services: []*ServiceConfig{{Name: "svc-dedup", Addr: "127.0.0.1:19999"}}})
	if err := persist(); err != nil {
		t.Fatalf("first persist failed: %v", err)
	}
	st1, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat after first persist failed: %v", err)
	}
	// Backdate mtime to prove identical second persist does not touch disk
	past := time.Now().Add(-10 * time.Second).Truncate(time.Second)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatalf("chtimes failed: %v", err)
	}
	if err := persist(); err != nil {
		t.Fatalf("second identical persist failed: %v", err)
	}
	st2, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat after second persist failed: %v", err)
	}
	if !st2.ModTime().Equal(past) {
		t.Fatalf("expected identical persist skipped without touching file (mtime=%v, want=%v)", st2.ModTime(), past)
	}
	_ = st1

	// If file is removed externally, persist must recreate it even with same hash
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if err := persist(); err != nil {
		t.Fatalf("persist after external delete failed: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected file recreated after external deletion: %v", err)
	}
}

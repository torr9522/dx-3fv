package socket

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateLocalConfigJSONEnforces0600(t *testing.T) {
	dir := t.TempDir()
	prevWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer func() { _ = os.Chdir(prevWd) }()

	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"addr":"https://example.com","secret":"s","http":0,"tls":0,"socks":0}`), 0644); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	if err := updateLocalConfigJSON(0, 0, 0); err != nil {
		t.Fatalf("updateLocalConfigJSON: %v", err)
	}
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600, got %o", info.Mode().Perm())
	}
}

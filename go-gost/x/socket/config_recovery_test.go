package socket

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuarantineCorruptJSONConfigBacksUpAndResets(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "gost.json")
	if err := os.WriteFile(p, []byte("BROKEN_NOT_JSON{{{"), 0600); err != nil {
		t.Fatal(err)
	}
	recovered, backup, err := QuarantineCorruptJSONConfig(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !recovered {
		t.Fatalf("expected corrupt config to be quarantined")
	}
	if backup == "" || !strings.HasPrefix(filepath.Base(backup), "gost.json.corrupt.") {
		t.Fatalf("unexpected backup path: %q", backup)
	}
	orig, err := os.ReadFile(backup)
	if err != nil || string(orig) != "BROKEN_NOT_JSON{{{" {
		t.Fatalf("backup content mismatch: %q err=%v", string(orig), err)
	}
	reset, err := os.ReadFile(p)
	if err != nil || strings.TrimSpace(string(reset)) != "{}" {
		t.Fatalf("reset config mismatch: %q err=%v", string(reset), err)
	}
}

func TestQuarantineCorruptJSONConfigPreservesValidJSON(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "gost.json")
	content := `{"services":[{"name":"svc1"}]}`
	if err := os.WriteFile(p, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	recovered, backup, err := QuarantineCorruptJSONConfig(p)
	if err != nil || recovered || backup != "" {
		t.Fatalf("valid JSON should not be touched: recovered=%v backup=%q err=%v", recovered, backup, err)
	}
	got, err := os.ReadFile(p)
	if err != nil || string(got) != content {
		t.Fatalf("valid JSON modified: %q err=%v", string(got), err)
	}
}

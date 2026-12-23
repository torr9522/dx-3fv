package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRound19PlanBConfigModeValidation(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return p
	}
	// Legacy config without mode -> defaults to normal (100% backward compatible)
	cfg1, err := LoadConfig(write("legacy.json", `{"addr":"https://panel.example.com","secret":"s1"}`))
	if err != nil || cfg1.Mode != AgentModeNormal {
		t.Fatalf("expected legacy config -> normal, got %+v err=%v", cfg1, err)
	}
	// Explicit landing mode with 15s interval
	cfg2, err := LoadConfig(write("landing.json", `{"addr":"https://panel.example.com","secret":"s2","mode":"landing","metric_interval_sec":15}`))
	if err != nil || cfg2.Mode != AgentModeLanding || cfg2.MetricIntervalSec != 15 {
		t.Fatalf("expected landing mode, got %+v err=%v", cfg2, err)
	}
	// Corrupted/invalid mode MUST fail closed (never silently fall back to full forwarding mode!)
	if _, err := LoadConfig(write("bad.json", `{"addr":"https://panel.example.com","secret":"s3","mode":"landng_typo"}`)); err == nil {
		t.Fatalf("expected invalid mode to fail closed")
	}
}

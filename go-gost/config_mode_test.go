package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeAgentMode(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", AgentModeNormal, false},
		{"normal", AgentModeNormal, false},
		{"NORMAL", AgentModeNormal, false},
		{"landing", AgentModeLanding, false},
		{" Landing ", AgentModeLanding, false},
		{"probe", "", true},
		{"entry", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeAgentMode(tc.in)
		if tc.wantErr && err == nil {
			t.Fatalf("NormalizeAgentMode(%q) expected error, got %q", tc.in, got)
		}
		if !tc.wantErr && (err != nil || got != tc.want) {
			t.Fatalf("NormalizeAgentMode(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
}

func TestResolveEffectiveAgentModeCorruptionAndLegacyCompat(t *testing.T) {
	// 1. Legacy normal agent (no mode field, no marker, no env) -> normal (100% compatible)
	dLegacy := t.TempDir()
	if got, err := ResolveEffectiveAgentMode(dLegacy, "", ""); err != nil || got != AgentModeNormal {
		t.Fatalf("legacy normal compat failed: got=%q err=%v", got, err)
	}

	// 2. Installed landing agent (.agent-mode=landing) whose config.json lost mode field -> FAIL CLOSED!
	dLandMissing := t.TempDir()
	if err := os.WriteFile(filepath.Join(dLandMissing, AgentModeMarkerFile), []byte("landing\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveEffectiveAgentMode(dLandMissing, "", ""); err == nil || !strings.Contains(err.Error(), "拒绝静默回退") {
		t.Fatalf("expected fail-closed on landing marker + missing config mode, got=(%q, %v)", got, err)
	}

	// 3. Installed landing agent (.agent-mode=landing) tampered to config mode=normal -> FAIL CLOSED!
	if got, err := ResolveEffectiveAgentMode(dLandMissing, "normal", ""); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("expected fail-closed on landing marker + config normal, got=(%q, %v)", got, err)
	}

	// 4. Installed landing agent (.agent-mode=landing + config mode=landing) -> landing OK!
	if got, err := ResolveEffectiveAgentMode(dLandMissing, "landing", "landing"); err != nil || got != AgentModeLanding {
		t.Fatalf("valid landing mode failed: got=%q err=%v", got, err)
	}

	// 5. Corrupted .agent-mode marker -> FAIL CLOSED!
	dBadMarker := t.TempDir()
	if err := os.WriteFile(filepath.Join(dBadMarker, AgentModeMarkerFile), []byte("corrupt_xyz\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveEffectiveAgentMode(dBadMarker, "landing", ""); err == nil {
		t.Fatalf("expected fail-closed on corrupted marker, got=%q", got)
	}
}

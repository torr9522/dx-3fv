package handler

import (
	"path/filepath"
	"testing"

	"go-backend/internal/store/repo"
)

func TestPersonalSingleLandingPolicyAndLegacyPreservation(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	h := New(r, "test-jwt-secret")

	// Single landing allowed on create
	if err := h.validatePersonalSingleLanding("192.0.2.50:41001", ""); err != nil {
		t.Fatalf("expected single landing allowed, got %v", err)
	}
	// Multi-landing rejected on create in personal mode
	if err := h.validatePersonalSingleLanding("192.0.2.50:41001,192.0.2.50:41002", ""); err == nil {
		t.Fatalf("expected multi-landing rejected on create")
	}
	if err := h.validatePersonalSingleLanding("192.0.2.50:41001\n192.0.2.50:41002", ""); err == nil {
		t.Fatalf("expected newline multi-landing rejected on create")
	}
	// Legacy multi-landing row untouched during ordinary edit is safely preserved
	legacy := "192.0.2.50:41001,192.0.2.50:41002"
	if err := h.validatePersonalSingleLanding(legacy, legacy); err != nil {
		t.Fatalf("expected untouched legacy multi-landing preserved, got %v", err)
	}
	// Legacy multi-landing simplified down to 1 target is allowed
	if err := h.validatePersonalSingleLanding("192.0.2.50:41001", legacy); err != nil {
		t.Fatalf("expected simplifying legacy multi-landing to 1 target allowed, got %v", err)
	}
	// Modifying a single-landing rule into multi-landing is rejected
	if err := h.validatePersonalSingleLanding(legacy, "192.0.2.50:41001"); err == nil {
		t.Fatalf("expected expanding single landing into multi-landing rejected")
	}
}

package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go-backend/internal/store/model"
)

func TestDX3FV0211_ActiveIXRouteEditFailsFastWhenIXOfflineWithoutDegradingRoute(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	route := createIXRouteThroughHandler(t, agent, profile.ID, "R10-OfflineGuard", 24521, 38001)

	if err := agent.h.repo.DB().Model(&model.IXPathProfile{}).Where("id = ?", profile.ID).Update("ix_node_id", 999).Error; err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := ixPortRequest(t, http.MethodPost, "/api/v1/ix-route/update", map[string]interface{}{
		"id":            route.ID,
		"pathProfileId": profile.ID,
		"name":          "R10-OfflineAttempt",
		"entryPort":     route.EntryPort,
		"ixPort":        route.IXPublicPort,
		"landingHost":   "127.0.0.1",
		"landingPort":   8082,
		"protocolMode":  route.ProtocolMode,
	}, 0)
	agent.h.ixRouteUpdate(rec, req)
	if code := ixPortResponseCode(t, rec); code == 0 {
		t.Fatalf("expected offline IX edit to fail fast, got success: %s", rec.Body.String())
	}

	stored, err := agent.h.repo.GetIXRoute(route.ID)
	if err != nil || stored == nil {
		t.Fatal(err)
	}
	if stored.ObservedState != "active" || stored.LandingPort != 8080 {
		t.Fatalf("expected route untouched & active after offline fail-fast, got %+v", stored)
	}
	var migCount int64
	_ = agent.h.repo.DB().Model(&model.IXRouteMigration{}).Where("route_id = ?", route.ID).Count(&migCount).Error
	if migCount != 0 {
		t.Fatalf("expected 0 migration rows created when node offline, got %d", migCount)
	}

	if err := agent.h.repo.DB().Model(&model.IXPathProfile{}).Where("id = ?", profile.ID).Update("ix_node_id", 2).Error; err != nil {
		t.Fatal(err)
	}
	rec2 := httptest.NewRecorder()
	req2 := ixPortRequest(t, http.MethodPost, "/api/v1/ix-route/update", map[string]interface{}{
		"id":            route.ID,
		"pathProfileId": profile.ID,
		"name":          "R10-RecoveredEdit",
		"entryPort":     route.EntryPort,
		"ixPort":        route.IXPublicPort,
		"landingHost":   "127.0.0.1",
		"landingPort":   8082,
		"protocolMode":  route.ProtocolMode,
	}, 0)
	agent.h.ixRouteUpdate(rec2, req2)
	if code := ixPortResponseCode(t, rec2); code != 0 {
		t.Fatalf("expected subsequent edit after IX online to succeed, got code=%d body=%s", code, rec2.Body.String())
	}
}

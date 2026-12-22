package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0209_MetadataOnlyActiveIXRouteUpdateSkipsMigrationAndAgentRPC(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	route := createIXRouteThroughHandler(t, agent, profile.ID, "R10-MetaOrig", 24501, 38001)

	now := time.Now().UnixMilli()
	if err := agent.h.repo.DB().Create(&model.BusinessHealth{
		BusinessType: businessHealthTypeIXRoute,
		BusinessID:   route.ID,
		Status:       businessHealthStatusHealthy,
		LatencyMS:    31,
		CheckedTime:  now,
		UpdatedTime:  now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	runtimesBefore, err := agent.h.repo.ListIXRouteRuntimes(route.ID)
	if err != nil || len(runtimesBefore) == 0 {
		t.Fatalf("expected runtimes before edit: %+v err=%v", runtimesBefore, err)
	}
	genBefore := runtimesBefore[0].Generation
	cmdsBefore := len(agent.commandsOfType("UpdateService"))

	rec := httptest.NewRecorder()
	req := ixPortRequest(t, http.MethodPost, "/api/v1/ix-route/update", map[string]interface{}{
		"id":             route.ID,
		"pathProfileId":  profile.ID,
		"name":           "R10-MetaRenamed",
		"entryPort":      route.EntryPort,
		"ixPort":         route.IXPublicPort,
		"landingHost":    route.LandingHost,
		"landingPort":    route.LandingPort,
		"protocolMode":   route.ProtocolMode,
		"trafficLimitGb": 12.5,
	}, 0)
	agent.h.ixRouteUpdate(rec, req)
	if code := ixPortResponseCode(t, rec); code != 0 {
		t.Fatalf("metadata-only ixRouteUpdate failed code=%d body=%s", code, rec.Body.String())
	}

	if got := len(agent.commandsOfType("UpdateService")); got != cmdsBefore {
		t.Fatalf("expected 0 UpdateService RPCs on metadata-only ixRouteUpdate, got %d", got-cmdsBefore)
	}
	runtimesAfter, _ := agent.h.repo.ListIXRouteRuntimes(route.ID)
	if len(runtimesAfter) == 0 || runtimesAfter[0].Generation != genBefore {
		t.Fatalf("expected runtime generation %d unchanged, got %+v", genBefore, runtimesAfter)
	}
	var migCount int64
	if err := agent.h.repo.DB().Model(&model.IXRouteMigration{}).Where("route_id = ?", route.ID).Count(&migCount).Error; err != nil {
		t.Fatal(err)
	}
	if migCount != 0 {
		t.Fatalf("expected 0 migration rows for metadata-only edit, got %d", migCount)
	}
	health, _ := agent.h.repo.GetBusinessHealth(businessHealthTypeIXRoute, route.ID)
	if health == nil || health.Status != businessHealthStatusHealthy || health.LatencyMS != 31 {
		t.Fatalf("expected business_health preserved, got %+v", health)
	}
	stored, _ := agent.h.repo.GetIXRoute(route.ID)
	if stored == nil || stored.Name != "R10-MetaRenamed" || stored.TrafficLimitBytes <= 0 {
		t.Fatalf("expected updated name and trafficLimitBytes, got %+v", stored)
	}
}

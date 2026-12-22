package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0210_ActiveIXRouteLandingChangeNotifiesPathChanged(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	route := createIXRouteThroughHandler(t, agent, profile.ID, "R10-HealthSync", 24511, 38001)

	now := time.Now().UnixMilli()
	if err := agent.h.repo.DB().Create(&model.BusinessHealth{
		BusinessType:  businessHealthTypeIXRoute,
		BusinessID:    route.ID,
		Status:        businessHealthStatusTimeout,
		FailureReason: "old landing dead",
		CheckedTime:   now,
		CreatedTime:   now,
		UpdatedTime:   now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.BusinessFaultIncident{
		BusinessType:  businessHealthTypeIXRoute,
		SubType:       "multiport",
		BusinessID:    route.ID,
		BusinessName:  route.Name,
		Status:        "active",
		FailureReason: "old landing dead",
		StartedTime:   now,
		LastSeenTime:  now,
		EndedTime:     0,
	}).Error; err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := ixPortRequest(t, http.MethodPost, "/api/v1/ix-route/update", map[string]interface{}{
		"id":            route.ID,
		"pathProfileId": profile.ID,
		"name":          route.Name,
		"entryPort":     route.EntryPort,
		"ixPort":        route.IXPublicPort,
		"landingHost":   "127.0.0.1",
		"landingPort":   8081,
		"protocolMode":  route.ProtocolMode,
	}, 0)
	agent.h.ixRouteUpdate(rec, req)
	if code := ixPortResponseCode(t, rec); code != 0 {
		t.Fatalf("ixRouteUpdate landing change failed code=%d body=%s", code, rec.Body.String())
	}

	var openCount int64
	if err := agent.h.repo.DB().Model(&model.BusinessFaultIncident{}).
		Where("business_type = ? AND business_id = ? AND status = ? AND ended_time = 0", businessHealthTypeIXRoute, route.ID, "active").
		Count(&openCount).Error; err != nil {
		t.Fatal(err)
	}
	if openCount != 0 {
		t.Fatalf("expected old open fault incident closed on path_changed, still have %d open", openCount)
	}
	health, _ := agent.h.repo.GetBusinessHealth(businessHealthTypeIXRoute, route.ID)
	if health != nil && health.FailureReason == "old landing dead" {
		t.Fatalf("expected stale business_health cleared after landing edit, got %+v", health)
	}
}

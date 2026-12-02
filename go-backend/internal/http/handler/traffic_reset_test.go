package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

func TestTrafficResetAllRequiresAdminAndKeepsRuntime(t *testing.T) {
	h, r := setupTrafficResetHandler(t)

	nonAdmin := trafficResetRequest(http.MethodPost, "/api/v1/traffic/reset-all", `{}`, 2, 1)
	nonAdminResult := httptest.NewRecorder()
	h.trafficResetAll(nonAdminResult, nonAdmin)
	if code := decodeTrafficResetCode(t, nonAdminResult); code != 403 {
		t.Fatalf("non-admin code = %d, want 403", code)
	}
	assertTrafficHandlerValue(t, r, "SELECT in_flow + out_flow FROM forward WHERE id = 20", 300)

	admin := trafficResetRequest(http.MethodPost, "/api/v1/traffic/reset-all", `{}`, 1, 0)
	adminResult := httptest.NewRecorder()
	h.trafficResetAll(adminResult, admin)
	if code := decodeTrafficResetCode(t, adminResult); code != 0 {
		t.Fatalf("admin code = %d, want 0; body=%s", code, adminResult.Body.String())
	}
	assertTrafficHandlerValue(t, r, "SELECT in_flow + out_flow FROM forward WHERE id = 20", 0)
	assertTrafficHandlerValue(t, r, "SELECT in_flow + out_flow FROM ix_route WHERE id = 30", 0)
	assertTrafficHandlerValue(t, r, "SELECT COUNT(*) FROM ix_route_runtime WHERE route_id = 30", 1)
}

func TestIXRouteResetFlowRequiresAdminAndIsolatesRoute(t *testing.T) {
	h, r := setupTrafficResetHandler(t)

	nonAdmin := trafficResetRequest(http.MethodPost, "/api/v1/ix-route/reset-flow", `{"id":30}`, 2, 1)
	nonAdminResult := httptest.NewRecorder()
	h.ixRouteResetFlow(nonAdminResult, nonAdmin)
	if code := decodeTrafficResetCode(t, nonAdminResult); code != 403 {
		t.Fatalf("non-admin code = %d, want 403", code)
	}

	admin := trafficResetRequest(http.MethodPost, "/api/v1/ix-route/reset-flow", `{"id":30}`, 1, 0)
	adminResult := httptest.NewRecorder()
	h.ixRouteResetFlow(adminResult, admin)
	if code := decodeTrafficResetCode(t, adminResult); code != 0 {
		t.Fatalf("admin code = %d, want 0; body=%s", code, adminResult.Body.String())
	}
	assertTrafficHandlerValue(t, r, "SELECT in_flow + out_flow FROM ix_route WHERE id = 30", 0)
	assertTrafficHandlerValue(t, r, "SELECT in_flow + out_flow FROM ix_route WHERE id = 31", 700)
	assertTrafficHandlerValue(t, r, "SELECT COUNT(*) FROM ix_route_runtime WHERE route_id = 30", 1)
}

func TestUserPackageReturnsThreeCategoryTrafficSummary(t *testing.T) {
	h, _ := setupTrafficResetHandler(t)
	req := trafficResetRequest(http.MethodPost, "/api/v1/user/package", `{}`, 1, 0)
	res := httptest.NewRecorder()
	h.userPackage(res, req)

	var payload struct {
		Code int `json:"code"`
		Data struct {
			TrafficSummary struct {
				SinglePortFlow int64 `json:"singlePortFlow"`
				TunnelFlow     int64 `json:"tunnelFlow"`
				MultiportFlow  int64 `json:"multiportFlow"`
				TotalFlow      int64 `json:"totalFlow"`
			} `json:"trafficSummary"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Code != 0 {
		t.Fatalf("code = %d; body=%s", payload.Code, res.Body.String())
	}
	summary := payload.Data.TrafficSummary
	if summary.SinglePortFlow != 300 || summary.TunnelFlow != 700 || summary.MultiportFlow != 1200 || summary.TotalFlow != 2200 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func setupTrafficResetHandler(t *testing.T) (*Handler, *repo.Repository) {
	t.Helper()
	r, err := repo.Open(filepath.Join(t.TempDir(), "traffic-reset-handler.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	statements := []string{
		`INSERT INTO user(id, user, pwd, role_id, exp_time, flow, in_flow, out_flow, flow_reset_time, num, created_time, updated_time, status) VALUES
			(2, 'user-two', 'pwd', 1, 0, 100, 700, 900, 0, 10, 1000, 1000, 1)`,
		`INSERT INTO tunnel(id, name, traffic_ratio, type, protocol, flow, created_time, updated_time, status, in_ip, inx) VALUES (1, 'tunnel', 1, 2, 'tls', 1, 1000, 1000, 1, NULL, 0)`,
		`INSERT INTO user_tunnel(id, user_id, tunnel_id, num, flow, in_flow, out_flow, flow_reset_time, exp_time, status) VALUES (10, 2, 1, 10, 100, 500, 600, 0, 0, 1)`,
		`INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx) VALUES
			(20, 1, 'admin', 'single', 0, '127.0.0.1:80', 'fifo', 100, 200, 1000, 1000, 1, 0),
			(21, 1, 'admin', 'tunnel', 1, '127.0.0.1:81', 'fifo', 300, 400, 1000, 1000, 1, 1)`,
		`INSERT INTO ix_path_profile(id, name, entry_node_id, ix_node_id, entry_pool_id, ix_pool_id, status, created_time, updated_time) VALUES (1, 'path', 1, 2, 1, 2, 1, 1000, 1000)`,
		`INSERT INTO ix_route(id, path_profile_id, name, entry_port, ix_public_port, ix_internal_port, landing_host, landing_port, protocol_mode, desired_state, observed_state, last_error, in_flow, out_flow, created_time, updated_time) VALUES
			(30, 1, 'active-a', 30001, 40001, 40001, '127.0.0.1', 80, 'tcp', 'active', 'active', '', 200, 300, 1000, 1000),
			(31, 1, 'active-b', 30002, 40002, 40002, '127.0.0.1', 81, 'tcp', 'active', 'active', '', 300, 400, 1000, 1000)`,
		`INSERT INTO ix_route_runtime(route_id, node_id, role, protocol, service_name, config, desired_state, observed_state, applied, last_error, generation, created_time, updated_time) VALUES (30, 1, 'entry', 'tcp', 'route-30', '{}', 'active', 'active', 1, '', 1, 1000, 1000)`,
	}
	for _, statement := range statements {
		if err := r.DB().Exec(statement).Error; err != nil {
			t.Fatalf("seed database: %v\nstatement: %s", err, statement)
		}
	}
	return New(r, "test-secret"), r
}

func trafficResetRequest(method, path, body string, actorID int64, roleID int) *http.Request {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	claims := auth.Claims{Sub: strconv.FormatInt(actorID, 10), RoleID: roleID}
	return req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, claims))
}

func decodeTrafficResetCode(t *testing.T, res *httptest.ResponseRecorder) int {
	t.Helper()
	var payload struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, res.Body.String())
	}
	return payload.Code
}

func assertTrafficHandlerValue(t *testing.T, r *repo.Repository, query string, want int64) {
	t.Helper()
	var got int64
	if err := r.DB().Raw(query).Scan(&got).Error; err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	if got != want {
		t.Fatalf("query %q returned %d, want %d", query, got, want)
	}
}

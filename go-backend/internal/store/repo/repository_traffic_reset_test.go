package repo

import (
	"path/filepath"
	"testing"
)

func TestTrafficSummarySeparatesBusinessTypesAndScope(t *testing.T) {
	r := openTrafficResetRepository(t)
	seedTrafficResetData(t, r)

	admin, err := r.GetTrafficSummary(1, true)
	if err != nil {
		t.Fatalf("GetTrafficSummary admin: %v", err)
	}
	if admin.SinglePortFlow != 100 || admin.TunnelFlow != 270 || admin.MultiportFlow != 1100 || admin.TotalFlow != 1470 {
		t.Fatalf("unexpected admin summary: %+v", admin)
	}

	user, err := r.GetTrafficSummary(2, false)
	if err != nil {
		t.Fatalf("GetTrafficSummary user: %v", err)
	}
	if user.SinglePortFlow != 100 || user.TunnelFlow != 200 || user.MultiportFlow != 0 || user.TotalFlow != 300 {
		t.Fatalf("unexpected user summary: %+v", user)
	}
}

func TestResetIXRouteFlowPreservesRuntimeAndOtherRoutes(t *testing.T) {
	r := openTrafficResetRepository(t)
	seedTrafficResetData(t, r)

	if err := r.ResetIXRouteFlow(30, 9000); err != nil {
		t.Fatalf("ResetIXRouteFlow: %v", err)
	}
	assertTrafficResetValue(t, r, "SELECT in_flow FROM ix_route WHERE id = 30", 0)
	assertTrafficResetValue(t, r, "SELECT out_flow FROM ix_route WHERE id = 30", 0)
	assertTrafficResetValue(t, r, "SELECT traffic_reset_at FROM ix_route WHERE id = 30", 9000)
	assertTrafficResetValue(t, r, "SELECT traffic_reset_at FROM ix_route WHERE id = 31", 0)
	assertTrafficResetValue(t, r, "SELECT in_flow FROM ix_route WHERE id = 31", 500)
	assertTrafficResetValue(t, r, "SELECT COUNT(*) FROM ix_route_runtime WHERE route_id = 30", 1)
	assertTrafficResetValue(t, r, "SELECT COUNT(*) FROM ix_port_lease WHERE owner_id = 30", 1)

	if err := r.AddIXRouteFlowBatch(1, []IXRouteFlowDelta{{RouteID: 30, InFlow: 12, OutFlow: 34}}); err != nil {
		t.Fatalf("AddIXRouteFlowBatch after reset: %v", err)
	}
	assertTrafficResetValue(t, r, "SELECT in_flow + out_flow FROM ix_route WHERE id = 30", 46)
}

func TestResetAllTrafficClearsDisplayedCountersOnly(t *testing.T) {
	r := openTrafficResetRepository(t)
	seedTrafficResetData(t, r)

	if err := r.ResetAllTraffic(9100); err != nil {
		t.Fatalf("ResetAllTraffic: %v", err)
	}
	for _, query := range []string{
		"SELECT COALESCE(SUM(in_flow + out_flow), 0) FROM forward",
		"SELECT COALESCE(SUM(in_flow + out_flow), 0) FROM ix_route WHERE desired_state <> 'deleted'",
	} {
		assertTrafficResetValue(t, r, query, 0)
	}
	assertTrafficResetValue(t, r, "SELECT in_flow + out_flow FROM user WHERE id = 2", 1600)
	assertTrafficResetValue(t, r, "SELECT in_flow + out_flow FROM user_tunnel WHERE id = 10", 1100)
	assertTrafficResetValue(t, r, "SELECT in_flow + out_flow FROM ix_route WHERE id = 32", 1500)
	assertTrafficResetValue(t, r, "SELECT COUNT(*) FROM ix_route_runtime", 1)
	assertTrafficResetValue(t, r, "SELECT COUNT(*) FROM ix_port_lease", 1)
	assertTrafficResetValue(t, r, "SELECT COUNT(*) FROM statistics_flow", 1)
	assertTrafficResetValue(t, r, "SELECT MIN(traffic_reset_at) FROM forward", 9100)
	assertTrafficResetValue(t, r, "SELECT MIN(traffic_reset_at) FROM ix_route WHERE desired_state <> 'deleted'", 9100)
	assertTrafficResetValue(t, r, "SELECT traffic_reset_at FROM ix_route WHERE id = 32", 0)

	if err := r.AddFlow(20, 2, 0, 11, 22); err != nil {
		t.Fatalf("AddFlow after reset: %v", err)
	}
	if err := r.AddIXRouteFlowBatch(1, []IXRouteFlowDelta{{RouteID: 30, InFlow: 33, OutFlow: 44}}); err != nil {
		t.Fatalf("AddIXRouteFlowBatch after reset: %v", err)
	}
	summary, err := r.GetTrafficSummary(1, true)
	if err != nil {
		t.Fatalf("GetTrafficSummary after new flow: %v", err)
	}
	if summary.SinglePortFlow != 33 || summary.TunnelFlow != 0 || summary.MultiportFlow != 77 || summary.TotalFlow != 110 {
		t.Fatalf("unexpected post-reset summary: %+v", summary)
	}
}

func openTrafficResetRepository(t *testing.T) *Repository {
	t.Helper()
	r, err := Open(filepath.Join(t.TempDir(), "traffic-reset.db"))
	if err != nil {
		t.Fatalf("open repository: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func seedTrafficResetData(t *testing.T, r *Repository) {
	t.Helper()
	statements := []string{
		`INSERT INTO user(id, user, pwd, role_id, exp_time, flow, in_flow, out_flow, flow_reset_time, num, created_time, updated_time, status) VALUES
			(2, 'owner', 'pwd', 1, 0, 100, 700, 900, 0, 10, 1000, 1000, 1),
			(3, 'other', 'pwd', 1, 0, 100, 100, 200, 0, 10, 1000, 1000, 1)`,
		`INSERT INTO tunnel(id, name, traffic_ratio, type, protocol, flow, created_time, updated_time, status, in_ip, inx) VALUES (1, 'tunnel', 1, 2, 'tls', 1, 1000, 1000, 1, NULL, 0)`,
		`INSERT INTO user_tunnel(id, user_id, tunnel_id, num, flow, in_flow, out_flow, flow_reset_time, exp_time, status) VALUES (10, 2, 1, 10, 100, 500, 600, 0, 0, 1)`,
		`INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx) VALUES
			(20, 2, 'owner', 'single', 0, '127.0.0.1:80', 'fifo', 40, 60, 1000, 1000, 1, 0),
			(21, 2, 'owner', 'tunnel', 1, '127.0.0.1:81', 'fifo', 80, 120, 1000, 1000, 1, 1),
			(22, 3, 'other', 'other-tunnel', 1, '127.0.0.1:82', 'fifo', 30, 40, 1000, 1000, 1, 2)`,
		`INSERT INTO ix_path_profile(id, name, entry_node_id, ix_node_id, entry_pool_id, ix_pool_id, status, created_time, updated_time) VALUES (1, 'path', 1, 2, 1, 2, 1, 1000, 1000)`,
		`INSERT INTO ix_route(id, path_profile_id, name, entry_port, ix_public_port, ix_internal_port, landing_host, landing_port, protocol_mode, desired_state, observed_state, last_error, in_flow, out_flow, created_time, updated_time) VALUES
			(30, 1, 'active-a', 30001, 40001, 40001, '127.0.0.1', 80, 'tcp', 'active', 'active', '', 200, 300, 1000, 1000),
			(31, 1, 'active-b', 30002, 40002, 40002, '127.0.0.1', 81, 'tcp', 'paused', 'paused', '', 500, 100, 1000, 1000),
			(32, 1, 'deleted', 30003, 40003, 40003, '127.0.0.1', 82, 'tcp', 'deleted', 'deleted', '', 700, 800, 1000, 1000)`,
		`INSERT INTO ix_route_runtime(route_id, node_id, role, protocol, service_name, config, desired_state, observed_state, applied, last_error, generation, created_time, updated_time) VALUES (30, 1, 'entry', 'tcp', 'route-30', '{}', 'active', 'active', 1, '', 1, 1000, 1000)`,
		`INSERT INTO ix_port_lease(pool_id, resource_id, node_id, internal_port, protocol, lease_key, owner_type, owner_id, state, created_time, updated_time) VALUES (1, 1, 1, 30001, 'tcp', 'route-30-entry', 'ix_route_entry', 30, 'active', 1000, 1000)`,
		`INSERT INTO statistics_flow(user_id, flow, total_flow, time, created_time) VALUES (2, 123, 456, '12:00', 1000)`,
	}
	for _, statement := range statements {
		if err := r.DB().Exec(statement).Error; err != nil {
			t.Fatalf("seed traffic reset data: %v\nstatement: %s", err, statement)
		}
	}
}

func assertTrafficResetValue(t *testing.T, r *Repository, query string, want int64) {
	t.Helper()
	var got int64
	if err := r.DB().Raw(query).Scan(&got).Error; err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	if got != want {
		t.Fatalf("query %q returned %d, want %d", query, got, want)
	}
}

package repo

import (
	"path/filepath"
	"testing"
	"time"
)

func TestGetRuleUsageSummaryCountsActiveAcrossAllThreeBusinessTypes(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`INSERT INTO forward(user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx) VALUES
		(1, 'admin', 'sp-1', 0, '1.1.1.1:41001', 'fifo', 0, 0, ?, ?, 1, 0),
		(1, 'admin', 'sp-2', 0, '1.1.1.1:41002', 'fifo', 0, 0, ?, ?, 0, 1),
		(1, 'admin', 'tf-1', 10, '1.1.1.1:41001', 'fifo', 0, 0, ?, ?, 1, 2),
		(1, 'admin', 'tf-2', 10, '1.1.1.1:41002', 'fifo', 0, 0, ?, ?, 1, 3),
		(1, 'admin', 'tf-3', 10, '1.1.1.1:41003', 'fifo', 0, 0, ?, ?, 0, 4)`,
		now, now, now, now, now, now, now, now, now, now).Error; err != nil {
		t.Fatalf("insert forwards: %v", err)
	}

	if err := r.DB().Exec(`INSERT INTO ix_route(path_profile_id, name, entry_port, ix_public_port, ix_internal_port, landing_host, landing_port, protocol_mode, desired_state, observed_state, created_time, updated_time) VALUES
		(1, 'mp-1', 20001, 38001, 38001, '1.1.1.1', 41001, 'tcp_udp', 'active', 'active', ?, ?),
		(1, 'mp-2', 20002, 38002, 38002, '1.1.1.1', 41002, 'tcp_udp', 'active', 'active', ?, ?),
		(1, 'mp-3', 20003, 38003, 38003, '1.1.1.1', 41003, 'tcp', 'active', 'active', ?, ?),
		(1, 'mp-4', 20004, 38004, 38004, '1.1.1.1', 41004, 'tcp_udp', 'active', 'active', ?, ?),
		(1, 'mp-paused', 20005, 38005, 38005, '1.1.1.1', 41004, 'tcp_udp', 'paused', 'paused', ?, ?),
		(1, 'mp-del-1', 20006, 38006, 38006, '1.1.1.1', 41004, 'tcp_udp', 'deleted', 'deleted', ?, ?),
		(1, 'mp-del-2', 20007, 38007, 38007, '1.1.1.1', 41004, 'tcp_udp', 'deleted', 'deleted', ?, ?)`,
		now, now, now, now, now, now, now, now, now, now, now, now, now, now).Error; err != nil {
		t.Fatalf("insert ix_route: %v", err)
	}

	adminSummary, err := r.GetRuleUsageSummary(1, true)
	if err != nil {
		t.Fatalf("GetRuleUsageSummary(admin): %v", err)
	}
	if adminSummary.SinglePortCount != 2 || adminSummary.TunnelForwardCount != 3 || adminSummary.MultiportCount != 5 || adminSummary.TotalCount != 10 {
		t.Fatalf("unexpected admin summary: %+v (want 2/3/5/10)", adminSummary)
	}

	userSummary, err := r.GetRuleUsageSummary(1, false)
	if err != nil {
		t.Fatalf("GetRuleUsageSummary(non-admin): %v", err)
	}
	if userSummary.SinglePortCount != 2 || userSummary.TunnelForwardCount != 3 || userSummary.MultiportCount != 0 || userSummary.TotalCount != 5 {
		t.Fatalf("unexpected non-admin summary: %+v (want 2/3/0/5)", userSummary)
	}
}

package handler

import (
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestRedeployLocalNodeRuntimeDoesNotResurrectPausedForwards(t *testing.T) {
	a := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	// user id=1 (admin_user) is seeded by repo.Open
	if err := a.h.repo.DB().Model(&model.Node{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"port": "20000-20020", "status": 1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	// Forward 201 is active (status=1), Forward 202 is paused (status=0)
	if err := a.h.repo.DB().Exec(`
		INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, protocol, traffic_limit_bytes, limit_paused)
		VALUES
		(201, 1, 'admin_user', 'active-fwd', 0, '198.51.100.11:41001', 'fifo', 0, 0, ?, ?, 1, 0, 'tcp', 0, 0),
		(202, 1, 'admin_user', 'paused-fwd', 0, '198.51.100.12:41002', 'fifo', 0, 0, ?, ?, 0, 0, 'tcp', 0, 1)
	`, now, now, now, now).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`
		INSERT INTO forward_port(id, forward_id, node_id, port, in_ip) VALUES
		(1, 201, 1, 20001, ''),
		(2, 202, 1, 20002, '')
	`).Error; err != nil {
		t.Fatal(err)
	}

	if ok := a.h.redeployLocalNodeRuntime(1); !ok {
		t.Fatalf("redeployLocalNodeRuntime returned false")
	}
	updates := a.commandsOfType("UpdateService")
	foundActive := false
	for _, cmd := range updates {
		payload := string(cmd.Data)
		if strings.Contains(payload, "198.51.100.11:41001") {
			foundActive = true
		}
		if strings.Contains(payload, "198.51.100.12:41002") || strings.Contains(payload, "202_1_0") {
			t.Fatalf("paused forward 202 was resurrected by UpdateService on reconnect: %s", payload)
		}
	}
	if !foundActive {
		t.Fatalf("active forward 201 was not deployed on reconnect: %+v", updates)
	}
}

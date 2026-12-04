package handler

import (
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestStartNodeOnlineRedeploySkipsRecentReconnects(t *testing.T) {
	h := &Handler{
		pendingUpgradeRedeploy:   map[int64]struct{}{},
		nodeOnlineRedeployAt:     map[int64]time.Time{},
		nodeOnlineRedeployQueued: map[int64]struct{}{},
		nodeOnlineRedeploying:    map[int64]struct{}{},
	}
	now := time.Now()

	if !h.startNodeOnlineRedeploy(54, now) {
		t.Fatalf("expected first reconnect to redeploy")
	}
	h.finishNodeOnlineRedeploy(54)

	if h.startNodeOnlineRedeploy(54, now.Add(5*time.Second)) {
		t.Fatalf("expected recent reconnect to skip redeploy")
	}
	if h.consumeNodePendingUpgradeRedeploy(54) {
		t.Fatalf("did not expect pending upgrade marker to be consumed")
	}
}

func TestStartNodeOnlineRedeployAllowsPendingUpgradeDuringCooldown(t *testing.T) {
	h := &Handler{
		pendingUpgradeRedeploy:   map[int64]struct{}{},
		nodeOnlineRedeployAt:     map[int64]time.Time{},
		nodeOnlineRedeployQueued: map[int64]struct{}{},
		nodeOnlineRedeploying:    map[int64]struct{}{},
	}
	now := time.Now()

	if !h.startNodeOnlineRedeploy(54, now) {
		t.Fatalf("expected first reconnect to redeploy")
	}
	h.finishNodeOnlineRedeploy(54)
	h.markNodePendingUpgradeRedeploy(54)

	if !h.startNodeOnlineRedeploy(54, now.Add(5*time.Second)) {
		t.Fatalf("expected pending upgrade reconnect to bypass cooldown")
	}
	if h.consumeNodePendingUpgradeRedeploy(54) {
		t.Fatalf("expected pending upgrade marker to be consumed during redeploy")
	}
}

func TestStartNodeOnlineRedeployQueuesCooldownReconnect(t *testing.T) {
	h := &Handler{
		pendingUpgradeRedeploy:   map[int64]struct{}{},
		nodeOnlineRedeployAt:     map[int64]time.Time{},
		nodeOnlineRedeployQueued: map[int64]struct{}{},
		nodeOnlineRedeploying:    map[int64]struct{}{},
	}
	now := time.Now()

	if !h.startNodeOnlineRedeploy(54, now) {
		t.Fatalf("expected first reconnect to redeploy")
	}
	h.finishNodeOnlineRedeploy(54)

	if h.startNodeOnlineRedeploy(54, now.Add(5*time.Second)) {
		t.Fatalf("expected cooldown reconnect to skip immediate redeploy")
	}
	h.upgradeMu.Lock()
	_, queued := h.nodeOnlineRedeployQueued[54]
	h.upgradeMu.Unlock()
	if !queued {
		t.Fatalf("expected cooldown reconnect to queue a follow-up redeploy")
	}
}

func TestStartNodeOnlineRedeployKeepsPendingUpgradeWhileInFlight(t *testing.T) {
	h := &Handler{
		pendingUpgradeRedeploy:   map[int64]struct{}{},
		nodeOnlineRedeployAt:     map[int64]time.Time{},
		nodeOnlineRedeployQueued: map[int64]struct{}{},
		nodeOnlineRedeploying:    map[int64]struct{}{},
	}
	now := time.Now()

	if !h.startNodeOnlineRedeploy(54, now) {
		t.Fatalf("expected first reconnect to redeploy")
	}
	h.markNodePendingUpgradeRedeploy(54)

	if h.startNodeOnlineRedeploy(54, now.Add(time.Second)) {
		t.Fatalf("expected in-flight redeploy to suppress parallel restart")
	}
	if !h.consumeNodePendingUpgradeRedeploy(54) {
		t.Fatalf("expected pending upgrade marker to remain for the next retry")
	}
	h.finishNodeOnlineRedeploy(54)
}

func TestNextNodeOnlineRedeployFireAtDefersExpiredInFlightReconnect(t *testing.T) {
	now := time.Now()
	last := now.Add(-nodeOnlineRedeployCooldown - 5*time.Second)

	fireAt, start := nextNodeOnlineRedeployFireAt(last, now, false, true)
	if start {
		t.Fatalf("expected in-flight reconnect to queue instead of starting immediately")
	}

	want := now.Add(nodeOnlineRedeployCooldown)
	if !fireAt.Equal(want) {
		t.Fatalf("expected queued reconnect at %s, got %s", want, fireAt)
	}
}

func TestRecordNodeRuntimeReconcileStateRecoversDegradedNode(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "runtime-reconcile-state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	now := time.Now().UnixMilli()
	if err := r.DB().Create(&model.Node{ID: 54, Name: "retry-node", Secret: "retry-secret", ServerIP: "127.0.0.1", Port: "30000", Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := r.BeginNodeSession(54, now, "v1.0.8", 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	h := &Handler{repo: r}
	h.recordNodeRuntimeReconcileState(54, false)
	liveness, err := r.ListNodeLiveness()
	if err != nil || len(liveness) != 1 || liveness[0].NodeID != 54 || liveness[0].RuntimeState != "degraded" {
		t.Fatalf("degraded state not persisted: liveness=%#v err=%v", liveness, err)
	}
	h.recordNodeRuntimeReconcileState(54, true)
	liveness, err = r.ListNodeLiveness()
	if err != nil || len(liveness) != 1 || liveness[0].NodeID != 54 || liveness[0].RuntimeState != "running" {
		t.Fatalf("successful retry did not restore running state: liveness=%#v err=%v", liveness, err)
	}
}

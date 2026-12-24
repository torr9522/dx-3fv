package handler

import (
	"database/sql"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"gorm.io/gorm"
)

func TestRound24UnifiedPortGovernanceAllScenarios(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/r24-port-gov.db")
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	now := time.Now().UnixMilli()

	mkNode := func(name, role, ip, port string, stPort int) int64 {
		n := model.Node{
			Name: name, Role: role, ServerIP: ip, Port: port, SpeedtestPort: stPort,
			Status: 1, Secret: "sec-" + name,
			CreatedTime: now, UpdatedTime: sql.NullInt64{Int64: now, Valid: true},
		}
		if err := r.DB().Create(&n).Error; err != nil {
			t.Fatalf("create node %s: %v", name, err)
		}
		return n.ID
	}
	mkPool := func(nodeID int64, name string, start, end, status int) int64 {
		p := model.IXPortPool{
			NodeID: nodeID, Name: name, Kind: repo.IXPoolKindNAT,
			RangeStart: start, RangeEnd: end, NextPort: start, Status: status,
			CreatedTime: now, UpdatedTime: now,
		}
		if err := r.DB().Create(&p).Error; err != nil {
			t.Fatalf("create pool: %v", err)
		}
		if status == 0 {
			if err := r.DB().Model(&p).Update("status", 0).Error; err != nil {
				t.Fatalf("disable pool: %v", err)
			}
		}
		return p.ID
	}
	mkRes := func(poolID, nodeID int64, pub, intern int, tcp, udp, excl bool, ver, reason string) {
		res := model.IXPortResource{
			PoolID: poolID, NodeID: nodeID, PublicIP: "10.0.2.1", PublicPort: pub,
			InternalIP: "172.16.0.1", InternalPort: intern, TCPMapped: tcp, UDPMapped: udp,
			VerificationStatus: ver, Excluded: excl, ReservedReason: reason,
			CreatedTime: now, UpdatedTime: now,
		}
		if err := r.DB().Create(&res).Error; err != nil {
			t.Fatalf("create res: %v", err)
		}
	}

	// 1. QHIX model: 1000-65535 node.port, NAT 34700-34799 (34700 SSH, 34711 unverified, 34730 gap, 34799 speedtest)
	qhixID := mkNode("前海IX", "ix", "10.0.2.1", "1000-65535", 34799)
	qhPool := mkPool(qhixID, "QHIX-NAT", 34700, 34799, 1)
	mkRes(qhPool, qhixID, 34700, 34700, false, false, true, "verified", "SSH")
	for p := 34701; p <= 34799; p++ {
		if p == 34730 {
			continue
		}
		ver := "verified"
		if p == 34711 {
			ver = "unverified"
		}
		mkRes(qhPool, qhixID, p, p, true, true, false, ver, "")
	}
	// 1000 auto-pick samples: MUST be 0/1000 out of valid NAT set!
	for i := 0; i < 1000; i++ {
		var p int
		if err := r.DB().Transaction(func(tx *gorm.DB) error {
			var e error
			p, e = r.PickRandomNodePortTx(tx, qhixID, map[int64]int{}, 0)
			return e
		}); err != nil {
			t.Fatalf("QHIX auto-pick #%d failed: %v", i, err)
		}
		if p < 34701 || p > 34798 || p == 34711 || p == 34730 {
			t.Fatalf("DX3FV-R23-01 regression: auto-picked invalid port %d", p)
		}
	}
	// Manual checks
	for _, bad := range []int{9999, 10000, 10001, 34699, 34700, 34711, 34730, 34799, 34800, 40000, 65535} {
		err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), qhixID, bad, 0)
		if err == nil {
			t.Fatalf("DX3FV-R23-02/03 regression: port %d should be rejected", bad)
		}
		if bad == 34799 && !strings.Contains(err.Error(), "测速专用端口") {
			t.Fatalf("DX3FV-R23-03 expected explicit speedtest port error, got: %v", err)
		}
	}
	if err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), qhixID, 34701, 0); err != nil {
		t.Fatalf("expected valid NAT port 34701 allowed, got: %v", err)
	}

	// 2. QIX discrete 4-port model: 56661, 56665 (tunnels), 56667 (only spare), 56668 (speedtest)
	qixID := mkNode("QIX", "ix", "10.0.2.2", "56661-56668", 56668)
	qixPool := mkPool(qixID, "QIX-Discrete", 56661, 56668, 1)
	for _, p := range []int{56661, 56665, 56667, 56668} {
		mkRes(qixPool, qixID, p, p, true, true, false, "verified", "")
	}
	r.DB().Create(&model.Tunnel{ID: 101, Name: "GZ1->QIX", Type: 2, Status: 1})
	r.DB().Create(&model.ChainTunnel{TunnelID: 101, ChainType: "3", NodeID: qixID, Port: sql.NullInt64{Int64: 56661, Valid: true}})
	r.DB().Create(&model.Tunnel{ID: 102, Name: "GZ2->QIX", Type: 2, Status: 1})
	r.DB().Create(&model.ChainTunnel{TunnelID: 102, ChainType: "3", NodeID: qixID, Port: sql.NullInt64{Int64: 56665, Valid: true}})

	// Auto-pick MUST return strictly 56667!
	var qixPicked int
	if err := r.DB().Transaction(func(tx *gorm.DB) error {
		var e error
		qixPicked, e = r.PickRandomNodePortTx(tx, qixID, map[int64]int{}, 0)
		return e
	}); err != nil || qixPicked != 56667 {
		t.Fatalf("QIX last-port test expected 56667, got %d err=%v", qixPicked, err)
	}
	// Discrete holes 56662..56666 MUST be rejected!
	for _, hole := range []int{56662, 56663, 56664, 56666} {
		if err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), qixID, hole, 0); err == nil {
			t.Fatalf("QIX discrete hole %d should be rejected", hole)
		}
	}
	// Occupy 56667 -> next auto-pick MUST fail cleanly (exhausted), never leak outside!
	r.DB().Create(&model.Tunnel{ID: 103, Name: "Temp-QIX", Type: 2, Status: 1})
	r.DB().Create(&model.ChainTunnel{TunnelID: 103, ChainType: "3", NodeID: qixID, Port: sql.NullInt64{Int64: 56667, Valid: true}})
	if err := r.DB().Transaction(func(tx *gorm.DB) error {
		_, e := r.PickRandomNodePortTx(tx, qixID, map[int64]int{}, 0)
		return e
	}); err == nil {
		t.Fatal("QIX exhaustion test expected error when all 4 ports occupied/reserved")
	}
	// Delete temp tunnel -> 56667 returns available!
	r.DB().Where("tunnel_id = ?", 103).Delete(&model.ChainTunnel{})
	var qixRealloc int
	if err := r.DB().Transaction(func(tx *gorm.DB) error {
		var e error
		qixRealloc, e = r.PickRandomNodePortTx(tx, qixID, map[int64]int{}, 0)
		return e
	}); err != nil || qixRealloc != 56667 {
		t.Fatalf("QIX post-delete expected 56667, got %d err=%v", qixRealloc, err)
	}

	// 3. Disabled NAT pool MUST NOT fall back to node.Port!
	disIX := mkNode("DisabledNAT-IX", "ix", "10.0.2.9", "20000-29999", 0)
	disPool := mkPool(disIX, "Disabled-Pool", 21000, 21010, 0)
	mkRes(disPool, disIX, 21001, 21001, true, true, false, "verified", "")
	if err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), disIX, 25000, 0); err == nil || !strings.Contains(err.Error(), "停用") {
		t.Fatalf("disabled NAT pool must reject fallback port 25000, got: %v", err)
	}
	if _, err := r.ConfigureNodeSpeedtestPort(disIX, "auto", 0, nil); err == nil || !strings.Contains(err.Error(), "停用") {
		t.Fatalf("disabled NAT pool speedtest auto must reject fallback, got: %v", err)
	}

	// 4. Blindbox IX TCP-only model (11949 SSH, 11950-11988 TCP-only)
	bbIX := mkNode("盲盒IX", "ix", "10.0.2.10", "11950-11988", 11988)
	bbPool := mkPool(bbIX, "BB-NAT", 11949, 11988, 1)
	mkRes(bbPool, bbIX, 11949, 11949, false, false, true, "verified", "SSH")
	for p := 11950; p <= 11988; p++ {
		mkRes(bbPool, bbIX, p, p, true, false, false, "verified", "")
	}
	if err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), bbIX, 11950, 0); err != nil {
		t.Fatalf("Blindbox TCP-only port 11950 should be allowed, got: %v", err)
	}
	if err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), bbIX, 11949, 0); err == nil {
		t.Fatal("Blindbox SSH port 11949 must be rejected")
	}

	// 5. Low NAT pool 5000-5099 works (DX3FV-R23-05)
	lowIX := mkNode("LowNAT-IX", "ix", "10.0.2.3", "5000-5099", 0)
	lowPool := mkPool(lowIX, "LowNAT", 5000, 5099, 1)
	for p := 5000; p <= 5099; p++ {
		mkRes(lowPool, lowIX, p, p, true, true, false, "verified", "")
	}
	var lowPicked int
	if err := r.DB().Transaction(func(tx *gorm.DB) error {
		var e error
		lowPicked, e = r.PickRandomNodePortTx(tx, lowIX, map[int64]int{}, 0)
		return e
	}); err != nil || lowPicked < 5000 || lowPicked > 5099 {
		t.Fatalf("Low NAT auto-pick expected 5000-5099, got %d err=%v", lowPicked, err)
	}

	// 6. Multi-pool speedtest & tunnel (DX3FV-R23-06A)
	mpIX := mkNode("MultiPool-IX", "ix", "10.0.2.4", "30000-31099", 0)
	mp1 := mkPool(mpIX, "MP-1", 30000, 30001, 1)
	mkRes(mp1, mpIX, 30000, 30000, true, true, true, "verified", "reserved")
	mkRes(mp1, mpIX, 30001, 30001, true, true, true, "verified", "reserved")
	mp2 := mkPool(mpIX, "MP-2", 31000, 31005, 1)
	for p := 31000; p <= 31005; p++ {
		mkRes(mp2, mpIX, p, p, true, true, false, "verified", "")
	}
	mpST, err := r.ConfigureNodeSpeedtestPort(mpIX, "auto", 0, nil)
	if err != nil || mpST != 31005 {
		t.Fatalf("MultiPool speedtest auto expected 31005 from pool 2, got %d err=%v", mpST, err)
	}

	// 7. Asymmetric NAT protection (DX3FV-R23-06B)
	asymIX := mkNode("Asym-IX", "ix", "10.0.2.5", "20000-40000", 0)
	asymPool := mkPool(asymIX, "AsymPool", 34750, 34751, 1)
	mkRes(asymPool, asymIX, 34750, 24750, true, true, false, "verified", "")
	mkRes(asymPool, asymIX, 34751, 24751, true, true, false, "verified", "")
	if _, err := r.ConfigureNodeSpeedtestPort(asymIX, "manual", 34750, nil); err == nil || !strings.Contains(err.Error(), "非对称") {
		t.Fatalf("Asymmetric speedtest port should be rejected cleanly, got: %v", err)
	}
	if err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), asymIX, 34750, 0); err == nil || !strings.Contains(err.Error(), "非对称") {
		t.Fatalf("Asymmetric tunnel port should be rejected cleanly, got: %v", err)
	}
	// Multiport lease on asymmetric 34750/24750 works, and blocks both sides from any double-allocation!
	if _, err := r.AllocateIXPorts(repo.IXPortAllocationRequest{
		PoolID: asymPool, OwnerType: "ix_route", OwnerID: 888, RequestedPort: 34750, Protocols: []string{"tcp"},
	}); err != nil {
		t.Fatalf("Multiport asymmetric allocation should succeed: %v", err)
	}
	if err := r.CheckForwardPortAvailabilityTx(r.DB(), asymIX, 24750, 0); err == nil {
		t.Fatal("Asymmetric leased internal port 24750 must be blocked")
	}

	// 8. Public non-NAT IX speedtest allowed (DX3FV-R23-06C)
	pubIX := mkNode("Public-IX", "ix", "10.0.2.6", "20000-29999", 0)
	pubST, err := r.ConfigureNodeSpeedtestPort(pubIX, "auto", 0, nil)
	if err != nil || pubST < 20000 || pubST > 29999 {
		t.Fatalf("Public IX speedtest auto failed: port=%d err=%v", pubST, err)
	}

	// 9. PortProbe runs OUTSIDE SQLite write lock (DX3FV-R23-06D)
	gz1ID := mkNode("广州1号", "entry", "10.0.1.1", "10001-65535", 0)
	doneCh := make(chan error, 1)
	go func() {
		_, e := r.ConfigureNodeSpeedtestPort(gz1ID, "manual", 25555, func(ports []int) (map[int]bool, error) {
			time.Sleep(800 * time.Millisecond)
			return map[int]bool{}, nil
		})
		doneCh <- e
	}()
	time.Sleep(100 * time.Millisecond)
	t0 := time.Now()
	if err := r.DB().Model(&model.Node{}).Where("id = ?", pubIX).Update("updated_time", time.Now().UnixMilli()).Error; err != nil {
		t.Fatalf("unrelated DB write failed during PortProbe: %v", err)
	}
	if elapsed := time.Since(t0); elapsed > 250*time.Millisecond {
		t.Fatalf("DX3FV-R23-06D regression: unrelated write blocked %v during 800ms PortProbe", elapsed)
	}
	if err := <-doneCh; err != nil {
		t.Fatalf("ConfigureNodeSpeedtestPort after non-blocking probe failed: %v", err)
	}

	// 10. 20-goroutine concurrency race for QIX's single remaining port 56667!
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		tid := int64(500 + i)
		go func(tunnelID int64) {
			defer wg.Done()
			err := r.DB().Transaction(func(tx *gorm.DB) error {
				p, e := r.PickRandomNodePortTx(tx, qixID, map[int64]int{}, 0)
				if e != nil {
					return e
				}
				return r.CreateChainTunnelTx(tx, tunnelID, "3", qixID, sql.NullInt64{Int64: int64(p), Valid: true}, "round", 0, "tcp", "")
			})
			if err == nil {
				wins.Add(1)
			}
		}(tid)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("20-goroutine race for last port 56667 expected exactly 1 winner, got %d", wins.Load())
	}

	// 11. Historical tunnel compatibility: existing tunnel keeping its own port succeeds even on legacy edit
	if err := r.CheckTunnelNodePortAvailabilityTx(r.DB(), qixID, 56661, 101); err != nil {
		t.Fatalf("legacy self-port edit must remain allowed, got: %v", err)
	}

	// 12. NodePortUsageSummary accurately reports QIX discrete range & remaining available=0 after race
	summary := r.GetNodePortUsageSummary(qixID)
	if !summary.HasNatPool || summary.Available != 0 || summary.SpeedtestPort != 56668 {
		t.Fatalf("unexpected QIX portUsage summary: %+v", summary)
	}
	if strings.Contains(summary.DisplayRange, "56662") {
		t.Fatalf("QIX DisplayRange leaked discrete hole: %s", summary.DisplayRange)
	}
}

func TestRound24BusinessMonitorFailureNodeIdentification(t *testing.T) {
	// Direct formatter checks
	if got := formatBusinessFailureLabelWithNode("entry_offline", "广州1号", "前海IX", "1.2.3.4:443", "广州1号"); got != "前置节点离线（广州1号）" {
		t.Fatalf("entry_offline label wrong: %s", got)
	}
	if got := formatBusinessFailureLabelWithNode("ix_offline", "广州1号", "前海IX", "1.2.3.4:443", "前海IX"); got != "IX 节点离线（前海IX）" {
		t.Fatalf("ix_offline label wrong: %s", got)
	}
	if got := formatBusinessFailureLabelWithNode("both_offline", "广州1号", "前海IX", "1.2.3.4:443", "广州1号、前海IX"); got != "前置与 IX 节点离线（广州1号、前海IX）" {
		t.Fatalf("both_offline label wrong: %s", got)
	}
	// Legacy "agent" stage with extracted IX nodeName MUST NOT blame entry!
	if got := formatBusinessFailureLabelWithNode("agent", "广州1号", "前海IX", "1.2.3.4:443", "前海IX"); got != "IX 节点离线（前海IX）" {
		t.Fatalf("legacy agent stage with IX details wrong: %s", got)
	}
	// Insufficient evidence on multi-hop business MUST NOT fabricate entry node blame!
	if got := formatBusinessFailureLabelWithNode("agent", "广州1号", "前海IX", "1.2.3.4:443", ""); got != "主机管理连接异常，业务连通性待确认" {
		t.Fatalf("ambiguous agent stage wrong: %s", got)
	}

	// End-to-end overview + incident check with real SQLite repo:
	r, err := repo.Open(t.TempDir() + "/r24-monitor.db")
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	now := time.Now().UnixMilli()
	h := New(r, "test-secret")

	gz1 := model.Node{Name: "广州1号", Role: "entry", ServerIP: "10.0.1.1", Port: "10001-65535", Status: 1, Secret: "s1", CreatedTime: now}
	ix1 := model.Node{Name: "前海IX", Role: "ix", ServerIP: "10.0.2.1", Port: "34700-34799", Status: 0, Secret: "s2", CreatedTime: now}
	land := model.Node{Name: "香港落地", Role: "landing", ServerIP: "10.0.9.9", Port: "", Status: 0, Secret: "s3", CreatedTime: now}
	r.DB().Create(&gz1)
	r.DB().Create(&ix1)
	r.DB().Create(&land)

	// Shared tunnel GZ1 -> 前海IX (IX offline, GZ1 online)
	tun := model.Tunnel{Name: "GZ1->前海IX", Type: 2, Status: 1, CreatedTime: now}
	r.DB().Create(&tun)
	r.DB().Create(&model.ChainTunnel{TunnelID: tun.ID, ChainType: "1", NodeID: gz1.ID})
	r.DB().Create(&model.ChainTunnel{TunnelID: tun.ID, ChainType: "3", NodeID: ix1.ID, Port: sql.NullInt64{Int64: 34705, Valid: true}})
	fwdTun := model.Forward{Name: "隧道业务-1", TunnelID: tun.ID, RemoteAddr: "10.0.9.9:443", Status: 1, CreatedTime: now}
	r.DB().Create(&fwdTun)
	r.DB().Create(&model.ForwardPort{ForwardID: fwdTun.ID, NodeID: gz1.ID, Port: 20001})

	// Single forward on GZ1 targeting 10.0.9.9:443 (GZ1 online, Landing offline -> MUST NOT mark single forward offline!)
	fwdSingle := model.Forward{Name: "单端口-香港", TunnelID: 0, RemoteAddr: "10.0.9.9:443", Status: 1, CreatedTime: now}
	r.DB().Create(&fwdSingle)
	r.DB().Create(&model.ForwardPort{ForwardID: fwdSingle.ID, NodeID: gz1.ID, Port: 20002})

	// Multiport IX route GZ1 -> 前海IX (IX offline, GZ1 online)
	prof := model.IXPathProfile{Name: "GZ1-QHIX", EntryNodeID: gz1.ID, IXNodeID: ix1.ID, Status: 1, CreatedTime: now, UpdatedTime: now}
	r.DB().Create(&prof)
	route := model.IXRoute{Name: "多端口-1", PathProfileID: prof.ID, EntryPort: 20003, IXPublicPort: 34710, LandingHost: "10.0.9.9", LandingPort: 443, ProtocolMode: "tcp", DesiredState: "active", CreatedTime: now, UpdatedTime: now}
	r.DB().Create(&route)

	ov, err := h.buildBusinessMonitorOverview(now)
	if err != nil {
		t.Fatalf("buildBusinessMonitorOverview: %v", err)
	}
	foundTun, foundRoute, foundSingle := false, false, false
	for _, it := range ov.Items {
		switch it.Name {
		case "隧道业务-1":
			foundTun = true
			if it.FailureLabel != "IX 节点离线（前海IX）" || !strings.Contains(it.FailureReason, "前海IX") {
				t.Fatalf("tunnel item blamed wrong node: label=%q reason=%q", it.FailureLabel, it.FailureReason)
			}
		case "多端口-1":
			foundRoute = true
			if it.FailureLabel != "IX 节点离线（前海IX）" || !strings.Contains(it.FailureReason, "前海IX") {
				t.Fatalf("multiport item blamed wrong node: label=%q reason=%q", it.FailureLabel, it.FailureReason)
			}
		case "单端口-香港":
			foundSingle = true
			if it.NodeOffline {
				t.Fatalf("landing agent offline must NOT mark single forward offline! item=%+v", it)
			}
		}
	}
	if !foundTun || !foundRoute || !foundSingle {
		t.Fatalf("missing items: tun=%v route=%v single=%v", foundTun, foundRoute, foundSingle)
	}
}

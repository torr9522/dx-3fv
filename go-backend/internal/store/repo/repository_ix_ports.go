package repo

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	IXPoolKindFull = "full"
	IXPoolKindNAT  = "nat"
)

type IXPortAllocationRequest struct {
	PoolID        int64
	RequestedPort int
	AutoMinPort   int
	RandomAuto    bool
	Protocols     []string
	OwnerType     string
	OwnerID       int64
	Manual        bool
}

type IXPortAllocation struct {
	Resource model.IXPortResource
	Leases   []model.IXPortLease
}

func normalizeIXProtocols(protocols []string) ([]string, error) {
	seen := map[string]bool{}
	for _, protocol := range protocols {
		protocol = strings.ToLower(strings.TrimSpace(protocol))
		if protocol != "tcp" && protocol != "udp" {
			return nil, fmt.Errorf("unsupported protocol %q", protocol)
		}
		seen[protocol] = true
	}
	if len(seen) == 0 {
		return nil, errors.New("at least one protocol is required")
	}
	out := make([]string, 0, len(seen))
	for protocol := range seen {
		out = append(out, protocol)
	}
	sort.Strings(out)
	return out, nil
}

func activeIXLeaseKey(nodeID int64, port int, protocol string) string {
	return fmt.Sprintf("%d:%d:%s", nodeID, port, protocol)
}

func (r *Repository) CreateIXPortPool(pool *model.IXPortPool) error {
	if r == nil || r.db == nil || pool == nil {
		return errors.New("repository not initialized")
	}
	pool.Name = strings.TrimSpace(pool.Name)
	pool.Kind = strings.ToLower(strings.TrimSpace(pool.Kind))
	if pool.NodeID <= 0 || pool.Name == "" {
		return errors.New("node and pool name are required")
	}
	node, err := r.GetNodeByID(pool.NodeID)
	if err != nil {
		return err
	}
	if node == nil {
		return errors.New("port pool node not found")
	}
	if pool.Kind != IXPoolKindFull && pool.Kind != IXPoolKindNAT {
		return errors.New("pool kind must be full or nat")
	}
	if pool.Kind == IXPoolKindFull {
		// Direct nodes such as GZ2 have a full listener-port policy. Keep the
		// eligibility range authoritative here so non-HTTP callers cannot turn
		// it into a synthetic provider-style narrow pool.
		pool.RangeStart, pool.RangeEnd = 1, 65535
	}
	if pool.RangeStart <= 0 {
		pool.RangeStart = 1
	}
	if pool.RangeEnd <= 0 {
		pool.RangeEnd = 65535
	}
	if pool.RangeStart > pool.RangeEnd || pool.RangeEnd > 65535 {
		return errors.New("invalid port range")
	}
	if pool.NextPort < pool.RangeStart || pool.NextPort > pool.RangeEnd {
		pool.NextPort = pool.RangeStart
	}
	now := time.Now().UnixMilli()
	pool.CreatedTime = now
	pool.UpdatedTime = now
	if pool.Status == 0 {
		pool.Status = 1
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(pool).Error; err != nil {
			return err
		}
		if pool.Kind == IXPoolKindNAT {
			if err := r.markNodeNATManagedTx(tx, pool.NodeID, now); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) GetIXPortPool(id int64) (*model.IXPortPool, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var pool model.IXPortPool
	err := r.db.First(&pool, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &pool, err
}

func (r *Repository) UpdateIXPortPool(update *model.IXPortPool) error {
	_, err := r.UpdateIXPortPoolGuarded(update)
	return err
}

func (r *Repository) SaveIXPortResource(resource *model.IXPortResource) error {
	return r.SaveIXPortResourceGuarded(resource)
}

func (r *Repository) GetIXPortResource(id int64) (*model.IXPortResource, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var resource model.IXPortResource
	err := r.db.First(&resource, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &resource, err
}

func (r *Repository) ListIXPortPools() ([]model.IXPortPool, error) {
	var pools []model.IXPortPool
	err := r.db.Order("node_id ASC, id ASC").Find(&pools).Error
	return pools, err
}

func (r *Repository) ListIXPortResources(poolID int64) ([]model.IXPortResource, error) {
	var resources []model.IXPortResource
	err := r.db.Where("pool_id = ?", poolID).Order("public_port ASC, internal_port ASC").Find(&resources).Error
	return resources, err
}

func (r *Repository) ListIXPortLeases(ownerType string, ownerID int64) ([]model.IXPortLease, error) {
	var leases []model.IXPortLease
	query := r.db.Order("id ASC")
	if strings.TrimSpace(ownerType) != "" {
		query = query.Where("owner_type = ?", strings.TrimSpace(ownerType))
	}
	if ownerID > 0 {
		query = query.Where("owner_id = ?", ownerID)
	}
	err := query.Find(&leases).Error
	return leases, err
}

func (r *Repository) AllocateIXPorts(req IXPortAllocationRequest) (*IXPortAllocation, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	protocols, err := normalizeIXProtocols(req.Protocols)
	if err != nil {
		return nil, err
	}
	if req.PoolID <= 0 || req.OwnerID <= 0 || strings.TrimSpace(req.OwnerType) == "" {
		return nil, errors.New("pool and owner are required")
	}
	if req.RequestedPort < 0 || req.RequestedPort > 65535 {
		return nil, errors.New("invalid requested port")
	}

	var allocated IXPortAllocation
	err = r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockPortAllocationTx(tx); err != nil {
			return err
		}
		var pool model.IXPortPool
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&pool, req.PoolID).Error; err != nil {
			return err
		}
		if pool.Status != 1 {
			return errors.New("port pool is disabled")
		}

		candidates, err := r.ixPortCandidates(tx, &pool, req.RequestedPort, req.AutoMinPort, req.RandomAuto, protocols)
		if err != nil {
			return err
		}
		for i := range candidates {
			resource := candidates[i]
			leases := make([]model.IXPortLease, 0, len(protocols))
			now := time.Now().UnixMilli()
			for _, protocol := range protocols {
				leases = append(leases, model.IXPortLease{
					PoolID:       pool.ID,
					ResourceID:   resource.ID,
					NodeID:       pool.NodeID,
					InternalPort: resource.InternalPort,
					Protocol:     protocol,
					LeaseKey:     activeIXLeaseKey(pool.NodeID, resource.InternalPort, protocol),
					OwnerType:    strings.TrimSpace(req.OwnerType),
					OwnerID:      req.OwnerID,
					Manual:       req.Manual || req.RequestedPort > 0,
					State:        "active",
					CreatedTime:  now,
					UpdatedTime:  now,
				})
			}
			if err := tx.Create(&leases).Error; err != nil {
				if isUniqueConstraintError(err) && req.RequestedPort == 0 {
					continue
				}
				if isUniqueConstraintError(err) {
					return errors.New("requested port is already leased")
				}
				return err
			}
			allocated = IXPortAllocation{Resource: resource, Leases: leases}
			next := resource.InternalPort + 1
			if next > pool.RangeEnd {
				next = pool.RangeStart
			}
			return tx.Model(&model.IXPortPool{}).Where("id = ?", pool.ID).Updates(map[string]interface{}{"next_port": next, "updated_time": now}).Error
		}
		if req.RequestedPort > 0 {
			return errors.New("requested port is unavailable")
		}
		return errors.New("port pool has no allocatable resource")
	})
	if err != nil {
		return nil, err
	}
	return &allocated, nil
}

func (r *Repository) ixPortCandidates(tx *gorm.DB, pool *model.IXPortPool, requested, autoMinPort int, randomAuto bool, protocols []string) ([]model.IXPortResource, error) {
	sshPorts, sshErr := r.nodeSSHReservedPortsTx(tx, pool.NodeID)
	if sshErr != nil {
		return nil, sshErr
	}
	if requested > 0 && sshPorts[requested] {
		return nil, fmt.Errorf("指定端口 %d 为主机 SSH 管理保留端口，不可分配", requested)
	}
	if pool.Kind == IXPoolKindNAT {
		if requested > 0 {
			if requested < pool.RangeStart || requested > pool.RangeEnd {
				return nil, fmt.Errorf("指定端口 %d 超出 NAT 端口池允许范围 (%d-%d)", requested, pool.RangeStart, pool.RangeEnd)
			}
			var res model.IXPortResource
			err := tx.Where("pool_id = ? AND public_port = ?", pool.ID, requested).First(&res).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, fmt.Errorf("指定端口 %d 不在 NAT 端口池资源中", requested)
			}
			if err != nil {
				return nil, err
			}
			if res.Excluded {
				reason := strings.TrimSpace(res.ReservedReason)
				if reason != "" {
					return nil, fmt.Errorf("指定端口 %d 为保留或排除端口 (%s)", requested, reason)
				}
				return nil, fmt.Errorf("指定端口 %d 为保留或排除端口", requested)
			}
			if res.VerificationStatus != "verified" {
				return nil, fmt.Errorf("指定端口 %d 尚未通过映射校验", requested)
			}
			if containsIXProtocol(protocols, "tcp") && !res.TCPMapped {
				return nil, fmt.Errorf("指定端口 %d 不支持 TCP 映射", requested)
			}
			if containsIXProtocol(protocols, "udp") && !res.UDPMapped {
				return nil, fmt.Errorf("指定端口 %d 不支持 UDP 映射", requested)
			}
			if sshPorts[res.PublicPort] || sshPorts[res.InternalPort] {
				return nil, fmt.Errorf("指定端口 %d 为主机 SSH 管理保留端口，不可分配", requested)
			}
			var nodeST int
			if err := tx.Model(&model.Node{}).Select("speedtest_port").Where("id = ?", pool.NodeID).Scan(&nodeST).Error; err == nil && nodeST > 0 && (nodeST == res.PublicPort || nodeST == res.InternalPort) {
				return nil, fmt.Errorf("指定端口 %d 已被当前主机设置为测速专用端口", requested)
			}
			occupied, err := r.ixPortAlreadyOwned(tx, pool.NodeID, res.InternalPort, protocols)
			if err != nil {
				return nil, err
			}
			if !occupied && res.PublicPort > 0 && res.PublicPort != res.InternalPort {
				occupied, err = r.ixPortAlreadyOwned(tx, pool.NodeID, res.PublicPort, protocols)
				if err != nil {
					return nil, err
				}
			}
			if occupied {
				return nil, fmt.Errorf("指定端口 %d 已被占用", requested)
			}
			return []model.IXPortResource{res}, nil
		}

		query := tx.Where("pool_id = ? AND excluded = ? AND verification_status = ?", pool.ID, false, "verified")
		if containsIXProtocol(protocols, "tcp") {
			query = query.Where("tcp_mapped = ?", true)
		}
		if containsIXProtocol(protocols, "udp") {
			query = query.Where("udp_mapped = ?", true)
		}
		var resources []model.IXPortResource
		if err := query.Order("public_port ASC, id ASC").Find(&resources).Error; err != nil {
			return nil, err
		}
		occupiedSet, err := r.ixOccupiedPortSetTx(tx, pool.NodeID, pool.ID, protocols, false)
		if err != nil {
			return nil, err
		}
		available := resources[:0]
		for i := range resources {
			if !occupiedSet[resources[i].InternalPort] && !occupiedSet[resources[i].PublicPort] && !sshPorts[resources[i].InternalPort] && !sshPorts[resources[i].PublicPort] {
				available = append(available, resources[i])
			}
		}
		return available, nil
	}

	// Full-pool allocation: the host's configured node.Port is authoritative.
	var node model.Node
	if err := tx.Select("id, name, port, is_remote, speedtest_port").Where("id = ?", pool.NodeID).First(&node).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("节点不存在")
		}
		return nil, err
	}
	nodePortSpec := strings.TrimSpace(node.Port)
	var nodeSegments []PortRangeSegment
	if node.IsRemote != 1 {
		if nodePortSpec == "" || len(ParsePortRangeSegments(nodePortSpec)) == 0 {
			return nil, fmt.Errorf("节点 %s 未配置合法可用端口范围，拒绝静默放宽端口池范围，请先在主机管理中设置端口范围", node.Name)
		}
		nodeSegments = ParsePortRangeSegments(nodePortSpec)
	} else {
		nodeSegments = []PortRangeSegment{{Start: pool.RangeStart, End: pool.RangeEnd}}
	}

	ensureFullPoolResource := func(port int) (*model.IXPortResource, error) {
		var resource model.IXPortResource
		err := tx.Where("node_id = ? AND internal_port = ?", pool.NodeID, port).First(&resource).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			now := time.Now().UnixMilli()
			resource = model.IXPortResource{PoolID: pool.ID, NodeID: pool.NodeID, PublicPort: port, InternalPort: port, TCPMapped: true, UDPMapped: true, VerificationStatus: "local", CreatedTime: now, UpdatedTime: now}
			if err = tx.Create(&resource).Error; err != nil {
				if isUniqueConstraintError(err) {
					if err = tx.Where("node_id = ? AND internal_port = ?", pool.NodeID, port).First(&resource).Error; err != nil {
						return nil, err
					}
				} else {
					return nil, err
				}
			}
		} else if err != nil {
			return nil, err
		}
		if resource.PoolID != pool.ID || resource.Excluded {
			return nil, fmt.Errorf("指定端口 %d 为保留或排除端口", port)
		}
		return &resource, nil
	}

	if requested > 0 {
		if requested == 22 {
			return nil, errors.New("端口 22 为 SSH 保留端口，不可分配")
		}
		if requested < pool.RangeStart || requested > pool.RangeEnd {
			return nil, fmt.Errorf("入口端口 %d 超出端口池允许范围（%d-%d）", requested, pool.RangeStart, pool.RangeEnd)
		}
		if nodePortSpec != "" && node.IsRemote != 1 && !IsPortInRangeSpec(nodePortSpec, requested) {
			return nil, PortOutOfNodeRangeError(node.Name, requested, nodePortSpec)
		}
		if node.SpeedtestPort > 0 && node.SpeedtestPort == requested {
			return nil, fmt.Errorf("指定端口 %d 已被该主机设为测速专用端口", requested)
		}
		occupied, err := r.ixPortAlreadyOwned(tx, pool.NodeID, requested, protocols)
		if err != nil {
			return nil, err
		}
		if occupied {
			return nil, fmt.Errorf("指定端口 %d 已被占用", requested)
		}
		res, err := ensureFullPoolResource(requested)
		if err != nil {
			return nil, err
		}
		return []model.IXPortResource{*res}, nil
	}

	autoStart := pool.RangeStart
	if autoMinPort > autoStart {
		autoStart = autoMinPort
	}
	if autoStart > pool.RangeEnd {
		return nil, errors.New("当前主机没有可分配的入口端口")
	}
	effectiveSegments := IntersectPortRangeSegments(nodeSegments, autoStart, pool.RangeEnd)
	if len(effectiveSegments) == 0 {
		return nil, errors.New("当前主机没有可分配的入口端口")
	}
	// Batch-load all occupied/excluded ports ONCE per transaction to avoid O(N) SQL storms.
	occupiedSet, err := r.ixOccupiedPortSetTx(tx, pool.NodeID, pool.ID, protocols, true)
	if err != nil {
		return nil, err
	}
	freePorts := make([]int, 0, 64)
	for _, seg := range effectiveSegments {
		for p := seg.Start; p <= seg.End; p++ {
			if p == 22 || occupiedSet[p] {
				continue
			}
			freePorts = append(freePorts, p)
		}
	}
	if len(freePorts) == 0 {
		return nil, errors.New("当前主机没有可分配的入口端口")
	}

	chosenPort := 0
	if randomAuto {
		idxVal, randErr := rand.Int(rand.Reader, big.NewInt(int64(len(freePorts))))
		if randErr != nil {
			return nil, fmt.Errorf("generate random port index: %w", randErr)
		}
		chosenPort = freePorts[int(idxVal.Int64())]
	} else {
		start := pool.NextPort
		if start < autoStart || start > pool.RangeEnd {
			start = autoStart
		}
		idx := sort.SearchInts(freePorts, start)
		if idx < len(freePorts) {
			chosenPort = freePorts[idx]
		} else {
			chosenPort = freePorts[0]
		}
	}
	res, err := ensureFullPoolResource(chosenPort)
	if err != nil {
		return nil, err
	}
	return []model.IXPortResource{*res}, nil
}

func randomIXPortOrder(start, end int) ([]int, error) {
	return randomPortOrder(start, end)
}

// ixOccupiedPortSetTx batch-loads all occupied/excluded ports for a node & protocol set
// in a small fixed number of SQL queries, eliminating per-candidate SQL storms under lock.
func (r *Repository) ixOccupiedPortSetTx(tx *gorm.DB, nodeID, poolID int64, protocols []string, excludeOtherPoolResources bool) (map[int]bool, error) {
	used := map[int]bool{22: true}
	var stPort int
	if err := tx.Model(&model.Node{}).Select("speedtest_port").Where("id = ?", nodeID).Scan(&stPort).Error; err != nil {
		return nil, err
	}
	if stPort > 0 {
		used[stPort] = true
	}
	var ports []int
	if err := tx.Model(&model.ForwardPort{}).Where("node_id = ? AND port > 0", nodeID).Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	if err := tx.Model(&model.PeerShareRuntime{}).Where("node_id = ? AND (status = ? OR release_pending <> 0) AND port > 0", nodeID, 1).Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	if err := tx.Model(&model.ChainTunnel{}).Where("node_id = ? AND port > 0", nodeID).Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	pendingPorts, err := r.PendingTunnelCleanupPortsTx(tx, nodeID, 0)
	if err != nil {
		return nil, err
	}
	for _, p := range pendingPorts {
		used[p] = true
	}
	if len(protocols) > 0 {
		if err := tx.Model(&model.IXPortLease{}).
			Where("node_id = ? AND protocol IN ? AND state IN ? AND internal_port > 0", nodeID, protocols, []string{"active", "releasing", "pending_release"}).
			Pluck("internal_port", &ports).Error; err != nil {
			return nil, err
		}
		for _, p := range ports {
			used[p] = true
		}
		if err := tx.Model(&model.IXPortObservation{}).
			Where("node_id = ? AND protocol IN ? AND state IN ? AND internal_port > 0", nodeID, protocols, []string{"listening", "in_use", "conflict"}).
			Pluck("internal_port", &ports).Error; err != nil {
			return nil, err
		}
		for _, p := range ports {
			used[p] = true
		}
	}
	if excludeOtherPoolResources {
		var blockedRes []model.IXPortResource
		if err := tx.Select("internal_port, public_port").
			Where("node_id = ? AND (excluded = ? OR pool_id <> ?)", nodeID, true, poolID).
			Find(&blockedRes).Error; err != nil {
			return nil, err
		}
		for _, res := range blockedRes {
			if res.InternalPort > 0 {
				used[res.InternalPort] = true
			}
			if res.PublicPort > 0 {
				used[res.PublicPort] = true
			}
		}
	}
	if sshPorts, sshErr := r.nodeSSHReservedPortsTx(tx, nodeID); sshErr == nil {
		for sp := range sshPorts {
			used[sp] = true
		}
	}
	if err := r.expandPortsAcrossNATResourcesTx(tx, nodeID, used); err != nil {
		return nil, err
	}
	return used, nil
}

func (r *Repository) ixPortAlreadyOwned(tx *gorm.DB, nodeID int64, port int, protocols []string) (bool, error) {
	var count int64
	var stPort int
	if err := tx.Model(&model.Node{}).Select("speedtest_port").Where("id = ?", nodeID).Scan(&stPort).Error; err != nil {
		return false, err
	}
	if stPort > 0 && stPort == port {
		return true, nil
	}
	if err := tx.Model(&model.ForwardPort{}).Where("node_id = ? AND port = ?", nodeID, port).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	if err := tx.Model(&model.PeerShareRuntime{}).Where("node_id = ? AND port = ? AND (status = ? OR release_pending <> 0)", nodeID, port, 1).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	if err := tx.Model(&model.ChainTunnel{}).Where("node_id = ? AND port = ?", nodeID, port).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	pendingPorts, err := r.PendingTunnelCleanupPortsTx(tx, nodeID, 0)
	if err != nil {
		return false, err
	}
	for _, pending := range pendingPorts {
		if pending == port {
			return true, nil
		}
	}
	for _, protocol := range protocols {
		if err := tx.Model(&model.IXPortLease{}).
			Where("node_id = ? AND internal_port = ? AND protocol = ? AND state IN ?", nodeID, port, protocol, []string{"active", "releasing", "pending_release"}).
			Count(&count).Error; err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
		if err := tx.Model(&model.IXPortObservation{}).
			Where("node_id = ? AND internal_port = ? AND protocol = ? AND state IN ?", nodeID, port, protocol, []string{"listening", "in_use", "conflict"}).
			Count(&count).Error; err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}

func containsIXProtocol(protocols []string, expected string) bool {
	for _, protocol := range protocols {
		if protocol == expected {
			return true
		}
	}
	return false
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") || strings.Contains(message, "duplicate key") || strings.Contains(message, "is not unique")
}

func (r *Repository) RequestIXPortLeaseRelease(ownerType string, ownerID int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	now := time.Now().UnixMilli()
	return r.db.Model(&model.IXPortLease{}).
		Where("owner_type = ? AND owner_id = ? AND state = ?", strings.TrimSpace(ownerType), ownerID, "active").
		Updates(map[string]interface{}{"state": "pending_release", "release_requested": now, "updated_time": now}).Error
}

func (r *Repository) CompleteIXPortLeaseRelease(ownerType string, ownerID int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		var leases []model.IXPortLease
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_type = ? AND owner_id = ? AND state = ?", strings.TrimSpace(ownerType), ownerID, "pending_release").Find(&leases).Error; err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		for _, lease := range leases {
			tombstone := fmt.Sprintf("released:%d:%d", lease.ID, now)
			if err := tx.Model(&model.IXPortLease{}).Where("id = ?", lease.ID).Updates(map[string]interface{}{
				"lease_key": tombstone, "state": "released", "released_time": now, "updated_time": now,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) UpsertIXPortObservation(observation *model.IXPortObservation) error {
	if r == nil || r.db == nil || observation == nil {
		return errors.New("repository not initialized")
	}
	if observation.NodeID <= 0 || observation.InternalPort <= 0 || (observation.Protocol != "tcp" && observation.Protocol != "udp") {
		return errors.New("invalid port observation")
	}
	observation.ObservedTime = time.Now().UnixMilli()
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "node_id"}, {Name: "internal_port"}, {Name: "protocol"}},
		DoUpdates: clause.AssignmentColumns([]string{"runtime_name", "state", "error", "observed_time"}),
	}).Create(observation).Error
}

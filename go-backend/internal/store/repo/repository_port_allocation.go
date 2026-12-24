package repo

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"go-backend/internal/store/model"
	"gorm.io/gorm"
	"math/big"
	"strings"
)

const AutoEntryPortMin = 10000
const AutoEntryPortMax = 65535

func randomPortOrder(start, end int) ([]int, error) {
	if start > end {
		return nil, errors.New("invalid random port range")
	}
	size := end - start + 1
	offsetValue, err := rand.Int(rand.Reader, big.NewInt(int64(size)))
	if err != nil {
		return nil, fmt.Errorf("generate random port start: %w", err)
	}
	step := 1
	if size > 3 {
		for {
			candidate, randomErr := rand.Int(rand.Reader, big.NewInt(int64(size-2)))
			if randomErr != nil {
				return nil, fmt.Errorf("generate random port step: %w", randomErr)
			}
			step = int(candidate.Int64()) + 2
			if greatestCommonDivisor(step, size) == 1 {
				break
			}
		}
	}
	offset := int(offsetValue.Int64())
	ports := make([]int, size)
	for i := range ports {
		ports[i] = start + (offset+i*step)%size
	}
	return ports, nil
}

func greatestCommonDivisor(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// lockPortAllocationTx serializes reservation mutations across processes sharing a database.
// PostgreSQL uses a transaction-scoped advisory lock; SQLite acquires its writer
// lock without changing any row, including when the node table is empty.
// All panel instances sharing this database must use this protocol; mixed old
// binaries and out-of-band SQL writes are not protected by advisory locks.
func lockPortAllocationTx(tx *gorm.DB) error {
	if tx.Dialector.Name() == "postgres" {
		return tx.Exec("SELECT pg_advisory_xact_lock(?)", int64(0x464c5658504f5254)).Error
	}
	if tx.Dialector.Name() == "sqlite" {
		return tx.Model(&model.Node{}).Where("1 = 0").UpdateColumn("id", gorm.Expr("id")).Error
	}
	return errors.New("unsupported database for atomic port allocation")
}

// LockPortNodesTx must precede occupancy reads and reservation writes.
func (r *Repository) LockPortNodesTx(tx *gorm.DB, ids []int64) error {
	if err := lockPortAllocationTx(tx); err != nil {
		return err
	}
	for _, id := range ids {
		if id <= 0 {
			return errors.New("节点不存在")
		}
	}
	return nil
}

func (r *Repository) usedPortSetTx(tx *gorm.DB, nodeID, excludeForwardID, excludeTunnelID int64, excludeRuntimeIDs ...int64) (map[int]bool, error) {
	used := map[int]bool{22: true}
	var ports []int
	if err := tx.Model(&model.ForwardPort{}).Where("node_id = ? AND forward_id <> ?", nodeID, excludeForwardID).Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	query := tx.Model(&model.ChainTunnel{}).Where("node_id = ? AND port > 0", nodeID)
	if excludeTunnelID > 0 {
		query = query.Where("tunnel_id <> ?", excludeTunnelID)
	}
	if err := query.Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	runtimeQuery := tx.Model(&model.PeerShareRuntime{}).Where("node_id = ? AND (status = 1 OR release_pending <> 0) AND port > 0", nodeID)
	if len(excludeRuntimeIDs) > 0 {
		runtimeQuery = runtimeQuery.Where("id <> ?", excludeRuntimeIDs[0])
	}
	if err := runtimeQuery.Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	pending, err := r.PendingTunnelCleanupPortsTx(tx, nodeID, excludeTunnelID)
	if err != nil {
		return nil, err
	}
	for _, p := range pending {
		used[p] = true
	}
	var ixLeasePorts []int
	if err := tx.Model(&model.IXPortLease{}).
		Where("node_id = ? AND state IN ? AND internal_port > 0", nodeID, []string{"active", "releasing", "pending_release"}).
		Pluck("internal_port", &ixLeasePorts).Error; err != nil {
		return nil, err
	}
	for _, p := range ixLeasePorts {
		used[p] = true
	}
	var excludedResources []model.IXPortResource
	if err := tx.Select("internal_port, public_port").
		Where("node_id = ? AND excluded = ?", nodeID, true).
		Find(&excludedResources).Error; err != nil {
		return nil, err
	}
	for _, res := range excludedResources {
		if res.InternalPort > 0 {
			used[res.InternalPort] = true
		}
		if res.PublicPort > 0 {
			used[res.PublicPort] = true
		}
	}
	var observedPorts []int
	if err := tx.Model(&model.IXPortObservation{}).
		Where("node_id = ? AND state IN ? AND internal_port > 0", nodeID, []string{"listening", "in_use", "conflict"}).
		Pluck("internal_port", &observedPorts).Error; err != nil {
		return nil, err
	}
	for _, p := range observedPorts {
		used[p] = true
	}
	var speedtestPort int
	if err := tx.Model(&model.Node{}).Select("speedtest_port").Where("id = ?", nodeID).Scan(&speedtestPort).Error; err == nil && speedtestPort > 0 {
		used[speedtestPort] = true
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

func (r *Repository) CheckForwardPortAvailability(nodeID int64, port int, currentForwardID int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.CheckForwardPortAvailabilityTx(r.db, nodeID, port, currentForwardID)
}

func (r *Repository) CheckForwardPortAvailabilityTx(tx *gorm.DB, nodeID int64, port int, currentForwardID int64) error {
	if tx == nil {
		return errors.New("database unavailable")
	}
	if nodeID <= 0 || port <= 0 {
		return nil
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("入口端口 %d 无效，必须为 1-65535 的整数", port)
	}
	if port == 22 {
		return errors.New("端口 22 为 SSH 保留端口，不可分配")
	}
	if sshPorts, sshErr := r.nodeSSHReservedPortsTx(tx, nodeID); sshErr != nil {
		return sshErr
	} else if sshPorts[port] {
		return fmt.Errorf("端口 %d 为主机 SSH 管理保留端口，不可分配", port)
	}
	var node model.Node
	errNode := tx.Select("id, name, port, is_remote, speedtest_port").Where("id = ?", nodeID).First(&node).Error
	if errNode != nil && !errors.Is(errNode, gorm.ErrRecordNotFound) {
		return errNode
	}
	if errNode == nil {
		if node.IsRemote != 1 {
			spec := strings.TrimSpace(node.Port)
			if spec == "" || len(ParsePortRangeSegments(spec)) == 0 {
				return fmt.Errorf("节点 %s 未配置合法可用端口范围，请先在主机管理中设置端口范围", node.Name)
			}
			if !IsPortInRangeSpec(spec, port) {
				return PortOutOfNodeRangeError(node.Name, port, spec)
			}
		}
		if node.SpeedtestPort > 0 && node.SpeedtestPort == port {
			return fmt.Errorf("端口 %d 已被该主机设为测速专用端口", port)
		}
	}
	pendingPorts, err := r.PendingTunnelCleanupPortsTx(tx, nodeID, 0)
	if err != nil {
		return err
	}
	for _, reserved := range pendingPorts {
		if reserved == port {
			return fmt.Errorf("端口 %d 仍在等待旧运行时清理", port)
		}
	}
	var excludedCount int64
	if err := tx.Model(&model.IXPortResource{}).
		Where("node_id = ? AND excluded = ? AND (internal_port = ? OR public_port = ?)", nodeID, true, port, port).
		Count(&excludedCount).Error; err != nil {
		return err
	}
	if excludedCount > 0 {
		return fmt.Errorf("端口 %d 已被标记为保留或排除端口", port)
	}
	occupied, err := r.HasOtherForwardOnNodePortTx(tx, nodeID, port, currentForwardID)
	if err != nil {
		return err
	}
	if occupied {
		return fmt.Errorf("端口 %d 已被其他转发占用", port)
	}
	var chainCount int64
	if err := tx.Model(&model.ChainTunnel{}).
		Where("node_id = ? AND port = ?", nodeID, port).
		Count(&chainCount).Error; err != nil {
		return err
	}
	if chainCount > 0 {
		return fmt.Errorf("端口 %d 已被隧道占用", port)
	}
	var shareCount int64
	if err := tx.Model(&model.PeerShareRuntime{}).
		Where("node_id = ? AND port = ? AND (status = 1 OR release_pending <> 0)", nodeID, port).
		Count(&shareCount).Error; err != nil {
		return err
	}
	if shareCount > 0 {
		return fmt.Errorf("端口 %d 已被共享运行时占用", port)
	}
	var leaseCount int64
	if err := tx.Model(&model.IXPortLease{}).
		Where("node_id = ? AND internal_port = ? AND state IN ?", nodeID, port, []string{"active", "releasing", "pending_release"}).
		Count(&leaseCount).Error; err != nil {
		return err
	}
	if leaseCount > 0 {
		return fmt.Errorf("端口 %d 已被多端口或 IX 业务租约占用", port)
	}
	var obsCount int64
	if err := tx.Model(&model.IXPortObservation{}).
		Where("node_id = ? AND internal_port = ? AND state IN ?", nodeID, port, []string{"listening", "in_use", "conflict"}).
		Count(&obsCount).Error; err != nil {
		return err
	}
	if obsCount > 0 {
		return fmt.Errorf("端口 %d 已被运行时监听占用或存在端口冲突", port)
	}
	return nil
}

// Selection and insert must be in the same transaction after locking all nodes.
func (r *Repository) selectForwardPortTx(tx *gorm.DB, ids []int64, requested int, excludeForwardID int64, _ bool, excludedSets ...map[int]bool) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("隧道没有可用入口节点")
	}
	var common []int
	excluded := map[int]bool{}
	if len(excludedSets) > 0 && excludedSets[0] != nil {
		excluded = excludedSets[0]
	}
	for i, id := range ids {
		var node model.Node
		if err := tx.Where("id = ?", id).First(&node).Error; err != nil {
			return 0, err
		}
		spec := strings.TrimSpace(node.Port)
		if node.IsRemote != 1 {
			if spec == "" || len(ParsePortRangeSegments(spec)) == 0 {
				return 0, fmt.Errorf("节点 %s 未配置合法可用端口范围，拒绝静默放宽端口范围，请先在主机管理中设置端口范围", node.Name)
			}
		} else if spec == "" {
			spec = "1000-65535"
			if requested > 0 {
				spec = "1-65535"
			}
		}
		candidates := parsePortRangeSpec(spec)
		used, err := r.usedPortSetTx(tx, id, excludeForwardID, 0)
		if err != nil {
			return 0, err
		}
		var remote struct {
			Start int `json:"portRangeStart"`
			End   int `json:"portRangeEnd"`
		}
		if node.IsRemote == 1 {
			_ = json.Unmarshal([]byte(node.RemoteConfig.String), &remote)
		}
		available := map[int]bool{}
		for _, p := range candidates {
			if requested == 0 && (p < AutoEntryPortMin || p > AutoEntryPortMax || excluded[p]) {
				continue
			}
			if p <= 65535 && !used[p] && (remote.Start <= 0 || remote.End <= 0 || (p >= remote.Start && p <= remote.End)) {
				available[p] = true
			}
		}
		if requested > 0 {
			if requested == 22 {
				return 0, errors.New("端口 22 为 SSH 保留端口，不可分配")
			}
			if node.IsRemote != 1 && !IsPortInRangeSpec(spec, requested) {
				return 0, PortOutOfNodeRangeError(node.Name, requested, spec)
			}
			if !available[requested] {
				if availErr := r.CheckForwardPortAvailabilityTx(tx, id, requested, excludeForwardID); availErr != nil {
					return 0, availErr
				}
				return 0, errors.New("端口已占用或不在节点允许范围内")
			}
			continue
		}
		if i == 0 {
			for _, p := range candidates {
				if available[p] {
					common = append(common, p)
				}
			}
		} else {
			filtered := common[:0]
			for _, p := range common {
				if available[p] {
					filtered = append(filtered, p)
				}
			}
			common = filtered
		}
	}
	if requested > 0 {
		return requested, nil
	}
	if len(common) == 0 {
		return 0, errors.New("节点端口已满，无可用端口")
	}
	order, err := randomPortOrder(0, len(common)-1)
	if err != nil {
		return 0, err
	}
	return common[order[0]], nil
}

// checkPeerRuntimePortTx permits only a verified federation-forward attachment
// to share its owning chain reservation. Other new reservations must be free.
func (r *Repository) checkPeerRuntimePortTx(tx *gorm.DB, item *model.PeerShareRuntime) error {
	if item.Port <= 0 || (item.Status != 1 && item.ReleasePending == 0) {
		return nil
	}
	var ownedTunnel int64
	if item.Role == "forward" {
		var shareID, tunnelID int64
		var port int
		_, err := fmt.Sscanf(item.ResourceKey, "federation-forward-%d-%d-%d", &shareID, &tunnelID, &port)
		if err == nil && shareID == item.ShareID && port == item.Port && item.ResourceKey == fmt.Sprintf("federation-forward-%d-%d-%d", shareID, tunnelID, port) {
			var count int64
			if err := tx.Model(&model.ChainTunnel{}).Where("tunnel_id = ? AND node_id = ? AND port = ?", tunnelID, item.NodeID, item.Port).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				ownedTunnel = tunnelID
			}
		}
	}
	used, err := r.usedPortSetTx(tx, item.NodeID, 0, ownedTunnel, item.ID)
	if err != nil {
		return err
	}
	if used[item.Port] {
		return errors.New("端口已占用")
	}
	return nil
}

// CheckTunnelNodePortAvailabilityTx validates an explicit tunnel node port (such as an IX fixed port)
// against port bounds, node allowed port range, SSH reservation, excluded NAT pool entries,
// other tunnels, active/pending IX port leases, forward ports, peer share runtimes, and live observations.
func (r *Repository) CheckTunnelNodePortAvailabilityTx(tx *gorm.DB, nodeID int64, port int, excludeTunnelID int64) error {
	if tx == nil {
		return errors.New("database unavailable")
	}
	if nodeID <= 0 || port <= 0 {
		return nil
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("端口 %d 无效，必须在 1-65535 之间", port)
	}
	if port == 22 {
		return errors.New("端口 22 为 SSH 保留端口，不可分配")
	}
	var node model.Node
	if err := tx.Select("id, name, port, role, is_remote, speedtest_port").Where("id = ?", nodeID).First(&node).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("节点不存在")
		}
		return err
	}
	sshPorts, err := r.nodeSSHReservedPortsTx(tx, nodeID)
	if err != nil {
		return err
	}
	if sshPorts[port] {
		return fmt.Errorf("端口 %d 为主机 %s 的 SSH 管理保留端口，不可分配", port, node.Name)
	}

	// Preserve existing self-port when editing an existing tunnel (historical compatibility):
	// if this tunnel ALREADY owns `port` on `nodeID`, still allow saving unchanged edits (such as rename)
	// unless another entity conflicts.
	isKeepingExistingTunnelPort := false
	if excludeTunnelID > 0 {
		var selfCnt int64
		if err := tx.Model(&model.ChainTunnel{}).
			Where("tunnel_id = ? AND node_id = ? AND port = ?", excludeTunnelID, nodeID, port).
			Count(&selfCnt).Error; err == nil && selfCnt > 0 {
			isKeepingExistingTunnelPort = true
		}
	}

	// Explicit speedtest port conflict check (including asymmetric NAT pair) BEFORE generic errors.
	if node.SpeedtestPort > 0 {
		if node.SpeedtestPort == port {
			return fmt.Errorf("端口 %d 已被当前主机（%s）设置为测速专用端口，请选择其他端口", port, node.Name)
		}
		var asymPair model.IXPortResource
		if err := tx.Where("node_id = ? AND ((public_port = ? AND internal_port = ?) OR (public_port = ? AND internal_port = ?))",
			nodeID, node.SpeedtestPort, port, port, node.SpeedtestPort).First(&asymPair).Error; err == nil {
			return fmt.Errorf("端口 %d 与当前主机（%s）测速专用端口 %d 共享同一非对称 NAT 映射，不可重复分配", port, node.Name, node.SpeedtestPort)
		}
	}

	// Check excluded resources explicitly (covers both NAT-pool nodes and standalone excluded rows).
	var excludedRes model.IXPortResource
	if err := tx.Where("node_id = ? AND excluded = ? AND (internal_port = ? OR public_port = ?)", nodeID, true, port, port).
		First(&excludedRes).Error; err == nil {
		reason := strings.TrimSpace(excludedRes.ReservedReason)
		if reason != "" {
			return fmt.Errorf("端口 %d 已被标记为保留或排除端口（%s）", port, reason)
		}
		return fmt.Errorf("端口 %d 已被标记为保留或排除端口", port)
	}

	// Unified NAT pool governance vs non-NAT node.Port governance
	if node.IsRemote != 1 && !isKeepingExistingTunnelPort {
		res, rErr := r.ResolveNodeAllocatablePortsTx(tx, nodeID, NodePortResolveOptions{
			ExcludeTunnelID:  excludeTunnelID,
			RequireTCP:       true,
			RequireSymmetric: true,
		})
		if rErr != nil {
			return rErr
		}
		if res.HasAnyNATPool {
			if len(res.ActiveNATPools) == 0 {
				return errors.New(res.NATStatusNotice)
			}
			// Also check if user entered an internal port of an asymmetric NAT resource
			var asymInt model.IXPortResource
			if err := tx.Where("node_id = ? AND internal_port = ? AND public_port <> internal_port", nodeID, port).First(&asymInt).Error; err == nil {
				return fmt.Errorf("端口 %d 为非对称 NAT 映射的内网端口（公网 %d -> 内网 %d），当前共享隧道仅支持同口 NAT 映射，请使用公网与内网一致的端口", port, asymInt.PublicPort, asymInt.InternalPort)
			}
			rawRes, exists := res.AnyResByPub[port]
			if !exists {
				if res.DisplayRange != "" {
					return fmt.Errorf("端口 %d 不在主机 %s 已登记的有效 NAT 端口资源中（允许范围：%s）", port, node.Name, res.DisplayRange)
				}
				return fmt.Errorf("端口 %d 不在主机 %s 已登记的有效 NAT 端口资源中", port, node.Name)
			}
			if rawRes.Excluded {
				reason := strings.TrimSpace(rawRes.ReservedReason)
				if reason != "" {
					return fmt.Errorf("端口 %d 已被标记为保留或排除端口（%s）", port, reason)
				}
				return fmt.Errorf("端口 %d 已被标记为保留或排除端口", port)
			}
			if rawRes.VerificationStatus != "verified" {
				return fmt.Errorf("端口 %d 尚未通过 NAT 映射校验（当前状态：%s），不可分配", port, rawRes.VerificationStatus)
			}
			if !rawRes.TCPMapped {
				return fmt.Errorf("端口 %d 未启用 TCP NAT 映射，不可用于 TCP 共享隧道", port)
			}
			if rawRes.PublicPort != rawRes.InternalPort {
				return fmt.Errorf("端口 %d 为非对称 NAT 映射（公网 %d -> 内网 %d），当前共享隧道仅支持同口 NAT 映射，请改用同口映射端口或多端口业务", port, rawRes.PublicPort, rawRes.InternalPort)
			}
			spec := strings.TrimSpace(node.Port)
			if spec != "" && len(ParsePortRangeSegments(spec)) > 0 && !IsPortInRangeSpec(spec, port) {
				return PortOutOfNodeRangeError(node.Name, port, spec)
			}
		} else {
			spec := strings.TrimSpace(node.Port)
			if spec == "" || len(ParsePortRangeSegments(spec)) == 0 {
				return fmt.Errorf("节点 %s 未配置合法可用端口范围，请先在主机管理中设置端口范围", node.Name)
			}
			if !IsPortInRangeSpec(spec, port) {
				return PortOutOfNodeRangeError(node.Name, port, spec)
			}
		}
	}

	pendingPorts, err := r.PendingTunnelCleanupPortsTx(tx, nodeID, excludeTunnelID)
	if err != nil {
		return err
	}
	for _, reserved := range pendingPorts {
		if reserved == port {
			return fmt.Errorf("端口 %d 仍在等待旧运行时清理", port)
		}
	}
	chainQuery := tx.Model(&model.ChainTunnel{}).Where("node_id = ? AND port = ?", nodeID, port)
	if excludeTunnelID > 0 {
		chainQuery = chainQuery.Where("tunnel_id <> ?", excludeTunnelID)
	}
	var chainCount int64
	if err := chainQuery.Count(&chainCount).Error; err != nil {
		return err
	}
	if chainCount > 0 {
		return fmt.Errorf("端口 %d 已被其他隧道占用", port)
	}
	var leaseCount int64
	if err := tx.Model(&model.IXPortLease{}).
		Where("node_id = ? AND state IN ? AND internal_port = ?", nodeID, []string{"active", "releasing", "pending_release"}, port).
		Count(&leaseCount).Error; err != nil {
		return err
	}
	if leaseCount > 0 {
		return fmt.Errorf("端口 %d 已被多端口业务租约占用", port)
	}
	// Also check if port matches the public_port of an active asymmetric NAT lease!
	var asymLeaseCount int64
	if err := tx.Table("ix_port_lease l").
		Joins("JOIN ix_port_resource r ON r.id = l.resource_id").
		Where("l.node_id = ? AND l.state IN ? AND r.public_port = ?", nodeID, []string{"active", "releasing", "pending_release"}, port).
		Count(&asymLeaseCount).Error; err == nil && asymLeaseCount > 0 {
		return fmt.Errorf("端口 %d 已被多端口业务租约占用", port)
	}
	var fwdCount int64
	if err := tx.Model(&model.ForwardPort{}).Where("node_id = ? AND port = ?", nodeID, port).Count(&fwdCount).Error; err != nil {
		return err
	}
	if fwdCount > 0 {
		return fmt.Errorf("端口 %d 已被单端口转发占用", port)
	}
	var peerCount int64
	if err := tx.Model(&model.PeerShareRuntime{}).
		Where("node_id = ? AND (status = 1 OR release_pending <> 0) AND port = ?", nodeID, port).
		Count(&peerCount).Error; err != nil {
		return err
	}
	if peerCount > 0 {
		return fmt.Errorf("端口 %d 已被共享运行时占用", port)
	}
	var obsCount int64
	if err := tx.Model(&model.IXPortObservation{}).
		Where("node_id = ? AND state IN ? AND internal_port = ?", nodeID, []string{"listening", "in_use", "conflict"}, port).
		Count(&obsCount).Error; err != nil {
		return err
	}
	if obsCount > 0 {
		return fmt.Errorf("端口 %d 已被节点系统监听占用", port)
	}
	return nil
}

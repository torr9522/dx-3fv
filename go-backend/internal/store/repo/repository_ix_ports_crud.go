package repo

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
)

func (r *Repository) isNodeSSHPortTx(tx *gorm.DB, nodeID int64, port int) (bool, error) {
	if port <= 0 {
		return false, nil
	}
	if port == 22 {
		return true, nil
	}
	var sshPort int
	err := tx.Model(&model.NodeSSHConfig{}).Select("port").Where("node_id = ?", nodeID).Scan(&sshPort).Error
	if err != nil {
		return false, err
	}
	return sshPort > 0 && sshPort == port, nil
}

// ixPortDependencyReasonTx returns a user-facing Chinese reason if the given
// node/publicPort/internalPort is currently referenced by any business, tunnel,
// lease, speedtest port, SSH port, or live observation.
func (r *Repository) ixPortDependencyReasonTx(tx *gorm.DB, nodeID int64, publicPort, internalPort int, resourceID int64, checkSSH bool) (string, error) {
	ports := make([]int, 0, 2)
	if publicPort > 0 {
		ports = append(ports, publicPort)
	}
	if internalPort > 0 && internalPort != publicPort {
		ports = append(ports, internalPort)
	}

	if checkSSH {
		for _, p := range ports {
			isSSH, err := r.isNodeSSHPortTx(tx, nodeID, p)
			if err != nil {
				return "", err
			}
			if isSSH {
				return fmt.Sprintf("端口 %d 为 SSH 管理端口，受保护无法修改或删除", p), nil
			}
		}
	}

	// 1. Active / releasing / pending_release IX port leases (includes paused ix_route businesses).
	var lease model.IXPortLease
	leaseQ := tx.Where("node_id = ? AND state IN ?", nodeID, []string{"active", "releasing", "pending_release"})
	if resourceID > 0 && len(ports) > 0 {
		leaseQ = leaseQ.Where("(resource_id = ? OR internal_port IN ?)", resourceID, ports)
	} else if resourceID > 0 {
		leaseQ = leaseQ.Where("resource_id = ?", resourceID)
	} else if len(ports) > 0 {
		leaseQ = leaseQ.Where("internal_port IN ?", ports)
	}
	if err := leaseQ.Order("id ASC").First(&lease).Error; err == nil {
		if strings.HasPrefix(lease.OwnerType, "ix_route") && lease.OwnerID > 0 {
			var route model.IXRoute
			if err := tx.Select("id, name, desired_state").First(&route, lease.OwnerID).Error; err == nil && strings.TrimSpace(route.Name) != "" {
				if route.DesiredState == "paused" {
					return fmt.Sprintf("该端口正在被已暂停的多端口业务「%s」保留占用，请先删除该业务后再操作", route.Name), nil
				}
				return fmt.Sprintf("该端口正在被多端口业务「%s」使用，暂时无法操作", route.Name), nil
			}
		}
		return fmt.Sprintf("该端口（%d）当前存在未释放租约（%s #%d），暂时无法操作", lease.InternalPort, lease.OwnerType, lease.OwnerID), nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}

	// 2. Single-port / tunnel forwards holding this port (active or paused).
	if len(ports) > 0 {
		var fp model.ForwardPort
		if err := tx.Where("node_id = ? AND port IN ?", nodeID, ports).Order("id ASC").First(&fp).Error; err == nil {
			var fwd model.Forward
			if err := tx.Select("id, name, status").First(&fwd, fp.ForwardID).Error; err == nil && strings.TrimSpace(fwd.Name) != "" {
				return fmt.Sprintf("该端口（%d）正在被转发业务「%s」使用，暂时无法操作", fp.Port, fwd.Name), nil
			}
			return fmt.Sprintf("该端口（%d）正在被转发业务 #%d 使用，暂时无法操作", fp.Port, fp.ForwardID), nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}

		// 3. Real tunnel fixed ports (chain_tunnel).
		var ct model.ChainTunnel
		if err := tx.Where("node_id = ? AND port IN ?", nodeID, ports).Order("id ASC").First(&ct).Error; err == nil {
			var tun model.Tunnel
			if err := tx.Select("id, name").First(&tun, ct.TunnelID).Error; err == nil && strings.TrimSpace(tun.Name) != "" {
				return fmt.Sprintf("该端口（%d）正在被真实隧道「%s」固定端口使用，暂时无法操作", ct.Port.Int64, tun.Name), nil
			}
			return fmt.Sprintf("该端口（%d）正在被真实隧道 #%d 固定端口使用，暂时无法操作", ct.Port.Int64, ct.TunnelID), nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}

		// 4. Dedicated node speedtest port.
		var stPort int
		if err := tx.Model(&model.Node{}).Select("speedtest_port").Where("id = ?", nodeID).Scan(&stPort).Error; err != nil {
			return "", err
		}
		for _, p := range ports {
			if stPort > 0 && stPort == p {
				return fmt.Sprintf("该端口（%d）已设为节点测速专用端口，请先在主机管理解除后再操作", p), nil
			}
		}

		// 5. PeerShareRuntime active / release_pending.
		var psr model.PeerShareRuntime
		if err := tx.Where("node_id = ? AND (status = 1 OR release_pending <> 0) AND port IN ?", nodeID, ports).First(&psr).Error; err == nil {
			return fmt.Sprintf("该端口（%d）正在被共享运行态占用，暂时无法操作", psr.Port), nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}

		// 6. Live system port observation (listening/in_use/conflict).
		var obs model.IXPortObservation
		if err := tx.Where("node_id = ? AND state IN ? AND internal_port IN ?", nodeID, []string{"listening", "in_use", "conflict"}, ports).First(&obs).Error; err == nil {
			return fmt.Sprintf("系统检测到端口 %d 当前处于监听或占用状态，暂时无法操作", obs.InternalPort), nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}

	return "", nil
}

func (r *Repository) UpdateIXPortPoolGuarded(update *model.IXPortPool) (*model.IXPortPool, error) {
	if r == nil || r.db == nil || update == nil || update.ID <= 0 {
		return nil, errors.New("端口池参数无效")
	}
	var updated model.IXPortPool
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockPortAllocationTx(tx); err != nil {
			return err
		}
		var current model.IXPortPool
		if err := tx.First(&current, update.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("端口池不存在")
			}
			return err
		}
		name := strings.TrimSpace(update.Name)
		if name == "" {
			return errors.New("端口池名称不能为空")
		}
		var dupCount int64
		if err := tx.Model(&model.IXPortPool{}).
			Where("node_id = ? AND name = ? AND id <> ?", current.NodeID, name, current.ID).
			Count(&dupCount).Error; err != nil {
			return err
		}
		if dupCount > 0 {
			return fmt.Errorf("同节点下已存在同名端口池「%s」", name)
		}

		start, end := update.RangeStart, update.RangeEnd
		if current.Kind == IXPoolKindFull {
			start, end = 1, 65535
		}
		if start <= 0 || end <= 0 || start > end || end > 65535 {
			return errors.New("端口范围无效，必须在 1-65535 之间且起点不大于终点")
		}
		status := update.Status
		if status != 0 && status != 1 {
			return errors.New("端口池状态无效")
		}

		if current.Kind == IXPoolKindNAT && (start != current.RangeStart || end != current.RangeEnd) {
			// 1. Registered NAT resources must stay inside new range.
			var outRes model.IXPortResource
			if err := tx.Where("pool_id = ? AND (public_port < ? OR public_port > ?)", current.ID, start, end).
				Order("public_port ASC").First(&outRes).Error; err == nil {
				return fmt.Errorf("当前范围缩小后会排除已登记的端口资源 %d，请先调整或删除对应端口后再修改范围", outRes.PublicPort)
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 2. Active leases in this pool must stay inside new range.
			var outLease model.IXPortLease
			if err := tx.Where("pool_id = ? AND state IN ? AND (internal_port < ? OR internal_port > ?)",
				current.ID, []string{"active", "releasing", "pending_release"}, start, end).
				Order("internal_port ASC").First(&outLease).Error; err == nil {
				return fmt.Errorf("当前范围缩小后会排除正在使用的租约端口 %d，无法缩小范围", outLease.InternalPort)
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 3. Tunnel fixed ports on this node that were within the old NAT range.
			var outCT model.ChainTunnel
			if err := tx.Where("node_id = ? AND port >= ? AND port <= ? AND (port < ? OR port > ?)",
				current.NodeID, current.RangeStart, current.RangeEnd, start, end).
				Order("port ASC").First(&outCT).Error; err == nil {
				var tun model.Tunnel
				if err := tx.Select("name").First(&tun, outCT.TunnelID).Error; err == nil && strings.TrimSpace(tun.Name) != "" {
					return fmt.Errorf("当前范围包含正在使用的隧道「%s」固定端口 %d，无法缩小范围", tun.Name, outCT.Port.Int64)
				}
				return fmt.Errorf("当前范围包含正在使用的隧道固定端口 %d，无法缩小范围", outCT.Port.Int64)
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 4. Forwards on this node that were within the old NAT range.
			var outFP model.ForwardPort
			if err := tx.Where("node_id = ? AND port >= ? AND port <= ? AND (port < ? OR port > ?)",
				current.NodeID, current.RangeStart, current.RangeEnd, start, end).
				Order("port ASC").First(&outFP).Error; err == nil {
				var fwd model.Forward
				if err := tx.Select("name").First(&fwd, outFP.ForwardID).Error; err == nil && strings.TrimSpace(fwd.Name) != "" {
					return fmt.Errorf("当前范围包含转发业务「%s」正在使用的端口 %d，无法缩小范围", fwd.Name, outFP.Port)
				}
				return fmt.Errorf("当前范围包含转发业务正在使用的端口 %d，无法缩小范围", outFP.Port)
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 5. Node speedtest port if within old NAT range.
			var stPort int
			if err := tx.Model(&model.Node{}).Select("speedtest_port").Where("id = ?", current.NodeID).Scan(&stPort).Error; err != nil {
				return err
			}
			if stPort >= current.RangeStart && stPort <= current.RangeEnd && (stPort < start || stPort > end) {
				return fmt.Errorf("当前范围包含节点测速专用端口 %d，请先在主机管理调整测速端口后再缩小范围", stPort)
			}
		}

		nextPort := current.NextPort
		if nextPort < start || nextPort > end {
			nextPort = start
		}
		now := time.Now().UnixMilli()
		if err := tx.Model(&model.IXPortPool{}).Where("id = ?", current.ID).Updates(map[string]interface{}{
			"name":         name,
			"range_start":  start,
			"range_end":    end,
			"next_port":    nextPort,
			"status":       status,
			"updated_time": now,
		}).Error; err != nil {
			return err
		}
		current.Name = name
		current.RangeStart = start
		current.RangeEnd = end
		current.NextPort = nextPort
		current.Status = status
		current.UpdatedTime = now
		updated = current
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *Repository) DeleteIXPortPool(poolID int64) error {
	if r == nil || r.db == nil || poolID <= 0 {
		return errors.New("端口池 ID 无效")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockPortAllocationTx(tx); err != nil {
			return err
		}
		var pool model.IXPortPool
		if err := tx.First(&pool, poolID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("端口池不存在")
			}
			return err
		}
		// 1. Multiport path profile dependency.
		var path model.IXPathProfile
		if err := tx.Where("entry_pool_id = ? OR ix_pool_id = ?", pool.ID, pool.ID).Order("id ASC").First(&path).Error; err == nil {
			return fmt.Errorf("该端口池仍被多端口路径「%s」关联，请先删除对应路径后再删除端口池", path.Name)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		// 2. Active / pending leases in this pool.
		var activeLease model.IXPortLease
		if err := tx.Where("pool_id = ? AND state IN ?", pool.ID, []string{"active", "releasing", "pending_release"}).
			Order("id ASC").First(&activeLease).Error; err == nil {
			reason, err := r.ixPortDependencyReasonTx(tx, pool.NodeID, activeLease.InternalPort, activeLease.InternalPort, activeLease.ResourceID, false)
			if err != nil {
				return err
			}
			if reason != "" {
				return fmt.Errorf("该端口池仍有关联业务，无法删除：%s", reason)
			}
			return fmt.Errorf("该端口池仍存在未释放租约（端口 %d），请先解除关联后再删除", activeLease.InternalPort)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		// 3. Check every registered resource in this pool for dependencies or reserved protection.
		var resources []model.IXPortResource
		if err := tx.Where("pool_id = ?", pool.ID).Order("public_port ASC").Find(&resources).Error; err != nil {
			return err
		}
		for _, res := range resources {
			reason, err := r.ixPortDependencyReasonTx(tx, res.NodeID, res.PublicPort, res.InternalPort, res.ID, true)
			if err != nil {
				return err
			}
			if reason != "" {
				return fmt.Errorf("该端口池仍有关联依赖，无法删除：%s", reason)
			}
			if res.Excluded {
				note := strings.TrimSpace(res.ReservedReason)
				if note == "" {
					note = "已保留"
				}
				return fmt.Errorf("该端口池内仍包含保留/排除端口 %d（%s），请先取消保留或删除该端口后再删除端口池", res.PublicPort, note)
			}
		}
		// 3b. Persist NAT-managed identity before deleting a NAT pool (even for historical pre-v2.0.5 nodes)
		// so deleting the last NAT pool allows clean pool recreation or full node deletion without silently falling back to node.Port.
		if strings.EqualFold(strings.TrimSpace(pool.Kind), IXPoolKindNAT) {
			if err := r.markNodeNATManagedTx(tx, pool.NodeID, time.Now().UnixMilli()); err != nil {
				return err
			}
		}
		// 4. Cleanly delete idle resources, released historical leases, and the pool itself (zero orphans).
		if err := tx.Where("pool_id = ? AND state = ?", pool.ID, "released").Delete(&model.IXPortLease{}).Error; err != nil {
			return err
		}
		if err := tx.Where("pool_id = ?", pool.ID).Delete(&model.IXPortResource{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.IXPortPool{}, pool.ID).Error
	})
}

func (r *Repository) SaveIXPortResourceGuarded(resource *model.IXPortResource) error {
	if r == nil || r.db == nil || resource == nil {
		return errors.New("端口资源参数无效")
	}
	if resource.PoolID <= 0 || resource.NodeID <= 0 || resource.InternalPort <= 0 || resource.InternalPort > 65535 {
		return errors.New("端口资源参数无效：端口必须在 1-65535 之间")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockPortAllocationTx(tx); err != nil {
			return err
		}
		var pool model.IXPortPool
		if err := tx.First(&pool, resource.PoolID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("所属端口池不存在")
			}
			return err
		}
		if pool.NodeID != resource.NodeID {
			return errors.New("端口资源所属节点与端口池不匹配")
		}
		if resource.PublicPort == 0 {
			resource.PublicPort = resource.InternalPort
		}
		if resource.PublicPort < 1 || resource.PublicPort > 65535 {
			return errors.New("公网端口无效，必须在 1-65535 之间")
		}
		if pool.Kind == IXPoolKindNAT && (resource.PublicPort < pool.RangeStart || resource.PublicPort > pool.RangeEnd) {
			return fmt.Errorf("公网端口 %d 超出端口池声明范围 %d-%d", resource.PublicPort, pool.RangeStart, pool.RangeEnd)
		}
		resource.PublicIP = strings.TrimSpace(resource.PublicIP)
		resource.InternalIP = strings.TrimSpace(resource.InternalIP)
		resource.ReservedReason = strings.TrimSpace(resource.ReservedReason)
		resource.VerificationStatus = strings.ToLower(strings.TrimSpace(resource.VerificationStatus))
		if resource.VerificationStatus == "" {
			resource.VerificationStatus = "unverified"
		}
		if !resource.TCPMapped && !resource.UDPMapped && !resource.Excluded {
			return errors.New("至少启用一种协议映射（TCP 或 UDP），或将该端口标记为保留/排除")
		}

		// SSH port guard: port 22 or configured node SSH port cannot be un-excluded.
		sshInternal, err := r.isNodeSSHPortTx(tx, resource.NodeID, resource.InternalPort)
		if err != nil {
			return err
		}
		sshPublic, err := r.isNodeSSHPortTx(tx, resource.NodeID, resource.PublicPort)
		if err != nil {
			return err
		}
		if sshInternal || sshPublic {
			if resource.ID > 0 && !resource.Excluded {
				return fmt.Errorf("端口 %d 为 SSH 管理端口，必须保持保留/排除状态", resource.InternalPort)
			}
			resource.Excluded = true
			if resource.ReservedReason == "" {
				resource.ReservedReason = "SSH"
			}
		}

		// Duplicate port checks against other rows.
		var dupInternal int64
		dupIQ := tx.Model(&model.IXPortResource{}).Where("node_id = ? AND internal_port = ?", resource.NodeID, resource.InternalPort)
		if resource.ID > 0 {
			dupIQ = dupIQ.Where("id <> ?", resource.ID)
		}
		if err := dupIQ.Count(&dupInternal).Error; err != nil {
			return err
		}
		if dupInternal > 0 {
			return fmt.Errorf("内部监听端口 %d 已登记，请直接编辑现有记录", resource.InternalPort)
		}
		var dupPublic int64
		dupPQ := tx.Model(&model.IXPortResource{}).Where("pool_id = ? AND public_port = ?", resource.PoolID, resource.PublicPort)
		if resource.ID > 0 {
			dupPQ = dupPQ.Where("id <> ?", resource.ID)
		}
		if err := dupPQ.Count(&dupPublic).Error; err != nil {
			return err
		}
		if dupPublic > 0 {
			return fmt.Errorf("公网端口 %d 已在该端口池中登记，请直接编辑现有记录", resource.PublicPort)
		}

		now := time.Now().UnixMilli()
		if resource.ID > 0 {
			var current model.IXPortResource
			if err := tx.First(&current, resource.ID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return errors.New("待编辑的端口资源不存在")
				}
				return err
			}
			if current.PoolID != resource.PoolID || current.NodeID != resource.NodeID {
				return errors.New("端口资源与目标端口池不匹配")
			}
			// Guard breaking edits on any in-use port resource.
			reason, err := r.ixPortDependencyReasonTx(tx, current.NodeID, current.PublicPort, current.InternalPort, current.ID, false)
			if err != nil {
				return err
			}
			if reason != "" {
				breaking := resource.PublicIP != current.PublicIP ||
					resource.PublicPort != current.PublicPort ||
					resource.InternalIP != current.InternalIP ||
					resource.InternalPort != current.InternalPort ||
					resource.Excluded ||
					resource.VerificationStatus != "verified" ||
					(current.TCPMapped && !resource.TCPMapped) ||
					(current.UDPMapped && !resource.UDPMapped)
				if breaking {
					return fmt.Errorf("%s；无法修改使用中端口的地址/端口、取消核验、设为排除或关闭已启用协议", reason)
				}
			}
			resource.CreatedTime = current.CreatedTime
			resource.UpdatedTime = now
			return tx.Save(resource).Error
		}

		resource.CreatedTime = now
		resource.UpdatedTime = now
		return tx.Create(resource).Error
	})
}

func (r *Repository) DeleteIXPortResource(resourceID int64) error {
	if r == nil || r.db == nil || resourceID <= 0 {
		return errors.New("端口资源 ID 无效")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockPortAllocationTx(tx); err != nil {
			return err
		}
		var res model.IXPortResource
		if err := tx.First(&res, resourceID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("端口资源不存在")
			}
			return err
		}
		reason, err := r.ixPortDependencyReasonTx(tx, res.NodeID, res.PublicPort, res.InternalPort, res.ID, true)
		if err != nil {
			return err
		}
		if reason != "" {
			return errors.New(reason)
		}
		if res.Excluded {
			note := strings.TrimSpace(res.ReservedReason)
			if note == "" {
				note = "已保留"
			}
			return fmt.Errorf("端口 %d 已设为保留/排除端口（%s），请先编辑取消保留后再删除", res.PublicPort, note)
		}
		if err := tx.Where("resource_id = ? AND state = ?", res.ID, "released").Delete(&model.IXPortLease{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.IXPortResource{}, res.ID).Error
	})
}

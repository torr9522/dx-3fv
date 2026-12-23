package repo

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"go-backend/internal/store/model"
)

const (
	NodeRoleUnset   = ""
	NodeRoleEntry   = "entry"
	NodeRoleIX      = "ix"
	NodeRoleLanding = "landing"
)

// IsLandingNodeRole returns true when the node role is landing (probe/speedtest-only).
func IsLandingNodeRole(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), NodeRoleLanding)
}

// NormalizeNodeRole validates and normalizes node role values.
func NormalizeNodeRole(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "unset", "none":
		return NodeRoleUnset, nil
	case "entry", "front", "frontend":
		return NodeRoleEntry, nil
	case "ix", "relay", "transit":
		return NodeRoleIX, nil
	case "landing", "exit", "egress", "probe":
		return NodeRoleLanding, nil
	default:
		return "", fmt.Errorf("无效的节点角色：%s（仅支持 前置入口 / IX中转 / 落地 / 未设置）", strings.TrimSpace(raw))
	}
}

// NodeRoleLabelChinese returns the Chinese label for a normalized role.
func NodeRoleLabelChinese(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case NodeRoleEntry:
		return "前置入口"
	case NodeRoleIX:
		return "IX中转"
	case NodeRoleLanding:
		return "落地"
	default:
		return "未设置"
	}
}

func migrateNodeRoleSchema(db *gorm.DB) error {
	if db == nil {
		return errors.New("nil db")
	}
	if !db.Migrator().HasTable(&model.Node{}) {
		return nil
	}
	if !db.Migrator().HasColumn(&model.Node{}, "role") {
		if err := db.Migrator().AddColumn(&model.Node{}, "role"); err != nil {
			return fmt.Errorf("add node.role column: %w", err)
		}
	}
	// Safely initialize unset roles ONLY when existing business relationships unambiguously indicate one role.
	var nodes []model.Node
	if err := db.Where("role = '' OR role IS NULL").Find(&nodes).Error; err != nil {
		return err
	}
	for _, n := range nodes {
		if n.IsRemote == 1 {
			continue
		}
		usedAsEntry, usedAsIX, err := inspectNodeRoleUsage(db, n.ID)
		if err != nil {
			continue
		}
		if usedAsEntry && !usedAsIX {
			_ = db.Model(&model.Node{}).Where("id = ?", n.ID).Update("role", NodeRoleEntry).Error
		} else if usedAsIX && !usedAsEntry {
			_ = db.Model(&model.Node{}).Where("id = ?", n.ID).Update("role", NodeRoleIX).Error
		}
	}
	return nil
}

func inspectNodeRoleUsage(db *gorm.DB, nodeID int64) (bool, bool, error) {
	var singleGroups, directForwards, tunnelEntries, ixPathEntries int64
	_ = db.Model(&model.ForwardPageGroup{}).Where("kind = ? AND entry_node_id = ?", ForwardPageGroupSingle, nodeID).Count(&singleGroups).Error
	_ = db.Raw(`SELECT COUNT(*) FROM forward_port fp INNER JOIN forward f ON f.id = fp.forward_id WHERE fp.node_id = ? AND f.tunnel_id = 0`, nodeID).Scan(&directForwards).Error
	_ = db.Raw(`SELECT COUNT(*) FROM chain_tunnel ct INNER JOIN tunnel t ON t.id = ct.tunnel_id WHERE ct.node_id = ? AND ct.chain_type = '1'`, nodeID).Scan(&tunnelEntries).Error
	_ = db.Model(&model.IXPathProfile{}).Where("entry_node_id = ?", nodeID).Count(&ixPathEntries).Error

	var tunnelExits, ixPathExits, natPools int64
	_ = db.Raw(`SELECT COUNT(*) FROM chain_tunnel ct INNER JOIN tunnel t ON t.id = ct.tunnel_id WHERE ct.node_id = ? AND ct.chain_type IN ('2','3')`, nodeID).Scan(&tunnelExits).Error
	_ = db.Model(&model.IXPathProfile{}).Where("ix_node_id = ?", nodeID).Count(&ixPathExits).Error
	_ = db.Model(&model.IXPortPool{}).Where("node_id = ? AND kind = ?", nodeID, "nat").Count(&natPools).Error

	return (singleGroups + directForwards + tunnelEntries + ixPathEntries) > 0, (tunnelExits + ixPathExits + natPools) > 0, nil
}

// CheckNodeRoleChangeConflicts blocks unsafe role switches when active groups, tunnels, or routes depend on the current role.
func (r *Repository) CheckNodeRoleChangeConflicts(nodeID int64, targetRole string) error {
	if r == nil || r.db == nil || nodeID <= 0 {
		return nil
	}
	normTarget, err := NormalizeNodeRole(targetRole)
	if err != nil {
		return err
	}

	var currentNode model.Node
	if err := r.db.Select("id, role").Where("id = ?", nodeID).First(&currentNode).Error; err == nil {
		if IsLandingNodeRole(currentNode.Role) && normTarget != NodeRoleLanding {
			return errors.New("落地角色主机禁止通过常规编辑切换为转发节点；如需变更用途，请先卸载落地探针并删除主机后重新添加")
		}
	}

	var singleGroups, directForwards, tunnelEntries, ixPathEntries int64
	_ = r.db.Model(&model.ForwardPageGroup{}).Where("kind = ? AND entry_node_id = ?", ForwardPageGroupSingle, nodeID).Count(&singleGroups).Error
	_ = r.db.Raw(`SELECT COUNT(*) FROM forward_port fp INNER JOIN forward f ON f.id = fp.forward_id WHERE fp.node_id = ? AND f.tunnel_id = 0`, nodeID).Scan(&directForwards).Error
	_ = r.db.Raw(`SELECT COUNT(*) FROM chain_tunnel ct INNER JOIN tunnel t ON t.id = ct.tunnel_id WHERE ct.node_id = ? AND ct.chain_type = '1'`, nodeID).Scan(&tunnelEntries).Error
	_ = r.db.Model(&model.IXPathProfile{}).Where("entry_node_id = ?", nodeID).Count(&ixPathEntries).Error

	var tunnelExits, ixPathExits, natPools int64
	_ = r.db.Raw(`SELECT COUNT(*) FROM chain_tunnel ct INNER JOIN tunnel t ON t.id = ct.tunnel_id WHERE ct.node_id = ? AND ct.chain_type IN ('2','3')`, nodeID).Scan(&tunnelExits).Error
	_ = r.db.Model(&model.IXPathProfile{}).Where("ix_node_id = ?", nodeID).Count(&ixPathExits).Error
	_ = r.db.Model(&model.IXPortPool{}).Where("node_id = ? AND kind = ?", nodeID, "nat").Count(&natPools).Error

	if normTarget != NodeRoleEntry && (singleGroups+directForwards+tunnelEntries+ixPathEntries) > 0 {
		parts := make([]string, 0, 4)
		if singleGroups > 0 {
			parts = append(parts, fmt.Sprintf("单端口分组 %d 个", singleGroups))
		}
		if directForwards > 0 {
			parts = append(parts, fmt.Sprintf("单端口业务 %d 条", directForwards))
		}
		if tunnelEntries > 0 {
			parts = append(parts, fmt.Sprintf("真实隧道入口 %d 条", tunnelEntries))
		}
		if ixPathEntries > 0 {
			parts = append(parts, fmt.Sprintf("多端口路径入口 %d 条", ixPathEntries))
		}
		return fmt.Errorf("无法修改节点角色：该节点当前作为前置入口被以下资源引用（%s），请先解除关联后再修改", strings.Join(parts, "、"))
	}

	if normTarget != NodeRoleIX && (tunnelExits+ixPathExits+natPools) > 0 {
		parts := make([]string, 0, 3)
		if tunnelExits > 0 {
			parts = append(parts, fmt.Sprintf("真实隧道出口 %d 条", tunnelExits))
		}
		if ixPathExits > 0 {
			parts = append(parts, fmt.Sprintf("多端口路径 IX %d 条", ixPathExits))
		}
		if natPools > 0 {
			parts = append(parts, fmt.Sprintf("IX NAT 端口池 %d 个", natPools))
		}
		return fmt.Errorf("无法修改节点角色：该节点当前作为 IX 中转被以下资源引用（%s），请先解除关联后再修改", strings.Join(parts, "、"))
	}

	if normTarget == NodeRoleLanding {
		var activeLeases, anyPools, anyForwards int64
		_ = r.db.Model(&model.IXPortLease{}).Where("node_id = ? AND state = ?", nodeID, "active").Count(&activeLeases).Error
		_ = r.db.Model(&model.IXPortPool{}).Where("node_id = ?", nodeID).Count(&anyPools).Error
		_ = r.db.Model(&model.ForwardPort{}).Where("node_id = ?", nodeID).Count(&anyForwards).Error
		if activeLeases > 0 || anyPools > 0 || anyForwards > 0 {
			parts := make([]string, 0, 3)
			if anyForwards > 0 {
				parts = append(parts, fmt.Sprintf("转发端口 %d 个", anyForwards))
			}
			if anyPools > 0 {
				parts = append(parts, fmt.Sprintf("业务端口池 %d 个", anyPools))
			}
			if activeLeases > 0 {
				parts = append(parts, fmt.Sprintf("活跃端口租约 %d 条", activeLeases))
			}
			return fmt.Errorf("无法切换为落地角色：该节点仍存在转发业务依赖（%s），请先清理关联资源", strings.Join(parts, "、"))
		}
	}

	return nil
}

// UpdateNodeRole updates node.role bound strictly by node ID.
func (r *Repository) UpdateNodeRole(nodeID int64, role string, now int64) error {
	if r == nil || r.db == nil || nodeID <= 0 {
		return errors.New("repository not initialized")
	}
	norm, err := NormalizeNodeRole(role)
	if err != nil {
		return err
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"role":         norm,
		"updated_time": now,
	}).Error
}

// CheckNodeDeleteBlocked prevents deleting a node while any group, forward, tunnel, path, route, port pool, or binding still references it.
func (r *Repository) CheckNodeDeleteBlocked(nodeID int64) error {
	if r == nil || r.db == nil || nodeID <= 0 {
		return nil
	}
	var singleGroups, directForwards, tunnelForwards, chainTunnels int64
	var ixPaths, ixRoutes, ixPortPools, fedBindings int64

	_ = r.db.Model(&model.ForwardPageGroup{}).Where("entry_node_id = ?", nodeID).Count(&singleGroups).Error
	_ = r.db.Raw(`SELECT COUNT(*) FROM forward_port fp INNER JOIN forward f ON f.id = fp.forward_id WHERE fp.node_id = ? AND f.tunnel_id = 0`, nodeID).Scan(&directForwards).Error
	_ = r.db.Raw(`SELECT COUNT(*) FROM forward_port fp INNER JOIN forward f ON f.id = fp.forward_id WHERE fp.node_id = ? AND f.tunnel_id != 0`, nodeID).Scan(&tunnelForwards).Error
	_ = r.db.Raw(`SELECT COUNT(DISTINCT ct.tunnel_id) FROM chain_tunnel ct INNER JOIN tunnel t ON t.id = ct.tunnel_id WHERE ct.node_id = ?`, nodeID).Scan(&chainTunnels).Error
	_ = r.db.Model(&model.IXPathProfile{}).Where("entry_node_id = ? OR ix_node_id = ?", nodeID, nodeID).Count(&ixPaths).Error
	_ = r.db.Model(&model.IXRoute{}).Where("(entry_node_id = ? OR ix_node_id = ?) AND desired_state != ? AND observed_state != ?", nodeID, nodeID, "deleted", "deleted").Count(&ixRoutes).Error
	_ = r.db.Model(&model.IXPortPool{}).Where("node_id = ?", nodeID).Count(&ixPortPools).Error
	_ = r.db.Model(&model.FederationTunnelBinding{}).Where("node_id = ?", nodeID).Count(&fedBindings).Error

	parts := make([]string, 0, 8)
	if singleGroups > 0 {
		parts = append(parts, fmt.Sprintf("单端口分组 %d 个", singleGroups))
	}
	if directForwards > 0 {
		parts = append(parts, fmt.Sprintf("单端口业务 %d 条", directForwards))
	}
	if tunnelForwards > 0 {
		parts = append(parts, fmt.Sprintf("隧道转发业务 %d 条", tunnelForwards))
	}
	if chainTunnels > 0 {
		parts = append(parts, fmt.Sprintf("真实隧道 %d 条", chainTunnels))
	}
	if ixPaths > 0 {
		parts = append(parts, fmt.Sprintf("多端口路径 %d 条", ixPaths))
	}
	if ixRoutes > 0 {
		parts = append(parts, fmt.Sprintf("多端口业务 %d 条", ixRoutes))
	}
	if ixPortPools > 0 {
		parts = append(parts, fmt.Sprintf("端口池 %d 个", ixPortPools))
	}
	if fedBindings > 0 {
		parts = append(parts, fmt.Sprintf("联邦隧道绑定 %d 条", fedBindings))
	}
	if len(parts) > 0 {
		return fmt.Errorf("无法删除节点：该节点仍被以下资源引用（%s），请先删除或解绑关联资源后再删除节点", strings.Join(parts, "、"))
	}
	return nil
}

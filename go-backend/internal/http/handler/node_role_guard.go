package handler

import (
	"fmt"
	"strings"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func (h *Handler) hasConfiguredNodeRoles() bool {
	if h == nil || h.repo == nil || h.repo.DB() == nil {
		return false
	}
	var cnt int64
	if err := h.repo.DB().Model(&model.Node{}).Where("is_remote = 0 AND role <> ''").Count(&cnt).Error; err != nil {
		return false
	}
	return cnt > 0
}

// validateNodeRoleForSlot enforces node role rules on the backend so frontend filtering cannot be bypassed.
// Always rejects mismatched roles (e.g. ix node used as entry, entry node used as ix).
// Also rejects unset ('') nodes once explicit roles are configured on the panel.
func (h *Handler) validateNodeRoleForSlot(nodeID int64, expectedRole string) error {
	if h == nil || h.repo == nil || nodeID <= 0 {
		return fmt.Errorf("节点不存在")
	}
	node, err := h.repo.GetNodeByID(nodeID)
	if err != nil || node == nil {
		return fmt.Errorf("节点不存在")
	}
	actual := strings.ToLower(strings.TrimSpace(node.Role))
	if actual == repo.NodeRoleLanding {
		slotLabel := "转发节点"
		if expectedRole == repo.NodeRoleEntry {
			slotLabel = "前置入口"
		} else if expectedRole == repo.NodeRoleIX {
			slotLabel = "IX 中转节点"
		}
		return fmt.Errorf("节点「%s」当前角色为落地（仅用于状态监控与原生测速），禁止作为%s使用", node.Name, slotLabel)
	}
	switch expectedRole {
	case repo.NodeRoleEntry:
		if actual == repo.NodeRoleIX {
			return fmt.Errorf("节点「%s」的角色为 IX 中转，不能作为前置入口节点", node.Name)
		}
		if actual == "" && h.hasConfiguredNodeRoles() {
			return fmt.Errorf("节点「%s」尚未设置角色，请先在节点管理中将其设置为「前置入口」", node.Name)
		}
	case repo.NodeRoleIX:
		if actual == repo.NodeRoleEntry {
			return fmt.Errorf("节点「%s」的角色为前置入口，不能作为 IX 中转节点", node.Name)
		}
		if actual == "" && h.hasConfiguredNodeRoles() {
			return fmt.Errorf("节点「%s」尚未设置角色，请先在节点管理中将其设置为「IX中转」", node.Name)
		}
	}
	return nil
}

// validateTunnelNodeRoles validates tunnel inNodeId (entry) and outNodeId (ix) roles and forbids same node in both slots.
func (h *Handler) validateTunnelNodeRoles(req map[string]interface{}) error {
	inIDs := extractNodeIDsFromTunnelPayload(req["inNodeId"])
	outIDs := extractNodeIDsFromTunnelPayload(req["outNodeId"])
	inSet := make(map[int64]struct{}, len(inIDs))
	for _, id := range inIDs {
		inSet[id] = struct{}{}
		if err := h.validateNodeRoleForSlot(id, repo.NodeRoleEntry); err != nil {
			return err
		}
	}
	for _, id := range outIDs {
		if _, same := inSet[id]; same {
			return fmt.Errorf("前置入口节点与 IX 中转节点不能为同一个节点")
		}
		if err := h.validateNodeRoleForSlot(id, repo.NodeRoleIX); err != nil {
			return err
		}
	}
	return nil
}

func extractNodeIDsFromTunnelPayload(raw interface{}) []int64 {
	items, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	seen := make(map[int64]struct{}, len(items))
	out := make([]int64, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		id := asInt64(m["nodeId"], 0)
		if id > 0 {
			if _, exists := seen[id]; !exists {
				seen[id] = struct{}{}
				out = append(out, id)
			}
		}
	}
	return out
}

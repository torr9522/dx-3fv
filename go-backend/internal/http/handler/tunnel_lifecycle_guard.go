package handler

import (
	"fmt"
	"strings"
)

func formatTunnelDependencyBlockMessage(groupCount, forwardCount int64, groupNames []string, action string) string {
	parts := make([]string, 0, 2)
	if groupCount > 0 {
		if len(groupNames) > 0 {
			parts = append(parts, fmt.Sprintf("%d 个业务分组（%s）", groupCount, strings.Join(groupNames, "、")))
		} else {
			parts = append(parts, fmt.Sprintf("%d 个业务分组", groupCount))
		}
	}
	if forwardCount > 0 {
		parts = append(parts, fmt.Sprintf("%d 条业务", forwardCount))
	}
	if len(parts) == 0 {
		return ""
	}
	if action == "edit" {
		return fmt.Sprintf("该隧道已关联 %s，不可直接修改入口节点、IX 节点或固定端口；仅支持修改隧道名称，如需变更拓扑请先解除关联或新建隧道", strings.Join(parts, "、"))
	}
	return fmt.Sprintf("该隧道仍被 %s 关联，请先删除对应业务并在「隧道转发」删除关联分组后再删除隧道", strings.Join(parts, "、"))
}

func (h *Handler) checkTunnelDeleteBlocked(tunnelID int64) (string, error) {
	if h == nil || h.repo == nil {
		return "", nil
	}
	groupCount, forwardCount, groupNames, err := h.repo.CountTunnelDependencies(tunnelID)
	if err != nil {
		return "", err
	}
	if groupCount > 0 {
		return formatTunnelDependencyBlockMessage(groupCount, forwardCount, groupNames, "delete"), nil
	}
	return "", nil
}

func sameTunnelChainTopology(oldRows []chainNodeRecord, state *tunnelCreateState) bool {
	if state == nil {
		return false
	}
	type sig struct {
		chainType int
		nodeID    int64
		port      int
		protocol  string
		connectIP string
	}
	oldSigs := make([]sig, 0, len(oldRows))
	for _, r := range oldRows {
		oldSigs = append(oldSigs, sig{
			chainType: r.ChainType,
			nodeID:    r.NodeID,
			port:      r.Port,
			protocol:  strings.ToLower(strings.TrimSpace(r.Protocol)),
			connectIP: strings.TrimSpace(r.ConnectIP),
		})
	}
	newSigs := make([]sig, 0, len(state.InNodes)+len(state.OutNodes))
	for _, n := range state.InNodes {
		newSigs = append(newSigs, sig{
			chainType: 1,
			nodeID:    n.NodeID,
			port:      n.Port,
			protocol:  strings.ToLower(strings.TrimSpace(n.Protocol)),
			connectIP: strings.TrimSpace(n.ConnectIP),
		})
	}
	for _, hop := range state.ChainHops {
		for _, n := range hop {
			newSigs = append(newSigs, sig{
				chainType: 2,
				nodeID:    n.NodeID,
				port:      n.Port,
				protocol:  strings.ToLower(strings.TrimSpace(n.Protocol)),
				connectIP: strings.TrimSpace(n.ConnectIP),
			})
		}
	}
	for _, n := range state.OutNodes {
		newSigs = append(newSigs, sig{
			chainType: 3,
			nodeID:    n.NodeID,
			port:      n.Port,
			protocol:  strings.ToLower(strings.TrimSpace(n.Protocol)),
			connectIP: strings.TrimSpace(n.ConnectIP),
		})
	}
	if len(oldSigs) != len(newSigs) {
		return false
	}
	for i := range oldSigs {
		a, b := oldSigs[i], newSigs[i]
		if a.chainType != b.chainType || a.nodeID != b.nodeID || a.port != b.port || a.connectIP != b.connectIP {
			return false
		}
		if a.chainType != 1 && a.protocol != b.protocol {
			return false
		}
	}
	return true
}

func (h *Handler) allTunnelNodesOnline(state *tunnelCreateState) bool {
	if state == nil || len(state.Nodes) == 0 {
		return false
	}
	for _, n := range state.Nodes {
		if n == nil {
			return false
		}
		if n.IsRemote != 1 {
			if n.Status != 1 {
				return false
			}
			if h != nil && h.wsServer != nil && !h.wsServer.IsNodeOnline(n.ID) {
				return false
			}
		}
	}
	return true
}

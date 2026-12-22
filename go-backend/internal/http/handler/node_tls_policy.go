package handler

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"go-backend/internal/store/model"
	"gorm.io/gorm"
)

const nodeForbidBusinessTLSConfigKey = "node_forbid_business_tls_ids"

// isTLSBusinessTransportProtocol reports whether a tunnel transport protocol
// wraps forwarded business traffic in TLS. Panel HTTPS and Agent WSS/HTTPS
// management channels are independent and unaffected by this check.
func isTLSBusinessTransportProtocol(protocol string) bool {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "tls", "wss", "mtls", "mwss", "quic", "grpc":
		return true
	default:
		return false
	}
}

func parseNodeForbidBusinessTLSJSON(raw string) map[int64]bool {
	out := make(map[int64]bool)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	var ids []int64
	if err := json.Unmarshal([]byte(raw), &ids); err == nil {
		for _, id := range ids {
			if id > 0 {
				out[id] = true
			}
		}
	}
	return out
}

func (h *Handler) getNodeForbidBusinessTLSSetTx(tx *gorm.DB) map[int64]bool {
	if tx != nil {
		var cfg model.ViteConfig
		if err := tx.Where("name = ?", nodeForbidBusinessTLSConfigKey).First(&cfg).Error; err == nil {
			return parseNodeForbidBusinessTLSJSON(cfg.Value)
		}
		return make(map[int64]bool)
	}
	if h == nil || h.repo == nil {
		return make(map[int64]bool)
	}
	cfg, err := h.repo.GetConfigByName(nodeForbidBusinessTLSConfigKey)
	if err != nil || cfg == nil {
		return make(map[int64]bool)
	}
	return parseNodeForbidBusinessTLSJSON(cfg.Value)
}

func (h *Handler) getNodeForbidBusinessTLSSet() map[int64]bool {
	return h.getNodeForbidBusinessTLSSetTx(nil)
}

func (h *Handler) setNodeForbidBusinessTLS(nodeID int64, forbid bool, now int64) error {
	if h == nil || h.repo == nil || nodeID <= 0 {
		return nil
	}
	set := h.getNodeForbidBusinessTLSSet()
	if forbid {
		set[nodeID] = true
	} else {
		delete(set, nodeID)
	}
	ids := make([]int64, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	return h.repo.UpsertConfig(nodeForbidBusinessTLSConfigKey, string(encoded), now)
}

func (h *Handler) attachNodePolicyFlags(items []map[string]interface{}) {
	if len(items) == 0 {
		return
	}
	forbidSet := h.getNodeForbidBusinessTLSSet()
	for _, item := range items {
		id := asInt64(item["id"], 0)
		item["forbidBusinessTls"] = forbidSet[id]
	}
}

func (h *Handler) validateTunnelNodeBusinessTLSPolicy(state *tunnelCreateState) error {
	return h.validateTunnelNodeBusinessTLSPolicyTx(nil, state)
}

func (h *Handler) validateTunnelNodeBusinessTLSPolicyTx(tx *gorm.DB, state *tunnelCreateState) error {
	if h == nil || state == nil {
		return nil
	}
	forbidSet := h.getNodeForbidBusinessTLSSetTx(tx)
	if len(forbidSet) == 0 {
		return nil
	}

	restrictedNames := make([]string, 0)
	seen := make(map[int64]struct{})
	checkNode := func(nodeID int64) {
		if nodeID <= 0 || !forbidSet[nodeID] {
			return
		}
		if _, exists := seen[nodeID]; exists {
			return
		}
		seen[nodeID] = struct{}{}
		name := fmt.Sprintf("节点#%d", nodeID)
		if node, ok := state.Nodes[nodeID]; ok && node != nil && strings.TrimSpace(node.Name) != "" {
			name = strings.TrimSpace(node.Name)
		}
		restrictedNames = append(restrictedNames, name)
	}

	for _, n := range state.InNodes {
		checkNode(n.NodeID)
	}
	for _, hop := range state.ChainHops {
		for _, n := range hop {
			checkNode(n.NodeID)
		}
	}
	for _, n := range state.OutNodes {
		checkNode(n.NodeID)
	}
	if len(restrictedNames) == 0 {
		return nil
	}

	var blockedProto string
	checkList := func(list []tunnelRuntimeNode) {
		if blockedProto != "" {
			return
		}
		for _, n := range list {
			if isTLSBusinessTransportProtocol(n.Protocol) {
				blockedProto = strings.ToLower(strings.TrimSpace(n.Protocol))
				return
			}
		}
	}
	checkList(state.InNodes)
	for _, hop := range state.ChainHops {
		checkList(hop)
	}
	checkList(state.OutNodes)
	if blockedProto == "" {
		return nil
	}

	return fmt.Errorf("节点 %s 已禁止使用 TLS 类业务转发协议 (%s)，请改用 TCP 等非 TLS 协议", strings.Join(restrictedNames, "、"), strings.ToUpper(blockedProto))
}

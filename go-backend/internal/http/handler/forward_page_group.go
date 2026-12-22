package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/repo"

	"gorm.io/gorm"
)

type forwardPageGroupRequest struct {
	ID          int64   `json:"id"`
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	EntryNodeID int64   `json:"entryNodeId"`
	TunnelID    int64   `json:"tunnelId"`
	Protocol    *string `json:"protocol,omitempty"`
}

func requireForwardPageGroupAdmin(w http.ResponseWriter, r *http.Request) bool {
	if isAdminRequest(r) {
		return true
	}
	response.WriteJSON(w, response.Err(403, "仅管理员可以管理转发路径"))
	return false
}

func (h *Handler) forwardPageGroupList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求方法错误"))
		return
	}
	var request forwardPageGroupRequest
	if err := decodeJSON(r.Body, &request); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	userID, roleID, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}
	groups, err := h.repo.ListForwardPageGroups(request.Kind)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if roleID != 0 {
		filtered := make([]repo.ForwardPageGroupView, 0, len(groups))
		for _, group := range groups {
			if group.Kind != repo.ForwardPageGroupTunnel {
				continue
			}
			if h.ensureTunnelPermission(userID, roleID, group.TunnelID) == nil {
				filtered = append(filtered, group)
			}
		}
		groups = filtered
	}
	response.WriteJSON(w, response.OK(groups))
}

func (h *Handler) forwardPageGroupCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !requireForwardPageGroupAdmin(w, r) {
		return
	}
	var request forwardPageGroupRequest
	if err := decodeJSON(r.Body, &request); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	request.Kind = strings.ToLower(strings.TrimSpace(request.Kind))
	request.Name = strings.TrimSpace(request.Name)
	if request.Kind == repo.ForwardPageGroupSingle {
		node, err := h.getNodeRecord(request.EntryNodeID)
		if err != nil || node == nil {
			response.WriteJSON(w, response.ErrDefault("前置入口不存在"))
			return
		}
		if defaultNodeForwardMode(node.ForwardMode) != "agent" {
			response.WriteJSON(w, response.ErrDefault("单端口路径仅支持 Agent 节点"))
			return
		}
		if err := h.validateNodeRoleForSlot(request.EntryNodeID, repo.NodeRoleEntry); err != nil {
			response.WriteJSON(w, response.ErrDefault(err.Error()))
			return
		}
		if request.Name == "" {
			request.Name = node.Name
		}
	} else if request.Kind == repo.ForwardPageGroupTunnel {
		tunnel, err := h.repo.GetTunnelRecord(request.TunnelID)
		if err != nil || tunnel == nil {
			response.WriteJSON(w, response.ErrDefault("隧道路径不存在"))
			return
		}
		chains, err := h.repo.ListChainNodesForTunnel(request.TunnelID)
		if err != nil {
			response.WriteJSON(w, response.Err(-2, err.Error()))
			return
		}
		hasEntry, hasDownstream := false, false
		for _, chain := range chains {
			hasEntry = hasEntry || chain.ChainType == 1
			hasDownstream = hasDownstream || chain.ChainType == 2 || chain.ChainType == 3
		}
		if !hasEntry || !hasDownstream {
			response.WriteJSON(w, response.ErrDefault("请选择具有实际 GZ 到 IX 路径的隧道"))
			return
		}
		if request.Name == "" {
			request.Name, _ = h.repo.GetTunnelName(request.TunnelID)
		}
	} else {
		response.WriteJSON(w, response.ErrDefault("不支持的分组类型"))
		return
	}
	if len([]rune(request.Name)) < 2 || len([]rune(request.Name)) > 50 {
		response.WriteJSON(w, response.ErrDefault("分组名称长度应为 2-50 个字符"))
		return
	}
	rawProto := ""
	if request.Protocol != nil {
		rawProto = *request.Protocol
	}
	group, err := h.repo.CreateForwardPageGroup(request.Kind, request.Name, request.EntryNodeID, request.TunnelID, time.Now().UnixMilli(), rawProto)
	if err != nil {
		response.WriteJSON(w, response.ErrDefault("该路径已经存在或无法创建"))
		return
	}
	response.WriteJSON(w, response.OK(group))
}

func (h *Handler) forwardPageGroupUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !requireForwardPageGroupAdmin(w, r) {
		return
	}
	var request forwardPageGroupRequest
	if err := decodeJSON(r.Body, &request); err != nil || request.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("分组不能为空"))
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	if len([]rune(request.Name)) < 2 || len([]rune(request.Name)) > 50 {
		response.WriteJSON(w, response.ErrDefault("分组名称长度应为 2-50 个字符"))
		return
	}
	rawProto := ""
	hasProto := false
	if request.Protocol != nil {
		rawProto = *request.Protocol
		hasProto = true
	}
	if err := h.repo.UpdateForwardPageGroup(request.ID, request.Name, rawProto, hasProto, time.Now().UnixMilli()); err != nil {
		if errors.Is(err, repo.ErrForwardPageGroupProtocolLocked) {
			response.WriteJSON(w, response.Err(409, err.Error()))
			return
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.WriteJSON(w, response.ErrDefault("分组不存在"))
			return
		}
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OKEmpty())
}

func (h *Handler) forwardPageGroupDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !requireForwardPageGroupAdmin(w, r) {
		return
	}
	var request forwardPageGroupRequest
	if err := decodeJSON(r.Body, &request); err != nil || request.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("分组不能为空"))
		return
	}
	if err := h.repo.DeleteForwardPageGroup(request.ID); err != nil {
		if errors.Is(err, repo.ErrForwardPageGroupNotEmpty) {
			response.WriteJSON(w, response.Err(409, "分组内仍有业务，请先迁移或删除业务"))
			return
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.WriteJSON(w, response.ErrDefault("分组不存在"))
			return
		}
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OKEmpty())
}

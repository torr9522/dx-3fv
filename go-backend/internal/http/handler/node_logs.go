package handler

import (
	"net/http"
	"strconv"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
)

func (h *Handler) nodeLogsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	claims, ok := r.Context().Value(middleware.ClaimsContextKey).(auth.Claims)
	if !ok || claims.RoleID != 0 {
		response.WriteJSON(w, response.Err(403, "仅管理员可查看节点日志"))
		return
	}

	var nodeID int64
	page := 1
	pageSize := 30
	if r.Method == http.MethodGet {
		nodeID, _ = strconv.ParseInt(r.URL.Query().Get("nodeId"), 10, 64)
		if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
			page = p
		}
		if ps, err := strconv.Atoi(r.URL.Query().Get("pageSize")); err == nil && ps > 0 {
			pageSize = ps
		}
	} else {
		var req struct {
			NodeID   int64 `json:"nodeId"`
			Page     int   `json:"page"`
			PageSize int   `json:"pageSize"`
		}
		if err := decodeJSON(r.Body, &req); err != nil {
			response.WriteJSON(w, response.ErrDefault("请求参数错误"))
			return
		}
		nodeID = req.NodeID
		if req.Page > 0 {
			page = req.Page
		}
		if req.PageSize > 0 {
			pageSize = req.PageSize
		}
	}

	if nodeID <= 0 {
		response.WriteJSON(w, response.ErrDefault("节点ID无效"))
		return
	}
	node, err := h.repo.GetNodeByID(nodeID)
	if err != nil || node == nil {
		response.WriteJSON(w, response.ErrDefault("节点不存在"))
		return
	}

	items, total, err := h.repo.ListNodeEventLogs(nodeID, page, pageSize)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{
		"nodeId":   node.ID,
		"nodeName": node.Name,
		"items":    items,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	}))
}

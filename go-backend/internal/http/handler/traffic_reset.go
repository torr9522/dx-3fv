package handler

import (
	"errors"
	"net/http"
	"time"

	"go-backend/internal/http/response"

	"gorm.io/gorm"
)

func requireTrafficAdmin(w http.ResponseWriter, r *http.Request) bool {
	if isAdminRequest(r) {
		return true
	}
	response.WriteJSON(w, response.Err(403, "仅管理员可以重置全部业务流量"))
	return false
}

func (h *Handler) ixRouteResetFlow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !requireIXPortAdmin(w, r) {
		return
	}
	var request ixRouteIDRequest
	if err := decodeJSON(r.Body, &request); err != nil || request.ID <= 0 {
		response.WriteJSON(w, response.Err(500, "业务不能为空"))
		return
	}
	if err := h.repo.ResetIXRouteFlow(request.ID, time.Now().UnixMilli()); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.WriteJSON(w, response.ErrDefault("多端口业务不存在"))
			return
		}
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OKEmpty())
}

func (h *Handler) trafficResetAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !requireTrafficAdmin(w, r) {
		return
	}
	if err := h.repo.ResetAllTraffic(time.Now().UnixMilli()); err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OKEmpty())
}

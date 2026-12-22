package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"go-backend/internal/http/response"
)

type nodeSpeedtestPortSetRequest struct {
	NodeID int64  `json:"nodeId"`
	Mode   string `json:"mode"` // auto | manual | clear
	Port   int    `json:"port"`
}

func (h *Handler) nodeSpeedtestPortSet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	if !requireIXPortAdmin(w, r) {
		return
	}
	var req nodeSpeedtestPortSetRequest
	if err := decodeJSON(r.Body, &req); err != nil || req.NodeID <= 0 {
		response.WriteJSON(w, response.ErrDefault("参数错误"))
		return
	}
	if h.isNodeBusyInSpeedtest(req.NodeID) {
		response.WriteJSON(w, response.Err(409, "该主机正在执行测速任务，请等待测速结束或停止后再修改测速专用端口"))
		return
	}

	var liveCheck func(ports []int) (map[int]bool, error)
	if h.wsServer != nil && h.wsServer.IsNodeOnline(req.NodeID) {
		liveCheck = func(ports []int) (map[int]bool, error) {
			return h.probeNodeBusyPorts(req.NodeID, ports, 4*time.Second)
		}
	}

	port, err := h.repo.ConfigureNodeSpeedtestPort(req.NodeID, strings.TrimSpace(req.Mode), req.Port, liveCheck)
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{
		"nodeId":        req.NodeID,
		"speedtestPort": port,
		"portUsage":     h.repo.GetNodePortUsageSummary(req.NodeID),
	}))
}

// probeNodeBusyPorts asks an online Agent to check if any given TCP ports are currently bound on the host.
// Falls back cleanly if an older Agent does not implement PortProbe yet.
func (h *Handler) probeNodeBusyPorts(nodeID int64, ports []int, timeout time.Duration) (map[int]bool, error) {
	if h.wsServer == nil || len(ports) == 0 {
		return nil, nil
	}
	res, err := h.wsServer.SendCommand(nodeID, "PortProbe", map[string]interface{}{
		"ports": ports,
	}, timeout)
	if err != nil {
		return nil, err
	}
	out := make(map[int]bool)
	if res.Data == nil {
		return out, nil
	}
	raw, err := json.Marshal(res.Data)
	if err != nil {
		return out, nil
	}
	var parsed struct {
		BusyPorts []int `json:"busyPorts"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return out, nil
	}
	for _, p := range parsed.BusyPorts {
		out[p] = true
	}
	return out, nil
}


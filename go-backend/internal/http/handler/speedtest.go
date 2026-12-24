package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
)

const (
	speedtestNoticeText = "正在测速，当前网络质量可能受到影响。"
	speedtestScopeText  = "仅测试所选两台受管主机之间的网络速度，不包含其它业务链路。"
	speedtestMaxDurSec  = 30
)

type speedtestPoint struct {
	ElapsedMs int64   `json:"elapsedMs"`
	Mbps      float64 `json:"mbps"`
	Bytes     int64   `json:"bytes"`
}

type speedtestDirectionResult struct {
	FromNodeID   int64            `json:"fromNodeId"`
	FromNodeName string           `json:"fromNodeName"`
	ToNodeID     int64            `json:"toNodeId"`
	ToNodeName   string           `json:"toNodeName"`
	Label        string           `json:"label"`
	Bytes        int64            `json:"bytes"`
	DurationMs   int64            `json:"durationMs"`
	AvgMbps      float64          `json:"avgMbps"`
	PeakMbps     float64          `json:"peakMbps"`
	CurrentMbps  float64          `json:"currentMbps"`
	Points       []speedtestPoint `json:"points"`
}

type speedtestTask struct {
	TaskID           string                   `json:"taskId"`
	State            string                   `json:"state"` // preparing | connecting | forward_running | reverse_running | completed | canceled | failed | timeout
	SourceNodeID     int64                    `json:"sourceNodeId"`
	SourceNodeName   string                   `json:"sourceNodeName"`
	TargetNodeID     int64                    `json:"targetNodeId"`
	TargetNodeName   string                   `json:"targetNodeName"`
	DialNodeID       int64                    `json:"dialNodeId"`
	ListenNodeID     int64                    `json:"listenNodeId"`
	ListenIP         string                   `json:"listenIp"`
	ListenPort       int                      `json:"listenPort"`
	Swapped          bool                     `json:"swapped"`
	DurationSec      int                      `json:"durationSec"`
	ConnectMs        float64                  `json:"connectMs"`
	StreamMode       string                   `json:"streamMode"`
	ScopeNotice      string                   `json:"scopeNotice"`
	Error            string                   `json:"error,omitempty"`
	StartedAt        int64                    `json:"startedAt"`
	UpdatedAt        int64                    `json:"updatedAt"`
	FinishedAt       int64                    `json:"finishedAt,omitempty"`
	Forward          speedtestDirectionResult `json:"forward"` // Source -> Target
	Reverse          speedtestDirectionResult `json:"reverse"` // Target -> Source
	cancelTimer      *time.Timer              `json:"-"`
}

type speedtestManager struct {
	mu        sync.Mutex
	tasks     map[string]*speedtestTask
	busyNodes map[int64]string // nodeID -> active taskID
}

func newSpeedtestManager() *speedtestManager {
	return &speedtestManager{
		tasks:     make(map[string]*speedtestTask),
		busyNodes: make(map[int64]string),
	}
}

func (m *speedtestManager) isNodeBusy(nodeID int64) bool {
	if m == nil || nodeID <= 0 {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.busyNodes[nodeID]
	return ok
}

func (m *speedtestManager) activeNodeIDs() []int64 {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.busyNodes) == 0 {
		return nil
	}
	out := make([]int64, 0, len(m.busyNodes))
	for id := range m.busyNodes {
		out = append(out, id)
	}
	return out
}

func (m *speedtestManager) purgeExpiredLocked(now int64) {
	// Completed/failed/canceled tasks are only held briefly for active modal polling; purge after 5 minutes.
	for id, t := range m.tasks {
		if t.FinishedAt > 0 && now-t.FinishedAt > 5*60*1000 {
			delete(m.tasks, id)
		}
	}
}

func (m *speedtestManager) releaseBusyLocked(t *speedtestTask) {
	if t == nil {
		return
	}
	if m.busyNodes[t.SourceNodeID] == t.TaskID {
		delete(m.busyNodes, t.SourceNodeID)
	}
	if m.busyNodes[t.TargetNodeID] == t.TaskID {
		delete(m.busyNodes, t.TargetNodeID)
	}
	if t.cancelTimer != nil {
		t.cancelTimer.Stop()
		t.cancelTimer = nil
	}
}

func (m *speedtestManager) snapshotTask(taskID string) *speedtestTask {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return nil
	}
	cp := *t
	cp.Forward.Points = append([]speedtestPoint(nil), t.Forward.Points...)
	cp.Reverse.Points = append([]speedtestPoint(nil), t.Reverse.Points...)
	cp.cancelTimer = nil
	return &cp
}

func randomHexToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func resolveNodeConnectIP(n *model.Node) string {
	if n == nil {
		return ""
	}
	if strings.TrimSpace(n.ServerIP) != "" {
		return strings.TrimSpace(n.ServerIP)
	}
	if n.ServerIPV4.Valid && strings.TrimSpace(n.ServerIPV4.String) != "" {
		return strings.TrimSpace(n.ServerIPV4.String)
	}
	return ""
}

type speedtestStartRequest struct {
	SourceNodeID int64 `json:"sourceNodeId"`
	TargetNodeID int64 `json:"targetNodeId"`
	DurationSec  int   `json:"durationSec"`
}

type speedtestTaskRequest struct {
	TaskID string `json:"taskId"`
}

func (h *Handler) activeSpeedtestNodeIDs() []int64 {
	if h == nil {
		return nil
	}
	mgr := h.getSpeedtestMgr()
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	mgr.purgeExpiredLocked(time.Now().UnixMilli())
	if len(mgr.busyNodes) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(mgr.busyNodes))
	for nid := range mgr.busyNodes {
		ids = append(ids, nid)
	}
	return ids
}

func (h *Handler) speedtestStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	if !requireIXPortAdmin(w, r) {
		return
	}
	var req speedtestStartRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("参数格式错误"))
		return
	}
	if req.SourceNodeID <= 0 || req.TargetNodeID <= 0 {
		response.WriteJSON(w, response.Err(400, "请选择发起主机和目标主机"))
		return
	}
	if req.SourceNodeID == req.TargetNodeID {
		response.WriteJSON(w, response.Err(400, "发起主机与目标主机不能相同"))
		return
	}
	durSec := req.DurationSec
	if durSec == 0 {
		durSec = 5
	}
	if durSec < 3 || durSec > speedtestMaxDurSec {
		response.WriteJSON(w, response.Err(400, fmt.Sprintf("单方向测速时长需在 3-%d 秒之间", speedtestMaxDurSec)))
		return
	}

	srcNode, err := h.repo.GetNodeByID(req.SourceNodeID)
	if err != nil || srcNode == nil {
		response.WriteJSON(w, response.Err(404, "发起主机不存在"))
		return
	}
	dstNode, err := h.repo.GetNodeByID(req.TargetNodeID)
	if err != nil || dstNode == nil {
		response.WriteJSON(w, response.Err(404, "目标主机不存在"))
		return
	}
	if srcNode.IsRemote == 1 || dstNode.IsRemote == 1 {
		response.WriteJSON(w, response.Err(400, "仅支持自有受管主机之间进行原生 TCP 测速"))
		return
	}
	if h.wsServer == nil || !h.wsServer.IsNodeOnline(srcNode.ID) {
		response.WriteJSON(w, response.Err(400, fmt.Sprintf("发起主机「%s」当前离线，无法测速", srcNode.Name)))
		return
	}
	if !h.wsServer.IsNodeOnline(dstNode.ID) {
		response.WriteJSON(w, response.Err(400, fmt.Sprintf("目标主机「%s」当前离线，无法测速", dstNode.Name)))
		return
	}

	dialNode, listenNode, swapped, dirErr := selectSpeedtestDirection(srcNode, dstNode)
	if dirErr != nil {
		response.WriteJSON(w, response.Err(400, dirErr.Error()))
		return
	}
	listenIP := resolveNodeConnectIP(listenNode)
	listenPort := listenNode.SpeedtestPort

	taskID := "st-" + randomHexToken(8)
	authToken := randomHexToken(24) // one-time task token, never written to DB or logs
	now := time.Now().UnixMilli()
	hardTimeoutSec := durSec*2 + 25

	task := &speedtestTask{
		TaskID:         taskID,
		State:          "preparing",
		SourceNodeID:   srcNode.ID,
		SourceNodeName: srcNode.Name,
		TargetNodeID:   dstNode.ID,
		TargetNodeName: dstNode.Name,
		DialNodeID:     dialNode.ID,
		ListenNodeID:   listenNode.ID,
		ListenIP:       listenIP,
		ListenPort:     listenPort,
		Swapped:        swapped,
		DurationSec:    durSec,
		StreamMode:     "single_tcp_v4",
		ScopeNotice:    speedtestScopeText,
		StartedAt:      now,
		UpdatedAt:      now,
		Forward: speedtestDirectionResult{
			FromNodeID: srcNode.ID, FromNodeName: srcNode.Name,
			ToNodeID: dstNode.ID, ToNodeName: dstNode.Name,
			Label:  fmt.Sprintf("%s → %s", srcNode.Name, dstNode.Name),
			Points: make([]speedtestPoint, 0, 32),
		},
		Reverse: speedtestDirectionResult{
			FromNodeID: dstNode.ID, FromNodeName: dstNode.Name,
			ToNodeID: srcNode.ID, ToNodeName: srcNode.Name,
			Label:  fmt.Sprintf("%s → %s", dstNode.Name, srcNode.Name),
			Points: make([]speedtestPoint, 0, 32),
		},
	}

	// Preflight control-channel freshness check:
	// If bidirectional Pong age or activity age exceeds threshold, perform a bounded 3s
	// singleflight Ping confirmation before rejecting, so freshly recovered links or 15s-interval
	// landing nodes succeed immediately while genuinely stalled links fast-fail cleanly.
	const maxSpeedtestHeartbeatAge = 20 * time.Second
	const preflightPingTimeout = 3 * time.Second
	for _, pair := range []struct {
		role string
		node *model.Node
	}{
		{role: "发起端", node: dialNode},
		{role: "接收端", node: listenNode},
	} {
		recvAge, online := h.wsServer.NodeLastActivityAge(pair.node.ID)
		pongAge, _ := h.wsServer.NodeLastPongAge(pair.node.ID)
		if online && (recvAge > maxSpeedtestHeartbeatAge || pongAge > maxSpeedtestHeartbeatAge) {
			if err := h.wsServer.ProbeNodeControlLiveness(pair.node.ID, preflightPingTimeout); err != nil {
				staleSec := int(pongAge.Seconds())
				if int(recvAge.Seconds()) > staleSec {
					staleSec = int(recvAge.Seconds())
				}
				msg := fmt.Sprintf("%s「%s」管理通信心跳已滞后 %d 秒且实时探测无响应，控制通道暂不稳定，请稍候重连后再测", pair.role, pair.node.Name, staleSec)
				response.WriteJSON(w, response.Err(400, msg))
				return
			}
		}
	}

	// Acquire per-host mutex atomically.
	mgr := h.getSpeedtestMgr()
	mgr.mu.Lock()
	mgr.purgeExpiredLocked(now)
	if busyID, ok := mgr.busyNodes[srcNode.ID]; ok {
		mgr.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(response.Err(409, fmt.Sprintf("主机「%s」正在执行测速任务 (%s)，请等待当前任务完成或手动停止", srcNode.Name, busyID)))
		return
	}
	if busyID, ok := mgr.busyNodes[dstNode.ID]; ok {
		mgr.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(response.Err(409, fmt.Sprintf("主机「%s」正在执行测速任务 (%s)，请等待当前任务完成或手动停止", dstNode.Name, busyID)))
		return
	}
	mgr.busyNodes[srcNode.ID] = taskID
	mgr.busyNodes[dstNode.ID] = taskID
	mgr.tasks[taskID] = task
	task.cancelTimer = time.AfterFunc(time.Duration(hardTimeoutSec+5)*time.Second, func() {
		h.abortSpeedtestTask(taskID, "timeout", "测速任务超时已自动清理")
	})
	mgr.mu.Unlock()

	// Step 1: Ask listener Agent to bind temporary TCP4 listener on its dedicated speedtest port.
	listenRes, lerr := h.wsServer.SendCommand(listenNode.ID, "SpeedtestListen", map[string]interface{}{
		"taskId":         taskID,
		"authToken":      authToken,
		"port":           listenPort,
		"durationSec":    durSec,
		"hardTimeoutSec": hardTimeoutSec,
	}, 10*time.Second)
	if lerr != nil || !listenRes.Success {
		msg := "接收端开启临时测速监听失败"
		if lerr != nil {
			msg = fmt.Sprintf("接收端「%s」开启测速监听失败: %v", listenNode.Name, lerr)
		} else if strings.Contains(listenRes.Message, "未知命令") {
			msg = fmt.Sprintf("接收端「%s」Agent 版本过旧，暂不支持原生测速，请先升级 Agent", listenNode.Name)
		} else if listenRes.Message != "" {
			msg = fmt.Sprintf("接收端「%s」%s", listenNode.Name, listenRes.Message)
		}
		h.abortSpeedtestTask(taskID, "failed", msg)
		response.WriteJSON(w, response.Err(400, msg))
		return
	}

	// Step 2: Ask dialer Agent to dial listener & run bidirectional unthrottled TCP test.
	runRes, rerr := h.wsServer.SendCommand(dialNode.ID, "SpeedtestRun", map[string]interface{}{
		"taskId":         taskID,
		"authToken":      authToken,
		"targetIp":       listenIP,
		"targetPort":     listenPort,
		"durationSec":    durSec,
		"hardTimeoutSec": hardTimeoutSec,
		"swapped":        swapped,
	}, 10*time.Second)
	if rerr != nil || !runRes.Success {
		msg := "发起端启动测速失败"
		if rerr != nil {
			msg = fmt.Sprintf("发起端「%s」启动测速失败: %v", dialNode.Name, rerr)
		} else if strings.Contains(runRes.Message, "未知命令") {
			msg = fmt.Sprintf("发起端「%s」Agent 版本过旧，暂不支持原生测速，请先升级 Agent", dialNode.Name)
		} else if runRes.Message != "" {
			msg = fmt.Sprintf("发起端「%s」%s", dialNode.Name, runRes.Message)
		}
		h.abortSpeedtestTask(taskID, "failed", msg)
		response.WriteJSON(w, response.Err(400, msg))
		return
	}

	response.WriteJSON(w, response.OK(mgr.snapshotTask(taskID)))
}

func (h *Handler) speedtestStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	if !requireIXPortAdmin(w, r) {
		return
	}
	taskID := strings.TrimSpace(r.URL.Query().Get("taskId"))
	if taskID == "" && r.Method == http.MethodPost {
		var req speedtestTaskRequest
		_ = decodeJSON(r.Body, &req)
		taskID = strings.TrimSpace(req.TaskID)
	}
	mgr := h.getSpeedtestMgr()
	if taskID == "" {
		response.WriteJSON(w, response.OK(map[string]interface{}{
			"activeNodeIds": mgr.activeNodeIDs(),
			"notice":        speedtestNoticeText,
		}))
		return
	}
	snap := mgr.snapshotTask(taskID)
	if snap == nil {
		response.WriteJSON(w, response.Err(404, "测速任务不存在或已清理"))
		return
	}
	response.WriteJSON(w, response.OK(snap))
}

func (h *Handler) speedtestStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	if !requireIXPortAdmin(w, r) {
		return
	}
	var req speedtestTaskRequest
	if err := decodeJSON(r.Body, &req); err != nil || strings.TrimSpace(req.TaskID) == "" {
		response.WriteJSON(w, response.Err(400, "缺少 taskId"))
		return
	}
	h.abortSpeedtestTask(strings.TrimSpace(req.TaskID), "canceled", "测速已手动停止")
	snap := h.getSpeedtestMgr().snapshotTask(strings.TrimSpace(req.TaskID))
	response.WriteJSON(w, response.OK(snap))
}

func (h *Handler) speedtestDismiss(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	if !requireIXPortAdmin(w, r) {
		return
	}
	var req speedtestTaskRequest
	_ = decodeJSON(r.Body, &req)
	taskID := strings.TrimSpace(req.TaskID)
	if taskID != "" {
		h.abortSpeedtestTask(taskID, "canceled", "弹窗关闭已自动停止并清理")
		mgr := h.getSpeedtestMgr()
		mgr.mu.Lock()
		delete(mgr.tasks, taskID)
		mgr.mu.Unlock()
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{"cleared": true}))
}

func (h *Handler) abortSpeedtestTask(taskID, finalState, reason string) {
	mgr := h.getSpeedtestMgr()
	var dialID, listenID int64
	mgr.mu.Lock()
	t, ok := mgr.tasks[taskID]
	if !ok {
		mgr.mu.Unlock()
		return
	}
	if t.FinishedAt == 0 {
		t.State = finalState
		t.Error = reason
		now := time.Now().UnixMilli()
		t.UpdatedAt = now
		t.FinishedAt = now
		dialID = t.DialNodeID
		listenID = t.ListenNodeID
		mgr.releaseBusyLocked(t)
	}
	mgr.mu.Unlock()

	if h.wsServer != nil {
		if dialID > 0 {
			go func() { _, _ = h.wsServer.SendCommand(dialID, "SpeedtestStop", map[string]interface{}{"taskId": taskID}, 3*time.Second) }()
		}
		if listenID > 0 {
			go func() { _, _ = h.wsServer.SendCommand(listenID, "SpeedtestStop", map[string]interface{}{"taskId": taskID}, 3*time.Second) }()
		}
	}
}

func (h *Handler) handleSpeedtestNodeOffline(nodeID int64) {
	mgr := h.getSpeedtestMgr()
	mgr.mu.Lock()
	taskID := mgr.busyNodes[nodeID]
	mgr.mu.Unlock()
	if taskID != "" {
		h.abortSpeedtestTask(taskID, "failed", "测速过程中参与主机离线，任务已中止并清理资源")
	}
}

func (h *Handler) handleSpeedtestProgress(nodeID int64, raw json.RawMessage) {
	var ev struct {
		TaskID      string  `json:"taskId"`
		State       string  `json:"state"`
		Phase       string  `json:"phase"`
		Swapped     bool    `json:"swapped"`
		ConnectMs   float64 `json:"connectMs"`
		CurrentMbps float64 `json:"currentMbps"`
		Bytes       int64   `json:"bytes"`
		ElapsedMs   int64   `json:"elapsedMs"`
		Phase1      *struct {
			Bytes      int64   `json:"bytes"`
			DurationMs int64   `json:"durationMs"`
			AvgMbps    float64 `json:"avgMbps"`
			PeakMbps   float64 `json:"peakMbps"`
		} `json:"phase1"`
		Phase2 *struct {
			Bytes      int64   `json:"bytes"`
			DurationMs int64   `json:"durationMs"`
			AvgMbps    float64 `json:"avgMbps"`
			PeakMbps   float64 `json:"peakMbps"`
		} `json:"phase2"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil || strings.TrimSpace(ev.TaskID) == "" {
		return
	}

	mgr := h.getSpeedtestMgr()
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	t, ok := mgr.tasks[ev.TaskID]
	if !ok || t.FinishedAt > 0 {
		return
	}
	if t.DialNodeID != nodeID && t.ListenNodeID != nodeID {
		return
	}

	now := time.Now().UnixMilli()
	t.UpdatedAt = now
	if ev.ConnectMs > 0 {
		t.ConnectMs = ev.ConnectMs
	}

	applyDir := func(dst *speedtestDirectionResult, srcBytes, srcDurMs int64, avg, peak float64) {
		dst.Bytes = srcBytes
		dst.DurationMs = srcDurMs
		dst.AvgMbps = avg
		dst.PeakMbps = peak
		dst.CurrentMbps = avg
	}
	p1Target := &t.Forward
	p2Target := &t.Reverse
	if t.Swapped {
		p1Target = &t.Reverse
		p2Target = &t.Forward
	}

	if ev.Phase1 != nil {
		applyDir(p1Target, ev.Phase1.Bytes, ev.Phase1.DurationMs, ev.Phase1.AvgMbps, ev.Phase1.PeakMbps)
	}
	if ev.Phase2 != nil {
		applyDir(p2Target, ev.Phase2.Bytes, ev.Phase2.DurationMs, ev.Phase2.AvgMbps, ev.Phase2.PeakMbps)
	}

	switch ev.State {
	case "connecting":
		t.State = "connecting"
	case "phase1":
		if t.Swapped {
			t.State = "reverse_running"
		} else {
			t.State = "forward_running"
		}
		if ev.ElapsedMs > 0 || ev.CurrentMbps > 0 {
			p1Target.CurrentMbps = ev.CurrentMbps
			p1Target.Bytes = ev.Bytes
			if ev.CurrentMbps > p1Target.PeakMbps {
				p1Target.PeakMbps = ev.CurrentMbps
			}
			p1Target.Points = append(p1Target.Points, speedtestPoint{ElapsedMs: ev.ElapsedMs, Mbps: ev.CurrentMbps, Bytes: ev.Bytes})
		}
	case "phase2":
		if t.Swapped {
			t.State = "forward_running"
		} else {
			t.State = "reverse_running"
		}
		if ev.ElapsedMs > 0 || ev.CurrentMbps > 0 {
			p2Target.CurrentMbps = ev.CurrentMbps
			p2Target.Bytes = ev.Bytes
			if ev.CurrentMbps > p2Target.PeakMbps {
				p2Target.PeakMbps = ev.CurrentMbps
			}
			p2Target.Points = append(p2Target.Points, speedtestPoint{ElapsedMs: ev.ElapsedMs, Mbps: ev.CurrentMbps, Bytes: ev.Bytes})
		}
	case "completed":
		t.State = "completed"
		t.FinishedAt = now
		mgr.releaseBusyLocked(t)
	case "canceled":
		t.State = "canceled"
		t.Error = ev.Error
		t.FinishedAt = now
		mgr.releaseBusyLocked(t)
		stopListenID, stopDialID, stopTaskID := t.ListenNodeID, t.DialNodeID, t.TaskID
		go func() {
			if h.wsServer != nil {
				_, _ = h.wsServer.SendCommand(stopListenID, "SpeedtestStop", map[string]interface{}{"taskId": stopTaskID}, 3*time.Second)
				_, _ = h.wsServer.SendCommand(stopDialID, "SpeedtestStop", map[string]interface{}{"taskId": stopTaskID}, 3*time.Second)
			}
		}()
	case "failed":
		t.State = "failed"
		t.Error = ev.Error
		t.FinishedAt = now
		mgr.releaseBusyLocked(t)
		stopListenID, stopDialID, stopTaskID := t.ListenNodeID, t.DialNodeID, t.TaskID
		go func() {
			if h.wsServer != nil {
				_, _ = h.wsServer.SendCommand(stopListenID, "SpeedtestStop", map[string]interface{}{"taskId": stopTaskID}, 3*time.Second)
				_, _ = h.wsServer.SendCommand(stopDialID, "SpeedtestStop", map[string]interface{}{"taskId": stopTaskID}, 3*time.Second)
			}
		}()
	}
}

// selectSpeedtestDirection determines which host temporarily listens on its dedicated speedtest port
// and which host initiates the single TCPv4 dial across all 6 role combinations:
//   - entry <-> ix: prefer IX listening (entry dials IX NAT port)
//   - ix <-> landing / entry <-> landing: prefer landing listening (domestic entry/IX dials overseas landing)
//   - same role or unset: prefer user-selected target listening, fallback to source if only source has a port
func selectSpeedtestDirection(srcNode, dstNode *model.Node) (dialNode, listenNode *model.Node, swapped bool, err error) {
	if srcNode == nil || dstNode == nil {
		return nil, nil, false, fmt.Errorf("测速主机不存在")
	}
	srcCanListen := srcNode.SpeedtestPort > 0 && resolveNodeConnectIP(srcNode) != ""
	dstCanListen := dstNode.SpeedtestPort > 0 && resolveNodeConnectIP(dstNode) != ""
	if !srcCanListen && !dstCanListen {
		return nil, nil, false, fmt.Errorf("「%s」与「%s」均未配置测速专用端口，请先在主机管理中为至少一台主机配置测速专用端口", srcNode.Name, dstNode.Name)
	}
	srcRole := strings.ToLower(strings.TrimSpace(srcNode.Role))
	dstRole := strings.ToLower(strings.TrimSpace(dstNode.Role))

	if dstRole == "landing" && srcRole != "landing" {
		if dstCanListen {
			return srcNode, dstNode, false, nil
		}
		return dstNode, srcNode, true, nil
	}
	if srcRole == "landing" && dstRole != "landing" {
		if srcCanListen {
			return dstNode, srcNode, true, nil
		}
		return srcNode, dstNode, false, nil
	}

	if srcRole == "ix" && dstRole != "ix" && srcCanListen {
		return dstNode, srcNode, true, nil
	}
	if dstRole == "ix" && srcRole != "ix" && dstCanListen {
		return srcNode, dstNode, false, nil
	}

	if dstCanListen {
		return srcNode, dstNode, false, nil
	}
	return dstNode, srcNode, true, nil
}

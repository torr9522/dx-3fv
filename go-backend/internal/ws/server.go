package ws

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"go-backend/internal/auth"
	"go-backend/internal/security"
	"go-backend/internal/store/repo"
)

type encryptedMessage struct {
	Encrypted bool   `json:"encrypted"`
	Data      string `json:"data"`
	Timestamp int64  `json:"timestamp"`
}

type broadcastMessage struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
	Data string `json:"data"`
}

type connWrap struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

const nodeSessionTouchThrottle = 15 * time.Second

const realtimeClientSendQueueSize = 64

type outboundBroadcast struct {
	payload  []byte
	critical bool
}

type nodeSession struct {
	nodeID      int64
	generation  int64
	secret      string
	role        string
	conn        *connWrap
	crypto      *security.AESCrypto // 缓存的 AES 加密器，避免每条消息重建
	lastTouchMs atomic.Int64
	lastRecvMs  atomic.Int64
}

// IsLandingNodeCommandAllowed defines the strict command allowlist for landing (probe/speedtest-only) nodes.
func IsLandingNodeCommandAllowed(cmdType string) bool {
	switch strings.ToLower(strings.TrimSpace(cmdType)) {
	case "speedtestlisten", "speedtestrun", "speedteststop", "portprobe", "upgradeagent", "rollbackagent", "ping", "heartbeat":
		return true
	default:
		return false
	}
}

type adminSession struct {
	userID int64
	claims auth.Claims
	conn   *connWrap
	send   chan outboundBroadcast
	done   chan struct{}
}

type monitorSession struct {
	userID int64
	claims auth.Claims
	conn   *connWrap
	send   chan outboundBroadcast
	done   chan struct{}
}

type commandResponse struct {
	Type      string          `json:"type"`
	Success   bool            `json:"success"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data,omitempty"`
	RequestID string          `json:"requestId,omitempty"`
}

type pendingRequest struct {
	nodeID     int64
	generation int64
	ch         chan CommandResult
}

const (
	wsPingPeriod = 15 * time.Second
	wsPongWait   = 45 * time.Second
	wsWriteWait  = 5 * time.Second
)

type CommandResult struct {
	Type    string                 `json:"type"`
	Success bool                   `json:"success"`
	Message string                 `json:"message"`
	Data    map[string]interface{} `json:"data,omitempty"`
}

type Server struct {
	repo             *repo.Repository
	jwtSecret        string
	upgrader         websocket.Upgrader
	onNodeOnline     func(nodeID int64)
	onNodeOffline       func(nodeID int64)
	onSpeedtestProgress func(nodeID int64, data json.RawMessage)
	onNodeMetric     func(nodeID int64, info SystemInfo)
	getUserAuthState func(userID int64) (*auth.UserAuthState, error)

	mu              sync.RWMutex
	nodeLifecycleMu sync.Mutex
	admins          map[*adminSession]struct{}
	monitors        map[*monitorSession]struct{}
	mismatchEventAt map[int64]int64
	nodes           map[int64]*nodeSession
	byConn          map[*websocket.Conn]*nodeSession
	pending            map[string]pendingRequest
	requestSeq         atomic.Uint64
	landingBlockedCmds atomic.Int64
	landingAllowedCmds atomic.Int64
}

type SystemInfo struct {
	Uptime           uint64  `json:"uptime"`
	BytesReceived    uint64  `json:"bytes_received"`
	BytesTransmitted uint64  `json:"bytes_transmitted"`
	CPUUsage         float64 `json:"cpu_usage"`
	MemoryUsage      float64 `json:"memory_usage"`
	DiskUsage        float64 `json:"disk_usage"`
	Load1            float64 `json:"load1"`
	Load5            float64 `json:"load5"`
	Load15           float64 `json:"load15"`
	TCPConns         int64   `json:"tcp_conns"`
	UDPConns         int64   `json:"udp_conns"`
	NetInSpeed       int64   `json:"net_in_speed"`
	NetOutSpeed      int64   `json:"net_out_speed"`
}

func (s *Server) SetNodeOnlineHook(fn func(nodeID int64)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onNodeOnline = fn
	s.mu.Unlock()
}

func (s *Server) SetSpeedtestProgressHook(fn func(nodeID int64, data json.RawMessage)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onSpeedtestProgress = fn
	s.mu.Unlock()
}

func (s *Server) SetNodeOfflineHook(fn func(nodeID int64)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onNodeOffline = fn
	s.mu.Unlock()
}

func (s *Server) SetNodeMetricHook(fn func(nodeID int64, info SystemInfo)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onNodeMetric = fn
	s.mu.Unlock()
}

func NewServer(repo *repo.Repository, jwtSecret string) *Server {
	return &Server{
		repo:      repo,
		jwtSecret: jwtSecret,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
		admins:   make(map[*adminSession]struct{}),
		monitors: make(map[*monitorSession]struct{}),
		nodes:    make(map[int64]*nodeSession),
		byConn:   make(map[*websocket.Conn]*nodeSession),
		pending:  make(map[string]pendingRequest),
	}
}

func (s *Server) SetUserAuthStateLookup(fn func(userID int64) (*auth.UserAuthState, error)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.getUserAuthState = fn
	s.mu.Unlock()
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	typeVal := query.Get("type")
	secret := query.Get("secret")

	if typeVal == "1" {
		node, err := s.repo.GetNodeBySecret(secret)
		if err != nil || node == nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		s.handleNode(w, r, node.ID, secret)
		return
	}

	if typeVal == "0" {
		claims, ok := auth.ValidateToken(secret, s.jwtSecret)
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		userID, err := strconv.ParseInt(claims.Sub, 10, 64)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if claims.RoleID == 0 {
			if !s.validateAdminSession(userID, claims) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			s.handleAdmin(w, r, userID, claims)
			return
		}
		if !s.validateMonitorSession(userID, claims) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		s.handleMonitor(w, r, userID, claims)
		return
	}

	http.Error(w, "bad request", http.StatusBadRequest)
}

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request, userID int64, claims auth.Claims) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	cw := &connWrap{conn: conn}
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})
	done := make(chan struct{})
	session := &adminSession{
		userID: userID,
		claims: claims,
		conn:   cw,
		send:   make(chan outboundBroadcast, realtimeClientSendQueueSize),
		done:   done,
	}
	go runRealtimeClientWriter(cw, session.send, done, func() bool {
		return s.validateAdminSession(session.userID, session.claims)
	})

	s.mu.Lock()
	s.admins[session] = struct{}{}
	s.mu.Unlock()

	defer func() {
		close(done)
		s.mu.Lock()
		delete(s.admins, session)
		s.mu.Unlock()
		_ = conn.Close()
	}()

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (s *Server) handleMonitor(w http.ResponseWriter, r *http.Request, userID int64, claims auth.Claims) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	cw := &connWrap{conn: conn}
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})
	done := make(chan struct{})
	session := &monitorSession{
		userID: userID,
		claims: claims,
		conn:   cw,
		send:   make(chan outboundBroadcast, realtimeClientSendQueueSize),
		done:   done,
	}
	go runRealtimeClientWriter(cw, session.send, done, func() bool {
		return s.validateMonitorSession(session.userID, session.claims)
	})

	s.mu.Lock()
	s.monitors[session] = struct{}{}
	s.mu.Unlock()

	defer func() {
		close(done)
		s.mu.Lock()
		delete(s.monitors, session)
		s.mu.Unlock()
		_ = conn.Close()
	}()

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (s *Server) handleNode(w http.ResponseWriter, r *http.Request, nodeID int64, secret string) {
	nodeRole := ""
	if s.repo != nil {
		if nRec, nErr := s.repo.GetNodeByID(nodeID); nErr == nil && nRec != nil {
			nodeRole = strings.ToLower(strings.TrimSpace(nRec.Role))
		}
	}
	agentMode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if agentMode == "landing" && !repo.IsLandingNodeRole(nodeRole) {
		if s.repo != nil {
			nowMs := time.Now().UnixMilli()
			s.mu.Lock()
			if s.mismatchEventAt == nil {
				s.mismatchEventAt = make(map[int64]int64)
			}
			lastEvt := s.mismatchEventAt[nodeID]
			shouldLog := lastEvt == 0 || nowMs-lastEvt >= 60000
			if shouldLog {
				s.mismatchEventAt[nodeID] = nowMs
			}
			s.mu.Unlock()
			if shouldLog {
				_ = s.repo.RecordNodeEvent(nodeID, "mode_mismatch", "error", "运行模式与节点角色不匹配", "Agent 运行在落地轻量模式（landing），但面板节点角色不是落地，已拒绝接入。", "agentMode=landing,nodeRole="+nodeRole, nowMs)
			}
		}
		http.Error(w, "agent mode=landing mismatches panel node role", http.StatusForbidden)
		return
	}
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	cw := &connWrap{conn: conn}
	version := r.URL.Query().Get("version")
	httpVal := parseIntDefault(r.URL.Query().Get("http"), 0)
	tlsVal := parseIntDefault(r.URL.Query().Get("tls"), 0)
	socksVal := parseIntDefault(r.URL.Query().Get("socks"), 0)
	s.nodeLifecycleMu.Lock()
	generation, err := s.repo.BeginNodeSession(nodeID, time.Now().UnixMilli(), version, httpVal, tlsVal, socksVal)
	if err != nil {
		s.nodeLifecycleMu.Unlock()
		_ = conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		deadlineErr := conn.SetReadDeadline(time.Now().Add(wsPongWait))
		s.recordNodeRecvActivity(nodeID, generation)
		s.touchNodeSessionThrottled(nodeID, generation)
		return deadlineErr
	})
	done := make(chan struct{})
	go startKeepalive(cw, done, nil)

	var replacedGen int64
	s.mu.Lock()
	if old, ok := s.nodes[nodeID]; ok {
		replacedGen = old.generation
		_ = old.conn.conn.Close()
		delete(s.byConn, old.conn.conn)
	}
	// 初始化 AES 加密器并缓存（仅创建一次）
	var nodeCrypto *security.AESCrypto
	if strings.TrimSpace(secret) != "" {
		nodeCrypto, _ = security.NewAESCrypto(secret)
	}

	ns := &nodeSession{nodeID: nodeID, generation: generation, role:        nodeRole,
		secret: secret, conn: cw, crypto: nodeCrypto}
	nowInitMs := time.Now().UnixMilli()
	ns.lastTouchMs.Store(nowInitMs)
	ns.lastRecvMs.Store(nowInitMs)
	s.nodes[nodeID] = ns
	s.byConn[conn] = ns
	s.mu.Unlock()
	s.nodeLifecycleMu.Unlock()
	if replacedGen > 0 {
		s.failPendingForNodeGeneration(nodeID, replacedGen, "节点连接已重建")
	}

	nowMs := time.Now().UnixMilli()
	recoveredCount, _ := s.repo.MarkNodeEventsRecovered(nodeID, []string{"node_disconnected", "node_offline", "node_timeout"}, nowMs)
	if recoveredCount > 0 {
		_ = s.repo.RecordNodeEvent(nodeID, "node_reconnected", "info", "连接恢复", "节点已重新连接，管理通信恢复正常。", "version="+strings.TrimSpace(version), nowMs)
	} else {
		_ = s.repo.RecordNodeEvent(nodeID, "node_connected", "info", "节点上线", "节点已建立管理连接并进入在线状态。", "version="+strings.TrimSpace(version), nowMs)
	}
	if peerIP := extractClientPeerIP(r); peerIP != "" {
		_ = s.repo.UpdateNodeEgressIP(nodeID, peerIP)
	}
	s.broadcastStatus(nodeID, 1)

	s.mu.RLock()
	onlineHook := s.onNodeOnline
	s.mu.RUnlock()
	if onlineHook != nil {
		go onlineHook(nodeID)
	}

	disconnectState := "offline"
	disconnectReason := "Agent WebSocket 已断开"
	defer func() {
		close(done)
		needOfflineBroadcast := false
		s.mu.Lock()
		current, ok := s.nodes[nodeID]
		if ok && current.conn != nil && current.conn.conn == conn {
			delete(s.nodes, nodeID)
			needOfflineBroadcast = true
		}
		delete(s.byConn, conn)
		s.mu.Unlock()
		if needOfflineBroadcast {
			s.failPendingForNode(nodeID, "节点连接已断开")
			disconnectNow := time.Now().UnixMilli()
			accepted, _ := s.repo.EndNodeSession(nodeID, generation, disconnectNow, disconnectState, disconnectReason)
			if accepted {
				evtType := "node_disconnected"
				evtTitle := "连接中断"
				if disconnectState == "timeout" {
					evtType = "node_timeout"
					evtTitle = "连接超时"
				}
				_ = s.repo.RecordNodeEvent(nodeID, evtType, "error", evtTitle, repo.FormatNodeErrorChinese(disconnectReason), disconnectReason, disconnectNow)
				s.broadcastStatus(nodeID, 0)
				s.mu.RLock()
				offlineHook := s.onNodeOffline
				s.mu.RUnlock()
				if offlineHook != nil {
					go offlineHook(nodeID)
				}
			}
		}
		_ = conn.Close()
	}()

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			disconnectReason = err.Error()
			if strings.Contains(strings.ToLower(disconnectReason), "timeout") {
				disconnectState = "timeout"
			}
			return
		}
		ns.lastRecvMs.Store(time.Now().UnixMilli())
		s.touchNodeSessionThrottled(nodeID, generation)

		msg := decryptIfNeeded(payload, ns.crypto, secret)
		if s.tryResolvePending(nodeID, msg) {
			continue
		}

		var parsed struct {
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(msg), &parsed) == nil && parsed.Type != "" {
			switch parsed.Type {
			case "speedtest_progress":
				var envelope struct {
					Data json.RawMessage `json:"data"`
				}
				if err := json.Unmarshal([]byte(msg), &envelope); err == nil && len(envelope.Data) > 0 {
					s.mu.RLock()
					onST := s.onSpeedtestProgress
					s.mu.RUnlock()
					if onST != nil {
						onST(nodeID, envelope.Data)
					}
				}
				continue
			case "metric":
				// Agent 新版指标消息：{type:"metric", data:{...}}
				var envelope struct {
					Data json.RawMessage `json:"data"`
				}
				if err := json.Unmarshal([]byte(msg), &envelope); err == nil && len(envelope.Data) > 0 {
					// 解析 SystemInfo 并调用 hook
					var sysInfo SystemInfo
					if json.Unmarshal(envelope.Data, &sysInfo) == nil {
						s.mu.RLock()
						onMetric := s.onNodeMetric
						s.mu.RUnlock()
						if onMetric != nil {
							go onMetric(nodeID, sysInfo)
						}
					}
					// 广播内层 data 给前端（保持平坦结构兼容性）
					s.broadcastTyped(nodeID, "metric", string(envelope.Data))
				}
				continue
			case "UpgradeProgress":
				s.broadcastTyped(nodeID, "upgrade_progress", msg)
				continue
			default:
				// Unknown typed messages still get broadcast so future
				// agent message types are not silently lost.
				s.broadcastInfo(nodeID, msg)
				continue
			}
		}

		// 兼容旧版 Agent：无 type 字段的系统信息消息
		if looksLikeSystemInfoMessage(msg) {
			var sysInfo SystemInfo
			if err := json.Unmarshal([]byte(msg), &sysInfo); err == nil {
				s.mu.RLock()
				onMetric := s.onNodeMetric
				s.mu.RUnlock()
				if onMetric != nil {
					go onMetric(nodeID, sysInfo)
				}
				s.broadcastTyped(nodeID, "metric", msg)
				continue
			}
		}

		s.broadcastInfo(nodeID, msg)
	}
}

func looksLikeSystemInfoMessage(msg string) bool {
	// Keep this as a cheap heuristic so that arbitrary JSON objects don't get
	// misclassified as metrics (SystemInfo unmarshal would otherwise succeed with
	// all-zero values).
	if strings.TrimSpace(msg) == "" {
		return false
	}
	if !strings.Contains(msg, "{") {
		return false
	}

	keys := []string{
		"\"uptime\"",
		"\"cpu_usage\"",
		"\"memory_usage\"",
		"\"disk_usage\"",
		"\"bytes_received\"",
		"\"bytes_transmitted\"",
		"\"net_in_speed\"",
		"\"net_out_speed\"",
		"\"tcp_conns\"",
		"\"udp_conns\"",
		"\"load1\"",
		"\"load5\"",
		"\"load15\"",
	}
	matched := 0
	for _, k := range keys {
		if strings.Contains(msg, k) {
			matched++
			if matched >= 3 {
				return true
			}
		}
	}
	return false
}

// IsNodeOnline reports whether the node currently holds an active WebSocket session.
func (s *Server) IsNodeOnline(nodeID int64) bool {
	if s == nil || nodeID <= 0 {
		return false
	}
	s.mu.RLock()
	ns, ok := s.nodes[nodeID]
	s.mu.RUnlock()
	return ok && ns != nil && ns.conn != nil && ns.conn.conn != nil
}

func (s *Server) SendCommand(nodeID int64, cmdType string, data interface{}, timeout time.Duration) (CommandResult, error) {
	if s == nil {
		return CommandResult{}, errors.New("server not initialized")
	}
	if strings.TrimSpace(cmdType) == "" {
		return CommandResult{}, errors.New("command type is empty")
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	s.mu.RLock()
	ns, ok := s.nodes[nodeID]
	nodeRole := ""
	if ns != nil {
		nodeRole = ns.role
	}
	s.mu.RUnlock()
	if !ok || ns == nil || ns.conn == nil || ns.conn.conn == nil {
		return CommandResult{}, errors.New("节点不在线")
	}
	if nodeRole == "" && s.repo != nil {
		if nRec, nErr := s.repo.GetNodeByID(nodeID); nErr == nil && nRec != nil {
			nodeRole = strings.ToLower(strings.TrimSpace(nRec.Role))
		}
	}
	if repo.IsLandingNodeRole(nodeRole) {
		if !IsLandingNodeCommandAllowed(cmdType) {
			s.landingBlockedCmds.Add(1)
			return CommandResult{}, fmt.Errorf("落地角色主机仅允许监控与原生测速，已拦截业务/控制命令：%s", cmdType)
		}
		s.landingAllowedCmds.Add(1)
	}

	requestID := fmt.Sprintf("%d_%d_%d", nodeID, time.Now().UnixNano(), s.requestSeq.Add(1))
	ch := make(chan CommandResult, 1)

	s.mu.Lock()
	s.pending[requestID] = pendingRequest{nodeID: nodeID, generation: ns.generation, ch: ch}
	s.mu.Unlock()

	cleanup := func() {
		s.mu.Lock()
		if p, exists := s.pending[requestID]; exists {
			delete(s.pending, requestID)
			close(p.ch)
		}
		s.mu.Unlock()
	}

	cmdPayload := map[string]interface{}{
		"type":      cmdType,
		"data":      data,
		"requestId": requestID,
	}
	rawCmd, err := json.Marshal(cmdPayload)
	if err != nil {
		cleanup()
		return CommandResult{}, err
	}

	messageData := rawCmd
	if ns.crypto != nil {
		encrypted, err := ns.crypto.Encrypt(rawCmd)
		if err != nil {
			cleanup()
			return CommandResult{}, err
		}
		wrapper := map[string]interface{}{
			"encrypted": true,
			"data":      encrypted,
			"timestamp": time.Now().UnixMilli(),
		}
		messageData, err = json.Marshal(wrapper)
		if err != nil {
			cleanup()
			return CommandResult{}, err
		}
	}

	err = writeWSMessage(ns.conn, websocket.TextMessage, messageData)
	if err != nil {
		cleanup()
		return CommandResult{}, err
	}

	select {
	case result, ok := <-ch:
		if !ok {
			return CommandResult{}, errors.New("命令通道已关闭")
		}
		if !result.Success {
			if strings.TrimSpace(result.Message) == "" {
				result.Message = "命令执行失败"
			}
			return result, errors.New(result.Message)
		}
		return result, nil
	case <-time.After(timeout):
		cleanup()
		return CommandResult{}, errors.New("等待节点响应超时")
	}
}

func (s *Server) tryResolvePending(nodeID int64, message string) bool {
	if s == nil || strings.TrimSpace(message) == "" {
		return false
	}

	// 快速短路：指标消息永远不含 requestId，跳过完整 JSON 解析
	if !strings.Contains(message, "\"requestId\"") {
		return false
	}

	var resp commandResponse
	if err := json.Unmarshal([]byte(message), &resp); err != nil {
		return false
	}
	if strings.TrimSpace(resp.RequestID) == "" {
		return false
	}

	s.mu.Lock()
	p, ok := s.pending[resp.RequestID]
	if ok {
		delete(s.pending, resp.RequestID)
	}
	s.mu.Unlock()
	if !ok {
		return strings.HasSuffix(resp.Type, "Response")
	}
	if p.nodeID != nodeID {
		select {
		case p.ch <- CommandResult{Type: resp.Type, Success: false, Message: "节点响应与请求不匹配"}:
		default:
		}
		close(p.ch)
		return true
	}

	result := CommandResult{
		Type:    resp.Type,
		Success: resp.Success,
		Message: resp.Message,
	}
	if len(resp.Data) > 0 {
		var data map[string]interface{}
		if err := json.Unmarshal(resp.Data, &data); err == nil {
			result.Data = data
		}
	}

	select {
	case p.ch <- result:
	default:
	}
	close(p.ch)
	return true
}

func (s *Server) recordNodeRecvActivity(nodeID, generation int64) {
	if s == nil || nodeID <= 0 {
		return
	}
	s.mu.RLock()
	ns := s.nodes[nodeID]
	s.mu.RUnlock()
	if ns != nil && ns.generation == generation {
		ns.lastRecvMs.Store(time.Now().UnixMilli())
	}
}

func (s *Server) NodeLastActivityAge(nodeID int64) (time.Duration, bool) {
	if s == nil || nodeID <= 0 {
		return 0, false
	}
	s.mu.RLock()
	ns := s.nodes[nodeID]
	s.mu.RUnlock()
	if ns == nil {
		return 0, false
	}
	lastMs := ns.lastRecvMs.Load()
	if lastMs <= 0 {
		return 0, true
	}
	age := time.Since(time.UnixMilli(lastMs))
	if age < 0 {
		age = 0
	}
	return age, true
}

func (s *Server) failPendingForNode(nodeID int64, message string) {
	if s == nil {
		return
	}

	type pair struct {
		id string
		pr pendingRequest
	}
	items := make([]pair, 0)

	s.mu.Lock()
	for id, pr := range s.pending {
		if pr.nodeID != nodeID {
			continue
		}
		items = append(items, pair{id: id, pr: pr})
		delete(s.pending, id)
	}
	s.mu.Unlock()

	for _, item := range items {
		select {
		case item.pr.ch <- CommandResult{Success: false, Message: message}:
		default:
		}
		close(item.pr.ch)
	}
}

func (s *Server) touchNodeSessionThrottled(nodeID, generation int64) {
	if s == nil || s.repo == nil || nodeID <= 0 {
		return
	}
	s.mu.RLock()
	ns := s.nodes[nodeID]
	s.mu.RUnlock()
	if ns == nil || ns.generation != generation {
		return
	}
	nowMs := time.Now().UnixMilli()
	last := ns.lastTouchMs.Load()
	if nowMs-last < nodeSessionTouchThrottle.Milliseconds() {
		return
	}
	if !ns.lastTouchMs.CompareAndSwap(last, nowMs) {
		return
	}
	go func() { _, _ = s.repo.TouchNodeSession(nodeID, generation, nowMs) }()
}

func (s *Server) failPendingForNodeGeneration(nodeID, generation int64, message string) {
	if s == nil {
		return
	}
	type pair struct {
		id string
		pr pendingRequest
	}
	items := make([]pair, 0)
	s.mu.Lock()
	for id, pr := range s.pending {
		if pr.nodeID != nodeID || pr.generation != generation {
			continue
		}
		items = append(items, pair{id: id, pr: pr})
		delete(s.pending, id)
	}
	s.mu.Unlock()
	for _, item := range items {
		select {
		case item.pr.ch <- CommandResult{Success: false, Message: message}:
		default:
		}
		close(item.pr.ch)
	}
}

func (s *Server) broadcastStatus(nodeID int64, status int) {
	payload := map[string]interface{}{
		"id":   strconv.FormatInt(nodeID, 10),
		"type": "status",
		"data": status,
	}
	raw, _ := json.Marshal(payload)
	s.broadcastToRealtime(raw, true)
}

func (s *Server) SetNodeRole(nodeID int64, role string) {
	if s == nil || nodeID <= 0 {
		return
	}
	s.mu.Lock()
	if ns, ok := s.nodes[nodeID]; ok && ns != nil {
		ns.role = strings.ToLower(strings.TrimSpace(role))
	}
	s.mu.Unlock()
}

func (s *Server) LandingCommandCounters() (allowed int64, blocked int64) {
	if s == nil {
		return 0, 0
	}
	return s.landingAllowedCmds.Load(), s.landingBlockedCmds.Load()
}

func (s *Server) hasRealtimeSubscribers() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	has := len(s.admins) > 0 || len(s.monitors) > 0
	s.mu.RUnlock()
	return has
}

func (s *Server) broadcastInfo(nodeID int64, data string) {
	if !s.hasRealtimeSubscribers() {
		return
	}
	payload := broadcastMessage{ID: nodeID, Type: "info", Data: data}
	raw, _ := json.Marshal(payload)
	s.broadcastToRealtime(raw, false)
}

func (s *Server) broadcastTyped(nodeID int64, msgType string, data string) {
	if !s.hasRealtimeSubscribers() {
		return
	}
	payload := broadcastMessage{ID: nodeID, Type: msgType, Data: data}
	raw, _ := json.Marshal(payload)
	critical := msgType == "status" || msgType == "upgrade_progress"
	s.broadcastToRealtime(raw, critical)
}

func enqueueRealtimeBroadcast(ch chan outboundBroadcast, done <-chan struct{}, conn *connWrap, item outboundBroadcast) {
	if ch == nil {
		return
	}
	select {
	case <-done:
		return
	default:
	}
	select {
	case ch <- item:
		return
	default:
	}
	select {
	case <-ch:
	default:
	}
	select {
	case ch <- item:
	default:
		if item.critical && conn != nil && conn.conn != nil {
			_ = conn.conn.Close()
		}
	}
}

func (s *Server) broadcastToRealtime(raw []byte, critical bool) {
	s.mu.RLock()
	admins := make([]*adminSession, 0, len(s.admins))
	for c := range s.admins {
		admins = append(admins, c)
	}
	monitors := make([]*monitorSession, 0, len(s.monitors))
	for c := range s.monitors {
		monitors = append(monitors, c)
	}
	s.mu.RUnlock()

	item := outboundBroadcast{payload: raw, critical: critical}
	for _, c := range admins {
		if c == nil {
			continue
		}
		if c.send != nil {
			enqueueRealtimeBroadcast(c.send, c.done, c.conn, item)
		} else if c.conn != nil && c.conn.conn != nil {
			if err := writeWSMessage(c.conn, websocket.TextMessage, raw); err != nil {
				log.Printf("websocket broadcast failed: %v", err)
			}
		}
	}
	for _, c := range monitors {
		if c == nil {
			continue
		}
		if c.send != nil {
			enqueueRealtimeBroadcast(c.send, c.done, c.conn, item)
		} else if c.conn != nil && c.conn.conn != nil {
			if err := writeWSMessage(c.conn, websocket.TextMessage, raw); err != nil {
				log.Printf("websocket broadcast failed: %v", err)
			}
		}
	}
}

func runRealtimeClientWriter(cw *connWrap, send <-chan outboundBroadcast, done <-chan struct{}, validate func() bool) {
	if cw == nil || cw.conn == nil {
		return
	}
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case item := <-send:
			if err := writeWSMessage(cw, websocket.TextMessage, item.payload); err != nil {
				_ = cw.conn.Close()
				return
			}
		case <-ticker.C:
			if validate != nil && !validate() {
				_ = cw.conn.Close()
				return
			}
			if err := writeWSMessage(cw, websocket.PingMessage, nil); err != nil {
				_ = cw.conn.Close()
				return
			}
		}
	}
}

func decryptIfNeeded(payload []byte, crypto *security.AESCrypto, secret string) string {
	text := string(payload)
	var wrap encryptedMessage
	if err := json.Unmarshal(payload, &wrap); err != nil || !wrap.Encrypted || strings.TrimSpace(wrap.Data) == "" {
		return text
	}

	// 优先使用缓存的 crypto 实例
	c := crypto
	if c == nil && strings.TrimSpace(secret) != "" {
		c, _ = security.NewAESCrypto(secret)
	}
	if c == nil {
		return text
	}
	plain, err := c.Decrypt(wrap.Data)
	if err != nil {
		return text
	}
	return string(plain)
}

func parseIntDefault(v string, fallback int) int {
	x, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return x
}

func (s *Server) validateAdminSession(userID int64, claims auth.Claims) bool {
	if s == nil {
		return false
	}
	if claims.Exp <= time.Now().Unix() {
		return false
	}
	if s.getUserAuthState == nil {
		return true
	}
	state, err := s.getUserAuthState(userID)
	if err != nil || state == nil || state.Status != 1 || state.RoleID != claims.RoleID || claims.IatMs <= state.PasswordChangedAt {
		return false
	}
	return true
}

func (s *Server) validateMonitorSession(userID int64, claims auth.Claims) bool {
	if s == nil {
		return false
	}
	if claims.Exp <= time.Now().Unix() {
		return false
	}
	if s.getUserAuthState != nil {
		state, err := s.getUserAuthState(userID)
		if err != nil || state == nil || state.Status != 1 || state.RoleID != claims.RoleID || claims.IatMs <= state.PasswordChangedAt {
			return false
		}
	}
	if s.repo == nil {
		return false
	}
	allowed, err := s.repo.HasMonitorPermission(userID)
	if err != nil || !allowed {
		return false
	}
	return true
}

func writeWSMessage(cw *connWrap, messageType int, payload []byte) error {
	if cw == nil || cw.conn == nil {
		return errors.New("websocket connection not initialized")
	}
	cw.mu.Lock()
	defer cw.mu.Unlock()

	_ = cw.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
	err := cw.conn.WriteMessage(messageType, payload)
	_ = cw.conn.SetWriteDeadline(time.Time{})
	return err
}

func startKeepalive(cw *connWrap, done <-chan struct{}, validate func() bool) {
	if cw == nil || cw.conn == nil {
		return
	}
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if validate != nil && !validate() {
				_ = cw.conn.Close()
				return
			}
			err := writeWSMessage(cw, websocket.PingMessage, nil)
			if err != nil {
				_ = cw.conn.Close()
				return
			}
		}
	}
}


func extractClientPeerIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	for _, h := range []string{"CF-Connecting-IP", "X-Real-IP", "X-Forwarded-For"} {
		val := strings.TrimSpace(r.Header.Get(h))
		if val != "" {
			if idx := strings.Index(val, ","); idx > 0 {
				val = strings.TrimSpace(val[:idx])
			}
			if val != "" {
				return val
			}
		}
	}
	host := strings.TrimSpace(r.RemoteAddr)
	if idx := strings.LastIndex(host, ":"); idx > 0 {
		host = host[:idx]
	}
	return strings.Trim(host, "[]")
}

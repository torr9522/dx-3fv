package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"go-backend/internal/http/response"
)

// failedForward tracks a forward that failed redeployment, for retry.
type failedForward struct {
	id      int64
	forward *forwardRecord
	err     error
}

const (
	githubRepo     = "torr9522/dx-3fv"
	githubAPIBase  = "https://api.github.com"
	githubHTMLBase = "https://github.com"
	upgradeTimeout = 8 * time.Minute
	batchWorkers   = 5

	releaseChannelStable = "stable"
	releaseChannelDev    = "dev"

	defaultGithubProxyEnabled = false
	defaultGithubProxyURL     = "https://gcode.hostcentral.cc"
)

var (
	stableVersionPattern = regexp.MustCompile(`^\d+(?:\.\d+)+$`)
	testKeywordPattern   = regexp.MustCompile(`(?i)(alpha|beta|rc)`)
)

const nodeOnlineRedeployCooldown = 30 * time.Second

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	PublishedAt string `json:"published_at"`
	Prerelease  bool   `json:"prerelease"`
	Draft       bool   `json:"draft"`
}

func normalizeReleaseChannel(channel string) string {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case releaseChannelDev:
		return releaseChannelDev
	default:
		return releaseChannelStable
	}
}

func releaseChannelFromTag(tag string) string {
	normalized := strings.ToLower(strings.TrimSpace(tag))
	if normalized == "" {
		return releaseChannelDev
	}
	if testKeywordPattern.MatchString(normalized) {
		return releaseChannelDev
	}
	normalized = strings.TrimPrefix(normalized, "v")
	if stableVersionPattern.MatchString(normalized) {
		return releaseChannelStable
	}

	return releaseChannelDev
}

func releaseChannelLabel(channel string) string {
	if normalizeReleaseChannel(channel) == releaseChannelDev {
		return "测试版"
	}

	return "正式版"
}

func (h *Handler) getGithubProxyConfig() (enabled bool, proxyURL string) {
	enabled = defaultGithubProxyEnabled
	proxyURL = defaultGithubProxyURL

	if h == nil || h.repo == nil {
		return
	}

	if enabledCfg, err := h.repo.GetConfigByName("github_proxy_enabled"); err == nil && enabledCfg != nil {
		enabled = strings.EqualFold(strings.TrimSpace(enabledCfg.Value), "true")
	}

	if urlCfg, err := h.repo.GetConfigByName("github_proxy_url"); err == nil && urlCfg != nil && urlCfg.Value != "" {
		proxyURL = strings.TrimSpace(urlCfg.Value)
		if !strings.HasPrefix(proxyURL, "http://") && !strings.HasPrefix(proxyURL, "https://") {
			proxyURL = "https://" + proxyURL
		}
		proxyURL = strings.TrimSuffix(proxyURL, "/")
	}

	return
}

func (h *Handler) buildGithubDownloadURL(version, filename string) string {
	enabled, proxyURL := h.getGithubProxyConfig()
	base := fmt.Sprintf("%s/%s/releases/download/%s/%s", githubHTMLBase, githubRepo, version, filename)

	if enabled {
		return fmt.Sprintf("%s/%s", proxyURL, base)
	}
	return base
}

func fetchGitHubReleases(perPage int) ([]githubRelease, error) {
	if perPage <= 0 {
		perPage = 20
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(fmt.Sprintf("%s/repos/%s/releases?per_page=%d", githubAPIBase, githubRepo, perPage))
	if err != nil {
		return nil, fmt.Errorf("请求GitHub API失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("GitHub API返回 %d: %s", resp.StatusCode, string(body))
	}

	var releases []githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("解析GitHub API响应失败: %v", err)
	}

	return releases, nil
}

func resolveLatestReleaseByChannel(channel string) (string, error) {
	normalizedChannel := normalizeReleaseChannel(channel)
	releases, err := fetchGitHubReleases(50)
	if err != nil {
		return "", err
	}

	filtered := filterGitHubReleasesForChannel(releases, normalizedChannel)
	if len(filtered) > 0 {
		return strings.TrimSpace(filtered[0].TagName), nil
	}

	return "", fmt.Errorf("未找到%s版本号", releaseChannelLabel(normalizedChannel))
}

func (h *Handler) nodeUpgrade(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(upgradeTimeout + 2*time.Minute))
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		ID      int64  `json:"id"`
		Version string `json:"version"`
		Channel string `json:"channel"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	if req.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("节点ID无效"))
		return
	}

	version := strings.TrimSpace(req.Version)
	if version == "" {
		releases, err := h.fetchAgentGitHubReleases(50)
		if err != nil {
			response.WriteJSON(w, response.Err(-2, fmt.Sprintf("获取最新正式版失败: %v", err)))
			return
		}
		formal := filterGitHubReleasesForChannel(releases, releaseChannelStable)
		if len(formal) == 0 {
			response.WriteJSON(w, response.Err(-2, "未找到可用的正式发布版本"))
			return
		}
		version = strings.TrimSpace(formal[0].TagName)
	}

	if !h.acquireNodeUpgradeLock(req.ID, version) {
		response.WriteJSON(w, response.ErrDefault("该节点正在升级中，请勿重复操作"))
		return
	}
	defer h.releaseNodeUpgradeLock(req.ID)

	pkgMeta, err := h.ensureAgentPackagePrepared(version)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, fmt.Sprintf("准备升级包失败: %v", err)))
		return
	}

	downloadURL, checksumURL := h.buildSignedAgentUpgradeURLs(r, req.ID, pkgMeta.Version)
	result, err := h.wsServer.SendCommand(req.ID, "UpgradeAgent", map[string]interface{}{
		"downloadUrl": downloadURL,
		"checksumUrl": checksumURL,
		"version":     pkgMeta.Version,
	}, upgradeTimeout)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, fmt.Sprintf("升级失败: %v", err)))
		return
	}
	h.markNodePendingUpgradeRedeploy(req.ID)

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"version": pkgMeta.Version,
		"arch":    pkgMeta.Arch,
		"source":  pkgMeta.Source,
		"sha256":  pkgMeta.SHA256,
		"message": result.Message,
	}))
}

func resolveLatestRelease() (string, error) {
	return resolveLatestReleaseByChannel(releaseChannelStable)
}

func resolveLatestReleaseAPI() (string, error) {
	return resolveLatestReleaseByChannel(releaseChannelStable)
}

func (h *Handler) nodeBatchUpgrade(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(upgradeTimeout + 4*time.Minute))
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		IDs     []int64 `json:"ids"`
		Version string  `json:"version"`
		Channel string  `json:"channel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	if len(req.IDs) == 0 {
		response.WriteJSON(w, response.ErrDefault("ids不能为空"))
		return
	}

	version := strings.TrimSpace(req.Version)
	if version == "" {
		releases, err := h.fetchAgentGitHubReleases(50)
		if err != nil {
			response.WriteJSON(w, response.Err(-2, fmt.Sprintf("获取最新正式版失败: %v", err)))
			return
		}
		formal := filterGitHubReleasesForChannel(releases, releaseChannelStable)
		if len(formal) == 0 {
			response.WriteJSON(w, response.Err(-2, "未找到可用的正式发布版本"))
			return
		}
		version = strings.TrimSpace(formal[0].TagName)
	}

	pkgMeta, err := h.ensureAgentPackagePrepared(version)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, fmt.Sprintf("准备升级包失败: %v", err)))
		return
	}

	type upgradeResult struct {
		ID      int64  `json:"id"`
		Success bool   `json:"success"`
		Message string `json:"message"`
	}

	results := make([]upgradeResult, len(req.IDs))
	sem := make(chan struct{}, batchWorkers)
	var wg sync.WaitGroup

	for i, id := range req.IDs {
		wg.Add(1)
		go func(index int, nodeID int64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			if !h.acquireNodeUpgradeLock(nodeID, pkgMeta.Version) {
				results[index] = upgradeResult{ID: nodeID, Success: false, Message: "该节点正在升级中，请勿重复操作"}
				return
			}
			defer h.releaseNodeUpgradeLock(nodeID)

			downloadURL, checksumURL := h.buildSignedAgentUpgradeURLs(r, nodeID, pkgMeta.Version)
			result, err := h.wsServer.SendCommand(nodeID, "UpgradeAgent", map[string]interface{}{
				"downloadUrl": downloadURL,
				"checksumUrl": checksumURL,
				"version":     pkgMeta.Version,
			}, upgradeTimeout)
			if err != nil {
				results[index] = upgradeResult{ID: nodeID, Success: false, Message: err.Error()}
				return
			}
			h.markNodePendingUpgradeRedeploy(nodeID)
			results[index] = upgradeResult{ID: nodeID, Success: true, Message: result.Message}
		}(i, id)
	}
	wg.Wait()

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"version": version,
		"results": results,
	}))
}

func (h *Handler) listReleases(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		Channel string `json:"channel"`
	}
	if err := decodeJSON(r.Body, &req); err != nil && err != io.EOF {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}

	channel := normalizeReleaseChannel(req.Channel)

	releases, err := h.fetchAgentGitHubReleases(50)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, fmt.Sprintf("获取版本列表失败: %v", err)))
		return
	}

	type releaseItem struct {
		Version     string `json:"version"`
		Name        string `json:"name"`
		PublishedAt string `json:"publishedAt"`
		Prerelease  bool   `json:"prerelease"`
		Channel     string `json:"channel"`
	}

	filtered := filterGitHubReleasesForChannel(releases, channel)
	items := make([]releaseItem, 0, len(filtered))
	for _, r := range filtered {
		tag := strings.TrimSpace(r.TagName)
		items = append(items, releaseItem{
			Version:     tag,
			Name:        r.Name,
			PublishedAt: r.PublishedAt,
			Prerelease:  channel == releaseChannelDev || r.Prerelease,
			Channel:     channel,
		})
	}

	response.WriteJSON(w, response.OK(items))
}

func (h *Handler) nodeRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	if req.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("节点ID无效"))
		return
	}

	result, err := h.wsServer.SendCommand(req.ID, "RollbackAgent", map[string]interface{}{}, 30*time.Second)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, fmt.Sprintf("回退失败: %v", err)))
		return
	}

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"message": result.Message,
	}))
}

func (h *Handler) markNodePendingUpgradeRedeploy(nodeID int64) {
	if h == nil || nodeID <= 0 {
		return
	}
	h.upgradeMu.Lock()
	h.pendingUpgradeRedeploy[nodeID] = struct{}{}
	h.upgradeMu.Unlock()
}

func (h *Handler) consumeNodePendingUpgradeRedeploy(nodeID int64) bool {
	if h == nil || nodeID <= 0 {
		return false
	}
	h.upgradeMu.Lock()
	_, ok := h.pendingUpgradeRedeploy[nodeID]
	if ok {
		delete(h.pendingUpgradeRedeploy, nodeID)
	}
	h.upgradeMu.Unlock()
	return ok
}

func (h *Handler) onNodeOnline(nodeID int64) {
	if h == nil || h.repo == nil || h.wsServer == nil {
		return
	}
	if h.isLandingNode(nodeID) {
		return // Landing nodes are monitor/speedtest-only and never receive forwarding syncs.
	}
	if node, err := h.getNodeRecord(nodeID); err == nil && (node == nil || node.Status != 1) {
		return // The next connection will resume any pending reconciliation.
	}
	if !h.startNodeOnlineRedeploy(nodeID, time.Now()) {
		return
	}
	defer h.finishNodeOnlineRedeploy(nodeID)

	// A fresh agent needs a full restore. Shared failures remain persisted and
	// are retried by maintenance without restarting acknowledged services.
	if err := h.retryPendingTunnelRuntimeCleanupOnNode(nodeID); err != nil {
		fmt.Printf("reconnect obsolete tunnel cleanup remains pending: %v\n", err)
	}
	h.reconcileSharedNodeRuntime(nodeID)
	if ok, reason := h.redeployLocalNodeRuntimeWithReason(nodeID); !ok {
		h.recordNodeRuntimeReconcileOutcome(nodeID, false, reason)
		h.scheduleNodeLocalRuntimeRetry(nodeID)
	} else {
		h.recordNodeRuntimeReconcileOutcome(nodeID, true, "")
		h.clearNodeLocalRuntimeRetry(nodeID)
		h.probeNodeDependentHealth(nodeID)
	}
}

func (h *Handler) recordNodeRuntimeReconcileState(nodeID int64, running bool) {
	h.recordNodeRuntimeReconcileOutcome(nodeID, running, "")
}

func (h *Handler) recordNodeRuntimeReconcileOutcome(nodeID int64, running bool, reason string) {
	if h == nil || h.repo == nil || nodeID <= 0 {
		return
	}
	now := time.Now().UnixMilli()
	state := "degraded"
	if running {
		state = "running"
	}
	_ = h.repo.UpdateOnlineNodeRuntimeState(nodeID, state, now)
	if running {
		if recovered, err := h.repo.MarkNodeEventsRecovered(nodeID, []string{"runtime_sync_failed"}, now); err == nil && recovered > 0 {
			_ = h.repo.RecordNodeEvent(nodeID, "runtime_sync_recovered", "info", "运行配置已恢复", "节点转发与多端口业务配置已同步完成，运行状态恢复正常。", "", now)
		}
	} else {
		detail := strings.TrimSpace(reason)
		msg := "节点运行配置同步失败，系统将自动退避重试"
		if detail != "" {
			msg = fmt.Sprintf("节点运行配置同步失败（%s），系统将自动退避重试", detail)
		}
		log.Printf("node runtime reconcile degraded node_id=%d reason=%s", nodeID, detail)
		_ = h.repo.RecordNodeEvent(nodeID, "runtime_sync_failed", "error", "运行配置同步异常", msg, detail, now)
	}
}

func nodeLocalRuntimeRetryDelay(attempt int) time.Duration {
	base := nodeOnlineRedeployCooldown
	if base <= 0 {
		base = 30 * time.Second
	}
	delay := base
	for i := 1; i < attempt && delay < 5*time.Minute; i++ {
		delay *= 2
	}
	if delay > 5*time.Minute {
		delay = 5 * time.Minute
	}
	return delay
}

// Local retries are separate from reconnect reconciliation: a failed local
// forward must not cause every shared listener to be replayed every 30 seconds.
func (h *Handler) scheduleNodeLocalRuntimeRetry(nodeID int64) {
	h.upgradeMu.Lock()
	defer h.upgradeMu.Unlock()
	if h.nodeLocalRuntimeRetryQueued == nil {
		h.nodeLocalRuntimeRetryQueued = make(map[int64]struct{})
	}
	if h.nodeLocalRuntimeRetryAttempt == nil {
		h.nodeLocalRuntimeRetryAttempt = make(map[int64]int)
	}
	if _, queued := h.nodeLocalRuntimeRetryQueued[nodeID]; queued {
		return
	}
	h.nodeLocalRuntimeRetryAttempt[nodeID]++
	attempt := h.nodeLocalRuntimeRetryAttempt[nodeID]
	delay := nodeLocalRuntimeRetryDelay(attempt)
	h.nodeLocalRuntimeRetryQueued[nodeID] = struct{}{}
	time.AfterFunc(delay, func() {
		h.upgradeMu.Lock()
		_, queued := h.nodeLocalRuntimeRetryQueued[nodeID]
		delete(h.nodeLocalRuntimeRetryQueued, nodeID)
		h.upgradeMu.Unlock()
		if !queued {
			return
		}
		h.retryNodeLocalRuntime(nodeID)
	})
}

func (h *Handler) clearNodeLocalRuntimeRetry(nodeID int64) {
	h.upgradeMu.Lock()
	delete(h.nodeLocalRuntimeRetryQueued, nodeID)
	delete(h.nodeLocalRuntimeRetryAttempt, nodeID)
	h.upgradeMu.Unlock()
}

func (h *Handler) retryNodeLocalRuntime(nodeID int64) {
	if h == nil || h.repo == nil || h.wsServer == nil {
		return
	}
	if node, err := h.getNodeRecord(nodeID); err == nil && (node == nil || node.Status != 1) {
		return
	}
	h.upgradeMu.Lock()
	if _, inFlight := h.nodeOnlineRedeploying[nodeID]; inFlight {
		h.upgradeMu.Unlock()
		h.scheduleNodeLocalRuntimeRetry(nodeID)
		return
	}
	if h.nodeOnlineRedeploying == nil {
		h.nodeOnlineRedeploying = make(map[int64]struct{})
	}
	h.nodeOnlineRedeploying[nodeID] = struct{}{}
	h.upgradeMu.Unlock()
	defer h.finishNodeOnlineRedeploy(nodeID)
	if ok, reason := h.redeployLocalNodeRuntimeWithReason(nodeID); !ok {
		h.recordNodeRuntimeReconcileOutcome(nodeID, false, reason)
		h.scheduleNodeLocalRuntimeRetry(nodeID)
	} else {
		h.recordNodeRuntimeReconcileOutcome(nodeID, true, "")
		h.clearNodeLocalRuntimeRetry(nodeID)
		h.probeNodeDependentHealth(nodeID)
	}
}

func (h *Handler) startNodeOnlineRedeploy(nodeID int64, now time.Time) bool {
	if h == nil || nodeID <= 0 {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}

	h.upgradeMu.Lock()
	defer h.upgradeMu.Unlock()
	if h.pendingUpgradeRedeploy == nil {
		h.pendingUpgradeRedeploy = make(map[int64]struct{})
	}
	if h.nodeOnlineRedeployAt == nil {
		h.nodeOnlineRedeployAt = make(map[int64]time.Time)
	}
	if h.nodeOnlineRedeployQueued == nil {
		h.nodeOnlineRedeployQueued = make(map[int64]struct{})
	}
	if h.nodeOnlineRedeploying == nil {
		h.nodeOnlineRedeploying = make(map[int64]struct{})
	}

	_, pendingUpgrade := h.pendingUpgradeRedeploy[nodeID]
	lastRedeployAt := h.nodeOnlineRedeployAt[nodeID]
	_, inFlight := h.nodeOnlineRedeploying[nodeID]
	if fireAt, start := nextNodeOnlineRedeployFireAt(lastRedeployAt, now, pendingUpgrade, inFlight); !start {
		h.queueNodeOnlineRedeployLocked(nodeID, fireAt)
		return false
	}

	delete(h.pendingUpgradeRedeploy, nodeID)
	h.nodeOnlineRedeployAt[nodeID] = now
	h.nodeOnlineRedeploying[nodeID] = struct{}{}
	return true
}

func nextNodeOnlineRedeployFireAt(lastRedeployAt, now time.Time, pendingUpgrade bool, inFlight bool) (time.Time, bool) {
	if now.IsZero() {
		now = time.Now()
	}
	if inFlight {
		fireAt := now.Add(nodeOnlineRedeployCooldown)
		if !lastRedeployAt.IsZero() {
			cooldownAt := lastRedeployAt.Add(nodeOnlineRedeployCooldown)
			if cooldownAt.After(now) {
				fireAt = cooldownAt
			}
		}
		return fireAt, false
	}
	if !pendingUpgrade && !lastRedeployAt.IsZero() && now.Sub(lastRedeployAt) < nodeOnlineRedeployCooldown {
		return lastRedeployAt.Add(nodeOnlineRedeployCooldown), false
	}
	return time.Time{}, true
}

func (h *Handler) queueNodeOnlineRedeployLocked(nodeID int64, fireAt time.Time) {
	if h == nil || nodeID <= 0 {
		return
	}
	if h.nodeOnlineRedeployQueued == nil {
		h.nodeOnlineRedeployQueued = make(map[int64]struct{})
	}
	if _, queued := h.nodeOnlineRedeployQueued[nodeID]; queued {
		return
	}
	if fireAt.IsZero() {
		fireAt = time.Now().Add(nodeOnlineRedeployCooldown)
	}
	delay := time.Until(fireAt)
	if delay < 0 {
		delay = 0
	}
	h.nodeOnlineRedeployQueued[nodeID] = struct{}{}
	time.AfterFunc(delay, func() {
		h.upgradeMu.Lock()
		delete(h.nodeOnlineRedeployQueued, nodeID)
		h.upgradeMu.Unlock()
		h.onNodeOnline(nodeID)
	})
}

func (h *Handler) finishNodeOnlineRedeploy(nodeID int64) {
	if h == nil || nodeID <= 0 {
		return
	}
	h.upgradeMu.Lock()
	delete(h.nodeOnlineRedeploying, nodeID)
	h.upgradeMu.Unlock()
}

func (h *Handler) redeployNodeRuntimeAfterUpgrade(nodeID int64) bool {
	cleanupOK := h.retryPendingTunnelRuntimeCleanupOnNode(nodeID) == nil
	sharedOK := h.reconcileSharedNodeRuntime(nodeID)
	localOK := h.redeployLocalNodeRuntime(nodeID)
	return cleanupOK && sharedOK && localOK
}

func (h *Handler) reconcileSharedNodeRuntime(nodeID int64) bool {
	succeeded := true
	if err := h.reconcilePeerShareResourcesOnNode(nodeID); err != nil {
		fmt.Printf("reconnect shared resource reconciliation failed on node %d: %v\n", nodeID, err)
		succeeded = false
	}
	if err := h.reconcilePeerShareRoleRuntimesOnNode(nodeID); err != nil {
		fmt.Printf("reconnect shared role reconciliation failed on node %d: %v\n", nodeID, err)
		succeeded = false
	}
	return succeeded
}

func (h *Handler) redeployLocalNodeRuntime(nodeID int64) bool {
	ok, _ := h.redeployLocalNodeRuntimeWithReason(nodeID)
	return ok
}

func (h *Handler) redeployLocalNodeRuntimeWithReason(nodeID int64) (bool, string) {
	var reasons []string
	ixErr := h.reconcileIXRoutesOnNode(nodeID)
	ixRouteOK := ixErr == nil
	if ixErr != nil {
		summary := summarizeJoinedError(ixErr)
		reasons = append(reasons, fmt.Sprintf("多端口业务同步失败: %s", summary))
		log.Printf("post-upgrade redeploy: reconcile IX routes for node %d failed: %s", nodeID, summary)
	}
	tunnelIDs, err := h.repo.ListActiveTunnelIDsByNode(nodeID)
	if err != nil {
		log.Printf("post-upgrade redeploy: list tunnels for node %d failed: %v", nodeID, err)
		return false, fmt.Sprintf("读取隧道列表失败: %v", err)
	}
	forwardIDs, err := h.repo.ListForwardIDsByNode(nodeID)
	if err != nil {
		log.Printf("post-upgrade redeploy: list forwards for node %d failed: %v", nodeID, err)
		return false, fmt.Sprintf("读取转发列表失败: %v", err)
	}

	// First pass: deploy tunnels (which also sync their member forwards under per-forward lifecycle locks)
	tunnelFailed := make(map[int64]struct{})
	tunnelSynced := make(map[int64]struct{})
	for _, tunnelID := range tunnelIDs {
		if err := h.redeployTunnelAndForwards(tunnelID); err != nil {
			tunnelFailed[tunnelID] = struct{}{}
			reasons = append(reasons, fmt.Sprintf("隧道 #%d 同步失败: %v", tunnelID, err))
			log.Printf("post-upgrade redeploy: tunnel %d failed on node %d: %v", tunnelID, nodeID, err)
		} else {
			tunnelSynced[tunnelID] = struct{}{}
		}
	}

	// Collect forwards that failed independently (skip tunnels already synced or failed in this pass)
	var failedForwards []failedForward

	for _, forwardID := range forwardIDs {
		forward, getErr := h.getForwardRecord(forwardID)
		if getErr != nil || forward == nil {
			continue
		}
		if forward.TunnelID > 0 {
			if _, done := tunnelSynced[forward.TunnelID]; done {
				continue
			}
			if _, skipped := tunnelFailed[forward.TunnelID]; skipped {
				continue
			}
		}
		if err := h.redeploySingleForwardLocked(forwardID); err != nil {
			failedForwards = append(failedForwards, failedForward{id: forwardID, forward: forward, err: err})
			log.Printf("post-upgrade redeploy: forward %d failed on node %d: %v", forwardID, nodeID, err)
		}
	}

	// Retry failed items with exponential backoff (max 3 attempts)
	fwdOK := h.retryFailedRedeploys(nodeID, tunnelFailed, failedForwards)
	if !fwdOK {
		reasons = append(reasons, fmt.Sprintf("转发同步失败(隧道=%d 转发=%d)", len(tunnelFailed), len(failedForwards)))
	}
	ok := ixRouteOK && fwdOK
	if ok {
		return true, ""
	}
	return false, strings.Join(reasons, "；")
}

// isRetryableError returns true if the error looks transient and worth retrying.
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	// Skip non-retryable errors: not-found, already-exists, validation errors
	if strings.Contains(msg, "not found") || strings.Contains(msg, "不存在") {
		return false
	}
	if strings.Contains(msg, "already exists") || strings.Contains(msg, "已存在") {
		return false
	}
	// Everything else (timeout, connection lost, port in use, etc.) is retryable
	return true
}

// retryFailedRedeploys retries failed tunnels and forwards with exponential backoff.
func (h *Handler) retryFailedRedeploys(nodeID int64, tunnelFailed map[int64]struct{}, failedForwards []failedForward) bool {
	if len(tunnelFailed) == 0 && len(failedForwards) == 0 {
		return true
	}

	permanentFailure := false
	const maxRetries = 3
	baseDelay := time.Second

	for attempt := 1; attempt <= maxRetries; attempt++ {
		delay := baseDelay * time.Duration(1<<uint(attempt-1)) // 1s, 2s, 4s
		time.Sleep(delay)

		// Retry failed tunnels
		for tunnelID := range tunnelFailed {
			if err := h.redeployTunnelAndForwards(tunnelID); err == nil {
				delete(tunnelFailed, tunnelID)
				fmt.Printf("post-upgrade redeploy retry: tunnel %d succeeded on node %d (attempt %d)\n", tunnelID, nodeID, attempt)
			} else if !isRetryableError(err) {
				permanentFailure = true
				delete(tunnelFailed, tunnelID) // Preserve failure while avoiding immediate retries.
			} else {
				fmt.Printf("post-upgrade redeploy retry: tunnel %d still failing on node %d (attempt %d): %v\n", tunnelID, nodeID, attempt, err)
			}
		}

		// Retry failed forwards
		var stillFailed []failedForward
		for _, ff := range failedForwards {
			if ff.forward != nil {
				if _, skipped := tunnelFailed[ff.forward.TunnelID]; skipped {
					stillFailed = append(stillFailed, ff) // Tunnel still failed, skip forward
					continue
				}
			}
			if err := h.redeploySingleForwardLocked(ff.id); err == nil {
				fmt.Printf("post-upgrade redeploy retry: forward %d succeeded on node %d (attempt %d)\n", ff.id, nodeID, attempt)
			} else if !isRetryableError(err) {
				permanentFailure = true // Keep reconciliation pending for a later reconnect.
			} else {
				stillFailed = append(stillFailed, ff)
				fmt.Printf("post-upgrade redeploy retry: forward %d still failing on node %d (attempt %d): %v\n", ff.id, nodeID, attempt, err)
			}
		}
		failedForwards = stillFailed

		if len(tunnelFailed) == 0 && len(failedForwards) == 0 {
			fmt.Printf("post-upgrade redeploy retry: all items recovered on node %d\n", nodeID)
			return !permanentFailure
		}
	}

	// Final summary
	for tunnelID := range tunnelFailed {
		fmt.Printf("post-upgrade redeploy: tunnel %d permanently failed on node %d after retries\n", tunnelID, nodeID)
	}
	for _, ff := range failedForwards {
		fmt.Printf("post-upgrade redeploy: forward %d permanently failed on node %d after retries\n", ff.id, nodeID)
	}
	return false
}

func summarizeJoinedError(err error) string {
	if err == nil {
		return ""
	}
	rawLines := strings.Split(strings.TrimSpace(err.Error()), "\n")
	counts := make(map[string]int)
	order := make([]string, 0, len(rawLines))
	for _, ln := range rawLines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if _, seen := counts[ln]; !seen {
			order = append(order, ln)
		}
		counts[ln]++
	}
	parts := make([]string, 0, len(order))
	for _, ln := range order {
		if counts[ln] > 1 {
			parts = append(parts, fmt.Sprintf("%s（共 %d 项）", ln, counts[ln]))
		} else {
			parts = append(parts, ln)
		}
	}
	return strings.Join(parts, "；")
}

// redeploySingleForwardLocked acquires the per-forward lifecycle lock and re-reads
// the latest DB state so reconnect reconciliation and backoff retries can never
// overwrite a newer live edit or resurrect a paused/deleted forward.
func (h *Handler) redeploySingleForwardLocked(forwardID int64) error {
	if h == nil || forwardID <= 0 {
		return nil
	}
	unlock := h.lockForwardLifecycle(forwardID)
	defer unlock()
	forward, err := h.getForwardRecord(forwardID)
	if err != nil || forward == nil {
		return nil // Deleted before redeploy ran; never resurrect.
	}
	if forward.Status != 1 {
		_ = h.controlForwardServices(forward, "PauseService", true)
		h.cleanupObsoleteForwardProtocolServices(forward)
		return nil
	}
	if err := h.syncForwardServices(forward, "UpdateService", true); err != nil {
		return err
	}
	h.cleanupObsoleteForwardProtocolServices(forward)
	return nil
}

// cleanupObsoleteForwardProtocolServices removes ONLY the exact opposite-protocol GOST service
// owned by this forward (<forwardID>_<userID>_<userTunnelID>_{udp,tcp}) when the forward is
// single-protocol ("tcp" or "udp"). Never matches by port number or fuzzy name, never affects
// tcp+udp forwards, and is best-effort/idempotent.
func (h *Handler) cleanupObsoleteForwardProtocolServices(forward *forwardRecord) {
	if h == nil || forward == nil || forward.ID <= 0 {
		return
	}
	proto := strings.ToLower(strings.TrimSpace(forward.Protocol))
	if proto != "tcp" && proto != "udp" {
		return
	}
	obsoleteSuffix := "_udp"
	if proto == "udp" {
		obsoleteSuffix = "_tcp"
	}
	var utID int64
	if forward.TunnelID > 0 {
		utID, _, _, _ = h.resolveUserTunnelAndLimiter(forward.UserID, forward.TunnelID)
	}
	svcBase := buildForwardServiceBaseWithResolvedUserTunnel(forward.ID, forward.UserID, utID)
	if ports, pErr := h.listForwardPorts(forward.ID); pErr == nil {
		for _, fp := range ports {
			_, _ = h.sendNodeCommand(fp.NodeID, "DeleteService", map[string]interface{}{"services": []string{svcBase + obsoleteSuffix}}, false, true)
		}
	}
}

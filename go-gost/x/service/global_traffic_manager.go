package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/go-gost/x/registry"
)

// GlobalTrafficManager 全局流量管理器（所有服务共享）
const outboxErrorLogThrottleInterval = 60 * time.Second

type GlobalTrafficManager struct {
	mu                     sync.RWMutex
	serviceTraffic         map[string]*ServiceTraffic
	ctx                    context.Context
	cancel                 context.CancelFunc
	reportTicker           *time.Ticker
	errLogMu               sync.Mutex
	lastOutboxErrAt        time.Time
	suppressedOutboxErrors int
	inOutboxErrorState     bool
}

// ServiceTraffic 单个服务的流量累积
type ServiceTraffic struct {
	mu          sync.Mutex
	ServiceName string
	UpBytes     int64 // 上行流量（累积）
	DownBytes   int64 // 下行流量（累积）
}

var (
	globalManager     *GlobalTrafficManager
	globalManagerOnce sync.Once
)

// GetGlobalTrafficManager 获取全局流量管理器单例
func GetGlobalTrafficManager() *GlobalTrafficManager {
	globalManagerOnce.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		globalManager = &GlobalTrafficManager{
			serviceTraffic: make(map[string]*ServiceTraffic),
			ctx:            ctx,
			cancel:         cancel,
			reportTicker:   time.NewTicker(5 * time.Second),
		}
		// 启动定时上报协程
		go globalManager.startReporting()
	})
	return globalManager
}

// AddTraffic 添加流量到指定服务（由各服务调用）
func (m *GlobalTrafficManager) AddTraffic(serviceName string, upBytes, downBytes int64) {
	m.addTraffic(serviceName, upBytes, downBytes, false)
}

// AddClosingTraffic flushes final buffered bytes from a service being closed or
// replaced (e.g. UpdateService on Panel reconnect) even if the service has already
// been unregistered from ServiceRegistry. removeReportedStaleServices cleans up
// the map entry once the outbox batch is acknowledged.
func (m *GlobalTrafficManager) AddClosingTraffic(serviceName string, upBytes, downBytes int64) {
	m.addTraffic(serviceName, upBytes, downBytes, true)
}

func (m *GlobalTrafficManager) addTraffic(serviceName string, upBytes, downBytes int64, allowUnregistered bool) {
	if m == nil || (upBytes == 0 && downBytes == 0) {
		return
	}
	if !allowUnregistered && !registry.ServiceRegistry().IsRegistered(serviceName) {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// 获取或创建服务流量记录
	traffic, exists := m.serviceTraffic[serviceName]
	if !exists {
		traffic = &ServiceTraffic{
			ServiceName: serviceName,
		}
		m.serviceTraffic[serviceName] = traffic
	}

	// 累加流量
	traffic.mu.Lock()
	traffic.UpBytes += upBytes
	traffic.DownBytes += downBytes
	traffic.mu.Unlock()
}

// RemoveServices drops cached traffic counters for services that no longer exist.
func (m *GlobalTrafficManager) RemoveServices(serviceNames ...string) {
	if m == nil || len(serviceNames) == 0 {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, name := range serviceNames {
		if m.isTrafficEmptyLocked(name) {
			delete(m.serviceTraffic, name)
		}
	}
}

// RetainServices removes traffic counters for every service not in activeNames.
func (m *GlobalTrafficManager) RetainServices(activeNames map[string]struct{}) {
	if m == nil {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for name := range m.serviceTraffic {
		if _, ok := activeNames[name]; !ok {
			if m.isTrafficEmptyLocked(name) {
				delete(m.serviceTraffic, name)
			}
		}
	}
}

func (m *GlobalTrafficManager) isTrafficEmptyLocked(name string) bool {
	traffic, ok := m.serviceTraffic[name]
	if !ok {
		return true
	}

	traffic.mu.Lock()
	defer traffic.mu.Unlock()
	return traffic.UpBytes == 0 && traffic.DownBytes == 0
}

// startReporting 启动定时上报协程（每5秒执行一次）
func (m *GlobalTrafficManager) startReporting() {

	for {
		select {
		case <-m.reportTicker.C:
			m.collectAndReport()

		case <-m.ctx.Done():
			fmt.Printf("⏹️ 全局流量上报器已停止\n")
			return
		}
	}
}

// collectAndReport 收集所有服务流量并合并上报
const maxOutboxDrainPerTick = 20

func (m *GlobalTrafficManager) drainPendingOutbox() (bool, error) {
	for drained := 0; drained < maxOutboxDrainPerTick; drained++ {
		pending, err := loadTrafficOutbox()
		if err != nil {
			return false, err
		}
		if pending == nil {
			return true, nil
		}
		if !m.sendOutbox(pending) {
			return false, nil
		}
		m.removeReportedStaleServices(pending.Items)
	}
	remaining, err := loadTrafficOutbox()
	if err != nil {
		return false, err
	}
	return remaining == nil, nil
}

func (m *GlobalTrafficManager) collectAndReport() {
	queueClear, err := m.drainPendingOutbox()
	if err != nil {
		fmt.Printf("❌ 读取流量 outbox 失败: %v\n", err)
		return
	}

	m.mu.Lock()

	if len(m.serviceTraffic) == 0 {
		m.mu.Unlock()
		return
	}

	reportItems := make([]TrafficReportItem, 0, len(m.serviceTraffic))

	for name, traffic := range m.serviceTraffic {
		traffic.mu.Lock()
		up := traffic.UpBytes
		down := traffic.DownBytes
		if up > 0 || down > 0 {
			traffic.UpBytes = 0
			traffic.DownBytes = 0
		}
		traffic.mu.Unlock()
		if up > 0 || down > 0 {
			reportItems = append(reportItems, TrafficReportItem{
				N: name,
				U: up,
				D: down,
			})
		}
	}

	m.mu.Unlock()

	if len(reportItems) == 0 {
		return
	}

	var totalUp, totalDown int64
	for _, item := range reportItems {
		totalUp += item.U
		totalDown += item.D
	}

	outbox, persistErr := newTrafficOutbox(reportItems)
	if persistErr != nil {
		m.restoreReportItems(reportItems)
		fmt.Printf("❌ 持久化流量 outbox 失败: %v\n", persistErr)
		return
	}
	if outbox != nil {
		if queueClear && m.sendOutbox(outbox) {
			m.removeReportedStaleServices(reportItems)
		}
		return
	}

	success, err := sendBatchTrafficReport(m.ctx, "", 0, reportItems)
	if err != nil {
		m.restoreReportItems(reportItems)
		fmt.Printf("❌ 全局流量上报失败: %v (总流量: ↑%d ↓%d, %d个服务)\n", err, totalUp, totalDown, len(reportItems))
		return
	}

	if !success {
		m.restoreReportItems(reportItems)
		fmt.Printf("⚠️ 全局流量上报未成功 (总流量: ↑%d ↓%d, %d个服务)\n", totalUp, totalDown, len(reportItems))
		return
	}
	m.removeReportedStaleServices(reportItems)
}

func (m *GlobalTrafficManager) logOutboxUploadFailure(err error) {
	if err == nil {
		return
	}
	now := time.Now()
	m.errLogMu.Lock()
	defer m.errLogMu.Unlock()
	if !m.inOutboxErrorState || isVerboseTrafficLogEnabled() || now.Sub(m.lastOutboxErrAt) >= outboxErrorLogThrottleInterval {
		suppressed := m.suppressedOutboxErrors
		m.suppressedOutboxErrors = 0
		m.lastOutboxErrAt = now
		m.inOutboxErrorState = true
		if suppressed > 0 {
			fmt.Printf("❌ 全局流量 outbox 上报失败 (已聚合抑制 %d 次重复错误): %s\n", suppressed, sanitizeReportError(err))
		} else {
			fmt.Printf("❌ 全局流量 outbox 上报失败: %s\n", sanitizeReportError(err))
		}
		return
	}
	m.suppressedOutboxErrors++
}

func (m *GlobalTrafficManager) logOutboxUploadRecovered() {
	m.errLogMu.Lock()
	defer m.errLogMu.Unlock()
	if !m.inOutboxErrorState {
		return
	}
	suppressed := m.suppressedOutboxErrors
	m.suppressedOutboxErrors = 0
	m.inOutboxErrorState = false
	if suppressed > 0 {
		fmt.Printf("✅ 全局流量 outbox 上报已恢复 (断线期间共聚合抑制 %d 次重复失败日志)\n", suppressed)
	} else {
		fmt.Printf("✅ 全局流量 outbox 上报已恢复\n")
	}
}

func (m *GlobalTrafficManager) sendOutbox(outbox *trafficOutbox) bool {
	if m == nil || outbox == nil || len(outbox.Items) == 0 {
		return false
	}
	success, err := sendBatchTrafficReport(m.ctx, outbox.ReportID, outbox.CreatedTime, outbox.Items)
	if err != nil || !success {
		if err != nil {
			m.logOutboxUploadFailure(err)
		}
		return false
	}
	m.logOutboxUploadRecovered()
	if err := removeTrafficOutbox(outbox.ReportID); err != nil {
		fmt.Printf("❌ 删除已确认流量 outbox 失败: %v\n", err)
		return false
	}
	return true
}

func (m *GlobalTrafficManager) restoreReportItems(items []TrafficReportItem) {
	if m == nil || len(items) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range items {
		traffic := m.serviceTraffic[item.N]
		if traffic == nil {
			traffic = &ServiceTraffic{ServiceName: item.N}
			m.serviceTraffic[item.N] = traffic
		}
		traffic.mu.Lock()
		traffic.UpBytes += item.U
		traffic.DownBytes += item.D
		traffic.mu.Unlock()
	}
}

func (m *GlobalTrafficManager) removeReportedStaleServices(items []TrafficReportItem) {
	if m == nil || len(items) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range items {
		if !registry.ServiceRegistry().IsRegistered(item.N) && m.isTrafficEmptyLocked(item.N) {
			delete(m.serviceTraffic, item.N)
		}
	}
}

// FlushPendingToOutbox persists any buffered in-memory traffic into the disk
// outbox so a graceful agent stop/restart never drops the last <5s of traffic.
func (m *GlobalTrafficManager) FlushPendingToOutbox() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	reportItems := make([]TrafficReportItem, 0, len(m.serviceTraffic))
	for name, traffic := range m.serviceTraffic {
		traffic.mu.Lock()
		up := traffic.UpBytes
		down := traffic.DownBytes
		if up > 0 || down > 0 {
			traffic.UpBytes = 0
			traffic.DownBytes = 0
		}
		traffic.mu.Unlock()
		if up > 0 || down > 0 {
			reportItems = append(reportItems, TrafficReportItem{
				N: name,
				U: up,
				D: down,
			})
		}
	}
	m.mu.Unlock()
	if len(reportItems) == 0 {
		return nil
	}
	if _, err := newTrafficOutbox(reportItems); err != nil {
		m.restoreReportItems(reportItems)
		return err
	}
	return nil
}

// Stop 停止全局流量管理器
func (m *GlobalTrafficManager) Stop() {
	if m.reportTicker != nil {
		m.reportTicker.Stop()
	}
	if err := m.FlushPendingToOutbox(); err != nil {
		fmt.Printf("❌ 停止前持久化剩余流量 outbox 失败: %v\n", err)
	}
	if m.cancel != nil {
		m.cancel()
	}
	fmt.Printf("🛑 全局流量管理器已停止\n")
}

// GetServiceTraffic 获取指定服务的当前流量（用于调试）
func (m *GlobalTrafficManager) GetServiceTraffic(serviceName string) (upBytes, downBytes int64) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if traffic, exists := m.serviceTraffic[serviceName]; exists {
		traffic.mu.Lock()
		upBytes = traffic.UpBytes
		downBytes = traffic.DownBytes
		traffic.mu.Unlock()
	}
	return
}

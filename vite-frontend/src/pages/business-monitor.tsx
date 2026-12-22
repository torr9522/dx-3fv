import { useCallback, useEffect, useMemo, useState } from "react";
import { Activity, AlertTriangle, RefreshCw, Search } from "lucide-react";

import {
  getBusinessMonitorIncidents,
  getBusinessMonitorOverview,
  type BusinessFaultIncidentApiItem,
  type BusinessMonitorItemApiData,
  type BusinessMonitorOverviewApiData,
  type BusinessSubType,
} from "@/api";
import { AnimatedPage } from "@/components/animated-page";
import {
  BusinessDiagnosisModal,
  type BusinessDiagnosisTarget,
} from "@/components/diagnosis-result-view";
import { PageLoadingState } from "@/components/page-state";
import { Alert } from "@/shadcn-bridge/heroui/alert";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Input } from "@/shadcn-bridge/heroui/input";
import {
  getHealthStatusDisplay,
  getLatencyToneClass,
} from "@/utils/status-display";

type MonitorTab = "all" | "fault" | "healthy" | "paused" | "history";

const subTypeLabel: Record<BusinessSubType, string> = {
  single: "单端口",
  tunnel: "隧道",
  multiport: "多端口",
};

const closeReasonText = (status: string, closeReason: string): string => {
  if (status === "active") return "持续故障中";
  if (status === "recovered" || closeReason === "recovered") return "已恢复";
  switch (closeReason) {
    case "paused":
      return "已结束（手动暂停）";
    case "limit_paused":
      return "已结束（流量超限暂停）";
    case "deleted":
      return "已结束（业务已删除）";
    case "path_changed":
      return "已结束（路径已修改）";
    default:
      return "已结束";
  }
};

const formatDuration = (ms: number): string => {
  if (!ms || ms < 1000) return "< 1秒";
  const totalSec = Math.floor(ms / 1000);
  const days = Math.floor(totalSec / 86400);
  const hours = Math.floor((totalSec % 86400) / 3600);
  const mins = Math.floor((totalSec % 3600) / 60);
  const secs = totalSec % 60;
  if (days > 0) return `${days}天${hours}小时`;
  if (hours > 0) return `${hours}小时${mins}分`;
  if (mins > 0) return `${mins}分${secs}秒`;
  return `${secs}秒`;
};

const isAbnormalStatus = (status: string): boolean =>
  status === "timeout" ||
  status === "degraded" ||
  status === "offline" ||
  status === "stale";

export default function BusinessMonitorPage() {
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [overview, setOverview] =
    useState<BusinessMonitorOverviewApiData | null>(null);
  const [incidents, setIncidents] = useState<BusinessFaultIncidentApiItem[]>(
    [],
  );
  const [activeTab, setActiveTab] = useState<MonitorTab>("all");
  const [search, setSearch] = useState("");
  const [typeFilter, setTypeFilter] = useState<string>("all");
  const [entryNodeFilter, setEntryNodeFilter] = useState<string>("all");
  const [ixNodeFilter, setIxNodeFilter] = useState<string>("all");
  const [groupFilter, setGroupFilter] = useState<string>("all");
  const [incidentStatusFilter, setIncidentStatusFilter] =
    useState<string>("all");
  const [diagTarget, setDiagTarget] =
    useState<BusinessDiagnosisTarget | null>(null);

  const loadData = useCallback(async (silent = false) => {
    if (!silent) setRefreshing(true);
    try {
      const [ovRes, incRes] = await Promise.all([
        getBusinessMonitorOverview(),
        getBusinessMonitorIncidents({ limit: 200 }),
      ]);
      if (ovRes.code === 0 && ovRes.data) {
        setOverview(ovRes.data);
      }
      if (incRes.code === 0 && Array.isArray(incRes.data)) {
        setIncidents(incRes.data);
      }
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadData(false);
    const timer = window.setInterval(() => {
      void loadData(true);
    }, 15_000);
    return () => window.clearInterval(timer);
  }, [loadData]);

  const filteredItems = useMemo<BusinessMonitorItemApiData[]>(() => {
    const list = overview?.items || [];
    const kw = search.trim().toLowerCase();
    return list.filter((item) => {
      if (activeTab === "fault") {
        if (!item.enabled || !isAbnormalStatus(item.effectiveStatus)) {
          return false;
        }
      } else if (activeTab === "healthy") {
        if (!item.enabled || item.effectiveStatus !== "healthy") {
          return false;
        }
      } else if (activeTab === "paused") {
        if (item.enabled) return false;
      }

      if (typeFilter !== "all" && item.subType !== typeFilter) return false;
      if (
        entryNodeFilter !== "all" &&
        String(item.entryNodeId || 0) !== entryNodeFilter
      ) {
        return false;
      }
      if (
        ixNodeFilter !== "all" &&
        String(item.ixNodeId || 0) !== ixNodeFilter
      ) {
        return false;
      }
      if (groupFilter !== "all" && (item.groupName || "") !== groupFilter) {
        return false;
      }
      if (kw) {
        const hay = [
          item.name,
          item.groupName,
          item.entryNodeName,
          item.entryAddress,
          item.ixNodeName,
          item.ixPort ? String(item.ixPort) : "",
          item.targetAddress,
          item.failureLabel,
          item.failureReason,
        ]
          .filter(Boolean)
          .join(" ")
          .toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  }, [
    overview,
    activeTab,
    typeFilter,
    entryNodeFilter,
    ixNodeFilter,
    groupFilter,
    search,
  ]);

  const filteredIncidents = useMemo<BusinessFaultIncidentApiItem[]>(() => {
    const kw = search.trim().toLowerCase();
    return incidents.filter((inc) => {
      if (incidentStatusFilter === "active" && inc.status !== "active") {
        return false;
      }
      if (incidentStatusFilter === "history" && inc.status === "active") {
        return false;
      }
      if (typeFilter !== "all" && inc.subType !== typeFilter) return false;
      if (kw) {
        const hay = [
          inc.businessName,
          inc.entryNodeName,
          inc.ixNodeName,
          inc.targetSummary,
          inc.failureLabel,
          inc.failureReason,
        ]
          .filter(Boolean)
          .join(" ")
          .toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  }, [incidents, incidentStatusFilter, typeFilter, search]);

  if (loading && !overview) {
    return <PageLoadingState message="正在加载业务监控数据" />;
  }

  const summary = overview?.summary;
  const offlineNodes = overview?.offlineNodes || [];
  const activeIncidentCount = incidents.filter(
    (i) => i.status === "active",
  ).length;

  return (
    <AnimatedPage className="px-3 py-6 space-y-5 lg:px-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <Activity className="h-5 w-5 text-primary" />
            <h1 className="text-xl font-bold text-foreground">业务监控</h1>
          </div>
          <p className="mt-1 text-xs text-default-500">
            后台每 60 秒自动探测全部启用业务（单端口 / 隧道 / 多端口），连续 2
            次失败确认故障、连续 2 次成功确认恢复，7 天故障历史自动留存。
          </p>
        </div>
        <div className="flex items-center gap-2">
          {overview?.generatedAt ? (
            <span className="text-xs text-default-500">
              刷新于 {new Date(overview.generatedAt).toLocaleTimeString()}
            </span>
          ) : null}
          <Button
            color="primary"
            isLoading={refreshing}
            size="sm"
            startContent={<RefreshCw className="h-4 w-4" />}
            variant="flat"
            onPress={() => void loadData(false)}
          >
            刷新
          </Button>
        </div>
      </div>

      {Array.isArray((summary as any)?.activeSpeedtestNodeIds) &&
        (summary as any).activeSpeedtestNodeIds.length > 0 && (
          <div className="rounded-xl border border-warning-300 bg-warning-50/80 dark:bg-warning-950/30 px-4 py-2.5 text-xs text-warning-800 dark:text-warning-300 font-medium">
            {(summary as any).speedtestNotice || "正在测速，当前网络质量可能受到影响。"}（真实健康监测与故障记录继续正常运行，不会屏蔽异常）
          </div>
        )}

      {/* Top Summary Cards */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <Card
          role="button"
          tabIndex={0}
          className={`cursor-pointer transition-colors border ${activeTab === "all" ? "border-primary" : "border-divider"}`}
          onClick={() => setActiveTab("all")}
        >
          <CardBody className="p-3.5">
            <div className="text-xs text-default-500">全部启用</div>
            <div className="mt-1 text-2xl font-bold text-foreground">
              {summary?.enabled ?? 0}
            </div>
            <div className="mt-1 text-[11px] text-default-400">
              单口 {summary?.byType.single ?? 0} · 隧道{" "}
              {summary?.byType.tunnel ?? 0} · 多口{" "}
              {summary?.byType.multiport ?? 0}
            </div>
          </CardBody>
        </Card>

        <Card
          role="button"
          tabIndex={0}
          className={`cursor-pointer transition-colors border ${activeTab === "healthy" ? "border-success" : "border-divider"}`}
          onClick={() => setActiveTab("healthy")}
        >
          <CardBody className="p-3.5">
            <div className="text-xs text-default-500">探测正常</div>
            <div className="mt-1 text-2xl font-bold text-success-600">
              {summary?.healthy ?? 0}
            </div>
            <div className="mt-1 text-[11px] text-default-400">
              恢复中 {summary?.recovering ?? 0} · 等待 {summary?.waiting ?? 0}
            </div>
          </CardBody>
        </Card>

        <Card
          role="button"
          tabIndex={0}
          className={`cursor-pointer transition-colors border ${activeTab === "fault" ? "border-danger" : "border-divider"}`}
          onClick={() => setActiveTab("fault")}
        >
          <CardBody className="p-3.5">
            <div className="text-xs text-default-500">已确认故障</div>
            <div className="mt-1 text-2xl font-bold text-danger-600">
              {summary?.fault ?? 0}
            </div>
            <div className="mt-1 text-[11px] text-default-400">
              活动故障事件 {activeIncidentCount} 条
            </div>
          </CardBody>
        </Card>

        <Card
          role="button"
          tabIndex={0}
          className={`cursor-pointer transition-colors border ${activeTab === "fault" ? "border-warning" : "border-divider"}`}
          onClick={() => setActiveTab("fault")}
        >
          <CardBody className="p-3.5">
            <div className="text-xs text-default-500">异常 / 离线 / 过期</div>
            <div className="mt-1 text-2xl font-bold text-warning-600">
              {(summary?.degraded ?? 0) +
                (summary?.offline ?? 0) +
                (summary?.stale ?? 0)}
            </div>
            <div className="mt-1 text-[11px] text-default-400">
              确认中 {summary?.degraded ?? 0} · 离线 {summary?.offline ?? 0} ·
              过期 {summary?.stale ?? 0}
            </div>
          </CardBody>
        </Card>

        <Card
          role="button"
          tabIndex={0}
          className={`cursor-pointer transition-colors border ${activeTab === "paused" ? "border-default-500" : "border-divider"}`}
          onClick={() => setActiveTab("paused")}
        >
          <CardBody className="p-3.5">
            <div className="text-xs text-default-500">已暂停</div>
            <div className="mt-1 text-2xl font-bold text-default-600">
              {summary?.paused ?? 0}
            </div>
            <div className="mt-1 text-[11px] text-default-400">
              含流量超限暂停 {summary?.limitPaused ?? 0} 条
            </div>
          </CardBody>
        </Card>
      </div>

      {/* Node Offline Summary Banner (keeps individual business rows visible & searchable) */}
      {offlineNodes.length > 0 && (
        <Alert
          color="danger"
          description={
            <div className="mt-1 flex flex-wrap items-center gap-2 text-xs">
              <span>
                以下节点管理通道离线，受影响业务的转发状态待确认（下方仍保留全部独立业务行供筛选定位）：
              </span>
              {offlineNodes.map((n) => (
                <Chip key={n.nodeId} color="danger" size="sm" variant="flat">
                  {n.nodeName}（影响 {n.affectedCount} 条）
                </Chip>
              ))}
            </div>
          }
          title="检测到节点 Agent 离线"
          variant="flat"
        />
      )}

      {/* Tabs + Filters */}
      <div className="space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          {(
            [
              ["all", `全部 (${overview?.items.length ?? 0})`],
              ["fault", `仅看异常 (${summary?.abnormalTotal ?? 0})`],
              ["healthy", `仅看正常 (${summary?.healthy ?? 0})`],
              ["paused", `已暂停 (${summary?.paused ?? 0})`],
              ["history", `故障历史（7天 · ${incidents.length}）`],
            ] as const
          ).map(([tabKey, label]) => (
            <Button
              key={tabKey}
              color={
                activeTab === tabKey
                  ? tabKey === "fault"
                    ? "danger"
                    : "primary"
                  : "default"
              }
              size="sm"
              variant={activeTab === tabKey ? "solid" : "flat"}
              onClick={() => setActiveTab(tabKey)}
            >
              {label}
            </Button>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="w-full sm:w-64">
            <Input
              aria-label="搜索业务"
              placeholder="搜索业务名 / 端口 / 落地 IP / 故障..."
              size="sm"
              startContent={<Search className="h-4 w-4 text-default-400" />}
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>

          <select
            aria-label="业务类型筛选"
            className="h-8 rounded-lg border border-divider bg-content1 px-2.5 text-xs text-foreground"
            value={typeFilter}
            onChange={(e) => setTypeFilter(e.target.value)}
          >
            <option value="all">全部类型</option>
            <option value="single">单端口转发</option>
            <option value="tunnel">隧道转发</option>
            <option value="multiport">多端口转发</option>
          </select>

          {activeTab !== "history" ? (
            <>
              <select
                aria-label="前置入口节点筛选"
                className="h-8 rounded-lg border border-divider bg-content1 px-2.5 text-xs text-foreground"
                value={entryNodeFilter}
                onChange={(e) => setEntryNodeFilter(e.target.value)}
              >
                <option value="all">全部前置节点</option>
                {(overview?.filters.entryNodes || []).map((n) => (
                  <option key={String(n.id)} value={String(n.id)}>
                    {n.name}
                  </option>
                ))}
              </select>

              <select
                aria-label="IX 节点筛选"
                className="h-8 rounded-lg border border-divider bg-content1 px-2.5 text-xs text-foreground"
                value={ixNodeFilter}
                onChange={(e) => setIxNodeFilter(e.target.value)}
              >
                <option value="all">全部 IX / 出口节点</option>
                {(overview?.filters.ixNodes || []).map((n) => (
                  <option key={String(n.id)} value={String(n.id)}>
                    {n.name}
                  </option>
                ))}
              </select>

              <select
                aria-label="分组筛选"
                className="h-8 rounded-lg border border-divider bg-content1 px-2.5 text-xs text-foreground"
                value={groupFilter}
                onChange={(e) => setGroupFilter(e.target.value)}
              >
                <option value="all">全部分组 / 路径</option>
                {(overview?.filters.groups || []).map((g) => (
                  <option key={g} value={g}>
                    {g}
                  </option>
                ))}
              </select>
            </>
          ) : (
            <select
              aria-label="故障状态筛选"
              className="h-8 rounded-lg border border-divider bg-content1 px-2.5 text-xs text-foreground"
              value={incidentStatusFilter}
              onChange={(e) => setIncidentStatusFilter(e.target.value)}
            >
              <option value="all">全部事件</option>
              <option value="active">仅看持续故障中</option>
              <option value="history">仅看已恢复 / 已结束</option>
            </select>
          )}
        </div>
      </div>

      {/* Main Content */}
      {activeTab === "history" ? (
        <div className="space-y-2.5">
          {filteredIncidents.length === 0 ? (
            <Card className="border border-divider">
              <CardBody className="py-12 text-center text-sm text-default-500">
                近 7 天暂无匹配的业务故障记录
              </CardBody>
            </Card>
          ) : (
            filteredIncidents.map((inc) => (
              <Card
                key={inc.id}
                className={`border ${
                  inc.status === "active"
                    ? "border-danger-300 bg-danger-50/30 dark:border-danger-800/50 dark:bg-danger-900/10"
                    : "border-divider"
                }`}
              >
                <CardBody className="p-3.5">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <Chip
                          color={
                            inc.status === "active"
                              ? "danger"
                              : inc.status === "recovered"
                                ? "success"
                                : "default"
                          }
                          size="sm"
                          variant="flat"
                        >
                          {closeReasonText(inc.status, inc.closeReason)}
                        </Chip>
                        <Chip color="primary" size="sm" variant="bordered">
                          {subTypeLabel[inc.subType] || inc.subType}
                        </Chip>
                        <span className="font-semibold text-sm text-foreground break-words">
                          {inc.businessName}
                        </span>
                      </div>
                      <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-default-600">
                        {inc.failureLabel ? (
                          <span className="font-medium text-danger">
                            故障段：{inc.failureLabel}
                          </span>
                        ) : null}
                        {inc.failureReason ? (
                          <span className="text-default-500 break-words">
                            原因：{inc.failureReason}
                          </span>
                        ) : null}
                      </div>
                      <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-default-400">
                        <span>
                          开始：{new Date(inc.startedTime).toLocaleString()}
                        </span>
                        <span>
                          结束：
                          {inc.endedTime > 0
                            ? new Date(inc.endedTime).toLocaleString()
                            : "持续中"}
                        </span>
                        <span>持续时长：{formatDuration(inc.durationMs)}</span>
                        <span>累计失败：{inc.failureCount} 次</span>
                      </div>
                    </div>
                  </div>
                </CardBody>
              </Card>
            ))
          )}
        </div>
      ) : (
        <div className="space-y-2.5">
          {filteredItems.length === 0 ? (
            <Card className="border border-divider">
              <CardBody className="py-12 text-center text-sm text-default-500">
                当前筛选条件下暂无业务
              </CardBody>
            </Card>
          ) : (
            filteredItems.map((item) => {
              const display = getHealthStatusDisplay(
                item.effectiveStatus,
                item.failureStreak,
                item.successStreak,
                item.failureReason,
              );
              const abnormal =
                item.enabled && isAbnormalStatus(item.effectiveStatus);
              const showLatency =
                item.enabled &&
                (item.effectiveStatus === "healthy" ||
                  item.effectiveStatus === "recovering") &&
                item.estimatedLatencyMs > 0;
              return (
                <Card
                  key={`${item.businessType}-${item.businessId}`}
                  className={`border ${
                    abnormal
                      ? "border-danger-300 bg-danger-50/20 dark:border-danger-800/50 dark:bg-danger-900/10"
                      : "border-divider"
                  }`}
                >
                  <CardBody className="p-3.5">
                    <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto] md:items-center">
                      <div className="min-w-0 space-y-1.5">
                        <div className="flex flex-wrap items-center gap-2">
                          <Chip
                            color={display.color}
                            size="sm"
                            variant="flat"
                          >
                            {display.text}
                          </Chip>
                          <Chip color="primary" size="sm" variant="bordered">
                            {subTypeLabel[item.subType]}
                          </Chip>
                          <span className="font-semibold text-sm text-foreground break-words">
                            {item.name}
                          </span>
                          {item.groupName ? (
                            <span className="text-xs text-default-400">
                              [{item.groupName}]
                            </span>
                          ) : null}
                          {item.limitPaused ? (
                            <Chip color="warning" size="sm" variant="flat">
                              流量超限暂停
                            </Chip>
                          ) : null}
                          {showLatency ? (
                            <span
                              className={`text-xs font-semibold ${getLatencyToneClass(item.estimatedLatencyMs)}`}
                            >
                              约 {item.estimatedLatencyMs.toFixed(1)} ms
                            </span>
                          ) : null}
                        </div>

                        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-default-600 font-mono">
                          <span>
                            {item.entryNodeName || "前置"}
                            {item.entryAddress ? ` (${item.entryAddress})` : ""}
                          </span>
                          {item.ixNodeName ? (
                            <>
                              <span className="text-default-400">→</span>
                              <span>
                                {item.ixNodeName}
                                {item.ixPort ? `:${item.ixPort}` : ""}
                              </span>
                            </>
                          ) : null}
                          <span className="text-default-400">→</span>
                          <span className="break-all">
                            {item.targetAddress || "-"}
                          </span>
                        </div>

                        {abnormal && (item.failureLabel || item.failureReason) ? (
                          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-danger">
                            <span className="inline-flex items-center gap-1 font-medium">
                              <AlertTriangle className="h-3.5 w-3.5" />
                              {item.failureLabel || "链路异常"}
                            </span>
                            {item.failureReason ? (
                              <span className="break-words">
                                {item.failureReason}
                              </span>
                            ) : null}
                            {item.activeIncidentStartedTime ? (
                              <span className="text-default-500">
                                故障起于{" "}
                                {new Date(
                                  item.activeIncidentStartedTime,
                                ).toLocaleString()}
                              </span>
                            ) : null}
                          </div>
                        ) : null}

                        <div className="flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-default-400">
                          <span>
                            协议：
                            {item.protocol
                              .trim()
                              .toLowerCase()
                              .replace(/_/g, "+")
                              .toUpperCase()}
                          </span>
                          <span>
                            最近探测：
                            {item.checkedTime > 0
                              ? new Date(item.checkedTime).toLocaleString()
                              : "尚未探测"}
                          </span>
                        </div>
                      </div>

                      <div className="flex items-center gap-2 md:justify-end">
                        <Button
                          color={abnormal ? "danger" : "primary"}
                          isDisabled={!item.enabled}
                          size="sm"
                          startContent={<Activity className="h-3.5 w-3.5" />}
                          variant="flat"
                          onPress={() =>
                            setDiagTarget({
                              businessType: item.businessType,
                              subType: item.subType,
                              businessId: item.businessId,
                              businessName: item.name,
                            })
                          }
                        >
                          手动探测
                        </Button>
                      </div>
                    </div>
                  </CardBody>
                </Card>
              );
            })
          )}
        </div>
      )}

      <BusinessDiagnosisModal
        target={diagTarget}
        onClose={() => setDiagTarget(null)}
      />
    </AnimatedPage>
  );
}

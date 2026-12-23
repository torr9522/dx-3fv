import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import toast from "react-hot-toast";
import { ArrowLeftRight, Gauge, Play, Square, Wrench, AlertTriangle } from "lucide-react";

import { Button } from "@/shadcn-bridge/heroui/button";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import {
  dismissSpeedtest,
  getNodeList,
  getSpeedtestStatus,
  setNodeSpeedtestPort,
  startSpeedtest,
  stopSpeedtest,
  type SpeedtestPoint,
  type SpeedtestTask,
} from "@/api";
import { useNodeRealtime } from "@/pages/node/use-node-realtime";

export interface ManagedHostLite {
  id: number;
  name: string;
  role?: string;
  serverIp: string;
  egressIp?: string;
  status: number;
  isRemote?: number;
  speedtestPort?: number;
  speedtestBusy?: boolean;
}

const DURATIONS = [3, 5, 10, 15];

function formatBytesDual(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 MiB (0 MB)";
  const mib = bytes / (1024 * 1024);
  const mb = bytes / 1_000_000;
  return `${mib.toFixed(2)} MiB (${mb.toFixed(2)} MB)`;
}

function formatRateBps(bps: number): string {
  if (!Number.isFinite(bps) || bps <= 0) return "0 B/s";
  const units = ["B/s", "KB/s", "MB/s", "GB/s"];
  let v = bps;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(1)} ${units[i]}`;
}

function roleLabel(role?: string): string {
  if (role === "entry") return "广州前置";
  if (role === "ix") return "IX 中转";
  if (role === "landing") return "落地主机";
  return "未设置角色";
}

function SpeedCurveSvg({
  forwardPoints,
  reversePoints,
  forwardLabel,
  reverseLabel,
}: {
  forwardPoints: SpeedtestPoint[];
  reversePoints: SpeedtestPoint[];
  forwardLabel: string;
  reverseLabel: string;
}) {
  const maxY = Math.max(
    10,
    ...forwardPoints.map((p) => p.mbps),
    ...reversePoints.map((p) => p.mbps),
  );
  const w = 1000;
  const h = 175;
  const pad = 18;

  const toPath = (pts: SpeedtestPoint[]) => {
    if (pts.length === 0) return "";
    const maxX = Math.max(1000, ...pts.map((p) => p.elapsedMs));
    return pts
      .map((p, idx) => {
        const x = pad + ((p.elapsedMs / maxX) * (w - pad * 2));
        const y = h - pad - ((p.mbps / (maxY * 1.1)) * (h - pad * 2));
        return `${idx === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(" ");
  };

  const fwdPath = toPath(forwardPoints);
  const revPath = toPath(reversePoints);

  return (
    <div className="rounded-xl border border-divider bg-content1 p-3 space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="font-medium text-foreground">双向实时速率曲线（Mbps，不限速单流 TCP）</span>
        <div className="flex items-center gap-4">
          <span className="flex items-center gap-1.5 text-primary">
            <span className="inline-block w-2.5 h-2.5 rounded-full bg-primary" />
            {forwardLabel}
          </span>
          <span className="flex items-center gap-1.5 text-success">
            <span className="inline-block w-2.5 h-2.5 rounded-full bg-success" />
            {reverseLabel}
          </span>
        </div>
      </div>
      <svg className="w-full h-44 block" preserveAspectRatio="xMidYMid meet" viewBox={`0 0 ${w} ${h}`}>
        {[0.25, 0.5, 0.75, 1].map((r) => {
          const y = h - pad - r * (h - pad * 2);
          return (
            <g key={r}>
              <line
                stroke="currentColor"
                strokeDasharray="3 3"
                strokeOpacity={0.14}
                x1={pad}
                x2={w - pad}
                y1={y}
                y2={y}
              />
              <text
                fill="currentColor"
                fillOpacity={0.45}
                fontSize={10}
                x={pad + 2}
                y={y - 3}
              >
                {(maxY * 1.1 * r).toFixed(0)} Mbps
              </text>
            </g>
          );
        })}
        {fwdPath && (
          <path d={fwdPath} fill="none" stroke="#2563eb" strokeLinecap="round" strokeWidth={2.5} />
        )}
        {revPath && (
          <path d={revPath} fill="none" stroke="#10b981" strokeLinecap="round" strokeWidth={2.5} />
        )}
        {!fwdPath && !revPath && (
          <text
            fill="currentColor"
            fillOpacity={0.4}
            fontSize={12}
            textAnchor="middle"
            x={w / 2}
            y={h / 2}
          >
            点击「开始测速」后实时绘制双向速率曲线
          </text>
        )}
      </svg>
    </div>
  );
}

interface CenterProps {
  initialSourceNodeId?: number;
  initialTargetNodeId?: number;
  compact?: boolean;
}

export function SpeedtestCenter({
  initialSourceNodeId,
  initialTargetNodeId,
}: CenterProps) {
  const [hosts, setHosts] = useState<ManagedHostLite[]>([]);
  const [loadingHosts, setLoadingHosts] = useState(true);
  const [sourceId, setSourceId] = useState<number>(initialSourceNodeId || 0);
  const [targetId, setTargetId] = useState<number>(initialTargetNodeId || 0);
  const [durationSec, setDurationSec] = useState<number>(5);
  const [task, setTask] = useState<SpeedtestTask | null>(null);
  const [starting, setStarting] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [startError, setStartError] = useState<string>("");
  const [nowTick, setNowTick] = useState<number>(() => Date.now());
  const [allocatingPortFor, setAllocatingPortFor] = useState<number | null>(null);
  const [liveNet, setLiveNet] = useState<
    Record<number, { inSpeed: number; outSpeed: number; updatedAt: number }>
  >({});

  const activeTaskIdRef = useRef<string>("");
  const pollTimerRef = useRef<number | null>(null);

  const loadHosts = useCallback(async () => {
    setLoadingHosts(true);
    try {
      const res = await getNodeList();
      if (res.code === 0 && Array.isArray(res.data)) {
        const localHosts: ManagedHostLite[] = res.data
          .filter((n: any) => Number(n.isRemote ?? 0) === 0)
          .map((n: any) => ({
            id: Number(n.id),
            name: String(n.name || `主机#${n.id}`),
            role: String(n.role || ""),
            serverIp: String(n.serverIp || n.ip || ""),
            egressIp: String(n.egressIp || ""),
            status: Number(n.status ?? 0),
            isRemote: Number(n.isRemote ?? 0),
            speedtestPort: Number(n.speedtestPort ?? 0),
            speedtestBusy: Boolean(n.speedtestBusy),
          }));
        setHosts(localHosts);
        const defaultEntry = localHosts.find((h) => h.role === "entry") || localHosts[0];
        const chosenSourceId =
          initialSourceNodeId && localHosts.some((h) => h.id === initialSourceNodeId)
            ? initialSourceNodeId
            : (defaultEntry?.id || 0);
        const defaultOther =
          localHosts.find((h) => h.id !== chosenSourceId && h.status === 1) ||
          localHosts.find((h) => h.id !== chosenSourceId) ||
          null;
        setSourceId((prev) => {
          if (initialSourceNodeId && localHosts.some((h) => h.id === initialSourceNodeId)) {
            return initialSourceNodeId;
          }
          if (prev && localHosts.some((h) => h.id === prev)) return prev;
          return chosenSourceId;
        });
        setTargetId((prev) => {
          if (
            initialTargetNodeId &&
            initialTargetNodeId !== chosenSourceId &&
            localHosts.some((h) => h.id === initialTargetNodeId)
          ) {
            return initialTargetNodeId;
          }
          if (prev && prev !== chosenSourceId && localHosts.some((h) => h.id === prev)) {
            return prev;
          }
          return defaultOther?.id || 0;
        });
      }
    } finally {
      setLoadingHosts(false);
    }
  }, [initialSourceNodeId, initialTargetNodeId]);

  useEffect(() => {
    loadHosts();
  }, [loadHosts]);

  useEffect(() => {
    const t = window.setInterval(() => setNowTick(Date.now()), 1000);
    return () => window.clearInterval(t);
  }, []);

  // Reuse existing WS telemetry for pre-test host live bandwidth AND live online/offline status
  const handleWsMsg = useCallback((msg: any) => {
    const nid = Number(msg?.id ?? 0);
    if (!nid) return;
    if (msg?.type === "status") {
      const nextStatus = Number(msg?.data ?? 0) === 1 ? 1 : 0;
      setHosts((prev) =>
        prev.map((h) => (h.id === nid ? { ...h, status: nextStatus } : h)),
      );
      return;
    }
    if (msg?.type !== "metric") return;
    let raw = msg.data;
    if (typeof raw === "string") {
      try {
        raw = JSON.parse(raw);
      } catch {
        return;
      }
    }
    if (!raw || typeof raw !== "object") return;
    setLiveNet((prev) => ({
      ...prev,
      [nid]: {
        inSpeed: Number(raw.netInSpeed ?? raw.net_in_speed ?? 0),
        outSpeed: Number(raw.netOutSpeed ?? raw.net_out_speed ?? 0),
        updatedAt: Date.now(),
      },
    }));
  }, []);
  useNodeRealtime({ onMessage: handleWsMsg });

  // Cleanup active speedtest & clear memory when leaving SpeedtestCenter
  useEffect(() => {
    return () => {
      if (pollTimerRef.current) {
        window.clearInterval(pollTimerRef.current);
      }
      if (activeTaskIdRef.current) {
        void dismissSpeedtest(activeTaskIdRef.current);
        activeTaskIdRef.current = "";
      }
    };
  }, []);

  const srcHost = useMemo(() => hosts.find((h) => h.id === sourceId) || null, [hosts, sourceId]);
  const dstHost = useMemo(() => hosts.find((h) => h.id === targetId) || null, [hosts, targetId]);

  const isRunning =
    task !== null &&
    ["preparing", "connecting", "forward_running", "reverse_running"].includes(task.state);

  const stopPolling = () => {
    if (pollTimerRef.current) {
      window.clearInterval(pollTimerRef.current);
      pollTimerRef.current = null;
    }
  };

  const handleStart = async () => {
    if (!srcHost || !dstHost) {
      toast.error("请先选择两台自有受管主机");
      return;
    }
    if (srcHost.id === dstHost.id) {
      toast.error("发起主机与目标主机不能相同");
      return;
    }
    if (srcHost.status !== 1 || dstHost.status !== 1) {
      toast.error("参与测速的两台主机必须均在线");
      return;
    }
    if (!srcHost.speedtestPort && !dstHost.speedtestPort) {
      toast.error("请先为至少一台主机配置测速专用端口");
      return;
    }
    setStartError("");
    setStarting(true);
    stopPolling();
    try {
      const res = await startSpeedtest({
        sourceNodeId: srcHost.id,
        targetNodeId: dstHost.id,
        durationSec,
      });
      if (res.code !== 0 || !res.data) {
        const msg = res.msg || "启动测速失败，请检查主机控制通道与测速专用端口后重试";
        setStartError(msg);
        toast.error(msg);
        return;
      }
      const created = res.data;
      setTask(created);
      activeTaskIdRef.current = created.taskId;
      pollTimerRef.current = window.setInterval(async () => {
        try {
          const st = await getSpeedtestStatus(created.taskId);
          if (st.code === 0 && st.data) {
            setTask(st.data);
            if (["completed", "canceled", "failed", "timeout"].includes(st.data.state)) {
              stopPolling();
            }
          }
        } catch {
          // ignore transient poll hiccup
        }
      }, 450);
    } catch {
      const msg = "启动测速请求异常，请检查网络连接或刷新页面后重试";
      setStartError(msg);
      toast.error(msg);
    } finally {
      setStarting(false);
    }
  };

  const handleStop = async () => {
    if (!task) return;
    setStopping(true);
    try {
      const res = await stopSpeedtest(task.taskId);
      stopPolling();
      if (res.code === 0 && res.data) {
        setTask(res.data);
      }
      toast.success("已停止当前测速并释放临时监听");
    } finally {
      setStopping(false);
    }
  };

  const handleQuickAutoPort = async (host: ManagedHostLite) => {
    setAllocatingPortFor(host.id);
    try {
      const res = await setNodeSpeedtestPort({ nodeId: host.id, mode: "auto" });
      if (res.code === 0) {
        toast.success(`已为「${host.name}」自动分配测速专用端口：${res.data?.speedtestPort}`);
        await loadHosts();
      } else {
        toast.error(res.msg || "自动分配测速端口失败");
      }
    } finally {
      setAllocatingPortFor(null);
    }
  };

  const handleSwap = () => {
    if (isRunning) return;
    setSourceId(targetId);
    setTargetId(sourceId);
  };

  const activeMbps = useMemo(() => {
    if (!task) return 0;
    if (task.state === "forward_running") return task.forward.currentMbps || 0;
    if (task.state === "reverse_running") return task.reverse.currentMbps || 0;
    if (task.state === "completed") return task.forward.avgMbps || 0;
    return 0;
  }, [task]);

  const stateLabel = (s?: string) => {
    switch (s) {
      case "preparing": return "准备临时监听中";
      case "connecting": return "正在建立 TCP 连接";
      case "forward_running": return `正在测速：${task?.forward.label || ""}`;
      case "reverse_running": return `正在测速：${task?.reverse.label || ""}`;
      case "completed": return "双向测速完成";
      case "canceled": return "已手动停止";
      case "timeout": return "超时已自动清理";
      case "failed": return "测速失败";
      default: return "就绪";
    }
  };

  if (loadingHosts) {
    return <div className="py-12 text-center text-sm text-default-500">正在加载受管主机列表...</div>;
  }

  if (hosts.length < 2) {
    return (
      <div className="rounded-xl border border-divider bg-content1 p-8 text-center space-y-2">
        <Gauge className="h-8 w-8 text-default-400 mx-auto" />
        <div className="text-base font-medium text-foreground">需要至少 2 台自有受管主机才能互测</div>
        <div className="text-xs text-default-500">
          当前已登记 {hosts.length} 台自有主机。请在「主机管理」添加并上线第二台主机后再使用测速中心。
        </div>
      </div>
    );
  }

  const fwdLabel = task?.forward.label || `${srcHost?.name || "发起主机"} → ${dstHost?.name || "目标主机"}`;
  const revLabel = task?.reverse.label || `${dstHost?.name || "目标主机"} → ${srcHost?.name || "发起主机"}`;

  return (
    <div className="space-y-4">
      {/* Scope & impact notice */}
      <div className="rounded-xl border border-primary-200/70 bg-primary-50/50 dark:bg-primary-950/20 px-4 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="text-primary-700 dark:text-primary-300 font-medium">
          仅测试所选两台受管主机之间的网络速度，不包含其它业务链路。原生单连接 TCP 双向不限速，不保存历史记录，关闭即清空。
        </span>
        {isRunning && (
          <Chip color="warning" size="sm" variant="flat">
            <span className="inline-flex items-center gap-1"><AlertTriangle className="h-3.5 w-3.5" />正在测速，当前网络质量可能受到影响。</span>
          </Chip>
        )}
      </div>

      {/* Host selector bar */}
      <div className="grid grid-cols-1 lg:grid-cols-[1fr_auto_1fr] gap-3 items-stretch">
        {[
          { title: "发起主机", host: srcHost, val: sourceId, setVal: setSourceId },
          null,
          { title: "目标主机", host: dstHost, val: targetId, setVal: setTargetId },
        ].map((slot, idx) =>
          slot === null ? (
            <div key="swap" className="flex items-center justify-center">
              <Button
                aria-label="交换主机"
                isDisabled={isRunning}
                isIconOnly
                size="sm"
                title="交换发起与目标主机"
                variant="flat"
                onPress={handleSwap}
              >
                <ArrowLeftRight className="h-4 w-4" />
              </Button>
            </div>
          ) : (
            <div key={idx} className="rounded-xl border border-divider bg-content1 p-3.5 space-y-2">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-medium text-default-500">{slot.title}</span>
                {slot.host && (
                  <div className="flex items-center gap-1.5">
                    <Chip color={slot.host.role === "ix" ? "secondary" : slot.host.role === "landing" ? "success" : "primary"} size="sm" variant="flat">
                      {roleLabel(slot.host.role)}
                    </Chip>
                    <Chip color={slot.host.status === 1 ? "success" : "danger"} size="sm" variant="flat">
                      {slot.host.status === 1 ? "在线" : "离线"}
                    </Chip>
                  </div>
                )}
              </div>
              <select
                className="w-full rounded-lg border border-divider bg-background px-3 py-2 text-sm text-foreground"
                disabled={isRunning}
                value={slot.val}
                onChange={(e) => slot.setVal(Number(e.target.value))}
              >
                {hosts.map((h) => (
                  <option key={h.id} value={h.id}>
                    {h.name} ({h.serverIp || "-"}) {h.status === 1 ? "" : "[离线]"}
                  </option>
                ))}
              </select>
              {slot.host && (
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-default-500">
                  <span className="font-mono">
                    地址：{slot.host.serverIp || "-"} · 测速端口：
                    {slot.host.speedtestPort && slot.host.speedtestPort > 0 ? (
                      <strong className="text-foreground">{slot.host.speedtestPort}</strong>
                    ) : (
                      <span className="text-warning">未配置</span>
                    )}
                  </span>
                  {(!slot.host.speedtestPort || slot.host.speedtestPort <= 0) && (
                    <Button
                      color="primary"
                      isLoading={allocatingPortFor === slot.host.id}
                      size="sm"
                      startContent={<Wrench className="h-3 w-3" />}
                      variant="light"
                      onPress={() => handleQuickAutoPort(slot.host!)}
                    >
                      自动分配
                    </Button>
                  )}
                </div>
              )}
              {slot.host && (
                <div className="text-[11px] text-default-400 font-mono">
                  当前实时网卡：↑ {formatRateBps(liveNet[slot.host.id]?.outSpeed || 0)} · ↓{" "}
                  {formatRateBps(liveNet[slot.host.id]?.inSpeed || 0)}
                  {liveNet[slot.host.id]?.updatedAt
                    ? (() => {
                        const sec = Math.max(1, Math.round((nowTick - liveNet[slot.host.id].updatedAt) / 1000));
                        const lagThreshold = slot.host.role === "landing" ? 45 : 15;
                        return sec > lagThreshold
                          ? `（心跳滞后 ${sec}s 前，通道可能波动）`
                          : `（心跳更新 ${sec}s 前）`;
                      })()
                    : "（等待心跳）"}
                </div>
              )}
            </div>
          ),
        )}
      </div>

      {/* Controls row: Duration + Start/Stop */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-divider bg-content1 p-3.5">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-default-500">每方向时长：</span>
          {DURATIONS.map((d) => (
            <Button
              key={d}
              color={durationSec === d ? "primary" : "default"}
              isDisabled={isRunning}
              size="sm"
              variant={durationSec === d ? "solid" : "flat"}
              onPress={() => setDurationSec(d)}
            >
              {d} 秒
            </Button>
          ))}
        </div>
        <div className="flex items-center gap-2">
          {!isRunning ? (
            <Button
              color="primary"
              isLoading={starting}
              size="sm"
              startContent={<Play className="h-4 w-4" />}
              onPress={handleStart}
            >
              开始测速
            </Button>
          ) : (
            <Button
              color="danger"
              isLoading={stopping}
              size="sm"
              startContent={<Square className="h-4 w-4" />}
              onPress={handleStop}
            >
              停止测速
            </Button>
          )}
        </div>
      </div>

      {/* Live Gauge + Bidirectional Result Cards */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div className="rounded-xl border border-divider bg-content1 p-4 flex flex-col items-center justify-center text-center gap-1">
          <span className="text-xs text-default-500">{stateLabel(task?.state)}</span>
          <div className="text-3xl font-bold font-mono text-primary">
            {activeMbps.toFixed(2)} <span className="text-sm font-normal text-default-500">Mbps</span>
          </div>
          {task?.connectMs ? (
            <span className="text-xs text-default-400 font-mono">
              TCP 建连：{task.connectMs.toFixed(1)} ms · 目标端口：{task.listenPort}
            </span>
          ) : (
            <span className="text-xs text-default-400">单连接双向真实接收端字节计速</span>
          )}
        </div>

        <div className="rounded-xl border border-primary-200/60 bg-content1 p-4 space-y-1.5">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-semibold text-primary">{fwdLabel}</span>
            <Chip color="primary" size="sm" variant="flat">
              正向
            </Chip>
          </div>
          <div className="text-2xl font-bold font-mono text-foreground">
            {(task?.forward.avgMbps || 0).toFixed(2)}{" "}
            <span className="text-xs font-normal text-default-500">Mbps 均值</span>
          </div>
          <div className="text-xs text-default-500 font-mono space-y-0.5">
            <div>峰值：{(task?.forward.peakMbps || 0).toFixed(2)} Mbps</div>
            <div>数据量：{formatBytesDual(task?.forward.bytes || 0)}</div>
            <div>耗时：{((task?.forward.durationMs || 0) / 1000).toFixed(2)} s</div>
          </div>
        </div>

        <div className="rounded-xl border border-success-200/60 bg-content1 p-4 space-y-1.5">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-semibold text-success">{revLabel}</span>
            <Chip color="success" size="sm" variant="flat">
              反向
            </Chip>
          </div>
          <div className="text-2xl font-bold font-mono text-foreground">
            {(task?.reverse.avgMbps || 0).toFixed(2)}{" "}
            <span className="text-xs font-normal text-default-500">Mbps 均值</span>
          </div>
          <div className="text-xs text-default-500 font-mono space-y-0.5">
            <div>峰值：{(task?.reverse.peakMbps || 0).toFixed(2)} Mbps</div>
            <div>数据量：{formatBytesDual(task?.reverse.bytes || 0)}</div>
            <div>耗时：{((task?.reverse.durationMs || 0) / 1000).toFixed(2)} s</div>
          </div>
        </div>
      </div>

      {(startError || task?.error) && (
        <div className="rounded-lg border border-danger-200 bg-danger-50/70 dark:bg-danger-950/30 px-3 py-2.5 text-xs text-danger flex flex-wrap items-center justify-between gap-2">
          <span>{startError || task?.error}</span>
          {startError && !isRunning && (
            <Button
              color="danger"
              size="sm"
              variant="flat"
              onPress={() => {
                setStartError("");
                void handleStart();
              }}
            >
              重试测速
            </Button>
          )}
        </div>
      )}

      <SpeedCurveSvg
        forwardLabel={fwdLabel}
        forwardPoints={task?.forward.points || []}
        reverseLabel={revLabel}
        reversePoints={task?.reverse.points || []}
      />
    </div>
  );
}

export function SpeedtestModal({
  isOpen,
  initialSourceNodeId,
  initialTargetNodeId,
  title,
  onClose,
}: {
  isOpen: boolean;
  initialSourceNodeId?: number;
  initialTargetNodeId?: number;
  title?: string;
  onClose: () => void;
}) {
  return (
    <Modal backdrop="blur" isOpen={isOpen} scrollBehavior="inside" size="4xl" onOpenChange={(open) => !open && onClose()}>
      <ModalContent>
        <ModalHeader className="flex items-center gap-2">
          <Gauge className="h-5 w-5 text-primary" />
          <span>{title || "主机双向 TCP 测速"}</span>
        </ModalHeader>
        <ModalBody>
          {isOpen && (
            <SpeedtestCenter
              compact
              initialSourceNodeId={initialSourceNodeId}
              initialTargetNodeId={initialTargetNodeId}
            />
          )}
        </ModalBody>
        <ModalFooter>
          <Button size="sm" variant="flat" onPress={onClose}>
            关闭并清空结果
          </Button>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}

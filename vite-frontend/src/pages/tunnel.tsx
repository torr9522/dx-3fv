import type {
  BatchOperationFailure,
  TunnelBatchDeletePreviewApiData,
  TunnelDeletePreviewApiData,
} from "@/api/types";

import { useState, useEffect, useMemo, useRef, useCallback } from "react";
import { useNavigate } from "react-router";
import toast from "react-hot-toast";
import {
  DndContext,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  type DragEndEvent,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { ArrowDown, ArrowUp } from "lucide-react";

import { SearchBar } from "@/components/search-bar";
import { AnimatedPage } from "@/components/animated-page";
import { BatchActionResultModal } from "@/components/batch-action-result-modal";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Input } from "@/shadcn-bridge/heroui/input";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import {
  Modal,
  ModalContent,
  ModalHeader,
  ModalBody,
  ModalFooter,
} from "@/shadcn-bridge/heroui/modal";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { Alert } from "@/shadcn-bridge/heroui/alert";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { Progress } from "@/shadcn-bridge/heroui/progress";
import { Radio, RadioGroup } from "@/shadcn-bridge/heroui/radio";
import {
  createTunnel,
  batchDeleteTunnelsWithForwards,
  getTunnelList,
  updateTunnel,
  deleteTunnelWithForwards,
  getNodeList,
  diagnoseTunnel,
  updateTunnelOrder,
  previewBatchTunnelDelete,
  previewTunnelDelete,
} from "@/api";
import { PageLoadingState } from "@/components/page-state";
import {
  buildDiagnosisFallbackResult,
  getDiagnosisQualityDisplay,
  type DiagnosisResult,
} from "@/pages/tunnel/diagnosis";
import { useTunnelRedeploy } from "@/pages/tunnel/use-tunnel-redeploy";
import {
  TunnelRedeployStatus,
  TunnelRedeploySummary,
} from "@/pages/tunnel/redeploy-progress";
import { diagnoseTunnelStream } from "@/api/diagnosis-stream";
import { LinkLatencyModal, type LinkLatencyItem } from "@/components/speedtest/LinkLatencyModal";
import { SpeedtestModal } from "@/components/speedtest/SpeedtestCenter";
import {
  createTunnelFormDefaults,
  FIXED_TUNNEL_STRATEGY,
  isLegacyMultiNodeTunnelPath,
  validateTunnelForm,
} from "@/pages/tunnel/form";
import { useLocalStorageState } from "@/hooks/use-local-storage-state";
import { saveOrder } from "@/utils/order-storage";
import { filterEntryNodes, filterIXNodes } from "@/utils/node-role";
import {
  buildBatchFailureMessage,
  extractBatchFailures,
  extractApiErrorMessage,
} from "@/api/error-message";

interface ChainTunnel {
  nodeId: number;
  port?: number; // IX 节点固定中转端口
  protocol?: string; // 'tls' | 'wss' | 'tcp' | 'mtls' | 'mwss' | 'mtcp' | 'kcp' - 转发链协议
  strategy?: string; // 'fifo' | 'round' | 'rand' | 'best' - 仅转发链/多出口需要
  chainType?: number; // 1: 入口, 2: 转发链, 3: 出口
  inx?: number; // 转发链序号
  connectIp?: string; // 连接IP（多IP节点指定连接地址）
}

interface BestExitStateItem {
  ownerNodeId: number;
  ownerNodeName: string;
  ownerRole: "entry" | "chain" | string;
  exitNodeId?: number;
  exitNodeName: string;
  updatedAt?: number;
  reason?: string;
}

interface BestExitState {
  enabled: boolean;
  summary: string;
  status: "applied" | "waiting" | string;
  updatedAt?: number;
  reason?: string;
  items: BestExitStateItem[];
}

interface Tunnel {
  id: number;
  inx?: number;
  name: string;
  type: number; // 1: 端口转发, 2: 隧道转发
  forwardMode?: "agent" | "nftables";
  inNodeId: ChainTunnel[]; // 入口节点列表
  outNodeId?: ChainTunnel[]; // 出口节点列表
  chainNodes?: ChainTunnel[][]; // 转发链节点列表，二维数组
  inIp: string;
  outIp?: string;
  protocol?: string;
  flow: number; // 1: 单向, 2: 双向
  trafficRatio: number;
  ipPreference?: string;
  probeTargetHost?: string;
  probeTargetPort?: number;
  bestExitState?: BestExitState;
  entryNodeName?: string;
  entryNodeStatus?: number;
  entryNodeIp?: string;
  ixNodeName?: string;
  ixNodeStatus?: number;
  ixConnectIp?: string;
  ixPort?: number;
  transportProtocol?: string;
  forwardCount?: number;
  groupCount?: number;
  groupNames?: string[];
  status: number;
  createdTime: string;
}

const DEFAULT_PROBE_TARGET_HOST = "";
const DEFAULT_PROBE_TARGET_PORT = 0;

const getTunnelDiagnosisTarget = (tunnel: Tunnel) => ({
  targetIp: tunnel.probeTargetHost || DEFAULT_PROBE_TARGET_HOST,
  targetPort: tunnel.probeTargetPort || DEFAULT_PROBE_TARGET_PORT,
});

interface NodePortUsageSummary {
  kind?: string;
  hasNatPool?: boolean;
  rangeStart?: number;
  rangeEnd?: number;
  total?: number;
  used?: number;
  available?: number;
  excluded?: number;
  speedtestPort?: number;
  displayRange?: string;
  availablePreview?: string;
  occupiedPreview?: string;
  sshPorts?: number[];
  natStatusNotice?: string;
}

interface Node {
  id: number;
  name: string;
  role?: string;
  port?: string;
  status: number; // 1: 在线, 0: 离线
  forwardMode?: "agent" | "nftables";
  forbidBusinessTls?: boolean;
  serverIp?: string;
  serverIpV4?: string;
  serverIpV6?: string;
  extraIPs?: string;
  speedtestPort?: number;
  portUsage?: NodePortUsageSummary;
  liveness?: { lastHeartbeat?: number; runtimeState?: string };
}

function buildIxPortDescription(node?: Node): string {
  if (!node) {
    return "留空将自动从 IX 节点可用端口分配；多个业务将共享此固定端口。";
  }
  const usage = node.portUsage;
  const stPort = usage?.speedtestPort || node.speedtestPort || 0;
  const parts: string[] = [];
  if (usage?.hasNatPool) {
    if (usage.natStatusNotice && (usage.available ?? 0) === 0) {
      return usage.natStatusNotice;
    }
    if (usage.displayRange) {
      parts.push(`可用映射范围：${usage.displayRange}`);
    }
    if (typeof usage.available === "number") {
      if (usage.availablePreview) {
        parts.push(`当前空闲（${usage.available} 个）：${usage.availablePreview}`);
      } else {
        parts.push(`当前空闲：${usage.available} 个`);
      }
    }
    if (usage.occupiedPreview) {
      parts.push(`已占用：${usage.occupiedPreview}`);
    }
    if (stPort > 0) {
      parts.push(`测速保留：${stPort}`);
    }
    if (usage.sshPorts && usage.sshPorts.length > 0) {
      parts.push(`SSH保留：${usage.sshPorts.join("、")}`);
    }
    return `${parts.join("；")}。留空将自动分配空闲映射端口，多个业务共享此固定端口。`;
  }
  const rangeText = usage?.displayRange || node.port || "";
  if (rangeText) {
    parts.push(`允许端口范围：${rangeText}`);
  }
  if (typeof usage?.available === "number") {
    parts.push(`当前空闲：${usage.available} 个`);
  }
  if (stPort > 0) {
    parts.push(`测速保留：${stPort}`);
  }
  if (parts.length > 0) {
    return `${parts.join("；")}。留空将自动分配并跳过已占用与保留端口。多个业务将共享此 IX 固定端口。`;
  }
  return "留空将自动从 IX 节点可用端口分配；多个业务将共享此固定端口。";
}

interface TunnelForm {
  id?: number;
  name: string;
  type: number;
  forwardMode?: "agent" | "nftables";
  inNodeId: ChainTunnel[];
  outNodeId?: ChainTunnel[];
  chainNodes?: ChainTunnel[][]; // 转发链节点列表，二维数组，外层是跳数，内层是该跳的节点
  flow: number;
  trafficRatio: number;
  inIp: string; // 入口IP
  ipPreference: string;
  probeTargetHost?: string;
  probeTargetPort?: number;
  status: number;
}

type TunnelForwardMode = NonNullable<TunnelForm["forwardMode"]>;

const getTunnelForwardMode = (
  inNodeId: ChainTunnel[],
  nodes: Node[],
): TunnelForwardMode =>
  inNodeId.some((item) => {
    const node = nodes.find((candidate) => candidate.id === item.nodeId);

    return node?.forwardMode === "nftables";
  })
    ? "nftables"
    : "agent";

const createTypedTunnelFormDefaults = (): TunnelForm =>
  createTunnelFormDefaults() as TunnelForm;

interface BatchProgressState {
  active: boolean;
  label: string;
  percent: number;
}

interface BatchResultModalState {
  failures: BatchOperationFailure[];
  open: boolean;
  summary: string;
  title: string;
}

type TunnelDeleteAction = "replace" | "delete_forwards";

const EMPTY_BATCH_RESULT_MODAL_STATE: BatchResultModalState = {
  failures: [],
  open: false,
  summary: "",
  title: "",
};

const DEFAULT_TUNNEL_DELETE_ACTION: TunnelDeleteAction = "replace";

const TUNNEL_ORDER_KEY = "tunnel-order";

const isObjectRecord = (value: unknown): value is Record<string, unknown> =>
  !!value && typeof value === "object" && !Array.isArray(value);

const toSafeString = (value: unknown): string => {
  if (typeof value === "string") return value;
  if (typeof value === "number" && Number.isFinite(value)) return String(value);

  return "";
};

const toSafeNumber = (value: unknown): number | undefined => {
  if (typeof value === "number" && Number.isFinite(value)) return value;
  if (typeof value !== "string" || !value.trim()) return undefined;

  const parsed = Number(value);

  return Number.isFinite(parsed) ? parsed : undefined;
};

const normalizeBestExitStateItem = (
  value: unknown,
): BestExitStateItem | undefined => {
  if (!isObjectRecord(value)) return undefined;

  const ownerNodeId = toSafeNumber(value.ownerNodeId);

  if (ownerNodeId === undefined) return undefined;

  const exitNodeId = toSafeNumber(value.exitNodeId);
  const updatedAt = toSafeNumber(value.updatedAt);
  const reason = toSafeString(value.reason);

  return {
    ownerNodeId,
    ownerNodeName: toSafeString(value.ownerNodeName),
    ownerRole: toSafeString(value.ownerRole),
    ...(exitNodeId !== undefined ? { exitNodeId } : {}),
    exitNodeName: toSafeString(value.exitNodeName),
    ...(updatedAt !== undefined ? { updatedAt } : {}),
    ...(reason ? { reason } : {}),
  };
};

const normalizeBestExitState = (value: unknown): BestExitState | undefined => {
  if (!isObjectRecord(value) || value.enabled !== true) return undefined;

  const updatedAt = toSafeNumber(value.updatedAt);
  const reason = toSafeString(value.reason);
  const items = Array.isArray(value.items)
    ? value.items.flatMap((item) => {
        const normalized = normalizeBestExitStateItem(item);

        return normalized ? [normalized] : [];
      })
    : [];

  return {
    enabled: true,
    summary: toSafeString(value.summary),
    status: toSafeString(value.status),
    ...(updatedAt !== undefined ? { updatedAt } : {}),
    ...(reason ? { reason } : {}),
    items,
  };
};

const bestExitOwnerRoleText = (role?: string) => {
  if (role === "chain") return "中转";

  return "入口";
};

const bestExitDetailTitle = (state?: BestExitState) => {
  if (!state?.items?.length) return undefined;

  return state.items
    .map(
      (item) =>
        `${bestExitOwnerRoleText(item.ownerRole)} ${item.ownerNodeName || item.ownerNodeId} -> ${item.exitNodeName || "等待探测"}`,
    )
    .join("\n");
};

const _renderBestExitStateLegacy = (state?: BestExitState) => {
  if (!state?.enabled) return null;

  const isWaiting = state.status === "waiting";
  const summaryText = state.summary || "等待探测";
  const displaySummary =
    isWaiting && !summaryText.includes("等待")
      ? `等待探测 · ${summaryText}`
      : summaryText;
  const className = isWaiting
    ? "border-warning-200/70 bg-warning-50/50 text-warning-700 dark:border-warning-300/20 dark:bg-warning-900/20 dark:text-warning-300"
    : "border-success-200/60 bg-success-50/40 text-success-700 dark:border-success-300/20 dark:bg-success-900/20 dark:text-success-300";

  return (
    <span
      className={`inline-flex max-w-full items-center rounded border px-1.5 py-0.5 text-[11px] leading-4 ${className}`}
      title={bestExitDetailTitle(state)}
    >
      <span className="min-w-0 truncate">最优出口：{displaySummary}</span>
    </span>
  );
};

void _renderBestExitStateLegacy;

const mapTunnelApiItems = (items: any[]): Tunnel[] => {
  return (items || []).map((tunnel) => {
    const { bestExitState: rawBestExitState, ...tunnelFields } = tunnel;
    const bestExitState = normalizeBestExitState(rawBestExitState);

    return {
      ...tunnelFields,
      ...(bestExitState ? { bestExitState } : {}),
      inx: tunnel.inx ?? 0,
      inNodeId: Array.isArray(tunnel.inNodeId) ? tunnel.inNodeId : [],
      outNodeId: Array.isArray(tunnel.outNodeId) ? tunnel.outNodeId : [],
      chainNodes: Array.isArray(tunnel.chainNodes) ? tunnel.chainNodes : [],
      inIp: tunnel.inIp || "",
      flow: tunnel.flow ?? 1,
      trafficRatio: tunnel.trafficRatio ?? 1,
      status: typeof tunnel.status === "number" ? tunnel.status : 0,
      createdTime: tunnel.createdTime || "",
    };
  });
};

export default function TunnelPage() {
  const navigate = useNavigate();
  const [loading, setLoading] = useState(true);
  const [tunnels, setTunnels] = useState<Tunnel[]>([]);
  const [tunnelOrder, setTunnelOrder] = useState<number[]>([]);
  const [nodes, setNodes] = useState<Node[]>([]);
  const [searchKeyword, setSearchKeyword] = useLocalStorageState(
    "tunnel-search-keyword",
    "",
  );
  const [isSearchVisible, setIsSearchVisible] = useState(false);
  // DX3FV-0189: 个人模式隧道管理统一采用清晰单行列表视图（避免多列窄卡片截断 IP:Port）
  const [viewMode] = useState<"vertical">("vertical");

  // 模态框状态
  const [modalOpen, setModalOpen] = useState(false);
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [diagnosisModalOpen, setDiagnosisModalOpen] = useState(false);
  const [speedtestPair, setSpeedtestPair] = useState<{ src?: number; dst?: number; name: string } | null>(null);
  const [latencyModalOpen, setLatencyModalOpen] = useState(false);
  const [latencyLoading, setLatencyLoading] = useState(false);
  const [latencyResults, setLatencyResults] = useState<LinkLatencyItem[]>([]);
  const [latencyNote, setLatencyNote] = useState("");
  const [latencyError, setLatencyError] = useState("");
  const [latencyTunnel, setLatencyTunnel] = useState<Tunnel | null>(null);

  const handleOpenLatencyTest = async (tunnel: Tunnel) => {
    setLatencyTunnel(tunnel);
    setLatencyModalOpen(true);
    setLatencyLoading(true);
    setLatencyResults([]);
    setLatencyError("");
    setLatencyNote("当前结果为TCP连接耗时，不包含代理协议认证及海外落地响应时间。");
    try {
      const res = await diagnoseTunnel(tunnel.id);
      if (res.code === 0 && res.data) {
        const list = Array.isArray(res.data.results) ? res.data.results : [];
        setLatencyResults(list);
        if (typeof (res.data as any).latencyNote === "string" && (res.data as any).latencyNote) {
          setLatencyNote((res.data as any).latencyNote);
        }
      } else {
        setLatencyError(res.msg || "延迟测试失败");
      }
    } catch {
      setLatencyError("请求延迟测试失败，请稍后重试");
    } finally {
      setLatencyLoading(false);
    }
  };
  const [isEdit, setIsEdit] = useState(false);
  const [editingTunnelDeps, setEditingTunnelDeps] = useState<{
    groupCount: number;
    forwardCount: number;
  }>({ groupCount: 0, forwardCount: 0 });
  const [ixPortInput, setIxPortInput] = useState<string>("");
  const tunnelTransportFallback = "tcp";
  const [submitLoading, setSubmitLoading] = useState(false);
  const [deleteLoading, setDeleteLoading] = useState(false);
  const [deletePreviewLoading, setDeletePreviewLoading] = useState(false);
  const [diagnosisLoading, setDiagnosisLoading] = useState(false);
  const [tunnelToDelete, setTunnelToDelete] = useState<Tunnel | null>(null);
  const [tunnelDeletePreview, setTunnelDeletePreview] =
    useState<TunnelDeletePreviewApiData | null>(null);
  const [deleteAction, setDeleteAction] = useState<TunnelDeleteAction>(
    DEFAULT_TUNNEL_DELETE_ACTION,
  );
  const [deleteTargetTunnelId, setDeleteTargetTunnelId] = useState<
    number | null
  >(null);
  const [currentDiagnosisTunnel, setCurrentDiagnosisTunnel] =
    useState<Tunnel | null>(null);
  const [diagnosisResult, setDiagnosisResult] =
    useState<DiagnosisResult | null>(null);
  const [diagnosisProgress, setDiagnosisProgress] = useState({
    total: 0,
    completed: 0,
    success: 0,
    failed: 0,
    timedOut: false,
  });
  const diagnosisAbortRef = useRef<AbortController | null>(null);

  const entryRoleNodes = useMemo(() => filterEntryNodes(nodes), [nodes]);
  const ixRoleNodes = useMemo(() => filterIXNodes(nodes), [nodes]);

  const getNodeIPv4Options = (nodeId: number): string[] => {
    const node = nodes.find((item) => item.id === nodeId);
    if (!node) return [];
    const values: string[] = [];
    const pushIPv4 = (value?: string) => {
      const trimmed = (value || "").trim();
      if (trimmed && !trimmed.includes(":")) {
        values.push(trimmed);
      }
    };
    pushIPv4(node.serverIpV4);
    pushIPv4(node.serverIp);
    (node.extraIPs || "")
      .split(",")
      .map((v) => v.trim())
      .forEach((v) => pushIPv4(v));
    return Array.from(new Set(values));
  };

  const getDefaultIXConnectIP = (nodeId: number): string => {
    const ipv4s = getNodeIPv4Options(nodeId);
    return ipv4s[0] || "";
  };

  const getNodeIpOptions = (nodeId: number): string[] => {
    const node = nodes.find((item) => item.id === nodeId);

    if (!node) {
      return [];
    }

    const values: string[] = [];
    const push = (value?: string) => {
      const trimmed = (value || "").trim();

      if (trimmed) {
        values.push(trimmed);
      }
    };

    push(node.serverIpV4);
    push(node.serverIpV6);
    push(node.serverIp);

    (node.extraIPs || "")
      .split(",")
      .map((v) => v.trim())
      .filter((v) => v)
      .forEach((v) => values.push(v));

    return Array.from(new Set(values));
  };

  const getCommonIpOptions = (nodeIds: number[]): string[] => {
    if (nodeIds.length === 0) {
      return [];
    }

    const optionSets = nodeIds.map(
      (nodeId) => new Set(getNodeIpOptions(nodeId)),
    );
    const base = optionSets[0];

    return Array.from(base).filter((ip) =>
      optionSets.every((set) => set.has(ip)),
    );
  };

  // 表单状态
  const [form, setForm] = useState<TunnelForm>(createTypedTunnelFormDefaults());

  // 表单验证错误
  const [errors, setErrors] = useState<{ [key: string]: string }>({});

  // 批量操作相关状态
  const [selectMode, setSelectMode] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [batchDeleteModalOpen, setBatchDeleteModalOpen] = useState(false);
  const [batchDeletePreviewLoading, setBatchDeletePreviewLoading] =
    useState(false);
  const [batchDeletePreview, setBatchDeletePreview] =
    useState<TunnelBatchDeletePreviewApiData | null>(null);
  const [batchDeleteAction, setBatchDeleteAction] =
    useState<TunnelDeleteAction>(DEFAULT_TUNNEL_DELETE_ACTION);
  const [batchDeleteTargetTunnelId, setBatchDeleteTargetTunnelId] = useState<
    number | null
  >(null);
  const [batchLoading, setBatchLoading] = useState(false);
  const redeploy = useTunnelRedeploy();
  const [batchProgress, setBatchProgress] = useState<BatchProgressState>({
    active: false,
    label: "",
    percent: 0,
  });
  const [batchResultModal, setBatchResultModal] =
    useState<BatchResultModalState>(EMPTY_BATCH_RESULT_MODAL_STATE);

  useEffect(() => {
    return () => {
      diagnosisAbortRef.current?.abort();
      diagnosisAbortRef.current = null;
    };
  }, []);

  const applyTunnelList = useCallback((items: Tunnel[]) => {
    setTunnels(items);
    const dbOrder = [...items]
      .sort((a, b) => (a.inx ?? 0) - (b.inx ?? 0) || a.id - b.id)
      .map((tunnel) => tunnel.id);

    setTunnelOrder(dbOrder);
    saveOrder(TUNNEL_ORDER_KEY, dbOrder);
  }, []);

  const refreshTunnelList = useCallback(
    async (withLoading = true) => {
      if (withLoading) {
        setLoading(true);
      }

      try {
        const tunnelsRes = await getTunnelList();

        if (tunnelsRes.code === 0) {
          applyTunnelList(mapTunnelApiItems(tunnelsRes.data || []));
        } else {
          toast.error(tunnelsRes.msg || "获取隧道列表失败");
        }
      } catch {
        toast.error("获取隧道列表失败");
      } finally {
        if (withLoading) {
          setLoading(false);
        }
      }
    },
    [applyTunnelList],
  );

  const refreshNodes = useCallback(async () => {
    try {
      const nodesRes = await getNodeList();

      if (nodesRes.code === 0) {
        setNodes((nodesRes.data || []).filter((n: any) => n.role !== "landing"));
      }
    } catch {}
  }, []);

  // 加载所有数据
  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      await Promise.all([refreshTunnelList(false), refreshNodes()]);
    } catch {
      toast.error("加载数据失败");
    } finally {
      setLoading(false);
    }
  }, [refreshNodes, refreshTunnelList]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const resetDeleteState = useCallback(() => {
    setDeleteLoading(false);
    setDeletePreviewLoading(false);
    setTunnelToDelete(null);
    setTunnelDeletePreview(null);
    setDeleteAction(DEFAULT_TUNNEL_DELETE_ACTION);
    setDeleteTargetTunnelId(null);
  }, []);

  const handleDeleteModalOpenChange = useCallback(
    (open: boolean) => {
      setDeleteModalOpen(open);
      if (!open) {
        resetDeleteState();
      }
    },
    [resetDeleteState],
  );

  const resetBatchDeleteState = useCallback(() => {
    setBatchDeletePreviewLoading(false);
    setBatchDeletePreview(null);
    setBatchDeleteAction(DEFAULT_TUNNEL_DELETE_ACTION);
    setBatchDeleteTargetTunnelId(null);
  }, []);

  const handleBatchDeleteModalOpenChange = useCallback(
    (open: boolean) => {
      setBatchDeleteModalOpen(open);
      if (!open) {
        resetBatchDeleteState();
      }
    },
    [resetBatchDeleteState],
  );

  // 表单验证
  const TLS_TRANSPORT_PROTOCOLS = ["tls", "wss", "mtls", "mwss"];

  const getSelectedTLSRestrictedNodeNames = (): string[] => {
    const ids = new Set<number>();

    (form.inNodeId || []).forEach((n) => {
      if (n.nodeId > 0) ids.add(n.nodeId);
    });
    (form.chainNodes || []).forEach((group) => {
      group.forEach((n) => {
        if (n.nodeId > 0) ids.add(n.nodeId);
      });
    });
    (form.outNodeId || []).forEach((n) => {
      if (n.nodeId > 0) ids.add(n.nodeId);
    });

    return nodes
      .filter((n) => ids.has(n.id) && n.forbidBusinessTls)
      .map((n) => n.name);
  };

  const hasSelectedTLSTransport = (): boolean => {
    const isTls = (p?: string) =>
      TLS_TRANSPORT_PROTOCOLS.includes((p || "").trim().toLowerCase());

    return (
      (form.inNodeId || []).some((n) => isTls(n.protocol)) ||
      (form.chainNodes || []).some((group) =>
        group.some((n) => isTls(n.protocol)),
      ) ||
      (form.outNodeId || []).some((n) => isTls(n.protocol))
    );
  };

  const tlsRestrictedNodeNames = getSelectedTLSRestrictedNodeNames();
  const tlsTransportSelected = hasSelectedTLSTransport();

  const validateForm = (): boolean => {
    const newErrors = validateTunnelForm(
      {
        ...form,
        forwardMode: getTunnelForwardMode(form.inNodeId, nodes),
      },
      nodes,
      isEdit,
    );

    if (
      form.type === 2 &&
      tlsRestrictedNodeNames.length > 0 &&
      tlsTransportSelected
    ) {
      newErrors.protocol = `节点 ${tlsRestrictedNodeNames.join("、")} 已禁止使用 TLS 类业务转发协议，请改用 TCP 等非 TLS 协议`;
    }

    if (form.type === 2) {
      const selectedIxId = form.outNodeId?.[0]?.nodeId;
      const selectedIx = nodes.find((n) => n.id === selectedIxId);
      const stPort = selectedIx?.portUsage?.speedtestPort || selectedIx?.speedtestPort || 0;
      if (ixPortInput.trim() !== "") {
        const parsedPort = Number(ixPortInput.trim());
        if (!Number.isInteger(parsedPort) || parsedPort < 1 || parsedPort > 65535) {
          newErrors.ixPort = "IX 固定端口必须是 1-65535 之间的整数";
        } else if (stPort > 0 && parsedPort === stPort && !isEdit) {
          newErrors.ixPort = `端口 ${parsedPort} 已被当前主机设为测速专用端口，请选择其他端口`;
        } else if (selectedIx?.portUsage?.sshPorts?.includes(parsedPort) && !isEdit) {
          newErrors.ixPort = `端口 ${parsedPort} 为当前主机 SSH 管理保留端口，不可用作隧道端口`;
        }
      } else if (!isEdit && selectedIx?.portUsage?.hasNatPool && (selectedIx.portUsage.available ?? 0) === 0) {
        newErrors.ixPort = selectedIx.portUsage.natStatusNotice || "当前 IX 没有符合条件的可用映射端口";
      }
    }

    setErrors(newErrors);

    return Object.keys(newErrors).length === 0;
  };

  // 新增隧道
  const handleAdd = () => {
    setIsEdit(false);
    setEditingTunnelDeps({ groupCount: 0, forwardCount: 0 });
    setIxPortInput("");
    setForm(createTypedTunnelFormDefaults());
    setErrors({});
    setModalOpen(true);
  };

  // 编辑隧道 - 只能修改部分字段
  const handleEdit = (tunnel: Tunnel) => {
    setIsEdit(true);
    setEditingTunnelDeps({
      groupCount: tunnel.groupCount ?? 0,
      forwardCount: tunnel.forwardCount ?? 0,
    });
    const existingIxPort = tunnel.ixPort || tunnel.outNodeId?.[0]?.port || 0;
    setIxPortInput(existingIxPort > 0 ? String(existingIxPort) : "");

    // 直接使用列表数据，getAllTunnels 已经包含完整的节点信息
    setForm({
      id: tunnel.id,
      name: tunnel.name,
      type: tunnel.type,
      forwardMode: tunnel.forwardMode === "nftables" ? "nftables" : "agent",
      inNodeId: tunnel.inNodeId || [],
      outNodeId: tunnel.outNodeId || [],
      chainNodes: tunnel.chainNodes || [],
      flow: tunnel.flow,
      trafficRatio: tunnel.trafficRatio,
      inIp: tunnel.inIp
        ? tunnel.inIp
            .split(",")
            .map((ip: string) => ip.trim())
            .join("\n")
        : "",
      ipPreference: tunnel.ipPreference || "",
      probeTargetHost: tunnel.probeTargetHost || "",
      probeTargetPort: tunnel.probeTargetPort || 0,
      status: tunnel.status,
    });
    setErrors({});
    setModalOpen(true);
  };

  // 删除隧道
  const handleDelete = async (tunnel: Tunnel) => {
    setTunnelToDelete(tunnel);
    setDeleteModalOpen(true);

    setDeletePreviewLoading(true);
    setTunnelDeletePreview(null);
    setDeleteAction(DEFAULT_TUNNEL_DELETE_ACTION);
    setDeleteTargetTunnelId(null);

    try {
      const response = await previewTunnelDelete(tunnel.id);

      if (response.code !== 0 || !response.data) {
        toast.error(response.msg || "获取删除依赖失败");
        setDeleteModalOpen(false);
        resetDeleteState();

        return;
      }

      setTunnelDeletePreview(response.data);
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "获取删除依赖失败"));
      setDeleteModalOpen(false);
      resetDeleteState();
    } finally {
      setDeletePreviewLoading(false);
    }
  };

  const confirmDelete = async () => {
    if (!tunnelToDelete) return;

    const forwardCount = tunnelDeletePreview?.forwardCount ?? 0;
    const action: TunnelDeleteAction =
      forwardCount > 0 ? deleteAction : "delete_forwards";

    if (
      action === "replace" &&
      forwardCount > 0 &&
      (!deleteTargetTunnelId ||
        !deleteReplacementTunnels.some(
          (tunnel) => tunnel.id === deleteTargetTunnelId,
        ))
    ) {
      toast.error("请选择替换规则的目标隧道");

      return;
    }

    setDeleteLoading(true);
    try {
      const response = await deleteTunnelWithForwards({
        id: tunnelToDelete.id,
        action,
        targetTunnelId:
          action === "replace"
            ? (deleteTargetTunnelId ?? undefined)
            : undefined,
      });

      if (response.code === 0) {
        const deleteResult = (response.data || null) as {
          warnings?: string[];
        } | null;

        if ((deleteResult?.warnings?.length ?? 0) > 0) {
          toast.success(
            `删除成功，另有 ${deleteResult?.warnings?.length ?? 0} 条节点清理提示`,
          );
        } else {
          toast.success("删除成功");
        }
        setDeleteModalOpen(false);
        setTunnels((prev) =>
          prev.filter((tunnel) => tunnel.id !== tunnelToDelete.id),
        );
        setTunnelOrder((prev) => {
          const next = prev.filter((id) => id !== tunnelToDelete.id);

          saveOrder(TUNNEL_ORDER_KEY, next);

          return next;
        });
        setSelectedIds((prev) => {
          const next = new Set(prev);

          next.delete(tunnelToDelete.id);

          return next;
        });
        resetDeleteState();
      } else if (
        response.data &&
        typeof response.data === "object" &&
        Number((response.data as { failCount?: number }).failCount ?? 0) > 0
      ) {
        const result = response.data as {
          failCount?: number;
          successCount?: number;
        };
        const failures = extractBatchFailures(response.data);

        if (failures.length > 0) {
          setBatchResultModal({
            failures,
            open: true,
            summary: `成功 ${Number(result.successCount ?? 0)} 项，失败 ${Number(result.failCount ?? failures.length)} 项`,
            title: "规则处理失败",
          });
        }
        toast.error(response.msg || "删除失败");
      } else {
        toast.error(response.msg || "删除失败");
      }
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "删除失败"));
    } finally {
      setDeleteLoading(false);
    }
  };

  // 隧道类型改变时的处理
  const handleTypeChange = (type: number) => {
    setForm((prev) => ({
      ...prev,
      type,
      outNodeId: type === 1 ? [] : prev.outNodeId,
      chainNodes: type === 1 ? [] : prev.chainNodes,
    }));
  };

  // 删除转发链中的某一跳（删除整个分组）
  const removeChainNode = (groupIndex: number) => {
    setForm((prev) => ({
      ...prev,
      chainNodes: (prev.chainNodes || []).filter(
        (_, index) => index !== groupIndex,
      ),
    }));
  };

  const toSelectedNodeIds = (keys: Iterable<unknown>): number[] => {
    return Array.from(keys)
      .map((key) => Number.parseInt(String(key), 10))
      .filter((nodeId) => Number.isFinite(nodeId));
  };

  // 更新某一跳的所有节点的协议
  const updateChainProtocol = (groupIndex: number, protocol: string) => {
    setForm((prev) => {
      const chainNodes = [...(prev.chainNodes || [])];

      chainNodes[groupIndex] = (chainNodes[groupIndex] || []).map((node) => ({
        ...node,
        protocol,
      }));

      return { ...prev, chainNodes };
    });
  };

  // 更新某一跳的所有节点的连接IP
  const updateChainConnectIp = (groupIndex: number, connectIp: string) => {
    setForm((prev) => {
      const chainNodes = [...(prev.chainNodes || [])];

      chainNodes[groupIndex] = (chainNodes[groupIndex] || []).map((node) => ({
        ...node,
        connectIp,
      }));

      return { ...prev, chainNodes };
    });
  };

  // 获取所有转发链中已选择的节点ID列表
  const getSelectedChainNodeIds = (): number[] => {
    return (form.chainNodes || []).flatMap((group) =>
      group.map((node) => node.nodeId),
    );
  };

  // 获取转发链分组（已经是二维数组）
  const getChainGroups = (): ChainTunnel[][] => {
    return form.chainNodes || [];
  };

  const mergeOrderedNodes = (
    currentNodes: ChainTunnel[],
    selectedNodeIds: number[],
    buildDefault: (nodeId: number) => ChainTunnel,
  ): ChainTunnel[] => {
    const selectedSet = new Set(selectedNodeIds);
    const kept = currentNodes.filter((node) => selectedSet.has(node.nodeId));
    const keptIds = new Set(kept.map((node) => node.nodeId));
    const added = selectedNodeIds
      .filter((nodeId) => !keptIds.has(nodeId))
      .map((nodeId) => buildDefault(nodeId));

    return [...kept, ...added];
  };

  const syncChainGroupNodes = (
    groupIndex: number,
    selectedNodeIds: number[],
  ) => {
    setForm((prev) => {
      const chainNodes = [...(prev.chainNodes || [])];
      const currentGroup = chainNodes[groupIndex] || [];
      const protocol = currentGroup[0]?.protocol || tunnelTransportFallback;
      const strategy = currentGroup[0]?.strategy || FIXED_TUNNEL_STRATEGY;
      const realNodes = currentGroup.filter((node) => node.nodeId !== -1);
      const mergedNodes = mergeOrderedNodes(
        realNodes,
        selectedNodeIds,
        (nodeId) => ({
          nodeId,
          chainType: 2,
          protocol,
          strategy,
        }),
      );

      chainNodes[groupIndex] =
        mergedNodes.length > 0
          ? mergedNodes
          : [{ nodeId: -1, chainType: 2, protocol, strategy }];

      return { ...prev, chainNodes };
    });
  };

  // 提交表单
  const handleSubmit = async () => {
    if (!validateForm()) return;

    setSubmitLoading(true);
    try {
      // 过滤掉占位节点（nodeId === -1 的节点）
      const cleanedChainNodes = (form.chainNodes || [])
        .map((group) => group.filter((node) => node.nodeId !== -1))
        .filter((group) => group.length > 0); // 移除空组

      // 过滤掉出口节点中的占位节点，并同步 IX 固定端口与默认连接 IPv4
      const manualIxPort =
        ixPortInput.trim() !== "" ? Number(ixPortInput.trim()) : 0;
      const cleanedOutNodeId = (form.outNodeId || [])
        .filter((node) => node.nodeId !== -1)
        .map((node, idx) => {
          const defaultIp = getDefaultIXConnectIP(node.nodeId);
          const rawConnectIp = (node.connectIp || "").trim();
          const finalConnectIp =
            rawConnectIp && rawConnectIp !== defaultIp ? rawConnectIp : "";
          return {
            ...node,
            protocol: node.protocol || "tcp",
            connectIp: finalConnectIp,
            ...(idx === 0 && manualIxPort > 0 ? { port: manualIxPort } : {}),
          };
        });

      // 将换行符分隔的IP转换为逗号分隔
      const inIpString = form.inIp
        .split("\n")
        .map((ip) => ip.trim())
        .filter((ip) => ip)
        .join(",");
      const probeTargetHost = (form.probeTargetHost || "").trim();
      const probeTargetPort = probeTargetHost
        ? Number(form.probeTargetPort || 0)
        : 0;

      const data = {
        ...form,
        ipPreference: isEdit ? form.ipPreference : "v4",
        forwardMode: getTunnelForwardMode(form.inNodeId, nodes),
        inIp: inIpString,
        outNodeId: cleanedOutNodeId,
        chainNodes: cleanedChainNodes,
        probeTargetHost,
        probeTargetPort,
      };

      const response = isEdit
        ? await updateTunnel(data)
        : await createTunnel(data);

      if (response.code === 0) {
        if (
          response.data &&
          typeof response.data === "object" &&
          "runtimeStatus" in response.data &&
          response.data.runtimeStatus === "pending"
        ) {
          toast(response.msg || "配置已保存，部分节点运行时待同步", {
            icon: "⚠️",
            duration: 6000,
          });
        } else {
          toast.success(isEdit ? "更新成功" : "创建成功");
        }
        setModalOpen(false);
        await refreshTunnelList(false);
      } else {
        toast.error(response.msg || (isEdit ? "更新失败" : "创建失败"));
      }
    } catch {
      toast.error("网络错误，请重试");
    } finally {
      setSubmitLoading(false);
    }
  };

  // 诊断隧道
  const handleDiagnose = async (tunnel: Tunnel) => {
    diagnosisAbortRef.current?.abort();
    const abortController = new AbortController();
    const diagnosisTarget = getTunnelDiagnosisTarget(tunnel);

    diagnosisAbortRef.current = abortController;

    setCurrentDiagnosisTunnel(tunnel);
    setDiagnosisModalOpen(true);
    setDiagnosisLoading(true);
    setDiagnosisProgress({
      total: 0,
      completed: 0,
      success: 0,
      failed: 0,
      timedOut: false,
    });
    setDiagnosisResult({
      tunnelName: tunnel.name,
      tunnelType: tunnel.type === 1 ? "端口转发" : "隧道转发",
      timestamp: Date.now(),
      results: [],
    });

    try {
      let streamErrorMessage = "";
      const streamResult = await diagnoseTunnelStream(
        tunnel.id,
        {
          onStart: (payload) => {
            const startTunnelName =
              typeof payload.tunnelName === "string" &&
              payload.tunnelName.trim() !== ""
                ? payload.tunnelName
                : tunnel.name;
            const startTunnelType =
              typeof payload.tunnelType === "string" &&
              payload.tunnelType.trim() !== ""
                ? payload.tunnelType
                : tunnel.type === 1
                  ? "端口转发"
                  : "隧道转发";
            const startTotal = Number(payload.total);
            const startItems = Array.isArray(payload.items)
              ? (payload.items as DiagnosisResult["results"])
              : [];

            setDiagnosisResult((prev) => ({
              tunnelName: startTunnelName,
              tunnelType: startTunnelType,
              timestamp: Date.now(),
              results: startItems.length > 0 ? startItems : prev?.results || [],
            }));
            if (Number.isFinite(startTotal) && startTotal >= 0) {
              setDiagnosisProgress((prev) => ({
                ...prev,
                total: startTotal,
              }));
            }
          },
          onItem: ({ result, progress }) => {
            setDiagnosisResult((prev) => {
              const base: DiagnosisResult = prev || {
                tunnelName: tunnel.name,
                tunnelType: tunnel.type === 1 ? "端口转发" : "隧道转发",
                timestamp: Date.now(),
                results: [],
              };
              const nextResults = [...base.results];
              const existingIndex = nextResults.findIndex(
                (item) =>
                  item.description === result.description &&
                  item.nodeId === result.nodeId &&
                  item.targetIp === result.targetIp &&
                  item.targetPort === result.targetPort,
              );

              if (existingIndex >= 0) {
                nextResults[existingIndex] = {
                  ...result,
                  diagnosing: false,
                };
              } else {
                nextResults.push({
                  ...result,
                  diagnosing: false,
                });
              }

              return {
                ...base,
                timestamp: Date.now(),
                results: nextResults,
              };
            });
            setDiagnosisProgress({
              total: progress.total,
              completed: progress.completed,
              success: progress.success,
              failed: progress.failed,
              timedOut: Boolean(progress.timedOut),
            });
          },
          onDone: (progress) => {
            setDiagnosisProgress({
              total: progress.total,
              completed: progress.completed,
              success: progress.success,
              failed: progress.failed,
              timedOut: Boolean(progress.timedOut),
            });
          },
          onError: (message) => {
            streamErrorMessage = message;
          },
        },
        abortController.signal,
      );

      if (streamResult.fallback) {
        const response = await diagnoseTunnel(tunnel.id);

        if (response.code === 0) {
          const resultData = response.data as DiagnosisResult;
          const successCount = resultData.results.filter(
            (r) => r.success,
          ).length;
          const failedCount = resultData.results.length - successCount;

          setDiagnosisResult(resultData);
          setDiagnosisProgress({
            total: resultData.results.length,
            completed: resultData.results.length,
            success: successCount,
            failed: failedCount,
            timedOut: false,
          });
        } else {
          toast.error(response.msg || "诊断失败");
          setDiagnosisResult(
            buildDiagnosisFallbackResult({
              tunnelName: tunnel.name,
              tunnelType: tunnel.type,
              description: "诊断失败",
              message: response.msg || "诊断过程中发生错误",
              ...diagnosisTarget,
            }),
          );
          setDiagnosisProgress({
            total: 1,
            completed: 1,
            success: 0,
            failed: 1,
            timedOut: false,
          });
        }

        return;
      }

      if (streamErrorMessage) {
        toast.error(streamErrorMessage);
      }
      if (streamResult.timedOut) {
        toast.error("诊断超时（单条30秒 / 整体2分钟），已返回当前结果");
      }
    } catch {
      if (abortController.signal.aborted) {
        return;
      }
      toast.error("网络错误，请重试");
      setDiagnosisResult(
        buildDiagnosisFallbackResult({
          tunnelName: tunnel.name,
          tunnelType: tunnel.type,
          description: "网络错误",
          message: "无法连接到服务器",
          ...diagnosisTarget,
        }),
      );
      setDiagnosisProgress({
        total: 1,
        completed: 1,
        success: 0,
        failed: 1,
        timedOut: false,
      });
    } finally {
      if (diagnosisAbortRef.current === abortController) {
        diagnosisAbortRef.current = null;
      }
      setDiagnosisLoading(false);
    }
  };

  const persistTunnelOrder = async (newOrder: number[], prevOrder: number[]) => {
    setTunnelOrder(newOrder);
    saveOrder(TUNNEL_ORDER_KEY, newOrder);
    try {
      const tunnelsToUpdate = newOrder.map((id, index) => ({ id, inx: index }));
      const response = await updateTunnelOrder({ tunnels: tunnelsToUpdate });

      if (response.code === 0) {
        setTunnels((prev) =>
          prev.map((tunnel) => {
            const updated = tunnelsToUpdate.find((t) => t.id === tunnel.id);

            return updated ? { ...tunnel, inx: updated.inx } : tunnel;
          }),
        );
      } else {
        setTunnelOrder(prevOrder);
        saveOrder(TUNNEL_ORDER_KEY, prevOrder);
        toast.error("保存排序失败：" + (response.msg || "未知错误"));
      }
    } catch {
      setTunnelOrder(prevOrder);
      saveOrder(TUNNEL_ORDER_KEY, prevOrder);
      toast.error("保存排序失败，请重试");
    }
  };

  const moveTunnelOrder = async (tunnelId: number, delta: -1 | 1) => {
    const baseOrder =
      tunnelOrder.length > 0 ? tunnelOrder : sortedTunnels.map((t) => t.id);
    const oldIndex = baseOrder.indexOf(tunnelId);
    const newIndex = oldIndex + delta;
    if (oldIndex < 0 || newIndex < 0 || newIndex >= baseOrder.length) return;
    const newOrder = arrayMove(baseOrder, oldIndex, newIndex);
    await persistTunnelOrder(newOrder, baseOrder);
  };

  // 处理拖拽结束
  const handleDragEnd = async (event: DragEndEvent) => {
    const { active, over } = event;

    if (!active || !over || active.id === over.id) return;
    const baseOrder =
      tunnelOrder.length > 0 ? tunnelOrder : sortedTunnels.map((t) => t.id);
    if (baseOrder.length === 0) return;

    const activeId = Number(active.id);
    const overId = Number(over.id);

    if (isNaN(activeId) || isNaN(overId)) return;

    const oldIndex = baseOrder.indexOf(activeId);
    const newIndex = baseOrder.indexOf(overId);

    if (oldIndex === -1 || newIndex === -1 || oldIndex === newIndex) return;

    const newOrder = arrayMove(baseOrder, oldIndex, newIndex);
    await persistTunnelOrder(newOrder, baseOrder);
  };

  const toggleSelectMode = () => {
    setSelectMode(!selectMode);
    if (selectMode) {
      setSelectedIds(new Set());
    }
  };

  const toggleSelect = (id: number) => {
    const newSet = new Set(selectedIds);

    if (newSet.has(id)) {
      newSet.delete(id);
    } else {
      newSet.add(id);
    }
    setSelectedIds(newSet);
  };

  const selectAll = () => {
    const allIds = sortedTunnels.map((t) => t.id);

    setSelectedIds(new Set(allIds));
  };

  const deselectAll = () => {
    setSelectedIds(new Set());
  };

  const openBatchResultModal = useCallback(
    (title: string, summary: string, failures: BatchOperationFailure[]) => {
      setBatchResultModal({
        failures,
        open: true,
        summary,
        title,
      });
    },
    [],
  );

  const handleOpenBatchDeleteModal = async () => {
    if (selectedIds.size === 0) return;

    setBatchDeleteModalOpen(true);
    setBatchDeletePreviewLoading(true);
    setBatchDeletePreview(null);
    setBatchDeleteAction(DEFAULT_TUNNEL_DELETE_ACTION);
    setBatchDeleteTargetTunnelId(null);

    try {
      const response = await previewBatchTunnelDelete(selectedTunnelIdList);

      if (response.code !== 0 || !response.data) {
        toast.error(response.msg || "获取批量删除依赖失败");
        setBatchDeleteModalOpen(false);
        resetBatchDeleteState();

        return;
      }

      setBatchDeletePreview(response.data);
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "获取批量删除依赖失败"));
      setBatchDeleteModalOpen(false);
      resetBatchDeleteState();
    } finally {
      setBatchDeletePreviewLoading(false);
    }
  };

  const handleBatchDelete = async () => {
    if (selectedIds.size === 0) return;
    if (
      batchDeleteHasForwardDependencies &&
      batchDeleteAction === "replace" &&
      (!batchDeleteTargetTunnelId || batchDeleteReplaceUnavailable)
    ) {
      toast.error("请选择替换规则的目标隧道");

      return;
    }

    setBatchLoading(true);
    setBatchProgress({
      active: true,
      label: `正在删除 ${selectedIds.size} 条隧道...`,
      percent: 30,
    });
    try {
      const res = await batchDeleteTunnelsWithForwards({
        ids: selectedTunnelIdList,
        action: batchDeleteHasForwardDependencies
          ? batchDeleteAction
          : "delete_forwards",
        targetTunnelId:
          batchDeleteHasForwardDependencies && batchDeleteAction === "replace"
            ? (batchDeleteTargetTunnelId ?? undefined)
            : undefined,
      });

      if (res.code === 0) {
        const result = (res.data || {
          successCount: 0,
          failCount: 0,
          warnings: [],
        }) as {
          successCount: number;
          failCount: number;
          warnings?: string[];
        };
        const warningCount = result?.warnings?.length ?? 0;

        if (result.failCount === 0) {
          toast.success(
            warningCount > 0
              ? `成功删除 ${result.successCount} 项，另有 ${warningCount} 条节点清理提示`
              : `成功删除 ${result.successCount} 项`,
          );
          setBatchProgress({
            active: true,
            label: `删除完成：成功 ${result.successCount} 项`,
            percent: 100,
          });
        } else {
          const failures = extractBatchFailures(result);

          if (failures.length > 0) {
            openBatchResultModal(
              "批量删除结果",
              `成功 ${result.successCount} 项，失败 ${result.failCount} 项`,
              failures,
            );
          } else {
            toast.error(
              `成功 ${result.successCount} 项，失败 ${result.failCount} 项`,
            );
          }
          setBatchProgress({
            active: true,
            label: `部分完成：成功 ${result.successCount} 项，正在刷新列表...`,
            percent: 75,
          });
        }
        await refreshTunnelList(false);
        setSelectedIds(new Set());
        setSelectMode(false);
        setBatchDeleteModalOpen(false);
        resetBatchDeleteState();
      } else {
        toast.error(res.msg || "删除失败");
      }
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "删除失败"));
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchLoading(false);
    }
  };

  const handleBatchRedeploy = async () => {
    if (selectedIds.size === 0 || batchLoading || redeploy.state?.running)
      return;
    try {
      const result = await redeploy.run(Array.from(selectedIds));

      if (!result) return;
      if (result.failCount === 0) {
        toast.success(`成功重新下发 ${result.successCount} 项`);
      } else {
        const failures = extractBatchFailures(result);

        if (failures.length > 0) {
          openBatchResultModal(
            "批量下发结果",
            `成功 ${result.successCount} 项，失败 ${result.failCount} 项`,
            failures,
          );
        } else {
          toast.error(
            buildBatchFailureMessage(
              result,
              `成功 ${result.successCount} 项，失败 ${result.failCount} 项`,
            ),
          );
        }
      }
      setSelectedIds(new Set());
      setSelectMode(false);
      await refreshTunnelList(false);
    } catch (error) {
      toast.error(
        extractApiErrorMessage(error, "下发进度中断，请检查结果后再重试"),
      );
    }
  };

  // 传感器配置
  const sensors = useSensors(
    useSensor(MouseSensor, {
      activationConstraint: {
        distance: 8,
      },
    }),
    useSensor(TouchSensor, {
      activationConstraint: {
        delay: 250,
        tolerance: 8,
      },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  // 根据排序顺序获取隧道列表
  const sortedTunnels = useMemo((): Tunnel[] => {
    if (!tunnels || tunnels.length === 0) return [];

    let filteredTunnels = tunnels;

    if (searchKeyword.trim()) {
      const lowerKeyword = searchKeyword.toLowerCase();

      filteredTunnels = filteredTunnels.filter(
        (t) =>
          (t.name && t.name.toLowerCase().includes(lowerKeyword)) ||
          (t.inIp && t.inIp.toLowerCase().includes(lowerKeyword)),
      );
    }

    const orderIndex = new Map<number, number>();
    tunnelOrder.forEach((id, idx) => orderIndex.set(id, idx));

    return [...filteredTunnels].sort((a, b) => {
      const aPos = orderIndex.get(a.id);
      const bPos = orderIndex.get(b.id);
      if (aPos !== undefined && bPos !== undefined && aPos !== bPos) {
        return aPos - bPos;
      }
      const aInx = a.inx ?? 0;
      const bInx = b.inx ?? 0;
      if (aInx !== bInx) {
        return aInx - bInx;
      }
      return a.id - b.id;
    });
  }, [tunnels, tunnelOrder, searchKeyword]);

  const sortableTunnelIds = useMemo(
    () => sortedTunnels.map((t) => t.id),
    [sortedTunnels],
  );

  const deleteReplacementTunnels = useMemo(() => {
    if (!tunnelToDelete) {
      return [] as Tunnel[];
    }

    return tunnels
      .filter(
        (tunnel) => tunnel.id !== tunnelToDelete.id && tunnel.status === 1,
      )
      .sort((a, b) => {
        const aInx = a.inx ?? 0;
        const bInx = b.inx ?? 0;

        return aInx - bInx;
      });
  }, [tunnelToDelete, tunnels]);

  useEffect(() => {
    if (!deleteModalOpen) {
      return;
    }

    if ((tunnelDeletePreview?.forwardCount ?? 0) <= 0) {
      return;
    }

    if (deleteReplacementTunnels.length === 0) {
      setDeleteAction("delete_forwards");
      setDeleteTargetTunnelId(null);

      return;
    }

    if (deleteAction !== "replace") {
      return;
    }

    setDeleteTargetTunnelId((prev) => {
      if (
        prev &&
        deleteReplacementTunnels.some((tunnel) => tunnel.id === prev)
      ) {
        return prev;
      }

      return deleteReplacementTunnels[0]?.id ?? null;
    });
  }, [
    deleteAction,
    deleteModalOpen,
    deleteReplacementTunnels,
    tunnelDeletePreview?.forwardCount,
  ]);

  const deletePreviewGroupCount = tunnelDeletePreview?.groupCount ?? 0;
  const deletePreviewGroupNames = tunnelDeletePreview?.groupNames ?? [];
  const deletePreviewForwardCount = tunnelDeletePreview?.forwardCount ?? 0;
  const deleteBlockedByDeps =
    deletePreviewGroupCount > 0 || deletePreviewForwardCount > 0;
  const deleteHasForwardDependencies = deletePreviewForwardCount > 0;
  const deleteReplaceUnavailable =
    deleteHasForwardDependencies && deleteReplacementTunnels.length === 0;
  const deleteConfirmLabel = deleteBlockedByDeps
    ? "请先解除关联后再删除"
    : "确认删除该隧道";
  void [deleteReplaceUnavailable, deleteAction, deleteTargetTunnelId];

  const selectedTunnelIdList = useMemo(
    () => Array.from(selectedIds),
    [selectedIds],
  );
  const batchDeleteReplacementTunnels = useMemo(() => {
    if (selectedIds.size === 0) {
      return [] as Tunnel[];
    }

    return tunnels
      .filter((tunnel) => !selectedIds.has(tunnel.id) && tunnel.status === 1)
      .sort((a, b) => {
        const aInx = a.inx ?? 0;
        const bInx = b.inx ?? 0;

        return aInx - bInx;
      });
  }, [selectedIds, tunnels]);

  useEffect(() => {
    if (!batchDeleteModalOpen) {
      return;
    }

    if ((batchDeletePreview?.totalForwardCount ?? 0) <= 0) {
      return;
    }

    if (batchDeleteReplacementTunnels.length === 0) {
      setBatchDeleteAction("delete_forwards");
      setBatchDeleteTargetTunnelId(null);

      return;
    }

    if (batchDeleteAction !== "replace") {
      return;
    }

    setBatchDeleteTargetTunnelId((prev) => {
      if (
        prev &&
        batchDeleteReplacementTunnels.some((tunnel) => tunnel.id === prev)
      ) {
        return prev;
      }

      return batchDeleteReplacementTunnels[0]?.id ?? null;
    });
  }, [
    batchDeleteAction,
    batchDeleteModalOpen,
    batchDeletePreview?.totalForwardCount,
    batchDeleteReplacementTunnels,
  ]);

  const batchDeleteTotalForwardCount =
    batchDeletePreview?.totalForwardCount ?? 0;
  const batchDeleteHasForwardDependencies = batchDeleteTotalForwardCount > 0;
  const batchDeleteDependentTunnelCount =
    batchDeletePreview?.items?.filter((item) => item.forwardCount > 0).length ??
    0;
  const batchDeleteDirectDeleteTunnelCount = Math.max(
    selectedTunnelIdList.length - batchDeleteDependentTunnelCount,
    0,
  );
  const batchDeletePreviewItems = useMemo(() => {
    return [...(batchDeletePreview?.items ?? [])].sort((a, b) => {
      if (a.forwardCount > 0 === b.forwardCount > 0) {
        return a.tunnelName.localeCompare(b.tunnelName, "zh-CN");
      }

      return a.forwardCount > 0 ? -1 : 1;
    });
  }, [batchDeletePreview?.items]);
  const batchDeleteDependentItems = useMemo(
    () => batchDeletePreviewItems.filter((item) => item.forwardCount > 0),
    [batchDeletePreviewItems],
  );
  const batchDeleteReplaceUnavailable =
    batchDeleteHasForwardDependencies &&
    batchDeleteReplacementTunnels.length === 0;
  const batchDeleteConfirmLabel = batchDeleteHasForwardDependencies
    ? batchDeleteAction === "replace"
      ? `迁移规则后删除这 ${selectedTunnelIdList.length} 条隧道`
      : `删除规则并删除 ${selectedTunnelIdList.length} 条隧道`
    : `删除这 ${selectedTunnelIdList.length} 条隧道`;

  const SortableItem = ({
    id,
    children,
  }: {
    id: number;
    children: (listeners: any) => any;
  }) => {
    const {
      attributes,
      listeners,
      setNodeRef,
      transform,
      transition,
      isDragging,
    } = useSortable({ id });

    const style: React.CSSProperties = {
      transform: transform
        ? CSS.Transform.toString({
            ...transform,
            x: Math.round(transform.x),
            y: Math.round(transform.y),
          })
        : undefined,
      transition: isDragging ? undefined : transition || undefined,
      opacity: isDragging ? 0.5 : 1,
      willChange: isDragging ? "transform" : undefined,
    };

    return (
      <div ref={setNodeRef} style={style} {...attributes}>
        {children(listeners)}
      </div>
    );
  };

  // Keep legacy multi-hop helpers referenced for backward compatibility
  void [getChainGroups, getCommonIpOptions, getSelectedChainNodeIds, handleTypeChange, removeChainNode, syncChainGroupNodes, toSelectedNodeIds, updateChainConnectIp, updateChainProtocol];

  if (loading) {
    return <PageLoadingState message="正在加载..." />;
  }

  return (
    <AnimatedPage className="px-3 lg:px-6 py-8">
      <div className="flex flex-col sm:flex-row items-stretch sm:items-center justify-between mb-6 gap-3">
        <div className="flex-1 max-w-sm flex items-center gap-2">
          <SearchBar
            isVisible={isSearchVisible}
            placeholder="搜索隧道名称或IP"
            value={searchKeyword}
            onChange={setSearchKeyword}
            onClose={() => setIsSearchVisible(false)}
            onOpen={() => setIsSearchVisible(true)}
          />
        </div>

        <div className="min-h-9 min-w-0 max-w-full overflow-x-auto touch-pan-x">
          <div className="flex min-h-9 w-max min-w-full items-center justify-end gap-2 whitespace-nowrap [&>*]:shrink-0">
            {selectMode ? (
              <>
                <span className="text-sm text-default-600 shrink-0">
                  已选择 {selectedIds.size} 项
                </span>
                <Button
                  color="primary"
                  size="sm"
                  variant="flat"
                  onPress={selectAll}
                >
                  全选
                </Button>
                <Button
                  color="secondary"
                  size="sm"
                  variant="flat"
                  onPress={deselectAll}
                >
                  清空
                </Button>
                <Button
                  color="danger"
                  isDisabled={
                    selectedIds.size === 0 ||
                    batchLoading ||
                    redeploy.state?.running
                  }
                  size="sm"
                  variant="flat"
                  onPress={handleOpenBatchDeleteModal}
                >
                  删除
                </Button>
                <Button
                  color="primary"
                  isDisabled={
                    selectedIds.size === 0 ||
                    batchLoading ||
                    redeploy.state?.running
                  }
                  isLoading={batchLoading || redeploy.state?.running}
                  size="sm"
                  variant="flat"
                  onPress={handleBatchRedeploy}
                >
                  下发
                </Button>
                <Button
                  color="secondary"
                  size="sm"
                  variant="solid"
                  onPress={toggleSelectMode}
                >
                  退出
                </Button>
              </>
            ) : (
              <>
                <Button
                  className="bg-sky-100 text-sky-700 hover:bg-sky-200 dark:bg-sky-900/30 dark:text-sky-300 dark:hover:bg-sky-900/45"
                  color="default"
                  size="sm"
                  variant="flat"
                  onPress={toggleSelectMode}
                >
                  批量
                </Button>

                <Button
                  color="primary"
                  size="sm"
                  variant="flat"
                  onPress={handleAdd}
                >
                  新增
                </Button>
              </>
            )}
          </div>
        </div>
      </div>

      {batchProgress.active && (
        <div className="mb-4">
          <Alert
            color="primary"
            description={batchProgress.label}
            variant="flat"
          />
          <Progress
            aria-label={batchProgress.label}
            className="mt-3"
            color="primary"
            size="sm"
            value={batchProgress.percent}
          />
        </div>
      )}

      <TunnelRedeploySummary
        state={redeploy.state}
        onDismiss={redeploy.clear}
      />

      {/* 隧道卡片网格 */}
      {sortedTunnels.length > 0 ? (
        <DndContext sensors={sensors} onDragEnd={handleDragEnd}>
          <SortableContext
            items={sortableTunnelIds}
            strategy={verticalListSortingStrategy}
          >
            <div
              className="flex flex-col gap-3"
              data-testid="tunnel-vertical-list"
              data-view-mode={viewMode}
            >
              {sortedTunnels.map((tunnel, index) => {
                const entryNodeObj = nodes.find(
                  (n) => n.id === tunnel.inNodeId?.[0]?.nodeId,
                );
                const ixNodeObj = nodes.find(
                  (n) => n.id === tunnel.outNodeId?.[0]?.nodeId,
                );
                const entryName =
                  tunnel.entryNodeName ||
                  entryNodeObj?.name ||
                  (tunnel.inNodeId?.[0]?.nodeId
                    ? `节点 #${tunnel.inNodeId[0].nodeId}`
                    : "未配置入口");
                const ixName =
                  tunnel.ixNodeName ||
                  ixNodeObj?.name ||
                  (tunnel.outNodeId?.[0]?.nodeId
                    ? `节点 #${tunnel.outNodeId[0].nodeId}`
                    : tunnel.type === 1
                      ? "直连单端口"
                      : "未配置 IX");
                const ixConnectIp =
                  tunnel.ixConnectIp ||
                  tunnel.outNodeId?.[0]?.connectIp ||
                  ixNodeObj?.serverIpV4 ||
                  ixNodeObj?.serverIp ||
                  "";
                const ixPort =
                  tunnel.ixPort || tunnel.outNodeId?.[0]?.port || 0;
                const ixEndpoint =
                  tunnel.type === 2
                    ? ixConnectIp && ixPort > 0
                      ? `${ixConnectIp}:${ixPort}`
                      : ixConnectIp || (ixPort > 0 ? `:${ixPort}` : "未分配端口")
                    : tunnel.inIp || entryNodeObj?.serverIpV4 || "-";
                const transportLabel = (
                  tunnel.transportProtocol ||
                  tunnel.outNodeId?.[0]?.protocol ||
                  tunnel.protocol ||
                  "tcp"
                ).toUpperCase();
                const forwardCount = tunnel.forwardCount ?? 0;
                const groupCount = tunnel.groupCount ?? 0;
                const groupNames = tunnel.groupNames || [];
                const entryOnline =
                  (tunnel.entryNodeStatus ?? entryNodeObj?.status ?? 1) === 1;
                const ixOnline =
                  tunnel.type !== 2 ||
                  (tunnel.ixNodeStatus ?? ixNodeObj?.status ?? 1) === 1;
                const statusChip =
                  !entryOnline || !ixOnline
                    ? { text: "节点离线", color: "danger" as const }
                    : tunnel.status !== 1
                      ? { text: "已禁用", color: "default" as const }
                      : forwardCount === 0 && groupCount === 0
                        ? { text: "未关联业务", color: "default" as const }
                        : { text: "运行中", color: "success" as const };

                return (
                  <SortableItem key={tunnel.id} id={tunnel.id}>
                    {(listeners) => (
                      <Card
                        className="overflow-hidden border border-divider/80 bg-content1/90 shadow-sm transition-colors hover:border-primary/40"
                        data-testid={`tunnel-row-${tunnel.id}`}
                        data-tunnel-id={tunnel.id}
                        data-tunnel-order={index}
                      >
                        <CardBody className="px-4 py-3.5">
                          <TunnelRedeployStatus
                            row={redeploy.state?.rows[tunnel.id]}
                          />
                          <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
                            {/* 左侧：拖拽手柄 + 名称 + 状态 + 拓扑 */}
                            <div className="flex min-w-0 flex-1 items-start gap-3">
                              {selectMode && (
                                <Checkbox
                                  className="mt-1 shrink-0"
                                  isSelected={selectedIds.has(tunnel.id)}
                                  onValueChange={() => toggleSelect(tunnel.id)}
                                />
                              )}
                              <div
                                className="mt-0.5 shrink-0 cursor-grab rounded p-1 text-default-400 transition-colors hover:bg-default-100 hover:text-default-700 active:cursor-grabbing touch-manipulation"
                                {...listeners}
                                aria-label={`拖拽排序 ${tunnel.name}`}
                                style={{ touchAction: "none" }}
                                title="拖拽调整隧道顺序"
                              >
                                <svg
                                  aria-hidden="true"
                                  className="h-4 w-4"
                                  fill="currentColor"
                                  viewBox="0 0 20 20"
                                >
                                  <path d="M7 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 2zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 14zm6-8a2 2 0 1 1-.001-4.001A2 2 0 0 1 13 6zm0 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 14z" />
                                </svg>
                              </div>

                              <div className="min-w-0 flex-1 space-y-1.5">
                                <div className="flex flex-wrap items-center gap-2">
                                  <h3 className="text-sm font-semibold text-foreground sm:text-base">
                                    {tunnel.name}
                                  </h3>
                                  <Chip
                                    color={statusChip.color}
                                    size="sm"
                                    variant="flat"
                                  >
                                    {statusChip.text}
                                  </Chip>
                                  <Chip
                                    color="primary"
                                    size="sm"
                                    variant="flat"
                                  >
                                    {transportLabel}
                                  </Chip>
                                  {(() => {
                                    const nowMs = Date.now();
                                    const epIds = [
                                      tunnel.inNodeId?.[0]?.nodeId,
                                      tunnel.outNodeId?.[0]?.nodeId,
                                    ].filter((id): id is number => typeof id === "number" && id > 0);
                                    const warnings: string[] = [];
                                    for (const nid of epIds) {
                                      const nd = nodes.find((n) => n.id === nid);
                                      if (!nd) continue;
                                      if (nd.status !== 1) {
                                        warnings.push(`${nd.name}离线`);
                                      } else {
                                        const lastHb = Number(nd.liveness?.lastHeartbeat || 0);
                                        const age = lastHb > 0 ? Math.floor((nowMs - lastHb) / 1000) : 0;
                                        if (age > 15) warnings.push(`${nd.name}心跳滞后${age}s`);
                                      }
                                    }
                                    if (warnings.length === 0) return null;
                                    return (
                                      <Chip
                                        color="warning"
                                        data-testid={`tunnel-heartbeat-hint-${tunnel.id}`}
                                        size="sm"
                                        variant="flat"
                                      >
                                        {warnings.join(" · ")}
                                      </Chip>
                                    );
                                  })()}
                                </div>

                                <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-default-600 sm:text-sm">
                                  <div className="flex items-center gap-1.5">
                                    <span className="text-default-400">路径：</span>
                                    <span className="font-medium text-foreground">
                                      {entryName}
                                    </span>
                                    {tunnel.type === 2 && (
                                      <>
                                        <span className="text-default-400">→</span>
                                        <span className="font-medium text-foreground">
                                          {ixName}
                                        </span>
                                      </>
                                    )}
                                  </div>

                                  <div className="flex items-center gap-1.5">
                                    <span className="text-default-400">
                                      {tunnel.type === 2
                                        ? "IX 固定入口："
                                        : "入口地址："}
                                    </span>
                                    <code
                                      className="rounded bg-default-100 px-1.5 py-0.5 font-mono text-xs font-medium text-foreground break-all"
                                      data-testid={`tunnel-endpoint-${tunnel.id}`}
                                    >
                                      {ixEndpoint}
                                    </code>
                                  </div>

                                  <div className="flex items-center gap-1.5">
                                    <span className="text-default-400">关联：</span>
                                    <span>
                                      {forwardCount} 条业务
                                      {groupCount > 0
                                        ? ` · ${groupCount} 个分组${
                                            groupNames.length > 0
                                              ? `（${groupNames.join("、")}）`
                                              : ""
                                          }`
                                        : " · 未关联分组"}
                                    </span>
                                  </div>
                                </div>
                              </div>
                            </div>

                            {/* 右侧：排序微调 + 操作按钮 */}
                            <div className="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
                              {sortedTunnels.length > 1 && (
                                <>
                                  <Button
                                    aria-label={`上移 ${tunnel.name}`}
                                    isDisabled={index === 0}
                                    isIconOnly
                                    size="sm"
                                    title="上移"
                                    variant="flat"
                                    onPress={() => moveTunnelOrder(tunnel.id, -1)}
                                  >
                                    <ArrowUp className="h-3.5 w-3.5" />
                                  </Button>
                                  <Button
                                    aria-label={`下移 ${tunnel.name}`}
                                    isDisabled={index === sortedTunnels.length - 1}
                                    isIconOnly
                                    size="sm"
                                    title="下移"
                                    variant="flat"
                                    onPress={() => moveTunnelOrder(tunnel.id, 1)}
                                  >
                                    <ArrowDown className="h-3.5 w-3.5" />
                                  </Button>
                                </>
                              )}
                              <Button
                                color="primary"
                                isDisabled={redeploy.state?.running}
                                size="sm"
                                variant="flat"
                                onPress={() => handleEdit(tunnel)}
                              >
                                编辑
                              </Button>
                              <Button
                                color="secondary"
                                size="sm"
                                variant="flat"
                                onPress={() =>
                                  setSpeedtestPair({
                                    src: tunnel.inNodeId?.[0]?.nodeId,
                                    dst: tunnel.outNodeId?.[0]?.nodeId,
                                    name: tunnel.name,
                                  })
                                }
                              >
                                测速
                              </Button>
                              <Button
                                color="warning"
                                size="sm"
                                variant="flat"
                                onPress={() => void handleOpenLatencyTest(tunnel)}
                              >
                                测试延迟
                              </Button>
                              <Button
                                color="danger"
                                isDisabled={redeploy.state?.running}
                                size="sm"
                                variant="flat"
                                onPress={() => handleDelete(tunnel)}
                              >
                                删除
                              </Button>
                            </div>
                          </div>
                        </CardBody>
                      </Card>
                    )}
                  </SortableItem>
                );
              })}
            </div>
          </SortableContext>
        </DndContext>
      ) : (
        /* 空状态 */
        <Card className="bg-white/20 dark:bg-zinc-900/20 backdrop-blur-3xl border border-white/80 dark:border-white/10 shadow-[0_15px_35px_rgba(0,0,0,0.1)]">
          <CardBody className="text-center py-20 flex flex-col items-center justify-center min-h-[240px]">
            <h3 className="text-xl font-medium text-foreground tracking-tight mb-2">
              暂无隧道配置
            </h3>
            <p className="text-default-500 text-sm max-w-xs mx-auto leading-relaxed">
              还没有创建任何隧道配置，点击上方按钮开始创建
            </p>
          </CardBody>
        </Card>
      )}

      {/* 新增/编辑模态框 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={modalOpen}
        placement="center"
        scrollBehavior="inside"
        size="2xl"
        onOpenChange={setModalOpen}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-xl font-bold">
                  {isEdit ? "编辑隧道" : "新增隧道"}
                </h2>
                <p className="text-small text-default-500">
                  {isEdit
                    ? editingTunnelDeps.groupCount > 0 ||
                      editingTunnelDeps.forwardCount > 0
                      ? "当前隧道已关联业务分组或业务，仅支持修改名称，不可直接变更节点或固定端口。"
                      : "修改未关联业务的隧道配置。"
                    : "创建前置入口到 IX 中转的固定端口隧道（非 TLS TCP，纯 IPv4）。"}
                </p>
              </ModalHeader>
              <ModalBody>
                {(() => {
                  const structureLocked =
                    isEdit &&
                    (editingTunnelDeps.groupCount > 0 ||
                      editingTunnelDeps.forwardCount > 0);
                  const selectedEntryId = form.inNodeId?.[0]?.nodeId || 0;
                  const selectedIxId =
                    (form.outNodeId || []).find((ct) => ct.nodeId > 0)
                      ?.nodeId || 0;
                  const selectedIxNode = nodes.find(
                    (n) => n.id === selectedIxId,
                  );
                  const ixIpv4Options = selectedIxId
                    ? getNodeIPv4Options(selectedIxId)
                    : [];
                  const currentConnectIp =
                    form.outNodeId?.[0]?.connectIp ||
                    (selectedIxId ? getDefaultIXConnectIP(selectedIxId) : "");
                  const isLegacyMultiExit = isLegacyMultiNodeTunnelPath(
                    form.outNodeId,
                  );
                  const entryOptions = isEdit
                    ? Array.from(
                        new Map(
                          [
                            ...entryRoleNodes,
                            ...nodes.filter((n) => n.id === selectedEntryId),
                          ].map((n) => [n.id, n]),
                        ).values(),
                      )
                    : entryRoleNodes;
                  const ixOptions = isEdit
                    ? Array.from(
                        new Map(
                          [
                            ...ixRoleNodes,
                            ...nodes.filter((n) => n.id === selectedIxId),
                          ].map((n) => [n.id, n]),
                        ).values(),
                      )
                    : ixRoleNodes;

                  return (
                    <div className="space-y-4">
                      {structureLocked && (
                        <Alert
                          color="warning"
                          description={`该隧道已关联 ${editingTunnelDeps.groupCount} 个业务分组、${editingTunnelDeps.forwardCount} 条业务，为避免中断在线业务，入口节点、IX 节点和固定端口已锁定；重命名隧道名称不会影响业务运行。`}
                          variant="flat"
                        />
                      )}

                      <Input
                        errorMessage={errors.name}
                        isInvalid={!!errors.name}
                        label="隧道名称"
                        placeholder="例如：广州2号到前海IX2隧道"
                        value={form.name}
                        variant="bordered"
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, name: e.target.value }))
                        }
                      />

                      {/* 1. 入口节点（前置入口角色筛选） */}
                      {entryOptions.length === 0 ? (
                        <div className="rounded-xl border border-warning-200 bg-warning-50/70 p-3 text-xs text-warning-800 space-y-2">
                          <div className="font-medium">
                            暂无可选前置入口节点
                          </div>
                          <div>
                            请先前往「节点管理」将广州前置节点角色设置为「前置入口」。
                          </div>
                          <Button
                            color="warning"
                            size="sm"
                            variant="flat"
                            onPress={() => {
                              setModalOpen(false);
                              navigate("/node");
                            }}
                          >
                            前往节点管理设置角色
                          </Button>
                        </div>
                      ) : (
                        <Select
                          disabledKeys={[
                            ...entryOptions
                              .filter(
                                (node) =>
                                  node.status !== 1 &&
                                  !(isEdit && node.id === selectedEntryId),
                              )
                              .map((node) => node.id.toString()),
                            ...(selectedIxId ? [String(selectedIxId)] : []),
                          ]}
                          errorMessage={errors.inNodeId}
                          isDisabled={structureLocked}
                          isInvalid={!!errors.inNodeId}
                          label="入口节点（前置）"
                          placeholder="请选择前置入口节点"
                          selectedKeys={
                            selectedEntryId ? [String(selectedEntryId)] : []
                          }
                          selectionMode="single"
                          variant="bordered"
                          onSelectionChange={(keys) => {
                            const selectedId = Number(
                              Array.from(keys)[0] || 0,
                            );
                            setForm((prev) => ({
                              ...prev,
                              inNodeId:
                                selectedId > 0
                                  ? [{ nodeId: selectedId, chainType: 1 }]
                                  : [],
                            }));
                          }}
                        >
                          {entryOptions.map((node) => (
                            <SelectItem key={node.id} textValue={node.name}>
                              <div className="flex items-center justify-between gap-2">
                                <span>{node.name}</span>
                                <Chip
                                  color={
                                    node.status === 1 ? "success" : "default"
                                  }
                                  size="sm"
                                  variant="flat"
                                >
                                  {node.status === 1 ? "在线" : "离线"}
                                </Chip>
                              </div>
                            </SelectItem>
                          ))}
                        </Select>
                      )}

                      {/* 2. IX 中转节点（IX中转角色筛选） */}
                      {form.type === 2 && (
                        <>
                          {ixOptions.length === 0 ? (
                            <div className="rounded-xl border border-warning-200 bg-warning-50/70 p-3 text-xs text-warning-800 space-y-2">
                              <div className="font-medium">
                                暂无可选 IX 中转节点
                              </div>
                              <div>
                                请先前往「节点管理」将 IX 节点角色设置为「IX中转」。
                              </div>
                              <Button
                                color="warning"
                                size="sm"
                                variant="flat"
                                onPress={() => {
                                  setModalOpen(false);
                                  navigate("/node");
                                }}
                              >
                                前往节点管理设置角色
                              </Button>
                            </div>
                          ) : (
                            <Select
                              disabledKeys={[
                                ...ixOptions
                                  .filter(
                                    (node) =>
                                      node.status !== 1 &&
                                      !(isEdit && node.id === selectedIxId),
                                  )
                                  .map((node) => node.id.toString()),
                                ...(selectedEntryId
                                  ? [String(selectedEntryId)]
                                  : []),
                              ]}
                              errorMessage={errors.outNodeId}
                              isDisabled={structureLocked || isLegacyMultiExit}
                              isInvalid={!!errors.outNodeId}
                              label="IX 中转节点"
                              placeholder="请选择 IX 中转节点"
                              selectedKeys={
                                selectedIxId ? [String(selectedIxId)] : []
                              }
                              selectionMode="single"
                              variant="bordered"
                              onSelectionChange={(keys) => {
                                if (structureLocked || isLegacyMultiExit) return;
                                const nextIxId = Number(
                                  Array.from(keys)[0] || 0,
                                );
                                // DX3FV-0191: 切换 IX 节点时自动重置默认连接 IPv4 并清空旧节点的固定端口
                                const nextDefaultIp = nextIxId
                                  ? getDefaultIXConnectIP(nextIxId)
                                  : "";
                                if (nextIxId !== selectedIxId) {
                                  setIxPortInput("");
                                }
                                setForm((prev) => ({
                                  ...prev,
                                  outNodeId:
                                    nextIxId > 0
                                      ? [
                                          {
                                            nodeId: nextIxId,
                                            chainType: 3,
                                            protocol: "tcp",
                                            strategy: FIXED_TUNNEL_STRATEGY,
                                            connectIp: nextDefaultIp,
                                          },
                                        ]
                                      : [],
                                }));
                              }}
                            >
                              {ixOptions.map((node) => (
                                <SelectItem key={node.id} textValue={node.name}>
                                  <div className="flex items-center justify-between gap-2">
                                    <span>{node.name}</span>
                                    <Chip
                                      color={
                                        node.status === 1
                                          ? "success"
                                          : "default"
                                      }
                                      size="sm"
                                      variant="flat"
                                    >
                                      {node.status === 1 ? "在线" : "离线"}
                                    </Chip>
                                  </div>
                                </SelectItem>
                              ))}
                            </Select>
                          )}

                          {/* 3. IX 默认连接 IPv4（自动获取；多 IP 时可切换） */}
                          {selectedIxId > 0 && (
                            ixIpv4Options.length > 1 ? (
                              <Select
                                description="已自动选择 IX 节点默认 IPv4，多 IP 节点可按需切换。"
                                isDisabled={structureLocked}
                                label="IX 连接 IP（IPv4）"
                                selectedKeys={
                                  currentConnectIp ? [currentConnectIp] : []
                                }
                                variant="bordered"
                                onSelectionChange={(keys) => {
                                  const nextIp = String(
                                    Array.from(keys)[0] || "",
                                  );
                                  setForm((prev) => ({
                                    ...prev,
                                    outNodeId: (prev.outNodeId || []).map(
                                      (ct) => ({
                                        ...ct,
                                        connectIp: nextIp,
                                      }),
                                    ),
                                  }));
                                }}
                              >
                                {ixIpv4Options.map((ip) => (
                                  <SelectItem key={ip}>{ip}</SelectItem>
                                ))}
                              </Select>
                            ) : (
                              <div className="rounded-xl border border-divider bg-content2/50 px-3.5 py-2.5 text-sm">
                                <div className="text-xs text-default-500">
                                  IX 默认连接地址（IPv4，自动获取）
                                </div>
                                <div
                                  className="mt-0.5 font-mono font-medium text-foreground"
                                  data-testid="tunnel-auto-ix-ip"
                                >
                                  {currentConnectIp || "未检测到 IPv4 地址"}
                                </div>
                              </div>
                            )
                          )}

                          {/* 4. IX 固定端口（可手填或留空自动分配） */}
                          <Input
                            description={buildIxPortDescription(selectedIxNode)}
                            errorMessage={errors.ixPort}
                            isDisabled={structureLocked}
                            isInvalid={!!errors.ixPort}
                            label="IX 固定端口"
                            placeholder="留空自动分配（推荐），例如 38052"
                            type="number"
                            value={ixPortInput}
                            variant="bordered"
                            onChange={(e) => setIxPortInput(e.target.value)}
                          />

                          {/* 5. 隧道传输协议（个人模式固定非 TLS TCP 只读说明） */}
                          <div className="rounded-xl border border-primary-200/60 bg-primary-50/40 px-3.5 py-2.5 text-xs text-primary-800 dark:border-primary-800/40 dark:bg-primary-900/20 dark:text-primary-200">
                            <span className="font-medium">
                              隧道传输协议：
                              {(
                                form.outNodeId?.[0]?.protocol ||
                                tunnelTransportFallback
                              ).toUpperCase()}
                            </span>
                            <span className="ml-2 text-default-600 dark:text-default-400">
                              非 TLS 认证中继（IPv4，符合广州前置合规策略）
                            </span>
                          </div>
                        </>
                      )}
                    </div>
                  );
                })()}
              </ModalBody>
              <ModalFooter>
                <Button variant="light" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="primary"
                  isLoading={submitLoading}
                  onPress={handleSubmit}
                >
                  {submitLoading
                    ? isEdit
                      ? "更新中..."
                      : "创建中..."
                    : isEdit
                      ? "更新"
                      : "创建"}
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>

      {/* 删除确认模态框 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={deleteModalOpen}
        placement="center"
        scrollBehavior="inside"
        size="2xl"
        onOpenChange={handleDeleteModalOpenChange}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-lg font-bold sm:text-xl">删除隧道</h2>
                <p className="text-xs font-normal leading-5 text-default-500 sm:text-sm">
                  {tunnelDeletePreview?.tunnelName || tunnelToDelete?.name
                    ? `即将删除“${tunnelDeletePreview?.tunnelName || tunnelToDelete?.name}”，删除前会先检查是否有关联规则。`
                    : "删除前会先检查是否有关联规则。"}
                </p>
              </ModalHeader>
              <ModalBody className="space-y-3 sm:space-y-4">
                {deletePreviewLoading ? (
                  <div className="flex items-center gap-3 rounded-xl border border-divider bg-content2/40 px-3 py-5 text-sm text-default-600 sm:px-4 sm:py-6">
                    <Spinner size="sm" />
                    正在检查是否有关联分组或业务...
                  </div>
                ) : deleteBlockedByDeps ? (
                  <div className="space-y-3" data-testid="tunnel-delete-blocked">
                    <Alert
                      color="danger"
                      description={`隧道「${tunnelDeletePreview?.tunnelName || tunnelToDelete?.name || ""}」当前仍被 ${deletePreviewGroupCount} 个业务分组${deletePreviewGroupNames.length > 0 ? `（${deletePreviewGroupNames.join("、")}）` : ""}、${deletePreviewForwardCount} 条业务关联。请先删除关联业务并在「隧道转发」删除对应分组，再删除此真实隧道。`}
                      title="已阻止删除：存在关联依赖"
                      variant="flat"
                    />
                    <div className="flex justify-end">
                      <Button
                        color="primary"
                        size="sm"
                        variant="flat"
                        onPress={() => {
                          setDeleteModalOpen(false);
                          navigate("/forward");
                        }}
                      >
                        前往隧道转发处理关联
                      </Button>
                    </div>
                  </div>
                ) : (
                  <Alert
                    color="warning"
                    description={`当前未发现关联规则。确认后将直接删除“${tunnelToDelete?.name || "该隧道"}”，此操作不可撤销。`}
                    title="可以直接删除"
                    variant="flat"
                  />
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="light" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="danger"
                  isDisabled={
                    deletePreviewLoading ||
                    deleteLoading ||
                    deleteBlockedByDeps
                  }
                  isLoading={deleteLoading}
                  onPress={confirmDelete}
                >
                  {deleteLoading ? "删除中..." : deleteConfirmLabel}
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>

      <LinkLatencyModal
        error={latencyError}
        isOpen={latencyModalOpen}
        latencyNote={latencyNote}
        loading={latencyLoading}
        results={latencyResults}
        tunnelName={latencyTunnel?.name || ""}
        onClose={() => setLatencyModalOpen(false)}
        onRetest={() => { if (latencyTunnel) void handleOpenLatencyTest(latencyTunnel); }}
      />
      <SpeedtestModal
        initialSourceNodeId={speedtestPair?.src}
        initialTargetNodeId={speedtestPair?.dst}
        isOpen={speedtestPair !== null}
        title={speedtestPair ? `链路测速：${speedtestPair.name}` : "链路测速"}
        onClose={() => setSpeedtestPair(null)}
      />

      {/* 诊断结果模态框 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden [&>div]:bg-content1 [&>div]:dark:bg-content1",
        }}
        isOpen={diagnosisModalOpen}
        placement="center"
        scrollBehavior="inside"
        size="4xl"
        onOpenChange={(open) => {
          setDiagnosisModalOpen(open);
          if (!open) {
            diagnosisAbortRef.current?.abort();
            diagnosisAbortRef.current = null;
            setDiagnosisLoading(false);
          }
        }}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1 bg-content1 border-b border-divider">
                <h2 className="text-xl font-bold">隧道诊断结果</h2>
                {currentDiagnosisTunnel && (
                  <div className="flex items-center gap-2">
                    <span className="text-small text-default-500">
                      {currentDiagnosisTunnel.name}
                    </span>
                    <Chip
                      color={
                        currentDiagnosisTunnel.type === 1
                          ? "primary"
                          : "secondary"
                      }
                      size="sm"
                      variant="flat"
                    >
                      {currentDiagnosisTunnel.type === 1
                        ? "端口转发"
                        : "隧道转发"}
                    </Chip>
                  </div>
                )}
              </ModalHeader>
              <ModalBody className="bg-transparent">
                {diagnosisResult ? (
                  <div className="space-y-4">
                    {diagnosisLoading && (
                      <div className="flex items-center justify-between rounded-lg border border-primary/20 bg-primary/5 px-3 py-2">
                        <div className="flex items-center gap-2 text-sm text-primary">
                          <Spinner size="sm" />
                          <span>
                            正在诊断 {diagnosisProgress.completed}/
                            {diagnosisProgress.total > 0
                              ? diagnosisProgress.total
                              : "?"}
                          </span>
                        </div>
                        <Chip color="primary" size="sm" variant="flat">
                          流式更新中
                        </Chip>
                      </div>
                    )}

                    {diagnosisProgress.timedOut && (
                      <Alert
                        color="warning"
                        description="诊断超时（单条30秒 / 整体2分钟），以下为当前已完成结果。"
                        title="诊断超时"
                        variant="flat"
                      />
                    )}

                    {/* 统计摘要 */}
                    <div className="grid grid-cols-3 gap-3">
                      <div className="text-center p-3 bg-default-100 rounded-lg border border-divider">
                        <div className="text-2xl font-bold text-foreground">
                          {diagnosisProgress.total > 0
                            ? diagnosisProgress.total
                            : diagnosisResult.results.length}
                        </div>
                        <div className="text-xs text-default-500 mt-1">
                          总测试数
                        </div>
                      </div>
                      <div className="text-center p-3 bg-success-50 dark:bg-success-900/20 rounded-lg border border-success-200 dark:border-success-700">
                        <div className="text-2xl font-bold text-success-600 dark:text-success-400">
                          {diagnosisProgress.completed > 0 ||
                          diagnosisProgress.total > 0
                            ? diagnosisProgress.success
                            : diagnosisResult.results.filter((r) => r.success)
                                .length}
                        </div>
                        <div className="text-xs text-success-600 dark:text-success-400/80 mt-1">
                          成功
                        </div>
                      </div>
                      <div className="text-center p-3 bg-danger-50 dark:bg-danger-900/20 rounded-lg border border-danger-200 dark:border-danger-700">
                        <div className="text-2xl font-bold text-danger-600 dark:text-danger-400">
                          {diagnosisProgress.completed > 0 ||
                          diagnosisProgress.total > 0
                            ? diagnosisProgress.failed
                            : diagnosisResult.results.filter((r) => !r.success)
                                .length}
                        </div>
                        <div className="text-xs text-danger-600 dark:text-danger-400/80 mt-1">
                          失败
                        </div>
                      </div>
                    </div>

                    {/* 桌面端表格展示 */}
                    <div className="hidden md:block space-y-3">
                      {(() => {
                        // 使用后端返回的 chainType 和 inx 字段进行分组
                        const groupedResults = {
                          entry: diagnosisResult.results.filter(
                            (r) => r.fromChainType === 1,
                          ),
                          chains: {} as Record<
                            number,
                            typeof diagnosisResult.results
                          >,
                          exit: diagnosisResult.results.filter(
                            (r) => r.fromChainType === 3,
                          ),
                        };

                        // 按 inx 分组链路测试
                        diagnosisResult.results.forEach((r) => {
                          if (r.fromChainType === 2 && r.fromInx != null) {
                            if (!groupedResults.chains[r.fromInx]) {
                              groupedResults.chains[r.fromInx] = [];
                            }
                            groupedResults.chains[r.fromInx].push(r);
                          }
                        });

                        const renderTableSection = (
                          title: string,
                          results: typeof diagnosisResult.results,
                        ) => {
                          if (results.length === 0) return null;

                          return (
                            <div
                              key={title}
                              className="border border-divider rounded-lg overflow-hidden"
                            >
                              <div className="bg-primary/10 dark:bg-primary/20 px-3 py-2 border-b border-divider">
                                <h3 className="text-sm font-semibold text-primary">
                                  {title}
                                </h3>
                              </div>
                              <table className="w-full text-sm">
                                <thead className="bg-default-100">
                                  <tr>
                                    <th className="px-3 py-2 text-left font-semibold text-xs">
                                      路径
                                    </th>
                                    <th className="px-3 py-2 text-center font-semibold text-xs w-20">
                                      状态
                                    </th>
                                    <th className="px-3 py-2 text-center font-semibold text-xs w-24">
                                      延迟(ms)
                                    </th>
                                    <th className="px-3 py-2 text-center font-semibold text-xs w-24">
                                      丢包率
                                    </th>
                                    <th className="px-3 py-2 text-center font-semibold text-xs w-20">
                                      质量
                                    </th>
                                  </tr>
                                </thead>
                                <tbody className="divide-y divide-divider bg-content1">
                                  {results.map((result, index) => {
                                    const isDiagnosing = Boolean(
                                      result.diagnosing,
                                    );
                                    const isSuccess = result.success === true;
                                    const quality = getDiagnosisQualityDisplay(
                                      result.averageTime,
                                      result.packetLoss,
                                    );

                                    return (
                                      <tr
                                        key={index}
                                        className={`hover:bg-default-50 dark:hover:bg-gray-700/50 ${
                                          isDiagnosing
                                            ? "bg-warning-50 dark:bg-warning-900/20"
                                            : isSuccess
                                              ? "bg-content1"
                                              : "bg-danger-50 dark:bg-danger-900/30"
                                        }`}
                                      >
                                        <td className="px-3 py-2">
                                          <div className="flex items-center gap-2">
                                            {isDiagnosing ? (
                                              <Spinner size="sm" />
                                            ) : (
                                              <span
                                                className={`w-5 h-5 rounded-full flex items-center justify-center text-xs ${
                                                  isSuccess
                                                    ? "bg-success text-white"
                                                    : "bg-danger text-white"
                                                }`}
                                              >
                                                {isSuccess ? "✓" : "✗"}
                                              </span>
                                            )}
                                            <div className="flex-1 min-w-0">
                                              <div className="font-medium text-foreground truncate">
                                                {result.description}
                                              </div>
                                              <div className="text-xs text-default-500 truncate">
                                                {result.targetIp}:
                                                {result.targetPort}
                                              </div>
                                            </div>
                                          </div>
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          <Chip
                                            color={
                                              isDiagnosing
                                                ? "warning"
                                                : isSuccess
                                                  ? "success"
                                                  : "danger"
                                            }
                                            size="sm"
                                            variant="flat"
                                          >
                                            {isDiagnosing
                                              ? "诊断中"
                                              : isSuccess
                                                ? "成功"
                                                : "失败"}
                                          </Chip>
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          {isSuccess ? (
                                            <span className="font-semibold text-primary">
                                              {result.averageTime?.toFixed(0)}
                                            </span>
                                          ) : (
                                            <span className="text-default-400">
                                              -
                                            </span>
                                          )}
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          {isSuccess ? (
                                            <span
                                              className={`font-semibold ${
                                                (result.packetLoss || 0) > 0
                                                  ? "text-warning"
                                                  : "text-success"
                                              }`}
                                            >
                                              {result.packetLoss?.toFixed(1)}%
                                            </span>
                                          ) : (
                                            <span className="text-default-400">
                                              -
                                            </span>
                                          )}
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          {isSuccess && quality ? (
                                            <Chip
                                              className="text-xs whitespace-nowrap"
                                              color={quality.color as any}
                                              size="sm"
                                              variant="flat"
                                            >
                                              {quality.text}
                                            </Chip>
                                          ) : (
                                            <span className="text-default-400">
                                              -
                                            </span>
                                          )}
                                        </td>
                                      </tr>
                                    );
                                  })}
                                </tbody>
                              </table>
                            </div>
                          );
                        };

                        return (
                          <>
                            {/* 入口测试 */}
                            {renderTableSection(
                              "🚪 入口测试",
                              groupedResults.entry,
                            )}

                            {/* 链路测试（按跳数排序） */}
                            {Object.keys(groupedResults.chains)
                              .map(Number)
                              .sort((a, b) => a - b)
                              .map((hop) =>
                                renderTableSection(
                                  `🔗 转发链 - 第${hop}跳`,
                                  groupedResults.chains[hop],
                                ),
                              )}

                            {/* 出口测试 */}
                            {renderTableSection(
                              "🚀 出口测试",
                              groupedResults.exit,
                            )}
                          </>
                        );
                      })()}
                    </div>

                    {/* 移动端卡片展示 */}
                    <div className="md:hidden space-y-3">
                      {(() => {
                        // 使用后端返回的 chainType 和 inx 字段进行分组
                        const groupedResults = {
                          entry: diagnosisResult.results.filter(
                            (r) => r.fromChainType === 1,
                          ),
                          chains: {} as Record<
                            number,
                            typeof diagnosisResult.results
                          >,
                          exit: diagnosisResult.results.filter(
                            (r) => r.fromChainType === 3,
                          ),
                        };

                        // 按 inx 分组链路测试
                        diagnosisResult.results.forEach((r) => {
                          if (r.fromChainType === 2 && r.fromInx != null) {
                            if (!groupedResults.chains[r.fromInx]) {
                              groupedResults.chains[r.fromInx] = [];
                            }
                            groupedResults.chains[r.fromInx].push(r);
                          }
                        });

                        const renderCardSection = (
                          title: string,
                          results: typeof diagnosisResult.results,
                        ) => {
                          if (results.length === 0) return null;

                          return (
                            <div key={title} className="space-y-2">
                              <div className="px-2 py-1.5 bg-primary/10 dark:bg-primary/20 rounded-lg border border-primary/30">
                                <h3 className="text-sm font-semibold text-primary">
                                  {title}
                                </h3>
                              </div>
                              {results.map((result, index) => {
                                const isDiagnosing = Boolean(result.diagnosing);
                                const isSuccess = result.success === true;
                                const quality = getDiagnosisQualityDisplay(
                                  result.averageTime,
                                  result.packetLoss,
                                );

                                return (
                                  <div
                                    key={index}
                                    className={`border rounded-lg p-3 ${
                                      isDiagnosing
                                        ? "border-warning-200 dark:border-warning-300/30 bg-warning-50 dark:bg-warning-900/20"
                                        : isSuccess
                                          ? "border-divider bg-content1"
                                          : "border-danger-200 dark:border-danger-300/30 bg-danger-50 dark:bg-danger-900/30"
                                    }`}
                                  >
                                    <div className="flex items-start gap-2 mb-2">
                                      {isDiagnosing ? (
                                        <Spinner size="sm" />
                                      ) : (
                                        <span
                                          className={`w-6 h-6 rounded-full flex items-center justify-center text-xs flex-shrink-0 ${
                                            isSuccess
                                              ? "bg-success text-white"
                                              : "bg-danger text-white"
                                          }`}
                                        >
                                          {isSuccess ? "✓" : "✗"}
                                        </span>
                                      )}
                                      <div className="flex-1 min-w-0">
                                        <div className="font-semibold text-sm text-foreground break-words">
                                          {result.description}
                                        </div>
                                        <div className="text-xs text-default-500 mt-0.5 break-all">
                                          {result.targetIp}:{result.targetPort}
                                        </div>
                                      </div>
                                      <Chip
                                        className="flex-shrink-0"
                                        color={
                                          isDiagnosing
                                            ? "warning"
                                            : isSuccess
                                              ? "success"
                                              : "danger"
                                        }
                                        size="sm"
                                        variant="flat"
                                      >
                                        {isDiagnosing
                                          ? "诊断中"
                                          : isSuccess
                                            ? "成功"
                                            : "失败"}
                                      </Chip>
                                    </div>

                                    {isSuccess ? (
                                      <div className="grid grid-cols-3 gap-2 mt-2 pt-2 border-t border-divider">
                                        <div className="text-center">
                                          <div className="text-lg font-bold text-primary">
                                            {result.averageTime?.toFixed(0)}
                                          </div>
                                          <div className="text-xs text-default-500">
                                            延迟(ms)
                                          </div>
                                        </div>
                                        <div className="text-center">
                                          <div
                                            className={`text-lg font-bold ${
                                              (result.packetLoss || 0) > 0
                                                ? "text-warning"
                                                : "text-success"
                                            }`}
                                          >
                                            {result.packetLoss?.toFixed(1)}%
                                          </div>
                                          <div className="text-xs text-default-500">
                                            丢包率
                                          </div>
                                        </div>
                                        <div className="text-center">
                                          {quality && (
                                            <>
                                              <Chip
                                                className="text-xs whitespace-nowrap"
                                                color={quality.color as any}
                                                size="sm"
                                                variant="flat"
                                              >
                                                {quality.text}
                                              </Chip>
                                              <div className="text-xs text-default-500 mt-0.5">
                                                质量
                                              </div>
                                            </>
                                          )}
                                        </div>
                                      </div>
                                    ) : (
                                      <div className="mt-2 pt-2 border-t border-divider">
                                        <div
                                          className={`text-xs ${
                                            isDiagnosing
                                              ? "text-warning"
                                              : "text-danger"
                                          }`}
                                        >
                                          {isDiagnosing
                                            ? result.message || "诊断中..."
                                            : result.message || "连接失败"}
                                        </div>
                                      </div>
                                    )}
                                  </div>
                                );
                              })}
                            </div>
                          );
                        };

                        return (
                          <>
                            {/* 入口测试 */}
                            {renderCardSection(
                              "🚪 入口测试",
                              groupedResults.entry,
                            )}

                            {/* 链路测试（按跳数排序） */}
                            {Object.keys(groupedResults.chains)
                              .map(Number)
                              .sort((a, b) => a - b)
                              .map((hop) =>
                                renderCardSection(
                                  `🔗 转发链 - 第${hop}跳`,
                                  groupedResults.chains[hop],
                                ),
                              )}

                            {/* 出口测试 */}
                            {renderCardSection(
                              "🚀 出口测试",
                              groupedResults.exit,
                            )}
                          </>
                        );
                      })()}
                    </div>

                    {/* 失败详情（仅桌面端显示，移动端已在卡片中显示） */}
                    {diagnosisResult.results.some(
                      (r) => r.success === false && !r.diagnosing,
                    ) && (
                      <div className="space-y-2 hidden md:block">
                        <h4 className="text-sm font-semibold text-danger">
                          失败详情
                        </h4>
                        <div className="space-y-2">
                          {diagnosisResult.results
                            .filter((r) => r.success === false && !r.diagnosing)
                            .map((result, index) => (
                              <Alert
                                key={index}
                                className="text-xs"
                                color="danger"
                                description={result.message || "连接失败"}
                                title={result.description}
                                variant="flat"
                              />
                            ))}
                        </div>
                      </div>
                    )}
                  </div>
                ) : (
                  <div className="text-center py-16">
                    <div className="w-16 h-16 bg-default-100 rounded-full flex items-center justify-center mx-auto mb-4">
                      <svg
                        aria-hidden="true"
                        className="w-8 h-8 text-default-400"
                        fill="none"
                        stroke="currentColor"
                        viewBox="0 0 24 24"
                      >
                        <path
                          d="M9.75 9.75l4.5 4.5m0-4.5l-4.5 4.5M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          strokeWidth={1.5}
                        />
                      </svg>
                    </div>
                    <h3 className="text-lg font-semibold text-foreground">
                      暂无诊断数据
                    </h3>
                  </div>
                )}
              </ModalBody>
              <ModalFooter className="border-t border-divider">
                <Button variant="light" onPress={onClose}>
                  关闭
                </Button>
                {currentDiagnosisTunnel && (
                  <Button
                    color="primary"
                    isLoading={diagnosisLoading}
                    onPress={() => handleDiagnose(currentDiagnosisTunnel)}
                  >
                    重新诊断
                  </Button>
                )}
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>

      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={batchDeleteModalOpen}
        onOpenChange={handleBatchDeleteModalOpenChange}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-lg font-bold sm:text-xl">批量删除隧道</h2>
                <p className="text-xs font-normal leading-5 text-default-500 sm:text-sm">
                  即将删除这 {selectedTunnelIdList.length}{" "}
                  条隧道，删除前会先检查是否有关联规则。
                </p>
              </ModalHeader>
              <ModalBody className="space-y-3 sm:space-y-4">
                {batchDeletePreviewLoading ? (
                  <div className="flex items-center gap-3 rounded-xl border border-divider bg-content2/40 px-3 py-5 text-sm text-default-600 sm:px-4 sm:py-6">
                    <Spinner size="sm" />
                    正在检查选中隧道是否有关联规则...
                  </div>
                ) : batchDeleteHasForwardDependencies ? (
                  <>
                    <Alert
                      color="warning"
                      description={`已选 ${selectedTunnelIdList.length} 条隧道，其中 ${batchDeleteDependentTunnelCount} 条仍被规则使用，共 ${batchDeleteTotalForwardCount} 条规则待处理。${batchDeleteDirectDeleteTunnelCount > 0 ? `其余 ${batchDeleteDirectDeleteTunnelCount} 条会直接删除。` : ""}`}
                      title="发现关联规则"
                      variant="flat"
                    />

                    <div className="max-h-64 space-y-3 overflow-y-auto scrollbar-hide rounded-xl border border-divider bg-content2/40 p-3 sm:max-h-72 sm:p-4">
                      {batchDeleteDependentItems.map((item) => (
                        <div
                          key={item.tunnelId}
                          className="rounded-lg border border-divider/70 bg-background/80 p-2.5 sm:p-3"
                        >
                          <div className="flex items-center justify-between gap-3">
                            <div className="min-w-0">
                              <p className="truncate text-sm font-medium text-foreground">
                                {item.tunnelName}
                              </p>
                              <p className="mt-1 text-xs text-default-500">
                                {item.forwardCount} 条规则依赖
                              </p>
                            </div>
                            <Chip color="warning" size="sm" variant="flat">
                              有关联
                            </Chip>
                          </div>

                          {item.sampleForwards.length > 0 ? (
                            <div className="mt-3 space-y-2">
                              {item.sampleForwards.map((forward) => (
                                <div
                                  key={forward.id}
                                  className="rounded-md bg-content1/70 px-2.5 py-2 sm:px-3"
                                >
                                  <div className="flex items-center justify-between gap-3">
                                    <span className="truncate text-xs font-medium text-foreground">
                                      {forward.name}
                                    </span>
                                    <span className="shrink-0 font-mono text-[11px] text-default-500">
                                      :{forward.inPort || 0}
                                    </span>
                                  </div>
                                  <p className="mt-1 text-[11px] text-default-500">
                                    用户：
                                    {forward.userName || `#${forward.userId}`}
                                  </p>
                                </div>
                              ))}
                              {item.forwardCount >
                              item.sampleForwards.length ? (
                                <p className="text-[11px] text-default-500">
                                  还有{" "}
                                  {item.forwardCount -
                                    item.sampleForwards.length}{" "}
                                  条规则未展开显示。
                                </p>
                              ) : null}
                            </div>
                          ) : null}
                        </div>
                      ))}
                    </div>

                    <RadioGroup
                      label="处理方式"
                      value={batchDeleteAction}
                      onValueChange={(value) => {
                        const nextAction = value as TunnelDeleteAction;

                        setBatchDeleteAction(nextAction);
                        if (nextAction !== "replace") {
                          setBatchDeleteTargetTunnelId(null);

                          return;
                        }

                        setBatchDeleteTargetTunnelId(
                          batchDeleteReplacementTunnels[0]?.id ?? null,
                        );
                      }}
                    >
                      <Radio value="replace">
                        保留规则，统一迁移到其他隧道
                        {batchDeleteReplaceUnavailable
                          ? "（当前无可用目标）"
                          : "（推荐）"}
                      </Radio>
                      <Radio value="delete_forwards">
                        直接删除这些关联规则
                      </Radio>
                    </RadioGroup>

                    {batchDeleteReplaceUnavailable ? (
                      <Alert
                        color="warning"
                        description="当前没有可承接这些规则的启用隧道，只能删除关联规则后再删除所选隧道。"
                        variant="flat"
                      />
                    ) : null}

                    {batchDeleteAction === "replace" &&
                    !batchDeleteReplaceUnavailable ? (
                      <div className="space-y-2">
                        <Select
                          label="目标隧道"
                          placeholder="请选择目标隧道"
                          selectedKeys={
                            batchDeleteTargetTunnelId
                              ? [String(batchDeleteTargetTunnelId)]
                              : []
                          }
                          variant="bordered"
                          onSelectionChange={(keys) => {
                            const selected = Array.from(keys)[0];

                            setBatchDeleteTargetTunnelId(
                              selected ? Number(selected) : null,
                            );
                          }}
                        >
                          {batchDeleteReplacementTunnels.map((tunnel) => (
                            <SelectItem key={String(tunnel.id)}>
                              {tunnel.name}
                            </SelectItem>
                          ))}
                        </Select>
                        <p className="text-xs text-default-500">
                          所有关联规则都会迁移到这里，删除列表中的隧道不会出现在可选项里。
                        </p>
                      </div>
                    ) : null}
                  </>
                ) : (
                  <Alert
                    color="warning"
                    description={`已选 ${selectedTunnelIdList.length} 条隧道，当前未发现关联规则。确认后将直接删除这些隧道，此操作不可撤销。`}
                    title="可以直接删除"
                    variant="flat"
                  />
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="light" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="danger"
                  isDisabled={
                    batchDeletePreviewLoading ||
                    (batchDeleteHasForwardDependencies &&
                      batchDeleteAction === "replace" &&
                      (!batchDeleteTargetTunnelId ||
                        batchDeleteReplaceUnavailable))
                  }
                  isLoading={batchLoading}
                  onPress={handleBatchDelete}
                >
                  {batchLoading ? "删除中..." : batchDeleteConfirmLabel}
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>

      <BatchActionResultModal
        failures={batchResultModal.failures}
        isOpen={batchResultModal.open}
        summary={batchResultModal.summary}
        title={batchResultModal.title}
        onOpenChange={(open) => {
          if (open) {
            setBatchResultModal((prev) => ({ ...prev, open: true }));

            return;
          }
          setBatchResultModal(EMPTY_BATCH_RESULT_MODAL_STATE);
        }}
      />
    </AnimatedPage>
  );
}

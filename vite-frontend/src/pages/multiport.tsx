import { SpeedtestModal } from "@/components/speedtest/SpeedtestCenter";
import { compareByCreatedTimeAsc, pruneCollapsedGroupMap } from "@/utils/group-collapse-storage";
import { useEffect, useMemo, useRef, useState } from "react";
import toast from "react-hot-toast";
import {
  Play,
  Square,
  Activity,
  Pencil,
  Route as RouteIcon,
  RotateCcw,
  RotateCw,
  Trash2,
} from "lucide-react";

import {
  createIXPathProfile,
  createIXRoute,
  diagnoseIXRoute,
  deleteIXPathProfile,
  deleteIXRoute,
  getIXPathProfiles,
  getIXPortPools,
  getIXPortResources,
  getIXRoutes,
  getNodeList,
  pauseIXRoute,
  reconcileIXRoute,
  resetIXRouteFlow,
  resumeIXRoute,
  updateIXPathProfile,
  updateIXRoute,
  type IXPathProfileApiItem,
  type IXPortPoolApiItem,
  type IXPortResourceApiItem,
  type IXRouteApiItem,
  type IXRouteDiagnosisApiItem,
} from "@/api";
import { AnimatedPage } from "@/components/animated-page";
import { filterEntryNodes, filterIXNodes, NO_ENTRY_NODES_HINT, NO_IX_NODES_HINT } from "@/utils/node-role";
import { CopyableEntryValue } from "@/components/copyable-entry-value";
import { needsIXRouteConfigSync } from "@/pages/multiport-sync";
import { BusinessHealthSummary } from "@/components/business-health-summary";
import {
  DiagnosisResultView,
  type DiagnosisDisplayItem,
} from "@/components/diagnosis-result-view";
import { PageLoadingState } from "@/components/page-state";
import {
  ForwardBusinessRow,
  ForwardBusinessList,
  ForwardGroupContainer,
  ForwardPageToolbar,
} from "@/components/forward-group-layout";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Input } from "@/shadcn-bridge/heroui/input";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import { formatTraffic } from "@/utils/traffic";
import {
  formatTrafficLimitGb,
  parseTrafficLimitGbInput,
  trafficLimitBytesToGbInput,
} from "@/utils/traffic-limit";
import { useLocalStorageState } from "@/hooks/use-local-storage-state";
import {
  isPathCollapsed,
  togglePathCollapsed,
  type CollapsedPathMap,
} from "@/pages/multiport-collapse";
import { isValidIPv4OnlyLandingHost } from "@/pages/forward/landing-target";
import { getNodePublicEntryAddress } from "@/utils/entry-address";
import {
  formatEntryPortHint,
  isPortAllowedInSpec,
  summarizePortRangeSpec,
} from "@/utils/port-range";
import { useBusinessHealth } from "@/hooks/use-business-health";
import {
  getBusinessStatusDisplay,
  getRuntimeStatusDisplay,
} from "@/utils/status-display";

interface NodeOption {
  id: number;
  name: string;
  role?: string;
  port?: string;
  serverIp?: string;
  serverIpV4?: string;
}

const emptyPathForm = {
  id: 0,
  name: "",
  entryNodeId: 0,
  ixNodeId: 0,
  entryPoolId: 0,
  ixPoolId: 0,
  protocolMode: "tcp_udp" as "tcp" | "udp" | "tcp_udp" | "",
  status: 1,
};

const emptyRouteForm = {
  id: 0,
  pathProfileId: 0,
  name: "",
  entryPort: "",
  ixPort: "",
  landingHost: "",
  landingPort: "",
  trafficLimitGb: "",
  protocolMode: "tcp_udp" as IXRouteApiItem["protocolMode"],
};

const protocolLabel: Record<IXRouteApiItem["protocolMode"], string> = {
  tcp: "TCP",
  udp: "UDP",
  tcp_udp: "TCP+UDP",
};

const protocolModes: IXRouteApiItem["protocolMode"][] = [
  "tcp",
  "tcp_udp",
  "udp",
];

const validOptionalPort = (value: string) => {
  if (!value.trim()) return true;
  const port = Number(value);

  return Number.isInteger(port) && port >= 1 && port <= 65535;
};

export default function MultiportPage() {
  const { byID: healthByID } = useBusinessHealth("ix_route");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [busyRouteId, setBusyRouteId] = useState(0);
  const [nodes, setNodes] = useState<NodeOption[]>([]);
  const [pools, setPools] = useState<IXPortPoolApiItem[]>([]);
  const [resourcesByPool, setResourcesByPool] = useState<
    Map<number, IXPortResourceApiItem[]>
  >(new Map());
  const [paths, setPaths] = useState<IXPathProfileApiItem[]>([]);
  const [routes, setRoutes] = useState<IXRouteApiItem[]>([]);
  const [pathModalOpen, setPathModalOpen] = useState(false);
  const [routeModalOpen, setRouteModalOpen] = useState(false);
  const [speedtestPath, setSpeedtestPath] = useState<{ src: number; dst: number; name: string } | null>(null);
  const [deletePath, setDeletePath] = useState<IXPathProfileApiItem | null>(
    null,
  );
  const [deleteRoute, setDeleteRoute] = useState<IXRouteApiItem | null>(null);
  const [resetRoute, setResetRoute] = useState<IXRouteApiItem | null>(null);
  const [syncRoute, setSyncRoute] = useState<IXRouteApiItem | null>(null);
  const [diagnosisRoute, setDiagnosisRoute] = useState<IXRouteApiItem | null>(
    null,
  );
  const [diagnosis, setDiagnosis] = useState<IXRouteDiagnosisApiItem | null>(
    null,
  );
  const diagnosisLoadGeneration = useRef(0);
  const [pathForm, setPathForm] = useState(emptyPathForm);
  const [routeForm, setRouteForm] = useState(emptyRouteForm);
  const [routeScopePathId, setRouteScopePathId] = useState<number | null>(null);
  const [collapsedPaths, setCollapsedPaths] =
    useLocalStorageState<CollapsedPathMap>(
      "dx3fv-multiport-collapsed-paths",
      {},
    );
  useEffect(() => {
    if (paths.length > 0) {
      setCollapsedPaths((prev) =>
        pruneCollapsedGroupMap(prev, paths.map((p) => p.id)),
      );
    }
  }, [paths, setCollapsedPaths]);

  const nodeById = useMemo(
    () => new Map(nodes.map((node) => [node.id, node])),
    [nodes],
  );
  const poolById = useMemo(
    () => new Map(pools.map((pool) => [pool.id, pool])),
    [pools],
  );
  const pathSupportsMode = (
    path: IXPathProfileApiItem,
    mode: IXRouteApiItem["protocolMode"],
  ) => {
    const entryPool = poolById.get(path.entryPoolId);
    const ixPool = poolById.get(path.ixPoolId);

    if (
      path.status !== 1 ||
      !nodeById.has(path.entryNodeId) ||
      !nodeById.has(path.ixNodeId) ||
      !entryPool ||
      !ixPool ||
      entryPool.status !== 1 ||
      ixPool.status !== 1 ||
      entryPool.kind !== "full" ||
      entryPool.nodeId !== path.entryNodeId ||
      ixPool.nodeId !== path.ixNodeId
    ) {
      return false;
    }
    if (ixPool.kind === "full") return true;

    return (resourcesByPool.get(ixPool.id) || []).some(
      (resource) =>
        !resource.excluded &&
        resource.verificationStatus === "verified" &&
        (mode === "udp" || resource.tcpMapped) &&
        (mode === "tcp" || resource.udpMapped),
    );
  };
  const availableRoutePaths = paths.filter((path) =>
    pathSupportsMode(path, routeForm.protocolMode),
  );
  const scopedRoutePath = routeScopePathId
    ? paths.find((path) => path.id === routeScopePathId)
    : undefined;
  const routesByPath = useMemo(() => {
    const grouped = new Map<number, IXRouteApiItem[]>();

    for (const route of routes) {
      const items = grouped.get(route.pathProfileId) || [];

      items.push(route);
      grouped.set(route.pathProfileId, items);
    }

    return grouped;
  }, [routes]);

  const loadAll = async () => {
    setLoading(true);
    try {
      const [pathResponse, routeResponse, poolResponse, nodeResponse] =
        await Promise.all([
          getIXPathProfiles(),
          getIXRoutes(),
          getIXPortPools(),
          getNodeList(),
        ]);

      for (const response of [
        pathResponse,
        routeResponse,
        poolResponse,
        nodeResponse,
      ]) {
        if (response.code !== 0) throw new Error(response.msg);
      }
      setPaths(pathResponse.data || []);
      setRoutes(routeResponse.data || []);
      setPools(poolResponse.data || []);
      setNodes(((nodeResponse.data || []) as NodeOption[]).filter((node) => node.role !== "landing"));
      const resourceEntries = await Promise.all(
        (poolResponse.data || [])
          .filter((pool) => pool.kind === "nat")
          .map(async (pool) => {
            const response = await getIXPortResources(pool.id);

            if (response.code !== 0) throw new Error(response.msg);

            return [pool.id, response.data || []] as const;
          }),
      );

      setResourcesByPool(new Map(resourceEntries));
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "加载多端口业务失败",
      );
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadAll();
  }, []);

  const openNewPath = () => {
    setPathForm(emptyPathForm);
    setPathModalOpen(true);
  };

  const openEditPath = (path: IXPathProfileApiItem) => {
    setPathForm({
      id: path.id,
      name: path.name,
      entryNodeId: path.entryNodeId,
      ixNodeId: path.ixNodeId,
      entryPoolId: path.entryPoolId,
      ixPoolId: path.ixPoolId,
      protocolMode: (path.protocolMode as "tcp" | "udp" | "tcp_udp" | "") || "",
      status: path.status,
    });
    setPathModalOpen(true);
  };

  const submitPath = async () => {
    if (!pathForm.name.trim() || !pathForm.entryNodeId || !pathForm.ixNodeId) {
      toast.error("请填写路径名称并选择前置入口与 IX 节点");

      return;
    }
    if (!pathForm.entryPoolId || !pathForm.ixPoolId) {
      toast.error("请选择前置入口与 IX 的端口资源");

      return;
    }
    if (pathForm.entryNodeId === pathForm.ixNodeId) {
      toast.error("前置入口与 IX 必须是两个独立节点身份");

      return;
    }
    setSaving(true);
    const response = pathForm.id
      ? await updateIXPathProfile(pathForm)
      : await createIXPathProfile({
          name: pathForm.name,
          entryNodeId: pathForm.entryNodeId,
          ixNodeId: pathForm.ixNodeId,
          entryPoolId: pathForm.entryPoolId,
          ixPoolId: pathForm.ixPoolId,
          protocolMode: pathForm.protocolMode || "tcp_udp",
          status: pathForm.status,
        });

    setSaving(false);
    if (response.code !== 0) {
      toast.error(response.msg || "保存路径失败");

      return;
    }
    toast.success(pathForm.id ? "路径已更新" : "路径已创建");
    setPathModalOpen(false);
    await loadAll();
  };

  const openGlobalNewRoute = () => {
    setRouteScopePathId(null);
    setRouteForm(emptyRouteForm);
    setRouteModalOpen(true);
  };

  const openScopedNewRoute = (path: IXPathProfileApiItem) => {
    const supportedModes = protocolModes.filter((mode) =>
      pathSupportsMode(path, mode),
    );

    if (supportedModes.length === 0) {
      toast.error("当前路径没有可用的协议端口资源");

      return;
    }
    const protocolMode =
      path.protocolMode === "tcp" ||
      path.protocolMode === "udp" ||
      path.protocolMode === "tcp_udp"
        ? path.protocolMode
        : supportedModes.includes("tcp_udp")
          ? "tcp_udp"
          : supportedModes[0];

    setRouteScopePathId(path.id);
    setRouteForm({ ...emptyRouteForm, pathProfileId: path.id, protocolMode });
    setRouteModalOpen(true);
  };

  const openEditRoute = (route: IXRouteApiItem) => {
    setRouteScopePathId(null);
    setRouteForm({
      id: route.id,
      pathProfileId: route.pathProfileId,
      name: route.name,
      entryPort: String(route.entryPort),
      ixPort: String(route.ixPublicPort),
      landingHost: route.landingHost,
      landingPort: String(route.landingPort),
      trafficLimitGb: trafficLimitBytesToGbInput(route.trafficLimitBytes),
      protocolMode: route.protocolMode,
    });
    setRouteModalOpen(true);
  };

  const submitRoute = async () => {
    const landingPort = Number(routeForm.landingPort);
    const parsedLimit = parseTrafficLimitGbInput(routeForm.trafficLimitGb);
    if (parsedLimit.error) {
      toast.error(parsedLimit.error);
      return;
    }

    if (!routeForm.pathProfileId || !routeForm.name.trim()) {
      toast.error("请选择路径并填写业务名称");

      return;
    }
    if (!routeForm.landingHost.trim()) {
      toast.error("请填写落地 IP 或域名");

      return;
    }
    if (!isValidIPv4OnlyLandingHost(routeForm.landingHost)) {
      toast.error("落地仅支持 IPv4 地址或具有 A 记录的域名");

      return;
    }
    if (
      !Number.isInteger(landingPort) ||
      landingPort < 1 ||
      landingPort > 65535
    ) {
      toast.error("落地端口必须是 1-65535");

      return;
    }
    if (!validOptionalPort(routeForm.entryPort)) {
      toast.error("前置入口端口必须留空或填写 1-65535");

      return;
    }
    if (routeForm.entryPort.trim()) {
      const parsedEntryPort = Number(routeForm.entryPort);
      if (parsedEntryPort === 22) {
        toast.error("端口 22 为 SSH 保留端口，不可分配");

        return;
      }
      const routePath = paths.find((p) => p.id === routeForm.pathProfileId);
      const entryNode = routePath ? nodeById.get(routePath.entryNodeId) : undefined;
      if (
        entryNode?.port &&
        !isPortAllowedInSpec(entryNode.port, parsedEntryPort)
      ) {
        toast.error(
          `入口端口 ${parsedEntryPort} 超出当前主机（${entryNode.name}）允许范围（${summarizePortRangeSpec(entryNode.port)}）`,
        );

        return;
      }
    }
    if (!validOptionalPort(routeForm.ixPort)) {
      toast.error("IX 中间端口必须留空或填写 1-65535");

      return;
    }
    const selectedPathForSubmit = paths.find(
      (p) => p.id === routeForm.pathProfileId,
    );
    const effectiveProtocolMode =
      selectedPathForSubmit?.protocolMode === "tcp" ||
      selectedPathForSubmit?.protocolMode === "udp" ||
      selectedPathForSubmit?.protocolMode === "tcp_udp"
        ? selectedPathForSubmit.protocolMode
        : routeForm.protocolMode;

    setSaving(true);
    const payload = {
      pathProfileId: routeForm.pathProfileId,
      name: routeForm.name.trim(),
      entryPort: routeForm.entryPort ? Number(routeForm.entryPort) : 0,
      ixPort: routeForm.ixPort ? Number(routeForm.ixPort) : 0,
      landingHost: routeForm.landingHost.trim(),
      landingPort,
      trafficLimitGb: parsedLimit.value,
      protocolMode: effectiveProtocolMode,
      ...(routeScopePathId && !routeForm.id
        ? { scopePathProfileId: routeScopePathId }
        : {}),
    };
    const response = routeForm.id
      ? await updateIXRoute({ ...payload, id: routeForm.id })
      : await createIXRoute(payload);

    setSaving(false);
    if (response.code !== 0) {
      toast.error(
        response.msg || (routeForm.id ? "更新业务失败" : "创建业务失败"),
      );

      return;
    }
    toast.success(
      routeForm.id
        ? "业务已更新，旧端口已在新 Listener 确认后释放"
        : response.data?.observedState === "active"
          ? "业务已创建并生效"
          : "业务已保存，等待节点同步",
    );
    setRouteModalOpen(false);
    await loadAll();
  };

  const mutateRoute = async (
    route: IXRouteApiItem,
    action: "pause" | "resume" | "reconcile",
  ) => {
    setBusyRouteId(route.id);
    const response =
      action === "pause"
        ? await pauseIXRoute(route.id)
        : action === "resume"
          ? await resumeIXRoute(route.id)
          : await reconcileIXRoute(route.id);

    setBusyRouteId(0);
    if (response.code !== 0) {
      toast.error(response.msg || "操作失败");

      return;
    }
    toast.success(
      action === "pause"
        ? "业务已暂停"
        : action === "resume"
          ? "业务已恢复"
          : "配置已重新同步",
    );
    await loadAll();
  };

  const confirmDeleteRoute = async () => {
    if (!deleteRoute) return;
    setBusyRouteId(deleteRoute.id);
    const response = await deleteIXRoute(deleteRoute.id);

    setBusyRouteId(0);
    if (response.code !== 0) {
      toast.error(response.msg || "删除业务失败");

      return;
    }
    toast.success(
      response.data?.observedState === "deleted"
        ? "业务与 Listener 已删除"
        : "删除已登记，Lease 将在 Listener 清理确认后释放",
    );
    setDeleteRoute(null);
    await loadAll();
  };

  const confirmResetRouteFlow = async () => {
    if (!resetRoute) return;
    setBusyRouteId(resetRoute.id);
    const response = await resetIXRouteFlow(resetRoute.id);

    setBusyRouteId(0);
    if (response.code !== 0) {
      toast.error(response.msg || "流量重置失败");

      return;
    }
    setRoutes((current) =>
      current.map((route) =>
        route.id === resetRoute.id
          ? { ...route, inFlow: 0, outFlow: 0 }
          : route,
      ),
    );
    setResetRoute(null);
    toast.success("流量已重置");
  };

  const confirmDeletePath = async () => {
    if (!deletePath) return;
    setSaving(true);
    const response = await deleteIXPathProfile(deletePath.id);

    setSaving(false);
    if (response.code !== 0) {
      toast.error(response.msg || "删除路径失败");

      return;
    }
    toast.success("路径已删除");
    setDeletePath(null);
    await loadAll();
  };

  const executeDiagnosis = async (route: IXRouteApiItem) => {
    const generation = ++diagnosisLoadGeneration.current;
    setDiagnosis(null);
    setBusyRouteId(route.id);
    const response = await diagnoseIXRoute(route.id);
    if (generation !== diagnosisLoadGeneration.current) return;
    setBusyRouteId(0);
    if (response.code !== 0 || !response.data) {
      toast.error(response.msg || "链路探测失败");
      return;
    }
    setDiagnosis(response.data);
  };

  const openDiagnosis = (route: IXRouteApiItem) => {
    setDiagnosisRoute(route);
    void executeDiagnosis(route);
  };

  const runDiagnosis = async () => {
    if (!diagnosisRoute) return;
    await executeDiagnosis(diagnosisRoute);
  };

  const diagnosisItems = useMemo<DiagnosisDisplayItem[]>(() => {
    if (!diagnosis) return [];
    return (diagnosis.legs || []).map((leg, index) => ({
      id: `${leg.protocol}-${leg.leg}-${index}`,
      section:
        leg.section || (leg.leg === "gz_to_ix" ? "隧道链路" : "目标连接"),
      path: `${leg.from} → ${leg.to}`,
      target: leg.target,
      protocol: leg.protocol,
      status: leg.status,
      latencyMs: leg.status === "PASS" ? leg.latencyMs : undefined,
      failureRate: leg.failureRate ?? leg.loss,
      successCount: leg.successCount,
      totalCount: leg.totalCount,
      quality: leg.quality,
      message: leg.error,
    }));
  }, [diagnosis]);

  if (loading) return <PageLoadingState message="正在加载多端口业务" />;

  return (
    <AnimatedPage className="px-3 py-6 space-y-5 lg:px-6">
      <ForwardPageToolbar
        busy={loading}
        description="前置入口到 IX 路径与独立落地业务"
        icon={<RouteIcon className="h-5 w-5" />}
        title="多端口转发"
        onAddBusiness={openGlobalNewRoute}
        onAddPath={openNewPath}
        onRefresh={() => void loadAll()}
      />

      {paths.length === 0 ? (
        <div className="py-14 text-center text-default-500">
          暂无前置入口到 IX 路径
        </div>
      ) : (
        <div className="space-y-4">
          {paths.map((path) => {
            const pathRoutes = routesByPath.get(path.id) || [].sort(compareByCreatedTimeAsc);
            const entryNode = nodeById.get(path.entryNodeId);
            const ixNode = nodeById.get(path.ixNodeId);
            const collapsed = isPathCollapsed(collapsedPaths, path.id);

            return (
              <ForwardGroupContainer
                key={path.id}
                collapsed={collapsed}
                count={pathRoutes.length}
                description={`${entryNode?.name || `Node #${path.entryNodeId}`} → ${ixNode?.name || `Node #${path.ixNodeId}`}`}
                name={path.name}
                onSpeedtest={() =>
                  setSpeedtestPath({
                    src: path.entryNodeId,
                    dst: path.ixNodeId,
                    name: path.name,
                  })
                }
                statusColor={path.status === 1 ? "success" : "default"}
                statusText={path.status === 1 ? "已启用" : "已停用"}
                onAddBusiness={() => openScopedNewRoute(path)}
                onDelete={() => setDeletePath(path)}
                onEdit={() => openEditPath(path)}
                onToggle={() =>
                  setCollapsedPaths((state) =>
                    togglePathCollapsed(state, path.id),
                  )
                }
              >
                <ForwardBusinessList emptyText="当前路径还没有业务">
                  {pathRoutes.length > 0
                    ? pathRoutes.map((route) => {
                        const businessStatus = getBusinessStatusDisplay(
                          route.desiredState,
                        );
                        const runtimeStatus = getRuntimeStatusDisplay(
                          route.observedState,
                        );

                        return (
                          <ForwardBusinessRow
                            key={route.id}
                            actions={
                              <>
                                <Button
                                  isIconOnly
                                  aria-label="诊断"
                                  isDisabled={route.observedState !== "active" && route.desiredState !== "paused"}
                                  isLoading={busyRouteId === route.id}
                                  size="sm"
                                  title="诊断"
                                  variant="light"
                                  onPress={() => void openDiagnosis(route)}
                                >
                                  <Activity className="h-4 w-4" />
                                </Button>
                                <Button
                                  isIconOnly
                                  aria-label="编辑"
                                  isDisabled={
                                    route.observedState !== "active" &&
                                    route.desiredState !== "paused"
                                  }
                                  size="sm"
                                  title="编辑"
                                  variant="light"
                                  onPress={() => openEditRoute(route)}
                                >
                                  <Pencil className="h-4 w-4" />
                                </Button>
                                {route.desiredState === "paused" ? (
                                  <Button
                                    isIconOnly
                                    aria-label="启用"
                                    isLoading={busyRouteId === route.id}
                                    size="sm"
                                    title="启用"
                                    variant="light"
                                    onPress={() =>
                                      void mutateRoute(route, "resume")
                                    }
                                  >
                                    <Play className="h-4 w-4" />
                                  </Button>
                                ) : (
                                  <Button
                                    isIconOnly
                                    aria-label="停用"
                                    isLoading={busyRouteId === route.id}
                                    size="sm"
                                    title="停用"
                                    variant="light"
                                    onPress={() =>
                                      void mutateRoute(route, "pause")
                                    }
                                  >
                                    <Square className="h-4 w-4" />
                                  </Button>
                                )}
                                {needsIXRouteConfigSync(route) && (
                                  <Button
                                    isIconOnly
                                    aria-label="重新同步配置"
                                    color="warning"
                                    isLoading={busyRouteId === route.id}
                                    size="sm"
                                    title="重新同步配置"
                                    variant="light"
                                    onPress={() => setSyncRoute(route)}
                                  >
                                    <RotateCw className="h-4 w-4" />
                                  </Button>
                                )}
                                <Button
                                  isIconOnly
                                  aria-label="删除"
                                  color="danger"
                                  isLoading={busyRouteId === route.id}
                                  size="sm"
                                  title="删除"
                                  variant="light"
                                  onPress={() => setDeleteRoute(route)}
                                >
                                  <Trash2 className="h-4 w-4" />
                                </Button>
                              </>
                            }
                            identity={
                              <div className="min-w-0 text-left">
                                <div className="break-words font-medium text-foreground">
                                  {route.name}
                                </div>
                                <div className="mt-1.5 flex flex-wrap items-center justify-start gap-1.5">
                                  <Chip
                                    color={businessStatus.color}
                                    size="sm"
                                    variant="flat"
                                  >
                                    业务状态：{businessStatus.text}
                                  </Chip>
                                  <Chip
                                    color={runtimeStatus.color}
                                    size="sm"
                                    variant="flat"
                                  >
                                    运行状态：{runtimeStatus.text}
                                  </Chip>
                                  <Chip size="sm" variant="bordered">
                                    {protocolLabel[route.protocolMode]}
                                  </Chip>
                                </div>
                              </div>
                            }
                            route={
                              <div className="text-sm break-all">
                                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                                  <span className="inline-flex min-w-0 items-center">
                                    IP：
                                    <CopyableEntryValue
                                      label="入口 IP"
                                      value={getNodePublicEntryAddress(
                                        entryNode,
                                      )}
                                    />
                                  </span>
                                  <span className="inline-flex items-center">
                                    端口：
                                    <CopyableEntryValue
                                      label="入口端口"
                                      value={route.entryPort || null}
                                    />
                                  </span>
                                </div>
                                <div className="text-default-500">
                                  IX :{route.ixPublicPort} → {route.landingHost}
                                  :{route.landingPort}
                                </div>
                              </div>
                            }
                            traffic={
                              <div className="text-sm">
                                <div>
                                  累计流量：
                                  {formatTraffic(route.inFlow + route.outFlow)}
                                  {Number(route.trafficLimitBytes || 0) > 0 && (
                                    <span className="ml-1 text-xs text-default-500">
                                      / {formatTrafficLimitGb(route.trafficLimitBytes)}
                                    </span>
                                  )}
                                </div>
                                {route.limitPaused === 1 && (
                                  <div className="mt-1">
                                    <Chip color="danger" size="sm" variant="flat">
                                      流量已达上限
                                    </Chip>
                                  </div>
                                )}
                                <Button
                                  className="mt-1 h-7 min-w-0 px-2 text-xs"
                                  isDisabled={route.inFlow + route.outFlow <= 0}
                                  isLoading={
                                    busyRouteId === route.id &&
                                    resetRoute?.id === route.id
                                  }
                                  size="sm"
                                  startContent={
                                    <RotateCcw className="h-3.5 w-3.5" />
                                  }
                                  variant="light"
                                  onPress={() => setResetRoute(route)}
                                >
                                  重置流量
                                </Button>
                                {route.lastError && (
                                  <div className="mt-1 text-danger break-words">
                                    {route.lastError}
                                  </div>
                                )}
                                <div className="mt-2">
                                  <BusinessHealthSummary
                                    compact
                                    enabled={route.desiredState === "active"}
                                    health={healthByID.get(route.id)}
                                  />
                                </div>
                              </div>
                            }
                          />
                        );
                      })
                    : undefined}
                </ForwardBusinessList>
              </ForwardGroupContainer>
            );
          })}
        </div>
      )}

      <Modal
        isOpen={pathModalOpen}
        scrollBehavior="inside"
        onOpenChange={setPathModalOpen}
      >
        <ModalContent>
          <ModalHeader>{pathForm.id ? "编辑路径" : "新增路径"}</ModalHeader>
          <ModalBody className="space-y-4">
            <Input
              label="路径名称"
              value={pathForm.name}
              onChange={(event) =>
                setPathForm((form) => ({ ...form, name: event.target.value }))
              }
            />
            {(() => {
              const entryCandidates = filterEntryNodes(nodes);
              if (entryCandidates.length === 0) {
                return (
                  <div className="rounded-lg border border-warning-200 bg-warning-50/70 px-3 py-2 text-xs text-warning-800">
                    {NO_ENTRY_NODES_HINT}
                  </div>
                );
              }
              return (
                <Select
                  label="前置入口"
                  placeholder="请选择前置入口节点"
                  selectedKeys={
                    pathForm.entryNodeId ? [String(pathForm.entryNodeId)] : []
                  }
                  onSelectionChange={(keys) =>
                    setPathForm((form) => ({
                      ...form,
                      entryNodeId: Number(Array.from(keys)[0]),
                      entryPoolId: 0,
                    }))
                  }
                >
                  {entryCandidates.map((node) => (
                    <SelectItem key={String(node.id)} textValue={node.name}>
                      {node.name}
                    </SelectItem>
                  ))}
                </Select>
              );
            })()}
            <Select
              label="前置入口端口策略"
              selectedKeys={
                pathForm.entryPoolId ? [String(pathForm.entryPoolId)] : []
              }
              onSelectionChange={(keys) =>
                setPathForm((form) => ({
                  ...form,
                  entryPoolId: Number(Array.from(keys)[0]),
                }))
              }
            >
              {pools
                .filter(
                  (pool) =>
                    pool.nodeId === pathForm.entryNodeId &&
                    pool.kind === "full",
                )
                .map((pool) => (
                  <SelectItem key={String(pool.id)} textValue={pool.name}>
                    {pool.name}
                  </SelectItem>
                ))}
            </Select>
            {(() => {
              const ixCandidates = filterIXNodes(nodes).filter(
                (n) => n.id !== pathForm.entryNodeId,
              );
              if (ixCandidates.length === 0) {
                return (
                  <div className="rounded-lg border border-warning-200 bg-warning-50/70 px-3 py-2 text-xs text-warning-800">
                    {NO_IX_NODES_HINT}
                  </div>
                );
              }
              return (
                <Select
                  label="IX 节点"
                  placeholder="请选择 IX 中转节点"
                  selectedKeys={
                    pathForm.ixNodeId ? [String(pathForm.ixNodeId)] : []
                  }
                  onSelectionChange={(keys) =>
                    setPathForm((form) => ({
                      ...form,
                      ixNodeId: Number(Array.from(keys)[0]),
                      ixPoolId: 0,
                    }))
                  }
                >
                  {ixCandidates.map((node) => (
                    <SelectItem key={String(node.id)} textValue={node.name}>
                      {node.name}
                    </SelectItem>
                  ))}
                </Select>
              );
            })()}
            <Select
              label="IX 端口资源"
              selectedKeys={
                pathForm.ixPoolId ? [String(pathForm.ixPoolId)] : []
              }
              onSelectionChange={(keys) =>
                setPathForm((form) => ({
                  ...form,
                  ixPoolId: Number(Array.from(keys)[0]),
                }))
              }
            >
              {pools
                .filter((pool) => pool.nodeId === pathForm.ixNodeId)
                .map((pool) => (
                  <SelectItem key={String(pool.id)} textValue={pool.name}>
                    {pool.name}
                  </SelectItem>
                ))}
            </Select>
            {(() => {
              const pathHasRoutes =
                pathForm.id > 0 &&
                routes.some(
                  (r) =>
                    r.pathProfileId === pathForm.id &&
                    r.desiredState !== "deleted",
                );
              if (pathHasRoutes) {
                return (
                  <div className="rounded-lg border border-warning-200 bg-warning-50/70 px-3 py-2 text-xs text-warning-800">
                    <div className="font-medium">
                      分组协议：
                      {pathForm.protocolMode
                        ? protocolLabel[pathForm.protocolMode]
                        : "历史混合"}
                      （已锁定）
                    </div>
                    <div className="mt-0.5">
                      当前分组下已有业务，不能直接修改协议。如需使用其他协议，请创建新的分组。
                    </div>
                  </div>
                );
              }
              return (
                <Select
                  label="分组业务协议"
                  selectedKeys={[pathForm.protocolMode || "tcp_udp"]}
                  onSelectionChange={(keys) =>
                    setPathForm((form) => ({
                      ...form,
                      protocolMode: String(
                        Array.from(keys)[0] || "tcp_udp",
                      ) as "tcp" | "udp" | "tcp_udp",
                    }))
                  }
                >
                  <SelectItem key="tcp">TCP</SelectItem>
                  <SelectItem key="tcp_udp">TCP+UDP</SelectItem>
                  <SelectItem key="udp">UDP</SelectItem>
                </Select>
              );
            })()}
            {pathForm.id > 0 && (
              <Select
                label="路径状态"
                selectedKeys={[String(pathForm.status)]}
                onSelectionChange={(keys) =>
                  setPathForm((form) => ({
                    ...form,
                    status: Number(Array.from(keys)[0]),
                  }))
                }
              >
                <SelectItem key="1">启用</SelectItem>
                <SelectItem key="0">停用</SelectItem>
              </Select>
            )}
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => setPathModalOpen(false)}>
              取消
            </Button>
            <Button
              color="primary"
              isLoading={saving}
              onPress={() => void submitPath()}
            >
              保存
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={routeModalOpen}
        placement="center"
        scrollBehavior="inside"
        size="lg"
        onOpenChange={(open) => {
          setRouteModalOpen(open);
          if (!open) setRouteScopePathId(null);
        }}
      >
        <ModalContent>
          <ModalHeader>
            {routeForm.id ? "编辑多端口业务" : "新增多端口业务"}
          </ModalHeader>
          <ModalBody className="space-y-4">
            {routeScopePathId || routeForm.id > 0 ? (() => {
              const boundPath = paths.find(
                (p) => p.id === (routeScopePathId || routeForm.pathProfileId),
              );
              return (
                <div
                  className="rounded-lg border border-divider bg-default-50/70 px-3 py-2"
                  data-testid="scoped-path-profile"
                >
                  <div className="text-xs text-default-500">当前路径</div>
                  <div className="mt-0.5 text-sm font-medium text-foreground">
                    {boundPath?.name || `路径 #${routeScopePathId || routeForm.pathProfileId}`}
                  </div>
                </div>
              );
            })() : (
              <Select
                isDisabled={routeForm.id > 0}
                label="前置入口 → IX 路径"
                selectedKeys={
                  routeForm.pathProfileId
                    ? [String(routeForm.pathProfileId)]
                    : []
                }
                onSelectionChange={(keys) => {
                  const nextPathId = Number(Array.from(keys)[0]);
                  const nextPath = paths.find((p) => p.id === nextPathId);
                  setRouteForm((form) => ({
                    ...form,
                    pathProfileId: nextPathId,
                    protocolMode:
                      nextPath?.protocolMode === "tcp" ||
                      nextPath?.protocolMode === "udp" ||
                      nextPath?.protocolMode === "tcp_udp"
                        ? nextPath.protocolMode
                        : form.protocolMode,
                  }));
                }}
              >
                {availableRoutePaths.map((path) => (
                  <SelectItem key={String(path.id)} textValue={path.name}>
                    {path.name}
                  </SelectItem>
                ))}
              </Select>
            )}
            <Input
              label="业务名称"
              value={routeForm.name}
              onChange={(event) =>
                setRouteForm((form) => ({ ...form, name: event.target.value }))
              }
            />
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              <Input
                description={(() => {
                  const activePath = paths.find(
                    (p) => p.id === routeForm.pathProfileId,
                  );
                  const activeEntryNode = activePath
                    ? nodeById.get(activePath.entryNodeId)
                    : undefined;
                  return formatEntryPortHint(
                    activeEntryNode?.port,
                    activeEntryNode?.name,
                    Boolean(routeForm.id),
                  );
                })()}
                label="前置入口端口"
                type="number"
                value={routeForm.entryPort}
                onChange={(event) =>
                  setRouteForm((form) => ({
                    ...form,
                    entryPort: event.target.value,
                  }))
                }
              />
              <Input
                description={
                  routeForm.id
                    ? "保留原值不迁移；清空后从已核验 NAT 资源重新分配"
                    : "留空从已核验 NAT 资源分配"
                }
                label="IX 中间端口"
                type="number"
                value={routeForm.ixPort}
                onChange={(event) =>
                  setRouteForm((form) => ({
                    ...form,
                    ixPort: event.target.value,
                  }))
                }
              />
              <Input
                description="IPv4 地址或具有 A 记录的域名"
                label="落地 IP / 域名"
                placeholder="192.0.2.10 或 example.com"
                value={routeForm.landingHost}
                onChange={(event) =>
                  setRouteForm((form) => ({
                    ...form,
                    landingHost: event.target.value,
                  }))
                }
              />
              <Input
                label="落地端口"
                type="number"
                value={routeForm.landingPort}
                onChange={(event) =>
                  setRouteForm((form) => ({
                    ...form,
                    landingPort: event.target.value,
                  }))
                }
              />
            </div>
            <Input
              description="留空或 0 表示不限制；支持小数（如 0.5），按累计上行+下行触发单业务自动暂停"
              label="流量限制（GB）"
              placeholder="不限制"
              type="number"
              value={routeForm.trafficLimitGb}
              onChange={(event) =>
                setRouteForm((form) => ({
                  ...form,
                  trafficLimitGb: event.target.value,
                }))
              }
            />
            {(() => {
              const selectedPath = paths.find((p) => p.id === routeForm.pathProfileId);
              const lockedMode = selectedPath?.protocolMode;
              if (lockedMode) {
                return (
                  <div className="rounded-lg border border-default-200 bg-default-50 px-3 py-2 text-xs text-default-600">
                    <span className="font-medium text-default-700">业务协议：</span>
                    <span>{protocolLabel[lockedMode]}（沿用所属分组协议，不可在业务内单独更改）</span>
                  </div>
                );
              }
              return (
            <Select
              label="协议"
              selectedKeys={[routeForm.protocolMode]}
              onSelectionChange={(keys) => {
                const protocolMode = Array.from(
                  keys,
                )[0] as IXRouteApiItem["protocolMode"];

                setRouteForm((form) => {
                  const selectedPath = paths.find(
                    (path) => path.id === form.pathProfileId,
                  );

                  return {
                    ...form,
                    protocolMode,
                    pathProfileId:
                      !routeScopePathId &&
                      selectedPath &&
                      !pathSupportsMode(selectedPath, protocolMode)
                        ? 0
                        : form.pathProfileId,
                  };
                });
              }}
            >
              {protocolModes
                .filter(
                  (mode) =>
                    !scopedRoutePath || pathSupportsMode(scopedRoutePath, mode),
                )
                .map((mode) => (
                  <SelectItem key={mode}>{protocolLabel[mode]}</SelectItem>
                ))}
            </Select>
              );
            })()}
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => setRouteModalOpen(false)}>
              取消
            </Button>
            <Button
              color="primary"
              isLoading={saving}
              onPress={() => void submitRoute()}
            >
              {routeForm.id ? "保存" : "创建"}
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={Boolean(diagnosisRoute)}
        scrollBehavior="inside"
        size="2xl"
        onOpenChange={(open) => {
          if (!open) {
            diagnosisLoadGeneration.current += 1;
            setDiagnosisRoute(null);
            setDiagnosis(null);
          }
        }}
      >
        <ModalContent>
          <ModalHeader>链路探测结果</ModalHeader>
          <ModalBody className="space-y-4">
            <DiagnosisResultView
              businessType="多端口转发"
              estimatedLatencyMs={diagnosis?.estimatedLatencyMs}
              faultLocation={diagnosis?.faultLocation}
              faultReason={diagnosis?.faultReason}
              items={diagnosisItems}
              loading={Boolean(
                diagnosisRoute && busyRouteId === diagnosisRoute.id,
              )}
              measuredAt={diagnosis?.completedTime}
              notApplicableMessage={diagnosis?.message}
              overallStatus={diagnosis?.overallStatus}
              ruleName={diagnosisRoute?.name || "-"}
              tcpNotApplicable={Boolean(diagnosis?.tcpNotApplicable)}
            />
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => setDiagnosisRoute(null)}>
              关闭
            </Button>
            <Button
              color="primary"
              isLoading={Boolean(
                diagnosisRoute && busyRouteId === diagnosisRoute.id,
              )}
              onPress={() => void runDiagnosis()}
            >
              重新诊断
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={Boolean(resetRoute)}
        placement="center"
        size="sm"
        onOpenChange={(open) => {
          if (!open && busyRouteId !== resetRoute?.id) setResetRoute(null);
        }}
      >
        <ModalContent>
          <ModalHeader>确认重置</ModalHeader>
          <ModalBody>
            确认重置这条业务的累计流量？该操作不会删除业务配置。
          </ModalBody>
          <ModalFooter>
            <Button
              isDisabled={busyRouteId === resetRoute?.id}
              variant="light"
              onPress={() => setResetRoute(null)}
            >
              取消
            </Button>
            <Button
              color="primary"
              isLoading={busyRouteId === resetRoute?.id}
              onPress={() => void confirmResetRouteFlow()}
            >
              确认重置
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={Boolean(syncRoute)}
        placement="center"
        size="sm"
        onOpenChange={(open) => {
          if (!open && busyRouteId !== syncRoute?.id) setSyncRoute(null);
        }}
      >
        <ModalContent>
          <ModalHeader>重新同步配置</ModalHeader>
          <ModalBody>
            <p className="text-sm text-default-700">
              确认向入口节点与 IX 节点重新同步“{syncRoute?.name}”的运行配置？
            </p>
            <p className="text-xs text-default-500">
              该操作仅作用于当前一条业务，不会修改入口端口、IX 端口或租约，也不会影响同组及其他正常运行的业务；可用于恢复配置同步异常或等待下发状态。
            </p>
          </ModalBody>
          <ModalFooter>
            <Button
              isDisabled={busyRouteId === syncRoute?.id}
              variant="light"
              onPress={() => setSyncRoute(null)}
            >
              取消
            </Button>
            <Button
              color="warning"
              isLoading={Boolean(syncRoute && busyRouteId === syncRoute.id)}
              onPress={async () => {
                if (!syncRoute) return;
                const target = syncRoute;
                await mutateRoute(target, "reconcile");
                setSyncRoute(null);
              }}
            >
              确认重新同步
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={Boolean(deleteRoute)}
        onOpenChange={(open) => !open && setDeleteRoute(null)}
      >
        <ModalContent>
          <ModalHeader>删除多端口业务</ModalHeader>
          <ModalBody>
            确认删除“{deleteRoute?.name}”？端口只会在两段 Listener
            清理确认后释放。
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => setDeleteRoute(null)}>
              取消
            </Button>
            <Button
              color="danger"
              isLoading={Boolean(deleteRoute && busyRouteId === deleteRoute.id)}
              onPress={() => void confirmDeleteRoute()}
            >
              删除
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={Boolean(deletePath)}
        onOpenChange={(open) => !open && setDeletePath(null)}
      >
        <ModalContent>
          <ModalHeader>删除路径</ModalHeader>
          <ModalBody>
            确认删除“{deletePath?.name}”？存在活动业务时系统会拒绝删除。
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => setDeletePath(null)}>
              取消
            </Button>
            <Button
              color="danger"
              isLoading={saving}
              onPress={() => void confirmDeletePath()}
            >
              删除
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>
          <SpeedtestModal
        initialSourceNodeId={speedtestPath?.src}
        initialTargetNodeId={speedtestPath?.dst}
        isOpen={speedtestPath !== null}
        title={speedtestPath ? `多端口路径测速：${speedtestPath.name}` : "链路测速"}
        onClose={() => setSpeedtestPath(null)}
      />
    </AnimatedPage>
  );
}

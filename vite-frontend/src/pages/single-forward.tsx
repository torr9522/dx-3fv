import { SpeedtestModal } from "@/components/speedtest/SpeedtestCenter";
import { useLocalStorageState } from "@/hooks/use-local-storage-state";
import { compareByCreatedTimeAsc, pruneCollapsedGroupMap, type CollapsedGroupMap } from "@/utils/group-collapse-storage";
import type {
  ForwardApiItem,
  ForwardPageGroupApiItem,
  NodeApiItem,
} from "@/api/types";
import type { ForwardDiagnosisResult } from "@/pages/forward/diagnosis";

import { useCallback, useEffect, useMemo, useState } from "react";
import toast from "react-hot-toast";
import {
  Activity,
  FolderTree,
  Pencil,
  Play,
  RotateCcw,
  Square,
  Trash2,
} from "lucide-react";

import {
  createForward,
  createForwardPageGroup,
  deleteForward,
  deleteForwardPageGroup,
  diagnoseForward,
  getForwardList,
  getForwardPageGroups,
  getNodeList,
  pauseForwardService,
  resetForwardFlow,
  resumeForwardService,
  updateForward,
  updateForwardPageGroup,
} from "@/api";
import { AnimatedPage } from "@/components/animated-page";
import { filterEntryNodes, NO_ENTRY_NODES_HINT } from "@/utils/node-role";
import { CopyableEntryValue } from "@/components/copyable-entry-value";
import { BusinessHealthSummary } from "@/components/business-health-summary";
import { LandingTargetFields } from "@/components/landing-target-fields";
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
import {
  emptyLandingTarget,
  formatLandingTargets,
  parseLandingTargets,
  type LandingTarget,
  validateLandingTargets,
} from "@/pages/forward/landing-target";
import { formatTraffic } from "@/utils/traffic";
import {
  formatTrafficLimitGb,
  parseTrafficLimitGbInput,
  trafficLimitBytesToGbInput,
} from "@/utils/traffic-limit";
import {
  getBusinessStatusDisplay,
  getRuntimeStatusDisplay,
} from "@/utils/status-display";
import { useBusinessHealth } from "@/hooks/use-business-health";
import {
  getNodePublicEntryAddress,
  normalizePublicEntryAddress,
} from "@/utils/entry-address";
import {
  formatEntryPortHint,
  isPortAllowedInSpec,
  summarizePortRangeSpec,
} from "@/utils/port-range";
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

type ForwardProtocol = "tcp" | "udp" | "tcp+udp";

interface DirectForward extends ForwardApiItem {
  entryNodeId: number;
  protocol: ForwardProtocol;
}

interface FormState {
  id?: number;
  groupId: number | null;
  name: string;
  entryNodeId: number | null;
  inPort: number | null;
  trafficLimitGb: string;
  landingTargets: LandingTarget[];
  protocol: ForwardProtocol;
}

const emptyForm = (): FormState => ({
  groupId: null,
  name: "",
  entryNodeId: null,
  inPort: null,
  trafficLimitGb: "",
  landingTargets: [emptyLandingTarget()],
  protocol: "tcp+udp",
});

const normalizeDirectForward = (item: ForwardApiItem): DirectForward => ({
  ...item,
  entryNodeId: Number(item.entryNodeId || 0),
  protocol:
    item.protocol === "tcp" ||
    item.protocol === "udp" ||
    item.protocol === "tcp+udp"
      ? item.protocol
      : "tcp+udp",
});

export default function SingleForwardPage() {
  const { byID: healthByID } = useBusinessHealth("forward");
  const [items, setItems] = useState<DirectForward[]>([]);
  const [nodes, setNodes] = useState<NodeApiItem[]>([]);
  const [groups, setGroups] = useState<ForwardPageGroupApiItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [modalOpen, setModalOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [landingErrors, setLandingErrors] = useState<
    Array<{ host?: string; port?: string }>
  >([]);
  const [diagnosisItem, setDiagnosisItem] = useState<DirectForward | null>(
    null,
  );
  const [diagnosis, setDiagnosis] = useState<ForwardDiagnosisResult | null>(
    null,
  );
  const [diagnosisLoading, setDiagnosisLoading] = useState(false);
  const [resetItem, setResetItem] = useState<DirectForward | null>(null);
  const [resettingFlow, setResettingFlow] = useState(false);
  const [deleteItem, setDeleteItem] = useState<DirectForward | null>(null);
  const [deletingItem, setDeletingItem] = useState(false);
  const [groupScopeId, setGroupScopeId] = useState<number | null>(null);
  const [collapsedGroups, setCollapsedGroups] =
    useLocalStorageState<CollapsedGroupMap>(
      "dx3fv-single-forward-collapsed-groups",
      {},
    );
  useEffect(() => {
    if (groups.length > 0) {
      setCollapsedGroups((prev) =>
        pruneCollapsedGroupMap(prev, groups.map((g) => g.id)),
      );
    }
  }, [groups, setCollapsedGroups]);
  const [groupModalOpen, setGroupModalOpen] = useState(false);
  const [groupSaving, setGroupSaving] = useState(false);
  const [groupForm, setGroupForm] = useState({
    id: 0,
    name: "",
    entryNodeId: 0,
    protocol: "tcp+udp" as ForwardProtocol | "",
    businessCount: 0,
  });
  const [speedtestNodeId, setSpeedtestNodeId] = useState<number | null>(null);
  const [deleteGroup, setDeleteGroup] =
    useState<ForwardPageGroupApiItem | null>(null);

  const nodeById = useMemo(
    () => new Map(nodes.map((node) => [node.id, node])),
    [nodes],
  );
  const getEntryAddress = (item: DirectForward) =>
    normalizePublicEntryAddress(item.entryIp) ||
    getNodePublicEntryAddress(nodeById.get(item.entryNodeId));
  const diagnosisItems = useMemo<DiagnosisDisplayItem[]>(
    () =>
      (diagnosis?.results || []).map((result, index) => {
        const status = result.diagnosing
          ? "RUNNING"
          : result.status || (result.success ? "PASS" : "FAIL");

        return {
          id: `${result.nodeId}-${result.targetIp}-${result.targetPort || 0}-${index}`,
          section: result.section || "目标连接",
          path:
            result.fromLabel && result.toLabel
              ? `${result.fromLabel} → ${result.toLabel}`
              : result.description,
          target:
            result.target || `${result.targetIp}:${result.targetPort || "-"}`,
          protocol: result.protocol || "tcp",
          status,
          latencyMs: status === "PASS" ? result.averageTime : undefined,
          failureRate: result.failureRate ?? result.packetLoss,
          successCount: result.successCount,
          totalCount: result.totalCount,
          quality: result.quality,
          message: result.message,
        };
      }),
    [diagnosis],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [forwardResult, nodeResult, groupResult] = await Promise.all([
        getForwardList(),
        getNodeList(),
        getForwardPageGroups("single"),
      ]);

      if (forwardResult.code !== 0) {
        throw new Error(forwardResult.msg || "获取单端口转发失败");
      }
      if (nodeResult.code !== 0) {
        throw new Error(nodeResult.msg || "获取节点失败");
      }
      if (groupResult.code !== 0) {
        throw new Error(groupResult.msg || "获取单端口路径失败");
      }
      setItems(
        (forwardResult.data || [])
          .filter((item) => Number(item.tunnelId || 0) === 0)
          .map(normalizeDirectForward),
      );
      setNodes(
        (nodeResult.data || []).filter(
          (node) => node.forwardMode !== "nftables" && node.role !== "landing",
        ),
      );
      setGroups(groupResult.data || []);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "加载失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const openCreate = (group?: ForwardPageGroupApiItem) => {
    setGroupScopeId(group?.id || null);
    const inheritedProtocol =
      group?.protocol === "tcp" ||
      group?.protocol === "udp" ||
      group?.protocol === "tcp+udp"
        ? group.protocol
        : emptyForm().protocol;
    setForm({
      ...emptyForm(),
      groupId: group?.id || null,
      entryNodeId: group?.entryNodeId || null,
      protocol: inheritedProtocol,
    });
    setErrors({});
    setLandingErrors([]);
    setModalOpen(true);
  };

  const openEdit = (item: DirectForward) => {
    const group = groups.find(
      (candidate) => candidate.entryNodeId === item.entryNodeId,
    );

    setGroupScopeId(null);
    setForm({
      id: item.id,
      groupId: group?.id || null,
      name: item.name,
      entryNodeId: item.entryNodeId,
      inPort: item.inPort || null,
      trafficLimitGb: trafficLimitBytesToGbInput(Number(item.trafficLimitBytes || 0)),
      landingTargets: parseLandingTargets(item.remoteAddr || ""),
      protocol: item.protocol,
    });
    setErrors({});
    setLandingErrors([]);
    setModalOpen(true);
  };

  const selectedEntryNode = useMemo(
    () => nodes.find((node) => node.id === form.entryNodeId) || null,
    [nodes, form.entryNodeId],
  );
  const selectedEntryNodePort =
    typeof selectedEntryNode?.port === "string" ? selectedEntryNode.port : "";

  const validate = () => {
    const next: Record<string, string> = {};

    if (form.name.trim().length < 2 || form.name.trim().length > 50) {
      next.name = "规则名称长度应为 2-50 个字符";
    }
    if (!form.groupId) next.groupId = "请选择业务分组";
    if (!form.entryNodeId) next.entryNodeId = "请选择前置入口";
    if (form.inPort !== null) {
      if (!Number.isInteger(form.inPort) || form.inPort < 1 || form.inPort > 65535) {
        next.inPort = "入口端口必须为 1-65535";
      } else if (form.inPort === 22) {
        next.inPort = "端口 22 为 SSH 保留端口，不可分配";
      } else if (
        selectedEntryNodePort &&
        !isPortAllowedInSpec(selectedEntryNodePort, form.inPort)
      ) {
        next.inPort = `入口端口 ${form.inPort} 超出当前主机（${selectedEntryNode?.name || "入口主机"}）允许范围（${summarizePortRangeSpec(selectedEntryNodePort)}）`;
      }
    }
    const parsedLimit = parseTrafficLimitGbInput(form.trafficLimitGb);
    if (parsedLimit.error) {
      next.trafficLimitGb = parsedLimit.error;
    }
    const targetValidation = validateLandingTargets(form.landingTargets);

    setLandingErrors(targetValidation.fieldErrors);
    if (!targetValidation.valid) next.landingTargets = "落地目标格式错误";
    setErrors(next);

    return Object.keys(next).length === 0;
  };

  const submit = async () => {
    if (!validate()) return;
    const selectedGroup = groups.find((g) => g.id === form.groupId);
    const effectiveProtocol: ForwardProtocol =
      selectedGroup?.protocol === "tcp" ||
      selectedGroup?.protocol === "udp" ||
      selectedGroup?.protocol === "tcp+udp"
        ? selectedGroup.protocol
        : form.protocol;

    setSaving(true);
    try {
      const payload = {
        ...(form.id ? { id: form.id } : {}),
        groupId: form.groupId || undefined,
        name: form.name.trim(),
        tunnelId: 0,
        entryNodeId: form.entryNodeId || undefined,
        inPort: form.inPort,
        remoteAddr: formatLandingTargets(form.landingTargets),
        trafficLimitGb: parseTrafficLimitGbInput(form.trafficLimitGb).value,
        protocol: effectiveProtocol,
        strategy: "fifo",
      };
      const result = form.id
        ? await updateForward(payload)
        : await createForward(payload);

      if (result.code !== 0) throw new Error(result.msg || "保存失败");
      toast.success(form.id ? "单端口转发已更新" : "单端口转发已创建");
      setModalOpen(false);
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  const selectBusinessGroup = (groupId: number) => {
    const group = groups.find((candidate) => candidate.id === groupId);

    setForm((current) => ({
      ...current,
      groupId: group?.id || null,
      entryNodeId: group?.entryNodeId || null,
      protocol:
        group?.protocol === "tcp" ||
        group?.protocol === "udp" ||
        group?.protocol === "tcp+udp"
          ? group.protocol
          : current.protocol,
    }));
  };

  const openNewGroup = () => {
    setGroupForm({ id: 0, name: "", entryNodeId: 0, protocol: "tcp+udp", businessCount: 0 });
    setGroupModalOpen(true);
  };

  const openEditGroup = (group: ForwardPageGroupApiItem) => {
    setGroupForm({
      id: group.id,
      name: group.name,
      entryNodeId: group.entryNodeId,
      protocol: (group.protocol as ForwardProtocol | "") || "",
      businessCount: group.businessCount || 0,
    });
    setGroupModalOpen(true);
  };

  const submitGroup = async () => {
    if (!groupForm.name.trim() || (!groupForm.id && !groupForm.entryNodeId)) {
      toast.error("请填写分组名称并选择前置入口");

      return;
    }
    setGroupSaving(true);
    const result = groupForm.id
      ? await updateForwardPageGroup(
          groupForm.id,
          groupForm.name.trim(),
          groupForm.businessCount === 0 && groupForm.protocol
            ? groupForm.protocol
            : undefined,
        )
      : await createForwardPageGroup({
          kind: "single",
          name: groupForm.name.trim(),
          entryNodeId: groupForm.entryNodeId,
          protocol: groupForm.protocol || "tcp+udp",
        });

    setGroupSaving(false);
    if (result.code !== 0) {
      toast.error(result.msg || "保存路径失败");

      return;
    }
    toast.success(groupForm.id ? "路径名称已更新" : "路径已创建");
    setGroupModalOpen(false);
    await load();
  };

  const confirmDeleteGroup = async () => {
    if (!deleteGroup) return;
    setGroupSaving(true);
    const result = await deleteForwardPageGroup(deleteGroup.id);

    setGroupSaving(false);
    if (result.code !== 0) {
      toast.error(result.msg || "删除路径失败");

      return;
    }
    toast.success("路径已删除");
    setDeleteGroup(null);
    await load();
  };

  const itemsByGroup = useMemo(() => {
    const result = new Map<number, DirectForward[]>();

    for (const group of groups) result.set(group.id, []);
    for (const item of items) {
      const group = groups.find(
        (candidate) => candidate.entryNodeId === item.entryNodeId,
      );

      if (group) result.get(group.id)?.push(item);
    }

    return result;
  }, [groups, items]);

  const toggle = async (item: DirectForward) => {
    const result =
      item.status === 1
        ? await pauseForwardService(item.id)
        : await resumeForwardService(item.id);

    if (result.code !== 0) {
      toast.error(result.msg || "状态修改失败");

      return;
    }
    toast.success(item.status === 1 ? "已停用" : "已启用");
    await load();
  };

  const confirmDelete = async () => {
    if (!deleteItem) return;
    setDeletingItem(true);
    try {
      const result = await deleteForward(deleteItem.id);

      if (result.code !== 0) {
        toast.error(result.msg || "删除失败");

        return;
      }
      toast.success("删除成功");
      setDeleteItem(null);
      await load();
    } finally {
      setDeletingItem(false);
    }
  };

  const confirmResetFlow = async () => {
    if (!resetItem) return;
    setResettingFlow(true);
    try {
      const result = await resetForwardFlow(resetItem.id);

      if (result.code !== 0) {
        throw new Error(result.msg || "流量重置失败");
      }
      setItems((current) =>
        current.map((item) =>
          item.id === resetItem.id ? { ...item, inFlow: 0, outFlow: 0 } : item,
        ),
      );
      setResetItem(null);
      toast.success("流量已重置");
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "流量重置失败");
    } finally {
      setResettingFlow(false);
    }
  };

  const runDiagnosis = async (item: DirectForward) => {
    setDiagnosisItem(item);
    setDiagnosisLoading(true);
    const result = await diagnoseForward(item.id);

    setDiagnosisLoading(false);
    if (result.code !== 0 || !result.data) {
      toast.error(result.msg || "诊断失败");

      return;
    }
    setDiagnosis(result.data as ForwardDiagnosisResult);
  };

  if (loading) return <PageLoadingState message="正在加载单端口转发..." />;

  return (
    <AnimatedPage>
      <div className="space-y-5 px-3 py-6 lg:px-6">
        <ForwardPageToolbar
          busy={loading}
          description="按前置入口节点组织直达落地业务"
          icon={<FolderTree className="h-5 w-5" />}
          title="单端口转发"
          onAddBusiness={() => openCreate()}
          onAddPath={openNewGroup}
          onRefresh={() => void load()}
        />

        {groups.length === 0 ? (
          <div className="py-16 text-center text-sm text-default-500">
            暂无前置入口路径，请先新增路径
          </div>
        ) : (
          <div className="space-y-4">
            {groups.map((group) => {
              const groupItems = itemsByGroup.get(group.id) || [].sort(compareByCreatedTimeAsc);
              const collapsed = Boolean(collapsedGroups[String(group.id)]);

              return (
                <ForwardGroupContainer
                  key={group.id}
                  collapsed={collapsed}
                  count={groupItems.length}
                  description={`前置入口：${group.entryNodeName || `Node #${group.entryNodeId}`}`}
                  name={group.name}
                  statusColor={group.status === 1 ? "success" : "default"}
                  statusText={group.status === 1 ? "已启用" : "已停用"}
                  speedtestLabel="主机测速"
                  onSpeedtest={() => setSpeedtestNodeId(group.entryNodeId)}
                  onAddBusiness={() => openCreate(group)}
                  onDelete={() => setDeleteGroup(group)}
                  onEdit={() => openEditGroup(group)}
                  onToggle={() =>
                    setCollapsedGroups((current) => {
                      const key = String(group.id);
                      if (current[key]) {
                        const next = { ...current };
                        delete next[key];
                        return next;
                      }
                      return { ...current, [key]: true };
                    })
                  }
                >
                  <ForwardBusinessList emptyText="当前路径还没有业务">
                    {groupItems.length > 0
                      ? groupItems.map((item) => {
                          const businessStatus = getBusinessStatusDisplay(
                            item.status,
                          );
                          const runtimeStatus = getRuntimeStatusDisplay(
                            item.serviceRunning === false
                              ? "stopped"
                              : item.status === 1
                                ? "running"
                                : "stopped",
                          );

                          return (
                            <ForwardBusinessRow
                              key={item.id}
                              actions={
                                <>
                                  <Button
                                    isIconOnly
                                    aria-label="诊断"
                                    size="sm"
                                    title="诊断"
                                    variant="light"
                                    onPress={() => void runDiagnosis(item)}
                                  >
                                    <Activity className="h-4 w-4" />
                                  </Button>
                                  <Button
                                    isIconOnly
                                    aria-label="编辑"
                                    size="sm"
                                    title="编辑"
                                    variant="light"
                                    onPress={() => openEdit(item)}
                                  >
                                    <Pencil className="h-4 w-4" />
                                  </Button>
                                  <Button
                                    isIconOnly
                                    aria-label={
                                      item.status === 1 ? "停用" : "启用"
                                    }
                                    size="sm"
                                    title={item.status === 1 ? "停用" : "启用"}
                                    variant="light"
                                    onPress={() => void toggle(item)}
                                  >
                                    {item.status === 1 ? (
                                      <Square className="h-4 w-4" />
                                    ) : (
                                      <Play className="h-4 w-4" />
                                    )}
                                  </Button>
                                  <Button
                                    isIconOnly
                                    aria-label="删除"
                                    color="danger"
                                    size="sm"
                                    title="删除"
                                    variant="light"
                                    onPress={() => setDeleteItem(item)}
                                  >
                                    <Trash2 className="h-4 w-4" />
                                  </Button>
                                </>
                              }
                              identity={
                                <div className="min-w-0 text-left">
                                  <div className="break-words font-medium text-foreground">
                                    {item.name}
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
                                      {item.protocol.toUpperCase()}
                                    </Chip>
                                  </div>
                                </div>
                              }
                              route={
                                <div className="text-sm">
                                  <div className="flex flex-wrap gap-x-2 gap-y-1">
                                    <span className="inline-flex min-w-0 items-center">
                                      IP：
                                      <CopyableEntryValue
                                        label="入口 IP"
                                        value={getEntryAddress(item)}
                                      />
                                    </span>
                                    <span className="inline-flex items-center">
                                      端口：
                                      <CopyableEntryValue
                                        label="入口端口"
                                        value={item.inPort || null}
                                      />
                                    </span>
                                  </div>
                                  <div className="break-all text-default-500">
                                    落地：{item.remoteAddr}
                                  </div>
                                </div>
                              }
                              traffic={
                                <>
                                  <div className="text-sm">
                                    累计流量：
                                    {formatTraffic(
                                      Number(item.inFlow || 0) +
                                        Number(item.outFlow || 0),
                                    )}
                                    {Number(item.trafficLimitBytes || 0) > 0 && (
                                      <span className="ml-1 text-xs text-default-500">
                                        / {formatTrafficLimitGb(Number(item.trafficLimitBytes || 0))}
                                      </span>
                                    )}
                                  </div>
                                  {item.limitPaused === 1 && (
                                    <div className="mt-1">
                                      <Chip color="danger" size="sm" variant="flat">
                                        流量已达上限
                                      </Chip>
                                    </div>
                                  )}
                                  <Button
                                    className="mt-1 h-7 min-w-0 px-2 text-xs"
                                    isDisabled={
                                      Number(item.inFlow || 0) +
                                        Number(item.outFlow || 0) <=
                                      0
                                    }
                                    size="sm"
                                    startContent={
                                      <RotateCcw className="h-3.5 w-3.5" />
                                    }
                                    variant="light"
                                    onPress={() => setResetItem(item)}
                                  >
                                    重置流量
                                  </Button>
                                  <div className="mt-2">
                                    <BusinessHealthSummary
                                      compact
                                      enabled={item.status === 1}
                                      health={healthByID.get(item.id)}
                                    />
                                  </div>
                                </>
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
      </div>

      <Modal
        isOpen={modalOpen}
        placement="center"
        scrollBehavior="inside"
        size="lg"
        onOpenChange={setModalOpen}
      >
        <ModalContent>
          <ModalHeader>
            {form.id ? "编辑单端口业务" : "新增单端口业务"}
          </ModalHeader>
          <ModalBody className="space-y-4">
            {Boolean(groupScopeId) || Boolean(form.id) ? (() => {
              const boundGroup = groups.find(
                (g) => g.id === form.groupId || (!form.groupId && g.entryNodeId === form.entryNodeId),
              );
              return (
                <div
                  className="rounded-lg border border-divider bg-default-50/70 px-3 py-2"
                  data-testid="scoped-single-group"
                >
                  <div className="text-xs text-default-500">当前路径</div>
                  <div className="mt-0.5 text-sm font-medium text-foreground">
                    {boundGroup
                      ? `${boundGroup.name}（${boundGroup.entryNodeName}）`
                      : `前置入口 #${form.entryNodeId || "-"}`}
                  </div>
                </div>
              );
            })() : (
              <Select
                errorMessage={errors.groupId}
                isInvalid={Boolean(errors.groupId)}
                label="当前路径分组"
                placeholder="请选择所属单端口分组"
                selectedKeys={form.groupId ? [String(form.groupId)] : []}
                variant="bordered"
                onSelectionChange={(keys) =>
                  selectBusinessGroup(Number(Array.from(keys)[0] || 0))
                }
              >
                {groups.map((group) => (
                  <SelectItem key={String(group.id)} textValue={group.name}>
                    {group.name}（{group.entryNodeName}）
                  </SelectItem>
                ))}
              </Select>
            )}
            <Input
              errorMessage={errors.name}
              isInvalid={Boolean(errors.name)}
              label="业务名称"
              placeholder="请输入业务名称"
              value={form.name}
              variant="bordered"
              onChange={(event) =>
                setForm((current) => ({ ...current, name: event.target.value }))
              }
            />
            <Input
              description={formatEntryPortHint(
                selectedEntryNodePort,
                selectedEntryNode?.name,
                Boolean(form.id),
              )}
              errorMessage={errors.inPort}
              isInvalid={Boolean(errors.inPort)}
              label="前置入口端口"
              placeholder="自动分配"
              type="number"
              value={form.inPort ? String(form.inPort) : ""}
              variant="bordered"
              onChange={(event) =>
                setForm((current) => ({
                  ...current,
                  inPort: event.target.value
                    ? Number(event.target.value)
                    : null,
                }))
              }
            />
            <LandingTargetFields
              errors={landingErrors}
              targets={form.landingTargets}
              onChange={(landingTargets) =>
                setForm((current) => ({ ...current, landingTargets }))
              }
            />
            <Input
              description="留空或 0 表示不限制；支持小数（如 0.5），按累计上行+下行触发单业务自动暂停"
              errorMessage={errors.trafficLimitGb}
              isInvalid={Boolean(errors.trafficLimitGb)}
              label="流量限制（GB）"
              placeholder="不限制"
              type="number"
              value={form.trafficLimitGb}
              variant="bordered"
              onChange={(event) =>
                setForm((current) => ({
                  ...current,
                  trafficLimitGb: event.target.value,
                }))
              }
            />
            {(() => {
              const boundGroup = groups.find(
                (g) => g.id === form.groupId || (!form.groupId && g.entryNodeId === form.entryNodeId),
              );
              const lockedProto = boundGroup?.protocol?.trim();
              if (lockedProto) {
                return (
                  <div className="rounded-lg border border-default-200 bg-default-50 px-3 py-2 text-xs text-default-600">
                    <span className="font-medium text-default-700">业务协议：</span>
                    <span>{lockedProto.toUpperCase()}（沿用所属分组协议，不可在业务内单独更改）</span>
                  </div>
                );
              }
              return (
                <Select
                  label="协议"
                  selectedKeys={[form.protocol]}
                  variant="bordered"
                  onSelectionChange={(keys) =>
                    setForm((current) => ({
                      ...current,
                      protocol: String(Array.from(keys)[0]) as ForwardProtocol,
                    }))
                  }
                >
                  <SelectItem key="tcp">TCP</SelectItem>
                  <SelectItem key="tcp+udp">TCP+UDP</SelectItem>
                  <SelectItem key="udp">UDP</SelectItem>
                </Select>
              );
            })()}
          </ModalBody>
          <ModalFooter>
            <Button variant="light" onPress={() => setModalOpen(false)}>
              取消
            </Button>
            <Button
              color="primary"
              isLoading={saving}
              onPress={() => void submit()}
            >
              {form.id ? "保存修改" : "创建业务"}
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={groupModalOpen}
        placement="center"
        size="md"
        onOpenChange={setGroupModalOpen}
      >
        <ModalContent>
          <ModalHeader>
            {groupForm.id ? "重命名路径" : "新增单端口路径"}
          </ModalHeader>
          <ModalBody className="gap-4">
            <Input
              label="分组名称"
              value={groupForm.name}
              variant="bordered"
              onChange={(event) =>
                setGroupForm((current) => ({
                  ...current,
                  name: event.target.value,
                }))
              }
            />
            {!groupForm.id && (() => {
              const entryCandidates = filterEntryNodes(nodes);
              const selectedProtocol = (groupForm.protocol || "tcp+udp").toLowerCase().trim();
              const availableEntries = entryCandidates.filter(
                (node) =>
                  !groups.some(
                    (group) =>
                      group.entryNodeId === node.id &&
                      (group.protocol || "").toLowerCase().trim() === selectedProtocol,
                  ),
              );
              if (entryCandidates.length === 0) {
                return (
                  <div className="rounded-lg border border-warning-200 bg-warning-50/70 px-3 py-2.5 text-xs text-warning-800">
                    {NO_ENTRY_NODES_HINT}
                  </div>
                );
              }
              return (
                <Select
                  description={
                    availableEntries.length === 0
                      ? "当前所选协议下所有前置入口节点均已创建分组，可切换下方「分组业务协议」"
                      : "仅展示角色为「前置入口」且当前协议下未建组的节点"
                  }
                  isDisabled={availableEntries.length === 0}
                  label="前置入口"
                  placeholder={
                    availableEntries.length === 0
                      ? "当前协议下暂无可分配的前置入口节点"
                      : "请选择前置入口节点"
                  }
                  selectedKeys={
                    groupForm.entryNodeId ? [String(groupForm.entryNodeId)] : []
                  }
                  variant="bordered"
                  onSelectionChange={(keys) =>
                    setGroupForm((current) => ({
                      ...current,
                      entryNodeId: Number(Array.from(keys)[0] || 0),
                    }))
                  }
                >
                  {availableEntries.map((node) => (
                    <SelectItem key={String(node.id)} textValue={node.name}>
                      {node.name}
                    </SelectItem>
                  ))}
                </Select>
              );
            })()}
          </ModalBody>
          <div className="px-6 pb-2">
            {groupForm.id > 0 && groupForm.businessCount > 0 ? (
              <div className="rounded-lg border border-warning-200 bg-warning-50/70 px-3 py-2 text-xs text-warning-800">
                <div className="font-medium">
                  分组协议：{(groupForm.protocol || "历史混合").toUpperCase()}（已锁定）
                </div>
                <div className="mt-0.5">
                  当前分组下已有业务，不能直接修改协议。如需使用其他协议，请创建新的分组。
                </div>
              </div>
            ) : (
              <Select
                label="分组业务协议"
                selectedKeys={[groupForm.protocol || "tcp+udp"]}
                variant="bordered"
                onSelectionChange={(keys) => {
                  const nextProtocol = String(Array.from(keys)[0] || "tcp+udp") as ForwardProtocol;
                  const normNext = nextProtocol.toLowerCase().trim();
                  const nextAvailable = filterEntryNodes(nodes).filter(
                    (node) =>
                      !groups.some(
                        (group) =>
                          group.entryNodeId === node.id &&
                          (group.protocol || "").toLowerCase().trim() === normNext,
                      ),
                  );
                  setGroupForm((current) => {
                    const keepCurrent =
                      current.id > 0 ||
                      nextAvailable.some((node) => node.id === current.entryNodeId);
                    return {
                      ...current,
                      protocol: nextProtocol,
                      entryNodeId: keepCurrent
                        ? current.entryNodeId
                        : (nextAvailable[0]?.id ?? 0),
                    };
                  });
                }}
              >
                <SelectItem key="tcp">TCP</SelectItem>
                <SelectItem key="tcp+udp">TCP+UDP</SelectItem>
                <SelectItem key="udp">UDP</SelectItem>
              </Select>
            )}
          </div>
          <ModalFooter>
            <Button variant="light" onPress={() => setGroupModalOpen(false)}>
              取消
            </Button>
            <Button
              color="primary"
              isLoading={groupSaving}
              onPress={() => void submitGroup()}
            >
              {groupForm.id ? "保存修改" : "创建路径"}
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={Boolean(deleteGroup)}
        placement="center"
        size="sm"
        onOpenChange={(open) => {
          if (!open && !groupSaving) setDeleteGroup(null);
        }}
      >
        <ModalContent>
          <ModalHeader>删除路径</ModalHeader>
          <ModalBody>
            仅空路径可以删除。路径内仍有业务时，系统会阻止删除且不会修改业务。
          </ModalBody>
          <ModalFooter>
            <Button
              isDisabled={groupSaving}
              variant="light"
              onPress={() => setDeleteGroup(null)}
            >
              取消
            </Button>
            <Button
              color="danger"
              isLoading={groupSaving}
              onPress={() => void confirmDeleteGroup()}
            >
              删除路径
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={Boolean(resetItem)}
        placement="center"
        size="sm"
        onOpenChange={(open) => {
          if (!open && !resettingFlow) setResetItem(null);
        }}
      >
        <ModalContent>
          <ModalHeader>确认重置</ModalHeader>
          <ModalBody>
            确认重置这条业务的累计流量？该操作不会删除业务配置。
          </ModalBody>
          <ModalFooter>
            <Button
              isDisabled={resettingFlow}
              variant="light"
              onPress={() => setResetItem(null)}
            >
              取消
            </Button>
            <Button
              color="primary"
              isLoading={resettingFlow}
              onPress={() => void confirmResetFlow()}
            >
              确认重置
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      <Modal
        isOpen={Boolean(diagnosisItem)}
        placement="center"
        scrollBehavior="inside"
        size="2xl"
        onOpenChange={(open) => {
          if (!open) {
            setDiagnosisItem(null);
            setDiagnosis(null);
          }
        }}
      >
        <ModalContent>
          <ModalHeader>规则诊断结果</ModalHeader>
          <ModalBody>
            <DiagnosisResultView
              businessType="单端口转发"
              estimatedLatencyMs={diagnosis?.estimatedLatencyMs}
              faultLocation={diagnosis?.faultLocation}
              faultReason={diagnosis?.faultReason}
              items={diagnosisItems}
              loading={diagnosisLoading}
              measuredAt={diagnosis?.timestamp}
              notApplicableMessage={diagnosis?.message}
              overallStatus={diagnosis?.overallStatus}
              ruleName={diagnosisItem?.name || "-"}
              tcpNotApplicable={Boolean(diagnosis?.tcpNotApplicable)}
            />
          </ModalBody>
          <ModalFooter>
            <Button variant="light" onPress={() => setDiagnosisItem(null)}>
              关闭
            </Button>
            {diagnosisItem && (
              <Button
                color="primary"
                isLoading={diagnosisLoading}
                onPress={() => void runDiagnosis(diagnosisItem)}
              >
                重新诊断
              </Button>
            )}
          </ModalFooter>
        </ModalContent>
      </Modal>
      <Modal
        isOpen={Boolean(deleteItem)}
        placement="center"
        size="sm"
        onOpenChange={(open) => {
          if (!open && !deletingItem) setDeleteItem(null);
        }}
      >
        <ModalContent>
          <ModalHeader>确认删除单端口业务</ModalHeader>
          <ModalBody>
            <p className="text-sm text-default-600">
              确定要删除单端口转发「{deleteItem?.name}」（入口端口{" "}
              {deleteItem?.inPort || "-"}）吗？
            </p>
            <p className="text-xs text-danger">
              影响范围：将立即停止该入口端口监听并释放端口资源，其他线路不受影响，删除后无法恢复。
            </p>
          </ModalBody>
          <ModalFooter>
            <Button
              isDisabled={deletingItem}
              variant="light"
              onPress={() => setDeleteItem(null)}
            >
              取消
            </Button>
            <Button
              color="danger"
              isLoading={deletingItem}
              onPress={() => void confirmDelete()}
            >
              确认删除
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>
          <SpeedtestModal
        initialSourceNodeId={speedtestNodeId ?? undefined}
        isOpen={speedtestNodeId !== null}
        title="前置主机测速（仅测自有主机间，不含海外落地）"
        onClose={() => setSpeedtestNodeId(null)}
      />
    </AnimatedPage>
  );
}

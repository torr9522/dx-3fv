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
import { CopyableEntryValue } from "@/components/copyable-entry-value";
import { BusinessHealthSummary } from "@/components/business-health-summary";
import { LandingTargetFields } from "@/components/landing-target-fields";
import {
  DiagnosisResultView,
  type DiagnosisDisplayItem,
} from "@/components/diagnosis-result-view";
import { PageLoadingState } from "@/components/page-state";
import {
  ForwardBusinessCardLayout,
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
import { getBusinessStatusDisplay } from "@/utils/status-display";
import { useBusinessHealth } from "@/hooks/use-business-health";
import {
  getNodePublicEntryAddress,
  normalizePublicEntryAddress,
} from "@/utils/entry-address";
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
  landingTargets: LandingTarget[];
  protocol: ForwardProtocol;
}

const emptyForm = (): FormState => ({
  groupId: null,
  name: "",
  entryNodeId: null,
  inPort: null,
  landingTargets: [emptyLandingTarget()],
  protocol: "tcp",
});

const normalizeDirectForward = (item: ForwardApiItem): DirectForward => ({
  ...item,
  entryNodeId: Number(item.entryNodeId || 0),
  protocol:
    item.protocol === "udp" || item.protocol === "tcp+udp"
      ? item.protocol
      : "tcp",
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
  const [groupScopeId, setGroupScopeId] = useState<number | null>(null);
  const [collapsedGroups, setCollapsedGroups] = useState<
    Record<number, boolean>
  >({});
  const [groupModalOpen, setGroupModalOpen] = useState(false);
  const [groupSaving, setGroupSaving] = useState(false);
  const [groupForm, setGroupForm] = useState({
    id: 0,
    name: "",
    entryNodeId: 0,
  });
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
          section: "入口到落地",
          path: result.description,
          target: `${result.targetIp}:${result.targetPort || "-"}`,
          protocol: result.protocol || "tcp",
          method: result.method || "tcp_connect",
          status,
          latencyMs: status === "PASS" ? result.averageTime : undefined,
          packetLoss: status === "PASS" ? result.packetLoss : undefined,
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
          (node) => node.forwardMode !== "nftables",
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
    setForm({
      ...emptyForm(),
      groupId: group?.id || null,
      entryNodeId: group?.entryNodeId || null,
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
      landingTargets: parseLandingTargets(item.remoteAddr || ""),
      protocol: item.protocol,
    });
    setErrors({});
    setLandingErrors([]);
    setModalOpen(true);
  };

  const validate = () => {
    const next: Record<string, string> = {};

    if (form.name.trim().length < 2 || form.name.trim().length > 50) {
      next.name = "规则名称长度应为 2-50 个字符";
    }
    if (!form.groupId) next.groupId = "请选择业务分组";
    if (!form.entryNodeId) next.entryNodeId = "请选择前置入口";
    if (form.inPort !== null && (form.inPort < 1 || form.inPort > 65535)) {
      next.inPort = "入口端口必须为 1-65535";
    }
    const targetValidation = validateLandingTargets(form.landingTargets);

    setLandingErrors(targetValidation.fieldErrors);
    if (!targetValidation.valid) next.landingTargets = "落地目标格式错误";
    setErrors(next);

    return Object.keys(next).length === 0;
  };

  const submit = async () => {
    if (!validate()) return;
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
        protocol: form.protocol,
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
    }));
  };

  const openNewGroup = () => {
    setGroupForm({ id: 0, name: "", entryNodeId: 0 });
    setGroupModalOpen(true);
  };

  const openEditGroup = (group: ForwardPageGroupApiItem) => {
    setGroupForm({
      id: group.id,
      name: group.name,
      entryNodeId: group.entryNodeId,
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
      ? await updateForwardPageGroup(groupForm.id, groupForm.name.trim())
      : await createForwardPageGroup({
          kind: "single",
          name: groupForm.name.trim(),
          entryNodeId: groupForm.entryNodeId,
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

  const remove = async (item: DirectForward) => {
    if (!window.confirm(`确认删除单端口转发“${item.name}”？`)) return;
    const result = await deleteForward(item.id);

    if (result.code !== 0) {
      toast.error(result.msg || "删除失败");

      return;
    }
    toast.success("删除成功");
    await load();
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
              const groupItems = itemsByGroup.get(group.id) || [];
              const collapsed = Boolean(collapsedGroups[group.id]);

              return (
                <ForwardGroupContainer
                  key={group.id}
                  collapsed={collapsed}
                  count={groupItems.length}
                  description={`前置入口：${group.entryNodeName || `Node #${group.entryNodeId}`}`}
                  name={group.name}
                  statusColor={group.status === 1 ? "success" : "default"}
                  statusText={group.status === 1 ? "节点在线" : "节点离线"}
                  onAddBusiness={() => openCreate(group)}
                  onDelete={() => setDeleteGroup(group)}
                  onEdit={() => openEditGroup(group)}
                  onToggle={() =>
                    setCollapsedGroups((current) => ({
                      ...current,
                      [group.id]: !collapsed,
                    }))
                  }
                >
                  <ForwardBusinessList emptyText="当前路径还没有业务">
                    {groupItems.length > 0
                      ? groupItems.map((item) => {
                          const businessStatus = getBusinessStatusDisplay(
                            item.status,
                          );

                          return (
                            <ForwardBusinessCardLayout
                              key={item.id}
                              actions={
                                <>
                                  <Button
                                    isIconOnly
                                    aria-label="诊断"
                                    size="sm"
                                    variant="light"
                                    onPress={() => void runDiagnosis(item)}
                                  >
                                    <Activity className="h-4 w-4" />
                                  </Button>
                                  <Button
                                    isIconOnly
                                    aria-label="编辑"
                                    size="sm"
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
                                    variant="light"
                                    onPress={() => void remove(item)}
                                  >
                                    <Trash2 className="h-4 w-4" />
                                  </Button>
                                </>
                              }
                              identity={
                                <>
                                  <div className="break-words font-medium">
                                    {item.name}
                                  </div>
                                  <div className="mt-1 flex flex-wrap gap-1">
                                    <Chip size="sm" variant="bordered">
                                      {item.protocol.toUpperCase()}
                                    </Chip>
                                    <Chip
                                      color={businessStatus.color}
                                      size="sm"
                                      variant="flat"
                                    >
                                      业务状态：{businessStatus.text}
                                    </Chip>
                                  </div>
                                </>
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
                                  </div>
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
            {form.id ? "编辑单端口转发" : "新增单端口转发"}
          </ModalHeader>
          <ModalBody className="gap-4">
            <Input
              errorMessage={errors.name}
              isInvalid={Boolean(errors.name)}
              label="规则名称"
              value={form.name}
              variant="bordered"
              onChange={(event) =>
                setForm((current) => ({ ...current, name: event.target.value }))
              }
            />
            <Select
              errorMessage={errors.groupId}
              isDisabled={Boolean(groupScopeId) || Boolean(form.id)}
              isInvalid={Boolean(errors.groupId)}
              label="业务分组"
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
            <Input
              description="留空随机分配 10000-65535 可用端口；手动填写可使用节点范围内的其他空闲端口"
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
              <SelectItem key="udp">UDP</SelectItem>
              <SelectItem key="tcp+udp">TCP+UDP</SelectItem>
            </Select>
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
              {form.id ? "保存修改" : "创建规则"}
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
            {!groupForm.id && (
              <Select
                label="前置入口"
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
                {nodes
                  .filter(
                    (node) =>
                      !groups.some((group) => group.entryNodeId === node.id),
                  )
                  .map((node) => (
                    <SelectItem key={String(node.id)} textValue={node.name}>
                      {node.name}
                    </SelectItem>
                  ))}
              </Select>
            )}
          </ModalBody>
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
              items={diagnosisItems}
              loading={diagnosisLoading}
              measuredAt={diagnosis?.timestamp}
              ruleName={diagnosisItem?.name || "-"}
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
    </AnimatedPage>
  );
}

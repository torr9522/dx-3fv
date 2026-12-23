import { useEffect, useMemo, useRef, useState } from "react";
import toast from "react-hot-toast";
import { getVerificationStatusDisplay } from "@/utils/status-display";
import { DatabaseZap, Pencil, Plus, RefreshCw, Trash2 } from "lucide-react";

import {
  createIXPortPool,
  deleteIXPortPool,
  deleteIXPortResource,
  getIXPortLeases,
  getIXPortPools,
  getIXPortResources,
  getNodeList,
  updateIXPortPool,
  upsertIXPortResource,
  type IXPortLeaseApiItem,
  type IXPortPoolApiItem,
  type IXPortResourceApiItem,
} from "@/api";
import { AnimatedPage } from "@/components/animated-page";
import {
  filterEntryNodes,
  filterIXNodes,
  NO_ENTRY_NODES_HINT,
  NO_IX_NODES_HINT,
} from "@/utils/node-role";
import { PageLoadingState } from "@/components/page-state";
import { Alert } from "@/shadcn-bridge/heroui/alert";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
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
import {
  Table,
  TableBody,
  TableCell,
  TableColumn,
  TableHeader,
  TableRow,
} from "@/shadcn-bridge/heroui/table";

interface NodeOption {
  id: number;
  name: string;
  role?: string;
}

const emptyPoolForm = {
  id: 0,
  nodeId: 0,
  name: "",
  kind: "nat" as IXPortPoolApiItem["kind"],
  rangeStart: 1,
  rangeEnd: 65535,
  status: 1,
};

const emptyResourceForm = {
  id: 0,
  publicIp: "",
  publicPort: 0,
  internalIp: "",
  internalPort: 0,
  tcpMapped: true,
  udpMapped: false,
  verificationStatus: "unverified" as IXPortResourceApiItem["verificationStatus"],
  excluded: false,
  reservedReason: "",
};

export default function IXPortsPage() {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const [nodes, setNodes] = useState<NodeOption[]>([]);
  const [pools, setPools] = useState<IXPortPoolApiItem[]>([]);
  const [resources, setResources] = useState<IXPortResourceApiItem[]>([]);
  const [leases, setLeases] = useState<IXPortLeaseApiItem[]>([]);
  const [selectedPoolId, setSelectedPoolId] = useState<number>(0);

  const [poolModalOpen, setPoolModalOpen] = useState(false);
  const [poolForm, setPoolForm] = useState(emptyPoolForm);
  const [poolError, setPoolError] = useState("");

  const [deletePoolModalOpen, setDeletePoolModalOpen] = useState(false);
  const [deletePoolError, setDeletePoolError] = useState("");

  const [resourceModalOpen, setResourceModalOpen] = useState(false);
  const [resourceForm, setResourceForm] = useState(emptyResourceForm);
  const [resourceError, setResourceError] = useState("");

  const [deleteResourceTarget, setDeleteResourceTarget] =
    useState<IXPortResourceApiItem | null>(null);
  const [deleteResourceError, setDeleteResourceError] = useState("");

  const selectedPool = useMemo(
    () => pools.find((pool) => pool.id === selectedPoolId),
    [pools, selectedPoolId],
  );
  const activeLeases = useMemo(
    () => leases.filter((lease) => lease.state !== "released"),
    [leases],
  );
  const nodeNameMap = useMemo(() => {
    const map = new Map<number, string>();
    for (const n of nodes) map.set(n.id, n.name);
    return map;
  }, [nodes]);

  const loadResources = async (poolId: number) => {
    if (!poolId) {
      setResources([]);
      return;
    }
    const response = await getIXPortResources(poolId);
    if (response.code !== 0) throw new Error(response.msg);
    setResources(response.data || []);
  };

  const loadAll = async (preferPoolId?: number) => {
    setLoading(true);
    try {
      const [poolResponse, nodeResponse, leaseResponse] = await Promise.all([
        getIXPortPools(),
        getNodeList(),
        getIXPortLeases(),
      ]);
      if (poolResponse.code !== 0) throw new Error(poolResponse.msg);
      if (nodeResponse.code !== 0) throw new Error(nodeResponse.msg);
      if (leaseResponse.code !== 0) throw new Error(leaseResponse.msg);
      const nextPools = poolResponse.data || [];
      const targetId = preferPoolId ?? selectedPoolId;
      const nextPoolId = nextPools.some((pool) => pool.id === targetId)
        ? targetId
        : nextPools[0]?.id || 0;
      setPools(nextPools);
      setNodes(((nodeResponse.data || []) as NodeOption[]).filter((node) => node.role !== "landing"));
      setLeases(leaseResponse.data || []);
      setSelectedPoolId(nextPoolId);
      await loadResources(nextPoolId);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "加载 IX 端口失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadAll();
  }, []);

  const changePool = async (poolId: number) => {
    setSelectedPoolId(poolId);
    try {
      await loadResources(poolId);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "加载端口映射失败");
    }
  };

  const openCreatePoolModal = () => {
    setPoolForm(emptyPoolForm);
    setPoolError("");
    setPoolModalOpen(true);
  };

  const openEditPoolModal = () => {
    if (!selectedPool) return;
    setPoolForm({
      id: selectedPool.id,
      nodeId: selectedPool.nodeId,
      name: selectedPool.name,
      kind: selectedPool.kind,
      rangeStart: selectedPool.rangeStart,
      rangeEnd: selectedPool.rangeEnd,
      status: selectedPool.status || 1,
    });
    setPoolError("");
    setPoolModalOpen(true);
  };

  const closePoolModal = (open: boolean) => {
    setPoolModalOpen(open);
    if (!open) {
      setPoolForm(emptyPoolForm);
      setPoolError("");
    }
  };

  const submitPool = async () => {
    if (savingRef.current) return;
    if (!poolForm.nodeId || !poolForm.name.trim()) {
      const msg = "请选择节点并填写端口池名称";
      setPoolError(msg);
      toast.error(msg);
      return;
    }
    if (
      poolForm.kind === "nat" &&
      (poolForm.rangeStart < 1 ||
        poolForm.rangeEnd > 65535 ||
        poolForm.rangeStart > poolForm.rangeEnd)
    ) {
      const msg = "请输入有效的 NAT 端口范围（1-65535 且起点不大于终点）";
      setPoolError(msg);
      toast.error(msg);
      return;
    }
    savingRef.current = true;
    setSaving(true);
    setPoolError("");
    try {
      if (poolForm.id > 0 && selectedPool) {
        const response = await updateIXPortPool({
          ...selectedPool,
          name: poolForm.name.trim(),
          rangeStart: poolForm.kind === "full" ? 1 : poolForm.rangeStart,
          rangeEnd: poolForm.kind === "full" ? 65535 : poolForm.rangeEnd,
          status: poolForm.status || 1,
        });
        if (response.code !== 0) {
          const msg = response.msg || "更新端口池失败";
          setPoolError(msg);
          toast.error(msg);
          return;
        }
        toast.success("端口池已更新");
        setPoolModalOpen(false);
        setPoolForm(emptyPoolForm);
        await loadAll(selectedPool.id);
      } else {
        const response = await createIXPortPool({
          nodeId: poolForm.nodeId,
          name: poolForm.name.trim(),
          kind: poolForm.kind,
          rangeStart: poolForm.kind === "full" ? 1 : poolForm.rangeStart,
          rangeEnd: poolForm.kind === "full" ? 65535 : poolForm.rangeEnd,
          status: 1,
        });
        if (response.code !== 0) {
          const msg = response.msg || "创建端口池失败";
          setPoolError(msg);
          toast.error(msg);
          return;
        }
        toast.success("端口池已创建");
        setPoolModalOpen(false);
        setPoolForm(emptyPoolForm);
        await loadAll(response.data?.id);
      }
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  const confirmDeletePool = async () => {
    if (!selectedPool || savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    setDeletePoolError("");
    try {
      const response = await deleteIXPortPool(selectedPool.id);
      if (response.code !== 0) {
        const msg = response.msg || "删除端口池失败";
        setDeletePoolError(msg);
        toast.error(msg);
        return;
      }
      toast.success("端口池已删除");
      setDeletePoolModalOpen(false);
      await loadAll(0);
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  const openCreateResourceModal = () => {
    setResourceForm(emptyResourceForm);
    setResourceError("");
    setResourceModalOpen(true);
  };

  const openEditResourceModal = (resource: IXPortResourceApiItem) => {
    setResourceForm({
      id: resource.id,
      publicIp: resource.publicIp || "",
      publicPort: resource.publicPort,
      internalIp: resource.internalIp || "",
      internalPort: resource.internalPort,
      tcpMapped: Boolean(resource.tcpMapped),
      udpMapped: Boolean(resource.udpMapped),
      verificationStatus: resource.verificationStatus,
      excluded: Boolean(resource.excluded),
      reservedReason: resource.reservedReason || "",
    });
    setResourceError("");
    setResourceModalOpen(true);
  };

  const closeResourceModal = (open: boolean) => {
    setResourceModalOpen(open);
    if (!open) {
      setResourceForm(emptyResourceForm);
      setResourceError("");
    }
  };

  const submitResource = async () => {
    if (!selectedPool || savingRef.current) return;
    if (!resourceForm.internalPort || !resourceForm.publicPort) {
      const msg = "公网端口和内部监听端口不能为空";
      setResourceError(msg);
      toast.error(msg);
      return;
    }
    if (!resourceForm.tcpMapped && !resourceForm.udpMapped && !resourceForm.excluded) {
      const msg = "至少登记一种协议，或将端口标记为排除";
      setResourceError(msg);
      toast.error(msg);
      return;
    }
    savingRef.current = true;
    setSaving(true);
    setResourceError("");
    try {
      const payload = {
        ...(resourceForm.id > 0 ? { id: resourceForm.id } : {}),
        publicIp: resourceForm.publicIp.trim(),
        publicPort: resourceForm.publicPort,
        internalIp: resourceForm.internalIp.trim(),
        internalPort: resourceForm.internalPort,
        tcpMapped: resourceForm.tcpMapped,
        udpMapped: resourceForm.udpMapped,
        verificationStatus: resourceForm.verificationStatus,
        excluded: resourceForm.excluded,
        reservedReason: resourceForm.excluded ? resourceForm.reservedReason.trim() : "",
        poolId: selectedPool.id,
        nodeId: selectedPool.nodeId,
      };
      const response = await upsertIXPortResource(payload);
      if (response.code !== 0) {
        const msg = response.msg || "保存端口资源失败";
        setResourceError(msg);
        toast.error(msg);
        return;
      }
      toast.success(resourceForm.id > 0 ? "端口资源已更新" : "端口资源已保存");
      setResourceModalOpen(false);
      setResourceForm(emptyResourceForm);
      await loadAll(selectedPool.id);
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  const confirmDeleteResource = async () => {
    if (!deleteResourceTarget || savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    setDeleteResourceError("");
    try {
      const response = await deleteIXPortResource(deleteResourceTarget.id);
      if (response.code !== 0) {
        const msg = response.msg || "删除端口资源失败";
        setDeleteResourceError(msg);
        toast.error(msg);
        return;
      }
      toast.success(`端口 ${deleteResourceTarget.publicPort} 已删除`);
      setDeleteResourceTarget(null);
      await loadAll(selectedPoolId);
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  if (loading) return <PageLoadingState message="正在加载 IX 端口资源" />;

  return (
    <AnimatedPage className="px-3 lg:px-6 py-6 space-y-5">
      <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
        <div>
          <h1 className="text-xl font-semibold flex items-center gap-2">
            <DatabaseZap className="w-5 h-5" />
            IX 端口
          </h1>
          <p className="text-sm text-default-500 mt-1">
            NAT 映射、保留端口、协议能力与持久租约
          </p>
        </div>
        <div className="flex gap-2">
          <Button isIconOnly title="刷新" variant="flat" onPress={() => void loadAll()}>
            <RefreshCw className="w-4 h-4" />
          </Button>
          <Button
            color="primary"
            startContent={<Plus className="w-4 h-4" />}
            onPress={openCreatePoolModal}
          >
            新增端口池
          </Button>
        </div>
      </div>

      {pools.length === 0 ? (
        <Card>
          <CardBody className="py-14 text-center text-default-500">
            暂无 IX 端口池
          </CardBody>
        </Card>
      ) : (
        <>
          <div className="grid grid-cols-1 md:grid-cols-[minmax(240px,360px)_1fr] gap-4 items-end">
            <Select
              label="节点端口池"
              selectedKeys={selectedPoolId ? [String(selectedPoolId)] : []}
              variant="bordered"
              onSelectionChange={(keys) => void changePool(Number(Array.from(keys)[0]))}
            >
              {pools.map((pool) => (
                <SelectItem key={String(pool.id)} textValue={pool.name}>
                  {pool.name}
                </SelectItem>
              ))}
            </Select>
            <div className="flex flex-wrap items-center justify-between gap-2 pb-1">
              <div className="flex flex-wrap gap-2">
                <Chip color="primary" variant="flat">
                  {selectedPool?.kind === "full"
                    ? "全端口策略"
                    : `${selectedPool?.rangeStart}-${selectedPool?.rangeEnd}`}
                </Chip>
                <Chip variant="flat">资源 {resources.length}</Chip>
                <Chip variant="flat">
                  使用中{" "}
                  {activeLeases.filter((lease) => lease.poolId === selectedPoolId).length}
                </Chip>
              </div>
              {selectedPool && (
                <div className="flex flex-wrap gap-2">
                  <Button
                    size="sm"
                    startContent={<Pencil className="w-3.5 h-3.5" />}
                    variant="flat"
                    onPress={openEditPoolModal}
                  >
                    编辑端口池
                  </Button>
                  <Button
                    color="danger"
                    size="sm"
                    startContent={<Trash2 className="w-3.5 h-3.5" />}
                    variant="flat"
                    onPress={() => {
                      setDeletePoolError("");
                      setDeletePoolModalOpen(true);
                    }}
                  >
                    删除端口池
                  </Button>
                </div>
              )}
            </div>
          </div>

          <div className="flex justify-end">
            <Button
              color="primary"
              startContent={<Plus className="w-4 h-4" />}
              variant="flat"
              onPress={openCreateResourceModal}
            >
              登记端口映射
            </Button>
          </div>

          <Table aria-label="IX 端口资源">
            <TableHeader>
              <TableColumn>公网端点</TableColumn>
              <TableColumn>内部监听</TableColumn>
              <TableColumn>协议</TableColumn>
              <TableColumn>核验</TableColumn>
              <TableColumn>租约</TableColumn>
              <TableColumn>操作</TableColumn>
            </TableHeader>
            <TableBody emptyContent="当前端口池还没有已登记资源">
              {resources.map((resource) => {
                const owned = activeLeases.filter(
                  (lease) => lease.resourceId === resource.id,
                );
                const verification = getVerificationStatusDisplay(
                  resource.verificationStatus,
                );
                return (
                  <TableRow key={resource.id}>
                    <TableCell>
                      {resource.publicIp || "-"}:{resource.publicPort}
                    </TableCell>
                    <TableCell>
                      {resource.internalIp || "*"}:{resource.internalPort}
                    </TableCell>
                    <TableCell>
                      <div className="flex gap-1">
                        {resource.tcpMapped && <Chip size="sm">TCP</Chip>}
                        {resource.udpMapped && <Chip size="sm">UDP</Chip>}
                      </div>
                    </TableCell>
                    <TableCell>
                      <Chip
                        color={resource.excluded ? "warning" : verification.color}
                        size="sm"
                        variant="flat"
                      >
                        {resource.excluded
                          ? resource.reservedReason || "已排除"
                          : verification.text}
                      </Chip>
                    </TableCell>
                    <TableCell>
                      {owned.length === 0
                        ? "空闲"
                        : owned
                            .map(
                              (lease) =>
                                `${lease.ownerType} #${lease.ownerId} ${lease.protocol.toUpperCase()}`,
                            )
                            .join(" / ")}
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center gap-1">
                        <Button
                          size="sm"
                          startContent={<Pencil className="w-3.5 h-3.5" />}
                          variant="light"
                          onPress={() => openEditResourceModal(resource)}
                        >
                          编辑
                        </Button>
                        <Button
                          color="danger"
                          size="sm"
                          startContent={<Trash2 className="w-3.5 h-3.5" />}
                          variant="light"
                          onPress={() => {
                            setDeleteResourceError("");
                            setDeleteResourceTarget(resource);
                          }}
                        >
                          删除
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </>
      )}

      {/* 新增 / 编辑端口池弹窗 */}
      <Modal isOpen={poolModalOpen} onOpenChange={closePoolModal}>
        <ModalContent>
          <ModalHeader>
            {poolForm.id > 0 ? "编辑端口池" : "新增端口池"}
          </ModalHeader>
          <ModalBody className="space-y-4">
            {poolError && (
              <Alert color="danger" description={poolError} title="保存失败" variant="flat" />
            )}
            {poolForm.id > 0 ? (
              <div className="rounded-lg border border-divider bg-default-50 px-3 py-2 text-xs text-default-600">
                所属节点：{nodeNameMap.get(poolForm.nodeId) || `#${poolForm.nodeId}`} · 类型：
                {poolForm.kind === "nat" ? "NAT 映射资源（IX 中转）" : "直连节点全端口（前置入口）"}
              </div>
            ) : (
              <>
                <Select
                  label="资源类型"
                  selectedKeys={[poolForm.kind]}
                  onSelectionChange={(keys) =>
                    setPoolForm((form) => {
                      const nextKind = Array.from(keys)[0] as IXPortPoolApiItem["kind"];
                      const nextCandidates =
                        nextKind === "nat"
                          ? filterIXNodes(nodes)
                          : filterEntryNodes(nodes);
                      const keepNode = nextCandidates.some((n) => n.id === form.nodeId);
                      return {
                        ...form,
                        kind: nextKind,
                        nodeId: keepNode ? form.nodeId : 0,
                      };
                    })
                  }
                >
                  <SelectItem key="full">直连节点全端口（前置入口）</SelectItem>
                  <SelectItem key="nat">NAT 映射资源（IX 中转）</SelectItem>
                </Select>
                {(() => {
                  const roleNodes =
                    poolForm.kind === "nat"
                      ? filterIXNodes(nodes)
                      : filterEntryNodes(nodes);
                  if (roleNodes.length === 0) {
                    return (
                      <div className="rounded-lg border border-warning-200 bg-warning-50/70 px-3 py-2 text-xs text-warning-800">
                        {poolForm.kind === "nat"
                          ? NO_IX_NODES_HINT
                          : NO_ENTRY_NODES_HINT}
                      </div>
                    );
                  }
                  return (
                    <Select
                      label={poolForm.kind === "nat" ? "IX 中转节点" : "前置入口节点"}
                      placeholder="请选择对应角色的节点"
                      selectedKeys={poolForm.nodeId ? [String(poolForm.nodeId)] : []}
                      onSelectionChange={(keys) =>
                        setPoolForm((form) => ({
                          ...form,
                          nodeId: Number(Array.from(keys)[0]),
                        }))
                      }
                    >
                      {roleNodes.map((node) => (
                        <SelectItem key={String(node.id)} textValue={node.name}>
                          {node.name}
                        </SelectItem>
                      ))}
                    </Select>
                  );
                })()}
              </>
            )}
            <Input
              label="名称"
              value={poolForm.name}
              onChange={(event) =>
                setPoolForm((form) => ({ ...form, name: event.target.value }))
              }
            />
            {poolForm.kind === "nat" && (
              <div className="grid grid-cols-2 gap-3">
                <Input
                  label="范围起点"
                  type="number"
                  value={String(poolForm.rangeStart)}
                  onChange={(event) =>
                    setPoolForm((form) => ({
                      ...form,
                      rangeStart: Number(event.target.value),
                    }))
                  }
                />
                <Input
                  label="范围终点"
                  type="number"
                  value={String(poolForm.rangeEnd)}
                  onChange={(event) =>
                    setPoolForm((form) => ({
                      ...form,
                      rangeEnd: Number(event.target.value),
                    }))
                  }
                />
              </div>
            )}
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => closePoolModal(false)}>
              取消
            </Button>
            <Button
              color="primary"
              isDisabled={saving}
              isLoading={saving}
              onPress={() => void submitPool()}
            >
              {poolForm.id > 0 ? "保存修改" : "创建"}
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      {/* 删除端口池确认弹窗 */}
      <Modal
        isOpen={deletePoolModalOpen}
        onOpenChange={(open) => {
          setDeletePoolModalOpen(open);
          if (!open) setDeletePoolError("");
        }}
      >
        <ModalContent>
          <ModalHeader>删除端口池</ModalHeader>
          <ModalBody className="space-y-3">
            {deletePoolError ? (
              <Alert
                color="danger"
                description={deletePoolError}
                title="无法删除该端口池"
                variant="flat"
              />
            ) : (
              <Alert
                color="warning"
                description={`确认删除端口池「${selectedPool?.name || ""}」？仅当该端口池不存在关联路径、活跃租约、保留端口、隧道固定端口、转发业务或测速专用端口时允许删除。`}
                title="删除前将执行完整依赖校验"
                variant="flat"
              />
            )}
          </ModalBody>
          <ModalFooter>
            <Button
              variant="flat"
              onPress={() => {
                setDeletePoolModalOpen(false);
                setDeletePoolError("");
              }}
            >
              取消
            </Button>
            <Button
              color="danger"
              isDisabled={saving}
              isLoading={saving}
              onPress={() => void confirmDeletePool()}
            >
              确认删除端口池
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      {/* 登记 / 编辑端口映射弹窗 */}
      <Modal
        isOpen={resourceModalOpen}
        scrollBehavior="inside"
        onOpenChange={closeResourceModal}
      >
        <ModalContent>
          <ModalHeader>
            {resourceForm.id > 0 ? "编辑端口映射" : "登记端口映射"}
          </ModalHeader>
          <ModalBody className="space-y-4">
            {resourceError && (
              <Alert
                color="danger"
                description={resourceError}
                title="保存失败"
                variant="flat"
              />
            )}
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              <Input
                label="公网 IP"
                value={resourceForm.publicIp}
                onChange={(event) =>
                  setResourceForm((form) => ({
                    ...form,
                    publicIp: event.target.value,
                  }))
                }
              />
              <Input
                label="公网端口"
                type="number"
                value={resourceForm.publicPort ? String(resourceForm.publicPort) : ""}
                onChange={(event) =>
                  setResourceForm((form) => ({
                    ...form,
                    publicPort: Number(event.target.value),
                  }))
                }
              />
              <Input
                label="内部 IP"
                value={resourceForm.internalIp}
                onChange={(event) =>
                  setResourceForm((form) => ({
                    ...form,
                    internalIp: event.target.value,
                  }))
                }
              />
              <Input
                label="内部监听端口"
                type="number"
                value={
                  resourceForm.internalPort ? String(resourceForm.internalPort) : ""
                }
                onChange={(event) =>
                  setResourceForm((form) => ({
                    ...form,
                    internalPort: Number(event.target.value),
                  }))
                }
              />
            </div>
            <div className="flex gap-5">
              <Checkbox
                isSelected={resourceForm.tcpMapped}
                onValueChange={(value) =>
                  setResourceForm((form) => ({ ...form, tcpMapped: value }))
                }
              >
                TCP 映射
              </Checkbox>
              <Checkbox
                isSelected={resourceForm.udpMapped}
                onValueChange={(value) =>
                  setResourceForm((form) => ({ ...form, udpMapped: value }))
                }
              >
                UDP 映射
              </Checkbox>
            </div>
            <Select
              label="NAT 核验状态"
              selectedKeys={[resourceForm.verificationStatus]}
              onSelectionChange={(keys) =>
                setResourceForm((form) => ({
                  ...form,
                  verificationStatus: Array.from(
                    keys,
                  )[0] as IXPortResourceApiItem["verificationStatus"],
                }))
              }
            >
              <SelectItem key="unverified">未核验</SelectItem>
              <SelectItem key="verified">已核验</SelectItem>
              <SelectItem key="unavailable">不可用</SelectItem>
            </Select>
            <Checkbox
              isSelected={resourceForm.excluded}
              onValueChange={(value) =>
                setResourceForm((form) => ({ ...form, excluded: value }))
              }
            >
              保留或排除此端口
            </Checkbox>
            {resourceForm.excluded && (
              <Input
                label="保留原因"
                value={resourceForm.reservedReason}
                onChange={(event) =>
                  setResourceForm((form) => ({
                    ...form,
                    reservedReason: event.target.value,
                  }))
                }
              />
            )}
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => closeResourceModal(false)}>
              取消
            </Button>
            <Button
              color="primary"
              isDisabled={saving}
              isLoading={saving}
              onPress={() => void submitResource()}
            >
              保存
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      {/* 删除端口映射确认弹窗 */}
      <Modal
        isOpen={deleteResourceTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteResourceTarget(null);
            setDeleteResourceError("");
          }
        }}
      >
        <ModalContent>
          <ModalHeader>删除端口映射</ModalHeader>
          <ModalBody className="space-y-3">
            {deleteResourceError ? (
              <Alert
                color="danger"
                description={deleteResourceError}
                title="无法删除该端口"
                variant="flat"
              />
            ) : (
              <Alert
                color="warning"
                description={`确认删除端口映射 ${deleteResourceTarget?.publicIp || "-"}:${deleteResourceTarget?.publicPort ?? ""}（内部 :${deleteResourceTarget?.internalPort ?? ""}）？使用中、已保留或受保护端口会被自动拦截。`}
                title="删除确认"
                variant="flat"
              />
            )}
          </ModalBody>
          <ModalFooter>
            <Button
              variant="flat"
              onPress={() => {
                setDeleteResourceTarget(null);
                setDeleteResourceError("");
              }}
            >
              取消
            </Button>
            <Button
              color="danger"
              isDisabled={saving}
              isLoading={saving}
              onPress={() => void confirmDeleteResource()}
            >
              确认删除
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>
    </AnimatedPage>
  );
}

import type {
  BatchOperationResult,
  ForwardDiagnosisApiData,
  ForwardApiItem,
  ForwardPageGroupApiItem,
  ForwardPageGroupKind,
  GroupPermissionApiItem,
  NodeReleaseApiItem,
  NodeApiItem,
  NodeEventLogListData,
  SpeedLimitApiItem,
  TunnelBatchDeletePreviewApiData,
  TunnelBatchDeleteWithForwardsApiData,
  TunnelDeletePreviewApiData,
  TunnelDeleteWithForwardsApiData,
  TunnelDiagnosisApiData,
  TunnelGroupApiItem,
  UserApiItem,
  UserGroupApiItem,
  UserListQuery,
  UserPackageInfoApiData,
  UserTunnelPermissionApiItem,
  TunnelApiItem,
  UserTunnelApiItem,
  UserMutationPayload,
  NodeMutationPayload,
  TunnelMutationPayload,
  UserQuotaResetPayload,
  UserTunnelAssignPayload,
  UserTunnelListQuery,
  UserTunnelRemovePayload,
  ForwardMutationPayload,
  SpeedLimitMutationPayload,
  UpdatePasswordPayload,
  BackupImportPayload,
  NodeMetricApiItem,
  TunnelMetricApiItem,
  ServiceMonitorApiItem,
  ServiceMonitorResultApiItem,
  ServiceMonitorLimitsApiData,
  ServiceMonitorMutationPayload,
  MonitorNodeApiItem,
  MonitorTunnelApiItem,
  MonitorPermissionApiItem,
  MonitorAccessApiData,
  TunnelQualityApiItem,
  StorageSummaryApiData,
  SystemUpgradeCheckApiData,
  SystemUpgradeRunApiData,
  SystemUpgradeStatusApiData,
  SystemUpgradeVersionApiData,
} from "./types";

import axios from "axios";

import Network from "./network";

export type ReleaseChannel = "stable" | "dev";

// 登陆相关接口
export interface LoginData {
  username: string;
  password: string;
  captchaId: string;
}

export interface LoginResponse {
  token: string;
  role_id: number;
  name: string;
  requirePasswordChange?: boolean;
}

export const login = (data: LoginData) =>
  Network.post<LoginResponse>("/user/login", data);

export interface PasskeyOptions {
  sessionId: string;
  options: { publicKey: Record<string, unknown> };
}

export interface PasskeyItem {
  id: string;
  name: string;
  createdAt: number;
  lastUsedAt: number;
}

export const getPasskeyStatus = () =>
  Network.post<{ enabled: boolean }>("/user/passkey/status");
export const beginPasskeyLogin = () =>
  Network.post<PasskeyOptions>("/user/passkey/login/begin", {});
export const finishPasskeyLogin = (sessionId: string, credential: unknown) =>
  Network.post<LoginResponse>("/user/passkey/login/finish", {
    sessionId,
    credential,
  });
export const beginPasskeyRegistration = (password: string) =>
  Network.post<PasskeyOptions>("/user/passkey/register/begin", { password });
export const finishPasskeyRegistration = (
  sessionId: string,
  credential: unknown,
  name: string,
) =>
  Network.post("/user/passkey/register/finish", {
    sessionId,
    credential,
    name,
  });
export const listPasskeys = () =>
  Network.post<PasskeyItem[]>("/user/passkey/list");
export const deletePasskey = (id: string, password: string) =>
  Network.post("/user/passkey/delete", { id, password });

// 用户CRUD操作 - 全部使用POST请求
export const createUser = (data: UserMutationPayload) =>
  Network.post("/user/create", data);
export const getAllUsers = (pageData: UserListQuery = {}) =>
  Network.post<UserApiItem[]>("/user/list", pageData);
export const updateUser = (data: UserMutationPayload) =>
  Network.post("/user/update", data);
export const deleteUser = (id: number) => Network.post("/user/delete", { id });
export const getUserPackageInfo = () =>
  Network.post<UserPackageInfoApiData>("/user/package");

// 节点CRUD操作 - 全部使用POST请求
export const createNode = (data: NodeMutationPayload) =>
  Network.post("/node/create", data);
export const getNodeList = () => Network.post<NodeApiItem[]>("/node/list");
export const getDashboardNodeExpiryList = () =>
  Network.post<NodeApiItem[]>("/node/list", {});
export const updateNode = (data: NodeMutationPayload) =>
  Network.post("/node/update", data);
export const deleteNode = (id: number) => Network.post("/node/delete", { id });
export const getNodeInstallCommand = (
  id: number,
  channel: ReleaseChannel = "stable",
) => Network.post<string>("/node/install", { id, channel });
export const updateNodeOrder = (data: {
  nodes: Array<{ id: number; inx: number }>;
}) => Network.post("/node/update-order", data);
export const dismissNodeExpiryReminder = (id: number) =>
  Network.post("/node/dismiss-expiry-reminder", { id });
export const checkNodeStatus = (nodeId?: number) => {
  const params = nodeId ? { nodeId } : {};

  return Network.post("/node/check-status", params);
};

export const upgradeNode = (
  id: number,
  version?: string,
  channel: ReleaseChannel = "stable",
) =>
  Network.post(
    "/node/upgrade",
    { id, version: version || "", channel },
    { timeout: 5 * 60 * 1000 },
  );
export const batchUpgradeNodes = (
  ids: number[],
  version?: string,
  channel: ReleaseChannel = "stable",
) =>
  Network.post(
    "/node/batch-upgrade",
    { ids, version: version || "", channel },
    { timeout: 15 * 60 * 1000 },
  );
export interface CachedAgentPackageApiItem {
  version: string;
  arch: string;
  sha256: string;
  size: number;
  source: "release" | "upload" | string;
  buildChannel?: string;
  commit?: string;
  cachedAt: number;
  integrityOk: boolean;
}

export interface NodeVersionStatusApiData {
  latestFormalVersion: string;
  checkStatus: "ok" | "error";
  checkError?: string;
  cachedPackages: CachedAgentPackageApiItem[];
}

export const getNodeReleases = (channel: ReleaseChannel = "stable") =>
  Network.post<NodeReleaseApiItem[]>("/node/releases", { channel });
export const getNodeVersionStatus = () =>
  Network.post<NodeVersionStatusApiData>("/node/version-status");
export const uploadNodeAgentPackage = (file: File, sha256?: string) => {
  const formData = new FormData();

  formData.append("file", file);
  if (sha256 && sha256.trim()) {
    formData.append("sha256", sha256.trim());
  }

  return Network.postForm<CachedAgentPackageApiItem>(
    "/node/agent-package/upload",
    formData,
    { timeout: 5 * 60 * 1000 },
  );
};
export const getNodeAgentPackages = () =>
  Network.post<CachedAgentPackageApiItem[]>("/node/agent-package/list");
export const deleteNodeAgentPackage = (version: string, arch: string) =>
  Network.post("/node/agent-package/delete", { version, arch });
export const rollbackNode = (id: number) =>
  Network.post("/node/rollback", { id });
export const testNodeNftables = (nodeId: number) =>
  Network.post("/node/nftables/test", { nodeId });
export const reconcileNodeNftables = (nodeId: number) =>
  Network.post("/node/nftables/reconcile", { nodeId });
export const clearNodeNftables = (nodeId: number) =>
  Network.post("/node/nftables/clear", { nodeId });

// 隧道CRUD操作 - 全部使用POST请求
export const createTunnel = (data: TunnelMutationPayload) =>
  Network.post("/tunnel/create", data);
export const getTunnelList = () =>
  Network.post<TunnelApiItem[]>("/tunnel/list");
export const getTunnelById = (id: number) =>
  Network.post<TunnelApiItem>("/tunnel/get", { id });
export const updateTunnel = (data: TunnelMutationPayload) =>
  Network.post("/tunnel/update", data, { timeout: 120_000 });
export const deleteTunnel = (id: number) =>
  Network.post("/tunnel/delete", { id });
export const previewTunnelDelete = (id: number) =>
  Network.post<TunnelDeletePreviewApiData>("/tunnel/delete-preview", { id });
export const deleteTunnelWithForwards = (data: {
  id: number;
  action: "replace" | "delete_forwards";
  targetTunnelId?: number;
}) =>
  Network.post<TunnelDeleteWithForwardsApiData | BatchOperationResult>(
    "/tunnel/delete-with-forwards",
    data,
  );
export const previewBatchTunnelDelete = (ids: number[]) =>
  Network.post<TunnelBatchDeletePreviewApiData>(
    "/tunnel/batch-delete-preview",
    {
      ids,
    },
  );
export const batchDeleteTunnelsWithForwards = (data: {
  ids: number[];
  action: "replace" | "delete_forwards";
  targetTunnelId?: number;
}) =>
  Network.post<TunnelBatchDeleteWithForwardsApiData>(
    "/tunnel/batch-delete-with-forwards",
    data,
  );
export const diagnoseTunnel = (tunnelId: number) =>
  Network.post<TunnelDiagnosisApiData>(
    "/tunnel/diagnose",
    { tunnelId },
    { timeout: 120 * 1000 },
  );
export const updateTunnelOrder = (data: {
  tunnels: Array<{ id: number; inx: number }>;
}) => Network.post("/tunnel/update-order", data);

// 用户隧道权限管理操作 - 全部使用POST请求
export const assignUserTunnel = (data: UserTunnelAssignPayload) =>
  Network.post("/tunnel/user/assign", data);
export const batchAssignUserTunnel = (data: {
  userId: number;
  tunnels: Array<{ tunnelId: number; speedId?: number | null }>;
}) => Network.post("/tunnel/user/batch-assign", data);
export const getUserTunnelList = (queryData: UserTunnelListQuery = {}) =>
  Network.post<UserTunnelPermissionApiItem[]>("/tunnel/user/list", queryData);
export const removeUserTunnel = (params: UserTunnelRemovePayload) =>
  Network.post("/tunnel/user/remove", params);
export const updateUserTunnel = (data: UserTunnelAssignPayload) =>
  Network.post("/tunnel/user/update", data);
export const userTunnel = () =>
  Network.post<UserTunnelApiItem[]>("/tunnel/user/tunnel");

// 转发CRUD操作 - 全部使用POST请求
export const createForward = (data: ForwardMutationPayload) =>
  Network.post("/forward/create", data);
export const getForwardList = () =>
  Network.post<ForwardApiItem[]>("/forward/list");
export const updateForward = (data: ForwardMutationPayload) =>
  Network.post("/forward/update", data);
export const deleteForward = (id: number) =>
  Network.post("/forward/delete", { id });
export const forceDeleteForward = (id: number) =>
  Network.post("/forward/force-delete", { id });

// 转发服务控制操作 - 通过Java后端接口
export const pauseForwardService = (forwardId: number) =>
  Network.post("/forward/pause", { id: forwardId });
export const resumeForwardService = (forwardId: number) =>
  Network.post("/forward/resume", { id: forwardId });
export const resetForwardFlow = (forwardId: number) =>
  Network.post("/forward/reset-flow", { id: forwardId });
export const resetAllTraffic = () => Network.post("/traffic/reset-all", {});

export const getForwardPageGroups = (kind: ForwardPageGroupKind) =>
  Network.post<ForwardPageGroupApiItem[]>("/forward-page-group/list", { kind });
export const createForwardPageGroup = (data: {
  kind: ForwardPageGroupKind;
  name: string;
  entryNodeId?: number;
  tunnelId?: number;
  protocol?: string;
}) => Network.post<ForwardPageGroupApiItem>("/forward-page-group/create", data);
export const updateForwardPageGroup = (
  id: number,
  name: string,
  protocol?: string,
) =>
  Network.post(
    "/forward-page-group/update",
    protocol !== undefined ? { id, name, protocol } : { id, name },
  );
export const deleteForwardPageGroup = (id: number) =>
  Network.post("/forward-page-group/delete", { id });

// 转发诊断操作
export const diagnoseForward = (forwardId: number) =>
  Network.post<ForwardDiagnosisApiData>(
    "/forward/diagnose",
    { forwardId },
    { timeout: 120 * 1000 },
  );

// 转发排序操作
export const updateForwardOrder = (data: {
  forwards: Array<{ id: number; inx: number }>;
}) => Network.post("/forward/update-order", data);

// 限速规则CRUD操作 - 全部使用POST请求
export const createSpeedLimit = (data: SpeedLimitMutationPayload) =>
  Network.post("/speed-limit/create", data);
export const getSpeedLimitList = () =>
  Network.post<SpeedLimitApiItem[]>("/speed-limit/list");
export const updateSpeedLimit = (data: SpeedLimitMutationPayload) =>
  Network.post("/speed-limit/update", data);
export const deleteSpeedLimit = (id: number) =>
  Network.post("/speed-limit/delete", { id });

// 修改密码接口
export const updatePassword = (data: UpdatePasswordPayload) =>
  Network.post("/user/updatePassword", data);

// 重置流量接口
export const resetUserFlow = (data: { id: number; type: number }) =>
  Network.post("/user/reset", data);
export const resetUserQuota = (data: UserQuotaResetPayload) =>
  Network.post("/user/quota/reset", data);

export const getUserGroups = (id: number) =>
  Network.post<number[]>("/user/groups", { id });

// 网站配置相关接口
export const getConfigs = () =>
  Network.post<Record<string, string>>("/config/list");
export const getConfigByName = (name: string) =>
  Network.post<{ name: string; value: string }>("/config/get", { name });
export const getPublicConfigByName = (name: string) =>
  Network.post<{ name: string; value: string }>("/public/config/get", { name });
export const updateConfigs = (configMap: Record<string, string>) =>
  Network.post("/config/update", configMap);
export const updateConfig = (name: string, value: string) =>
  Network.post("/config/update-single", { name, value });

export const getStorageSummary = () =>
  Network.get<StorageSummaryApiData>("/system/storage");

export const getSystemUpgradeVersion = () =>
  Network.post<SystemUpgradeVersionApiData>("/system/version");

export const checkSystemUpgrade = (channel: ReleaseChannel = "stable") =>
  Network.post<SystemUpgradeCheckApiData>("/system/check-updates", {
    channel,
  });

export const getSystemUpgradeStatus = (jobId?: string) =>
  Network.post<SystemUpgradeStatusApiData>(
    "/system/upgrade/status",
    jobId ? { jobId } : {},
    { timeout: 10000 },
  );

export const runSystemUpgrade = (
  version?: string,
  channel: ReleaseChannel = "stable",
) =>
  Network.post<SystemUpgradeRunApiData>(
    "/system/upgrade",
    { version: version || "", channel, confirmed: true },
    { timeout: 60 * 1000 },
  );

export const activateLicense = (licenseKey: string) =>
  Network.post("/license/activate", { license_key: licenseKey });

export const exportBackupData = () => Network.post("/backup/export");
export const importBackupData = (data: BackupImportPayload) =>
  Network.post("/backup/import", data);
export const restoreBackupData = (data: BackupImportPayload) =>
  Network.post("/backup/restore", data);

// 验证码相关接口
export const checkCaptcha = () => Network.post("/captcha/check");
export const generateCaptcha = () => Network.post(`/captcha/generate`);
export const verifyCaptcha = (data: { captchaId: string; trackData: string }) =>
  Network.post("/captcha/verify", data);

// 批量操作接口
export const batchDeleteForwards = (ids: number[]) =>
  Network.post<BatchOperationResult>("/forward/batch-delete", { ids });
export const batchPauseForwards = (ids: number[]) =>
  Network.post<BatchOperationResult>("/forward/batch-pause", { ids });
export const batchResumeForwards = (ids: number[]) =>
  Network.post<BatchOperationResult>("/forward/batch-resume", { ids });
export const batchDeleteTunnels = (ids: number[]) =>
  Network.post<BatchOperationResult>("/tunnel/batch-delete", { ids });
export const batchDeleteNodes = (ids: number[]) =>
  Network.post<BatchOperationResult>("/node/batch-delete", { ids });
export const batchRedeployForwards = (ids: number[]) =>
  Network.post<BatchOperationResult>("/forward/batch-redeploy", { ids });
export const batchRedeployTunnels = (ids: number[]) =>
  Network.post<BatchOperationResult>("/tunnel/batch-redeploy", { ids });
export const batchChangeTunnel = (data: {
  forwardIds: number[];
  targetTunnelId: number;
}) => Network.post<BatchOperationResult>("/forward/batch-change-tunnel", data);

// 分组与权限分配接口
export const getTunnelGroupList = () =>
  Network.post<TunnelGroupApiItem[]>("/group/tunnel/list");
export const createTunnelGroup = (data: { name: string; status?: number }) =>
  Network.post("/group/tunnel/create", data);
export const updateTunnelGroup = (data: {
  id: number;
  name: string;
  status?: number;
}) => Network.post("/group/tunnel/update", data);
export const deleteTunnelGroup = (id: number) =>
  Network.post("/group/tunnel/delete", { id });
export const assignTunnelsToGroup = (data: {
  groupId: number;
  tunnelIds: number[];
}) => Network.post("/group/tunnel/assign", data);

export const getUserGroupList = () =>
  Network.post<UserGroupApiItem[]>("/group/user/list");
export const createUserGroup = (data: { name: string; status?: number }) =>
  Network.post("/group/user/create", data);
export const updateUserGroup = (data: {
  id: number;
  name: string;
  status?: number;
}) => Network.post("/group/user/update", data);
export const deleteUserGroup = (id: number) =>
  Network.post("/group/user/delete", { id });
export const assignUsersToGroup = (data: {
  groupId: number;
  userIds: number[];
}) => Network.post("/group/user/assign", data);

export const getGroupPermissionList = () =>
  Network.post<GroupPermissionApiItem[]>("/group/permission/list");
export const assignGroupPermission = (data: {
  userGroupId: number;
  tunnelGroupId: number;
}) => Network.post("/group/permission/assign", data);
export const removeGroupPermission = (id: number) =>
  Network.post("/group/permission/remove", { id });

// 面板共享 (Federation) 接口
export const getPeerShareList = () =>
  Network.post<Array<Record<string, unknown>>>("/federation/share/list");
export const createPeerShare = (data: {
  name: string;
  nodeId: number;
  maxBandwidth?: number;
  expiryTime?: number;
  portRangeStart?: number;
  portRangeEnd?: number;
  allowedDomains?: string;
  allowedIps?: string;
}) => Network.post("/federation/share/create", data);
export const updatePeerShare = (data: {
  id: number;
  name: string;
  maxBandwidth: number;
  expiryTime: number;
  portRangeStart: number;
  portRangeEnd: number;
  allowedDomains: string;
  allowedIps: string;
}) => Network.post("/federation/share/update", data);
export const deletePeerShare = (id: number) =>
  Network.post("/federation/share/delete", { id });
export const resetPeerShareFlow = (id: number) =>
  Network.post("/federation/share/reset-flow", { id });
export const getPeerRemoteUsageList = () =>
  Network.post<Array<Record<string, unknown>>>(
    "/federation/share/remote-usage/list",
  );
export const importRemoteNode = (data: { remoteUrl: string; token: string }) =>
  Network.post("/federation/node/import", data);

export interface BackupTypes {
  users?: boolean;
  nodes?: boolean;
  tunnels?: boolean;
  forwards?: boolean;
  userTunnels?: boolean;
  speedLimits?: boolean;
  tunnelGroups?: boolean;
  userGroups?: boolean;
  permissions?: boolean;
  configs?: boolean;
}

export const exportBackup = async (types: string[] = []) => {
  const token = window.localStorage.getItem("token");
  const baseURL = axios.defaults.baseURL || "/api/v1/";

  const response = await axios.post(
    `${baseURL}/backup/export`,
    { types },
    {
      headers: {
        Authorization: token,
        "Content-Type": "application/json",
      },
      responseType: "blob",
    },
  );

  const url = window.URL.createObjectURL(new Blob([response.data]));
  const link = document.createElement("a");

  link.href = url;
  const timestamp = new Date().toISOString().slice(0, 19).replace(/[:-]/g, "");

  link.setAttribute("download", `backup_${timestamp}.json`);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  window.URL.revokeObjectURL(url);
};

export const importBackup = (data: BackupImportPayload) =>
  Network.post("/backup/import", data);

export interface AnnouncementData {
  content: string;
  enabled: number;
  update_time?: number;
}

export const getAnnouncement = () =>
  Network.get<AnnouncementData>("/announcement/get");
export const updateAnnouncement = ({
  content,
  enabled,
}: Pick<AnnouncementData, "content" | "enabled">) =>
  Network.post("/announcement/update", { content, enabled });

export const getNodeMetrics = (
  nodeId: number,
  start?: number,
  end?: number,
) => {
  const params: Record<string, string> = {};

  if (start) params.start = String(start);
  if (end) params.end = String(end);

  return Network.get<NodeMetricApiItem[]>(
    `/monitor/nodes/${nodeId}/metrics`,
    params,
    { timeout: 60_000 },
  );
};

export const getNodeMetricsLatest = (nodeId: number) =>
  Network.get<NodeMetricApiItem>(`/monitor/nodes/${nodeId}/metrics/latest`);

export const getTunnelMetrics = (
  tunnelId: number,
  start?: number,
  end?: number,
) => {
  const params: Record<string, string> = {};

  if (start) params.start = String(start);
  if (end) params.end = String(end);

  return Network.get<TunnelMetricApiItem[]>(
    `/monitor/tunnels/${tunnelId}/metrics`,
    params,
  );
};

export const getMonitorTunnels = () =>
  Network.get<MonitorTunnelApiItem[]>("/monitor/tunnels");

export const getMonitorTunnelQuality = () =>
  Network.get<TunnelQualityApiItem[]>("/monitor/tunnels/quality");

export const getMonitorTunnelQualityHistory = (
  tunnelId: number,
  start?: number,
  end?: number,
) => {
  const params: Record<string, string> = {};

  if (start) params.start = String(start);
  if (end) params.end = String(end);

  return Network.get<TunnelQualityApiItem[]>(
    `/monitor/tunnels/${tunnelId}/quality`,
    params,
  );
};

export const getServiceMonitorList = () =>
  Network.get<ServiceMonitorApiItem[]>("/monitor/services");

export const getServiceMonitorLimits = () =>
  Network.get<ServiceMonitorLimitsApiData>("/monitor/services/limits");

export const createServiceMonitor = (data: ServiceMonitorMutationPayload) =>
  Network.post<ServiceMonitorApiItem>("/monitor/services/create", data);

export const updateServiceMonitor = (data: ServiceMonitorMutationPayload) =>
  Network.post<ServiceMonitorApiItem>("/monitor/services/update", data);

export const deleteServiceMonitor = (id: number) =>
  Network.post("/monitor/services/delete", { id });

export const getServiceMonitorResults = (
  monitorId: number,
  options?: { limit?: number; start?: number; end?: number },
) => {
  const params: Record<string, string> = {};

  if (options?.start != null && options?.end != null) {
    params.start = String(options.start);
    params.end = String(options.end);
  } else if (options?.limit != null) {
    params.limit = String(options.limit);
  }

  return Network.get<ServiceMonitorResultApiItem[]>(
    `/monitor/services/${monitorId}/results`,
    params,
  );
};

export const getServiceMonitorLatestResults = () =>
  Network.get<ServiceMonitorResultApiItem[]>(
    "/monitor/services/latest-results",
  );

export const runServiceMonitor = (id: number) =>
  Network.post<ServiceMonitorResultApiItem>("/monitor/services/run", { id });

export const getMonitorNodes = () =>
  Network.get<MonitorNodeApiItem[]>("/monitor/nodes");

export const getMonitorAccess = () =>
  Network.get<MonitorAccessApiData>("/monitor/access");

export const getMonitorPermissionList = () =>
  Network.get<MonitorPermissionApiItem[]>("/monitor/permission/list");

export const assignMonitorPermission = (userId: number) =>
  Network.post("/monitor/permission/assign", { userId });

export const removeMonitorPermission = (userId: number) =>
  Network.post("/monitor/permission/remove", { userId });

// Complete ordered IDs plus the last observed server order for conflict detection.
export interface OrderUpdatePayload {
  ids: number[];
  expectedIds: number[];
}
export const updateUserOrder = (data: OrderUpdatePayload) =>
  Network.post("/user/update-order", data);
export const updateSpeedLimitOrder = (data: OrderUpdatePayload) =>
  Network.post("/speed-limit/update-order", data);

export interface IXPortPoolApiItem {
  id: number;
  nodeId: number;
  name: string;
  kind: "full" | "nat";
  rangeStart: number;
  rangeEnd: number;
  nextPort: number;
  status: number;
  createdTime: number;
  updatedTime: number;
}

export interface IXPortResourceApiItem {
  id: number;
  poolId: number;
  nodeId: number;
  publicIp: string;
  publicPort: number;
  internalIp: string;
  internalPort: number;
  tcpMapped: boolean;
  udpMapped: boolean;
  verificationStatus: "unverified" | "verified" | "unavailable" | "local";
  excluded: boolean;
  reservedReason: string;
  createdTime: number;
  updatedTime: number;
}

export interface IXPortLeaseApiItem {
  id: number;
  poolId: number;
  resourceId: number;
  nodeId: number;
  internalPort: number;
  protocol: "tcp" | "udp";
  ownerType: string;
  ownerId: number;
  manual: boolean;
  state: "active" | "pending_release" | "released";
  createdTime: number;
  updatedTime: number;
}

export const getIXPortPools = () =>
  Network.get<IXPortPoolApiItem[]>("/ix-port/pool/list");
export const createIXPortPool = (
  data: Omit<
    IXPortPoolApiItem,
    "id" | "nextPort" | "createdTime" | "updatedTime"
  >,
) => Network.post<IXPortPoolApiItem>("/ix-port/pool/create", data);
export const updateIXPortPool = (data: IXPortPoolApiItem) =>
  Network.post<IXPortPoolApiItem>("/ix-port/pool/update", data);
export const deleteIXPortPool = (id: number) =>
  Network.post("/ix-port/pool/delete", { id });
export const getIXPortResources = (poolId: number) =>
  Network.get<IXPortResourceApiItem[]>("/ix-port/resource/list", { poolId });
export const upsertIXPortResource = (
  data: Omit<IXPortResourceApiItem, "id" | "createdTime" | "updatedTime"> & {
    id?: number;
  },
) => Network.post<IXPortResourceApiItem>("/ix-port/resource/upsert", data);
export const deleteIXPortResource = (id: number) =>
  Network.post("/ix-port/resource/delete", { id });
export const getIXPortLeases = () =>
  Network.get<IXPortLeaseApiItem[]>("/ix-port/lease/list");

export interface IXPathProfileApiItem {
  id: number;
  name: string;
  entryNodeId: number;
  ixNodeId: number;
  entryPoolId: number;
  ixPoolId: number;
  protocolMode?: "tcp" | "udp" | "tcp_udp" | "";
  status: number;
  createdTime: number;
  updatedTime: number;
}

export interface IXRouteApiItem {
  id: number;
  pathProfileId: number;
  name: string;
  entryPort: number;
  ixPublicPort: number;
  ixInternalPort: number;
  landingHost: string;
  landingPort: number;
  protocolMode: "tcp" | "udp" | "tcp_udp";
  desiredState: "active" | "paused" | "deleted";
  observedState: string;
  lastError: string;
  inFlow: number;
  outFlow: number;
  createdTime: number;
  updatedTime: number;
  trafficLimitBytes?: number;
  limitPaused?: number;
}

export type IXPathProfileMutation = Omit<
  IXPathProfileApiItem,
  "createdTime" | "updatedTime"
>;

export interface IXRouteCreatePayload {
  pathProfileId: number;
  scopePathProfileId?: number;
  name: string;
  entryPort: number;
  ixPort: number;
  landingHost: string;
  landingPort: number;
  protocolMode: IXRouteApiItem["protocolMode"];
  trafficLimitGb?: number;
}

export type IXRouteUpdatePayload = Omit<
  IXRouteCreatePayload,
  "scopePathProfileId"
> & { id: number };

export interface IXRouteProbeLegApiItem {
  protocol: "tcp" | "udp";
  leg: "gz_to_ix" | "ix_to_landing" | "end_to_end";
  from: string;
  to: string;
  method: string;
  status: "PASS" | "FAIL" | "UNVERIFIED" | "NOT_PROBED";
  latencyMs: number;
  section?: string;
  target?: string;
  loss: number;
  failureRate?: number;
  successCount?: number;
  totalCount?: number;
  quality?: string;
  error?: string;
}

export interface IXRouteDiagnosisApiItem {
  id: number;
  routeId: number;
  routeName?: string;
  taskType: "MANUAL_DIAGNOSTIC";
  protocolMode: IXRouteApiItem["protocolMode"];
  payloadEcho: boolean;
  overallStatus: "PASS" | "FAIL" | "UNVERIFIED" | "TCP_NOT_APPLICABLE";
  tcpNotApplicable?: boolean;
  message?: string;
  estimatedLatencyMs?: number;
  totalHops?: number;
  successHops?: number;
  failedHops?: number;
  faultLocation?: string;
  faultReason?: string;
  startedTime: number;
  completedTime: number;
  legs: IXRouteProbeLegApiItem[];
}

export interface IXRouteDiagnosisEvidenceApiItem {
  diagnosis: Omit<IXRouteDiagnosisApiItem, "taskType" | "legs">;
  result: IXRouteProbeLegApiItem[];
}

export const getIXPathProfiles = () =>
  Network.get<IXPathProfileApiItem[]>("/ix-path/list");
export const createIXPathProfile = (data: Omit<IXPathProfileMutation, "id">) =>
  Network.post<IXPathProfileApiItem>("/ix-path/create", data);
export const updateIXPathProfile = (data: IXPathProfileMutation) =>
  Network.post("/ix-path/update", data);
export const deleteIXPathProfile = (id: number) =>
  Network.post("/ix-path/delete", { id });
export const getIXRoutes = () =>
  Network.get<IXRouteApiItem[]>("/ix-route/list");
export const createIXRoute = (data: IXRouteCreatePayload) =>
  Network.post<IXRouteApiItem>("/ix-route/create", data, {
    timeout: 120_000,
  });
export const updateIXRoute = (data: IXRouteUpdatePayload) =>
  Network.post<IXRouteApiItem>("/ix-route/update", data, {
    timeout: 120_000,
  });
export const pauseIXRoute = (id: number) =>
  Network.post<IXRouteApiItem>("/ix-route/pause", { id }, { timeout: 120_000 });
export const resumeIXRoute = (id: number) =>
  Network.post<IXRouteApiItem>(
    "/ix-route/resume",
    { id },
    { timeout: 120_000 },
  );
export const deleteIXRoute = (id: number) =>
  Network.post<IXRouteApiItem>(
    "/ix-route/delete",
    { id },
    { timeout: 120_000 },
  );
export const resetIXRouteFlow = (id: number) =>
  Network.post("/ix-route/reset-flow", { id });
export const reconcileIXRoute = (id: number) =>
  Network.post<IXRouteApiItem>(
    "/ix-route/reconcile",
    { id },
    { timeout: 120_000 },
  );
export const diagnoseIXRoute = (id: number) =>
  Network.post<IXRouteDiagnosisApiItem>(
    "/ix-route/diagnose",
    { id, taskType: "MANUAL_DIAGNOSTIC" },
    { timeout: 120_000 },
  );
export const getLatestIXRouteDiagnosis = (id: number) =>
  Network.get<IXRouteDiagnosisEvidenceApiItem | null>(
    "/ix-route/diagnosis/latest",
    { id },
  );

export type BusinessHealthType = "forward" | "ix_route";
export type BusinessSubType = "single" | "tunnel" | "multiport";

export type BusinessHealthStatus =
  | "waiting"
  | "checking"
  | "healthy"
  | "degraded"
  | "timeout"
  | "recovering"
  | "partial"
  | "unverified"
  | "stale"
  | "offline"
  | "paused";

export interface BusinessHealthApiItem {
  id: number;
  businessType: BusinessHealthType;
  subType?: BusinessSubType;
  businessId: number;
  status: BusinessHealthStatus;
  effectiveStatus?: BusinessHealthStatus;
  stale?: boolean;
  nodeOffline?: boolean;
  details?: unknown;
  latencyMs: number;
  failureStage: string;
  failureReason: string;
  failureStreak: number;
  successStreak: number;
  generation: number;
  checkedTime: number;
  lastSuccessTime: number;
  recoveredTime: number;
}

export const getBusinessHealthList = () =>
  Network.get<BusinessHealthApiItem[]>("/business-health/list");

export interface BusinessMonitorSummaryApiData {
  total: number;
  enabled: number;
  healthy: number;
  fault: number;
  degraded: number;
  recovering: number;
  offline: number;
  stale: number;
  waiting: number;
  paused: number;
  limitPaused: number;
  tcpNotApplicable: number;
  abnormalTotal: number;
  byType: {
    single: number;
    tunnel: number;
    multiport: number;
  };
}

export interface BusinessMonitorOfflineNodeApiItem {
  nodeId: number;
  nodeName: string;
  affectedCount: number;
}

export interface BusinessMonitorFilterOption {
  id?: number;
  name: string;
}

export interface BusinessMonitorItemApiData {
  businessType: BusinessHealthType;
  subType: BusinessSubType;
  businessId: number;
  name: string;
  protocol: string;
  enabled: boolean;
  paused: boolean;
  limitPaused: boolean;
  groupName?: string;
  entryNodeId?: number;
  entryNodeName?: string;
  entryAddress?: string;
  ixNodeId?: number;
  ixNodeName?: string;
  ixPort?: number;
  targetAddress?: string;
  status: BusinessHealthStatus;
  effectiveStatus: BusinessHealthStatus;
  stale: boolean;
  nodeOffline: boolean;
  estimatedLatencyMs: number;
  failureStage?: string;
  failureLabel?: string;
  failureReason?: string;
  failureStreak: number;
  successStreak: number;
  checkedTime: number;
  lastSuccessTime: number;
  recoveredTime: number;
  activeIncidentStartedTime?: number;
  activeIncidentFailureCount?: number;
}

export interface BusinessMonitorOverviewApiData {
  generatedAt: number;
  summary: BusinessMonitorSummaryApiData;
  offlineNodes: BusinessMonitorOfflineNodeApiItem[];
  filters: {
    entryNodes: BusinessMonitorFilterOption[];
    ixNodes: BusinessMonitorFilterOption[];
    groups: string[];
  };
  items: BusinessMonitorItemApiData[];
}

export interface BusinessFaultIncidentApiItem {
  id: number;
  businessType: BusinessHealthType;
  subType: BusinessSubType;
  businessId: number;
  businessName: string;
  entryNodeId: number;
  entryNodeName: string;
  ixNodeId: number;
  ixNodeName: string;
  targetSummary: string;
  status: "active" | "recovered" | "closed";
  closeReason: string;
  failureStage: string;
  failureLabel: string;
  failureReason: string;
  startedTime: number;
  lastSeenTime: number;
  endedTime: number;
  durationMs: number;
  failureCount: number;
  createdTime: number;
  updatedTime: number;
}

export const getBusinessMonitorOverview = () =>
  Network.get<BusinessMonitorOverviewApiData>("/business-monitor/overview");

export const getBusinessMonitorIncidents = (params?: {
  status?: string;
  subType?: string;
  search?: string;
  limit?: number;
}) =>
  Network.get<BusinessFaultIncidentApiItem[]>(
    "/business-monitor/incidents",
    params,
  );

export const getNodeLogs = (nodeId: number, page = 1, pageSize = 30) =>
  Network.get<NodeEventLogListData>(
    `/node/logs?nodeId=${encodeURIComponent(String(nodeId))}&page=${page}&pageSize=${pageSize}`,
  );

export * from "./speedtest";

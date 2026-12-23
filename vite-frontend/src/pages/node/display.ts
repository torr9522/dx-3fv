import type { NodeLivenessState } from "@/api/types";

export const getConnectionStatusMeta = (
  status: NodeLivenessState,
): { color: "success" | "danger" | "primary" | "default"; text: string } => {
  switch (status) {
    case "online":
      return { color: "success", text: "在线" };
    case "connecting":
      return { color: "primary", text: "连接异常" };
    case "timeout":
      return { color: "danger", text: "连接异常" };
    case "pending_registration":
      return { color: "default", text: "等待接入" };
    case "error":
      return { color: "danger", text: "连接异常" };
    default:
      return { color: "danger", text: "离线" };
  }
};

export const getRuntimeStateText = (state?: string): string => {
  switch ((state || "").toLowerCase()) {
    case "running":
    case "healthy":
      return "正常";
    case "degraded":
      return "异常";
    case "stopped":
      return "未运行";
    case "syncing":
    case "unverified":
    case "":
      return "等待同步";
    default:
      return `未知（${state}）`;
  }
};

export const getRemoteSyncErrorMessage = (syncError: string): string => {
  if (syncError === "provider_share_deleted") {
    return "提供方已删除该分享";
  }

  if (syncError === "provider_share_disabled") {
    return "提供方已禁用该分享";
  }

  if (syncError === "provider_share_expired") {
    return "提供方分享已过期";
  }

  return `远程同步失败: ${syncError}`;
};

export const getNodeRoleMeta = (
  role?: string,
): { label: string; color: "primary" | "secondary" | "success" | "default" } => {
  switch ((role || "").trim().toLowerCase()) {
    case "entry":
      return { label: "前置入口", color: "primary" };
    case "ix":
      return { label: "IX中转", color: "secondary" };
    case "landing":
      return { label: "落地", color: "success" };
    default:
      return { label: "未设置", color: "default" };
  }
};

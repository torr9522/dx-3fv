import type { NodeLivenessState } from "@/api/types";

export const getConnectionStatusMeta = (
  status: NodeLivenessState,
): { color: "success" | "danger" | "primary" | "default"; text: string } => {
  switch (status) {
    case "online":
      return { color: "success", text: "在线" };
    case "connecting":
      return { color: "primary", text: "连接中" };
    case "timeout":
      return { color: "danger", text: "超时" };
    case "pending_registration":
      return { color: "default", text: "待注册" };
    case "error":
      return { color: "danger", text: "异常" };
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
      return "已停止";
    case "unverified":
    case "":
      return "未验证";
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

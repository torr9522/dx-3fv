export type StatusTone = "default" | "primary" | "success" | "warning" | "danger";

export interface StatusDisplay {
  text: string;
  color: StatusTone;
}

const unknown = (value: unknown): StatusDisplay => ({
  text: value === undefined || value === null || String(value).trim() === ""
    ? "未知"
    : `未知（${String(value)}）`,
  color: "default",
});

export const getBusinessStatusDisplay = (status: unknown): StatusDisplay => {
  if (status === 1 || status === "active" || status === "enabled") {
    return { text: "已启用", color: "success" };
  }
  if (status === 0 || status === "inactive" || status === "disabled") {
    return { text: "已停用", color: "default" };
  }
  if (status === "paused") return { text: "已暂停", color: "warning" };
  if (status === "deleted") return { text: "已删除", color: "danger" };
  if (status === -1 || status === "error" || status === "failed") {
    return { text: "异常", color: "danger" };
  }
  return unknown(status);
};

export const getRuntimeStatusDisplay = (status: unknown): StatusDisplay => {
  switch (String(status ?? "").trim().toLowerCase()) {
    case "active":
    case "applied":
    case "running":
      return { text: "运行中", color: "success" };
    case "pending":
      return { text: "等待下发", color: "primary" };
    case "cleanup_pending":
      return { text: "等待清理", color: "primary" };
    case "paused":
    case "stopped":
      return { text: "已停止", color: "default" };
    case "degraded":
      return { text: "异常", color: "warning" };
    case "error":
    case "failed":
    case "missing":
      return { text: "下发失败", color: "danger" };
    case "deleted":
      return { text: "已删除", color: "default" };
    default:
      return unknown(status);
  }
};

export const getDiagnosisStatusDisplay = (status: unknown): StatusDisplay => {
  switch (String(status ?? "").trim().toUpperCase()) {
    case "PASS":
      return { text: "正常", color: "success" };
    case "FAIL":
      return { text: "故障", color: "danger" };
    case "TCP_NOT_APPLICABLE":
      return { text: "TCP 不适用", color: "default" };
    case "UNVERIFIED":
      return { text: "未验证", color: "warning" };
    case "NOT_PROBED":
      return { text: "未检测", color: "default" };
    case "RUNNING":
      return { text: "探测中", color: "primary" };
    default:
      return unknown(status);
  }
};

export const getVerificationStatusDisplay = (status: unknown): StatusDisplay => {
  switch (String(status ?? "").trim().toLowerCase()) {
    case "verified":
      return { text: "已核验", color: "success" };
    case "local":
      return { text: "本地直连", color: "success" };
    case "unverified":
      return { text: "未核验", color: "warning" };
    case "failed":
      return { text: "核验失败", color: "danger" };
    default:
      return unknown(status);
  }
};

export const getLeaseStatusDisplay = (status: unknown): StatusDisplay => {
  switch (String(status ?? "").trim().toLowerCase()) {
    case "active":
      return { text: "使用中", color: "success" };
    case "releasing":
    case "release_pending":
      return { text: "等待释放", color: "warning" };
    case "released":
      return { text: "已释放", color: "default" };
    default:
      return unknown(status);
  }
};

export const getHealthStatusDisplay = (
  status: unknown,
  failureStreak = 0,
  successStreak = 0,
  failureReason = "",
): StatusDisplay => {
  switch (String(status ?? "").trim().toLowerCase()) {
    case "healthy":
      return { text: "正常", color: "success" };
    case "degraded":
      return {
        text: `异常确认中（${Math.max(1, failureStreak)}/2）`,
        color: "warning",
      };
    case "timeout":
      return { text: "故障", color: "danger" };
    case "offline":
      return { text: "节点离线", color: "danger" };
    case "stale":
      return { text: "结果已过期", color: "warning" };
    case "paused":
      return { text: "已暂停", color: "default" };
    case "recovering":
      return {
        text: `恢复确认中（${Math.max(1, successStreak)}/2）`,
        color: "primary",
      };
    case "partial":
      return { text: "部分验证", color: "warning" };
    case "unverified":
      if (failureReason.includes("TCP 不适用")) {
        return { text: "TCP 不适用", color: "default" };
      }
      return { text: "TCP 不适用", color: "default" };
    case "checking":
      return { text: "探测中", color: "primary" };
    case "waiting":
    case "":
      return { text: "等待探测", color: "default" };
    default:
      return unknown(status);
  }
};

export const getLatencyToneClass = (latencyMs: number): string => {
  if (latencyMs < 80) return "text-success-600 dark:text-success-400";
  if (latencyMs < 180) return "text-primary-600 dark:text-primary-400";
  if (latencyMs < 300) return "text-warning-600 dark:text-warning-400";
  return "text-warning-700 dark:text-warning-300";
};

export const getFailureStageLabel = (stage: unknown): string => {
  switch (String(stage ?? "").trim().toLowerCase()) {
    case "gz":
      return "广州入口";
    case "gz_to_ix":
      return "广州入口到 IX";
    case "ix":
      return "IX";
    case "ix_to_landing":
      return "IX 到落地";
    case "landing":
      return "落地";
    case "end_to_end":
      return "端到端";
    case "agent":
      return "Agent";
    case "runtime":
      return "Runtime";
    default:
      return stage ? String(stage) : "-";
  }
};

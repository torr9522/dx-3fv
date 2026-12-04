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
      return { text: "检测失败", color: "danger" };
    case "UNVERIFIED":
      return { text: "未验证", color: "warning" };
    case "NOT_PROBED":
      return { text: "未检测", color: "default" };
    case "RUNNING":
      return { text: "检测中", color: "primary" };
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

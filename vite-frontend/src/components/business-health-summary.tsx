import type { BusinessHealthApiItem } from "@/api";

import { Chip } from "@/shadcn-bridge/heroui/chip";
import {
  getFailureStageLabel,
  getHealthStatusDisplay,
  getLatencyToneClass,
} from "@/utils/status-display";

interface BusinessHealthSummaryProps {
  health?: BusinessHealthApiItem;
  enabled?: boolean;
  compact?: boolean;
}

export function BusinessHealthSummary({
  health,
  enabled = true,
  compact = false,
}: BusinessHealthSummaryProps) {
  const effectiveStatus = !enabled
    ? "paused"
    : health?.effectiveStatus || health?.status || "waiting";

  const display = getHealthStatusDisplay(
    effectiveStatus,
    health?.failureStreak,
    health?.successStreak,
    health?.failureReason,
  );
  const showLatency =
    enabled &&
    (effectiveStatus === "healthy" || effectiveStatus === "recovering") &&
    health !== undefined &&
    health.latencyMs > 0;
  const isAbnormal =
    enabled &&
    (effectiveStatus === "timeout" ||
      effectiveStatus === "degraded" ||
      effectiveStatus === "offline" ||
      effectiveStatus === "stale");
  const checkedTime = health?.checkedTime
    ? new Date(health.checkedTime).toLocaleString()
    : "尚未探测";

  return (
    <div className="min-w-0 space-y-1 text-xs text-default-500">
      <div className="flex flex-wrap items-center gap-1.5">
        <span>链路：</span>
        <Chip color={display.color} size="sm" variant="flat">
          {display.text}
        </Chip>
        {showLatency ? (
          <span
            className={`font-medium ${getLatencyToneClass(health.latencyMs)}`}
            title="预计全链路延迟（真实网络分段估算之和）"
          >
            约 {health.latencyMs.toFixed(1)} ms
          </span>
        ) : null}
        {compact && isAbnormal && health?.failureStage ? (
          <span className="text-danger truncate max-w-[16rem]">
            故障段：{getFailureStageLabel(health.failureStage)}
          </span>
        ) : null}
      </div>
      {!compact ? (
        <div className="flex flex-wrap gap-x-3 gap-y-1">
          <span>最近探测：{checkedTime}</span>
          {isAbnormal && health?.failureStage ? (
            <span>故障段：{getFailureStageLabel(health.failureStage)}</span>
          ) : null}
          {isAbnormal && health?.failureReason ? (
            <span className="break-words text-danger">
              {health.failureReason}
            </span>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

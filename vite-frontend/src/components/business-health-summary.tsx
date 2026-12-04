import type { BusinessHealthApiItem } from "@/api";

import { Chip } from "@/shadcn-bridge/heroui/chip";
import {
  getFailureStageLabel,
  getHealthStatusDisplay,
} from "@/utils/status-display";

interface BusinessHealthSummaryProps {
  health?: BusinessHealthApiItem;
  compact?: boolean;
}

export function BusinessHealthSummary({ health, compact = false }: BusinessHealthSummaryProps) {
  const display = getHealthStatusDisplay(
    health?.status || "waiting",
    health?.failureStreak,
    health?.successStreak,
    health?.failureReason,
  );
  const checkedTime = health?.checkedTime
    ? new Date(health.checkedTime).toLocaleString()
    : "尚未检测";

  return (
    <div className="min-w-0 space-y-1 text-xs text-default-500">
      <div className="flex flex-wrap items-center gap-1.5">
        <span>线路健康：</span>
        <Chip color={display.color} size="sm" variant="flat">
          {display.text}
        </Chip>
        {health && health.latencyMs > 0 ? <span>{health.latencyMs.toFixed(1)} ms</span> : null}
      </div>
      {!compact ? (
        <div className="flex flex-wrap gap-x-3 gap-y-1">
          <span>最近检测：{checkedTime}</span>
          {health?.failureStage ? <span>故障位置：{getFailureStageLabel(health.failureStage)}</span> : null}
          {health?.failureReason ? <span className="break-words text-danger">{health.failureReason}</span> : null}
        </div>
      ) : null}
    </div>
  );
}

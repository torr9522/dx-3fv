import Network from "./network";

export interface NodePortUsageSummary {
  kind: string;
  rangeStart: number;
  rangeEnd: number;
  total: number;
  used: number;
  excluded: number;
  speedtestPort: number;
}

export interface SpeedtestPoint {
  elapsedMs: number;
  mbps: number;
  bytes: number;
}

export interface SpeedtestDirectionResult {
  fromNodeId: number;
  fromNodeName: string;
  toNodeId: number;
  toNodeName: string;
  label: string;
  bytes: number;
  durationMs: number;
  avgMbps: number;
  peakMbps: number;
  currentMbps: number;
  points: SpeedtestPoint[];
}

export interface SpeedtestTask {
  taskId: string;
  state:
    | "preparing"
    | "connecting"
    | "forward_running"
    | "reverse_running"
    | "completed"
    | "canceled"
    | "failed"
    | "timeout";
  sourceNodeId: number;
  sourceNodeName: string;
  targetNodeId: number;
  targetNodeName: string;
  dialNodeId: number;
  listenNodeId: number;
  listenIp: string;
  listenPort: number;
  swapped: boolean;
  durationSec: number;
  connectMs: number;
  streamMode: string;
  scopeNotice: string;
  error?: string;
  startedAt: number;
  updatedAt: number;
  finishedAt?: number;
  forward: SpeedtestDirectionResult;
  reverse: SpeedtestDirectionResult;
}

export const setNodeSpeedtestPort = (data: {
  nodeId: number;
  mode: "auto" | "manual" | "clear";
  port?: number;
}) => Network.post<{ nodeId: number; speedtestPort: number; portUsage?: NodePortUsageSummary }>("/node/speedtest-port/set", data);

export const startSpeedtest = (data: {
  sourceNodeId: number;
  targetNodeId: number;
  durationSec: number;
}) => Network.post<SpeedtestTask>("/speedtest/start", data);

export const getSpeedtestStatus = (taskId?: string) =>
  Network.post<any>("/speedtest/status", taskId ? { taskId } : {});

export const stopSpeedtest = (taskId: string) =>
  Network.post<SpeedtestTask>("/speedtest/stop", { taskId });

export const dismissSpeedtest = (taskId?: string) =>
  Network.post<{ cleared: boolean }>("/speedtest/dismiss", { taskId: taskId || "" });

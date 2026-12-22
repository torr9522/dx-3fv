export const BYTES_PER_GB = 1024 * 1024 * 1024;
export const MAX_TRAFFIC_LIMIT_GB = 1000000;

export function trafficLimitBytesToGbInput(bytes?: number | null): string {
  if (!bytes || !Number.isFinite(bytes) || bytes <= 0) {
    return "";
  }
  const gb = bytes / BYTES_PER_GB;
  const fixed = gb >= 1 ? gb.toFixed(4) : gb.toFixed(6);
  return fixed.replace(/\.0+$/, "").replace(/(\.\d*?[1-9])0+$/, "$1");
}

export function formatTrafficLimitGb(bytes?: number | null): string {
  const text = trafficLimitBytesToGbInput(bytes);
  return text ? `${text} GB` : "不限";
}

export function parseTrafficLimitGbInput(raw: string): {
  value: number;
  error?: string;
} {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { value: 0 };
  }
  const parsed = Number(trimmed);
  if (!Number.isFinite(parsed) || parsed < 0) {
    return { value: 0, error: "流量限制必须为大于等于 0 的数字（单位 GB）" };
  }
  if (parsed > MAX_TRAFFIC_LIMIT_GB) {
    return { value: 0, error: `流量限制不能超过 ${MAX_TRAFFIC_LIMIT_GB} GB` };
  }
  return { value: parsed };
}

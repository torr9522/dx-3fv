export interface PortRangeSegment {
  start: number;
  end: number;
}

export function parsePortRangeSegments(spec?: string | null): PortRangeSegment[] {
  const trimmed = String(spec || "").trim();
  if (!trimmed) return [];
  const rawSegments: PortRangeSegment[] = [];
  for (const raw of trimmed.split(",")) {
    const part = raw.trim();
    if (!part) continue;
    if (part.includes("-")) {
      const [aRaw, bRaw] = part.split("-", 2);
      const a = Number(aRaw.trim());
      const b = Number(bRaw.trim());
      if (!Number.isInteger(a) || !Number.isInteger(b) || a <= 0 || b <= 0) {
        continue;
      }
      const start = Math.max(1, Math.min(a, b));
      const end = Math.min(65535, Math.max(a, b));
      if (start <= end) rawSegments.push({ start, end });
      continue;
    }
    const p = Number(part);
    if (Number.isInteger(p) && p >= 1 && p <= 65535) {
      rawSegments.push({ start: p, end: p });
    }
  }
  if (rawSegments.length <= 1) return rawSegments;
  rawSegments.sort((x, y) => (x.start !== y.start ? x.start - y.start : x.end - y.end));
  const merged: PortRangeSegment[] = [rawSegments[0]];
  for (let i = 1; i < rawSegments.length; i++) {
    const last = merged[merged.length - 1];
    const cur = rawSegments[i];
    if (cur.start <= last.end + 1) {
      last.end = Math.max(last.end, cur.end);
    } else {
      merged.push({ ...cur });
    }
  }
  return merged;
}

export function isPortAllowedInSpec(
  spec: string | null | undefined,
  port: number,
): boolean {
  if (!Number.isInteger(port) || port < 1 || port > 65535) return false;
  const trimmed = String(spec || "").trim();
  if (!trimmed) return true;
  const segments = parsePortRangeSegments(trimmed);
  if (segments.length === 0) return true;
  for (const seg of segments) {
    if (port < seg.start) return false;
    if (port <= seg.end) return true;
  }
  return false;
}

export function summarizePortRangeSpec(spec?: string | null): string {
  const trimmed = String(spec || "").trim();
  if (!trimmed) return "1-65535";
  const parts = trimmed
    .split(",")
    .map((p) => p.trim())
    .filter(Boolean);
  if (parts.length <= 3) return parts.join(",");
  return `${parts.slice(0, 3).join(",")} 等 ${parts.length} 段`;
}

export function formatEntryPortHint(
  nodePort?: string | null,
  nodeName?: string | null,
  isEdit?: boolean,
): string {
  const trimmed = String(nodePort || "").trim();
  const hostPrefix = nodeName ? `当前主机（${nodeName}）` : "当前主机";
  if (!trimmed) {
    return isEdit
      ? "保留原值不迁移；留空自动分配主机允许范围内的可用端口"
      : "留空自动分配当前主机允许范围内的可用端口，并排除保留/已占用端口（含 SSH 22）";
  }
  const summary = summarizePortRangeSpec(trimmed);
  return isEdit
    ? `保留原值不迁移；${hostPrefix}允许入口端口：${summary}（留空自动分配范围内可用端口）`
    : `${hostPrefix}允许入口端口：${summary}；留空自动分配范围内可用端口（排除 SSH 22 及已占用端口）`;
}

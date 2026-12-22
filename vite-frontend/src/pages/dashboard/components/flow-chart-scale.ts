export interface FlowChartPoint {
  time: string;
  flow: number;
}

export function formatFlowAxisTick(value: number | string): string {
  const v = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(v) || v <= 0) return "0";
  if (v < 1024) return `${Math.round(v)}B`;
  if (v < 1024 * 1024) return `${(v / 1024).toFixed(1)}K`;
  if (v < 1024 * 1024 * 1024) return `${(v / (1024 * 1024)).toFixed(1)}M`;
  return `${(v / (1024 * 1024 * 1024)).toFixed(1)}G`;
}

// DX3FV-0267: Compute deterministic strictly ascending 5-tick YAxis scale so Recharts 3.x
// never renders out-of-order or left-clipped labels across B/K/M/G unit boundaries.
export function computeFlowYAxisScale(chartData: FlowChartPoint[]): {
  domain: [number, number];
  ticks: number[];
} {
  let maxVal = 0;
  for (const pt of chartData || []) {
    const n = Number(pt?.flow ?? 0);
    if (Number.isFinite(n) && n > maxVal) maxVal = n;
  }
  if (maxVal <= 0) {
    return { domain: [0, 4], ticks: [0, 1, 2, 3, 4] };
  }
  let unit = 1;
  if (maxVal >= 1024 * 1024 * 1024) unit = 1024 * 1024 * 1024;
  else if (maxVal >= 1024 * 1024) unit = 1024 * 1024;
  else if (maxVal >= 1024) unit = 1024;

  const scaled = maxVal / unit;
  const rawStep = scaled / 4;
  const mag = Math.pow(10, Math.floor(Math.log10(rawStep)));
  const norm = rawStep / mag;
  let niceNorm = 10;
  if (norm <= 1) niceNorm = 1;
  else if (norm <= 2) niceNorm = 2;
  else if (norm <= 2.5) niceNorm = 2.5;
  else if (norm <= 5) niceNorm = 5;
  const step = niceNorm * mag * unit;
  const ticks = [0, step, step * 2, step * 3, step * 4];
  return { domain: [0, step * 4], ticks };
}

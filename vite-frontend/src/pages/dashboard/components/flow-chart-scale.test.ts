import assert from "node:assert/strict";
import test from "node:test";
import { computeFlowYAxisScale, formatFlowAxisTick } from "./flow-chart-scale.ts";

test("DX3FV-0267 FlowChartCard Y-axis monotonic scale across B/K/M/G", () => {
  const cases = [0, 512, 1023, 1024, 93 * 1024, 1.5 * 1024 * 1024, 2.7 * 1024 * 1024 * 1024];
  for (const maxFlow of cases) {
    const { domain, ticks } = computeFlowYAxisScale([
      { time: "00:00", flow: 0 },
      { time: "01:00", flow: maxFlow },
    ]);
    assert.equal(ticks.length, 5);
    assert.equal(ticks[0], 0);
    assert.equal(domain[0], 0);
    assert.equal(domain[1], ticks[4]);
    assert.ok(domain[1] >= maxFlow);
    for (let i = 1; i < ticks.length; i++) {
      assert.ok(ticks[i] > ticks[i - 1], `ticks not strictly ascending for ${maxFlow}: ${ticks}`);
    }
    assert.equal(formatFlowAxisTick(ticks[0]), "0");
  }
});
